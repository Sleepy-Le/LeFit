package rights

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

type locator struct {
	ID       uint64
	ThreadID string
}
type Job struct {
	ID        uint64    `json:"id"`
	Owner     uint64    `json:"-"`
	Receipt   string    `json:"receipt"`
	Namespace string    `json:"-"`
	Threads   string    `json:"-"`
	Stage     string    `json:"stage"`
	Due       time.Time `json:"due"`
	RescanAt  time.Time `json:"rescan_at"`
	Attempts  int       `json:"attempts"`
	LastError string    `json:"last_error"`
}

var safeEnv = regexp.MustCompile("^[a-zA-Z0-9_-]{1,64}$")

// Transactional deletion is the write fence. Every private root references
// users; racing child inserts either finish before the delete or fail the FK.
func (s *Service) close(tx *gorm.DB, id uint64, receipt string) error {
	if !safeEnv.MatchString(s.Namespace) {
		return review
	}
	// Refuse inconsistent legacy links before any cross-owner cascade.
	var unsafe bool
	if err := tx.Raw(`SELECT EXISTS(SELECT 1 FROM chat_messages m JOIN chat_sessions s ON m.session_id=s.id WHERE s.user_id=? AND m.user_id<>?)
 OR EXISTS(SELECT 1 FROM journal_layers l JOIN journal_pages p ON l.page_id=p.id LEFT JOIN files f ON f.id=l.file_id LEFT JOIN food_checkins c ON c.id=l.checkin_id WHERE p.user_id<>? AND (f.owner_user_id=? OR c.user_id=?))
 OR EXISTS(SELECT 1 FROM cycle_slots s JOIN workouts w ON w.id=s.workout_id JOIN training_cycles c ON c.id=s.cycle_id WHERE w.user_id=? AND c.user_id<>?)
 OR EXISTS(SELECT 1 FROM food_previews p JOIN files f ON p.file_id=f.id WHERE f.owner_user_id=? AND p.user_id<>?)`, id, id, id, id, id, id, id, id, id).Scan(&unsafe).Error; err != nil {
		return err
	}
	if unsafe {
		return review
	}
	var threads = []locator{}
	if err := tx.Raw("SELECT id,thread_id FROM chat_sessions WHERE user_id=? FOR UPDATE", id).Scan(&threads).Error; err != nil {
		return err
	}
	raw, err := json.Marshal(threads)
	if err != nil {
		return err
	}
	prefix := fmt.Sprintf("%s/%d/", s.Namespace, id)
	var files []struct{ ObjectKey, Purpose string }
	if err := tx.Raw("SELECT object_key,purpose FROM files WHERE owner_user_id=? FOR UPDATE", id).Scan(&files).Error; err != nil {
		return err
	}
	for _, f := range files {
		if !strings.HasPrefix(strings.TrimPrefix(f.ObjectKey, "staging/"), prefix) {
			return review
		}
		switch f.Purpose {
		case "chat_image", "life_image", "food_image", "food_sticker":
		default:
			return review
		}
	}
	if err := tx.Exec(`INSERT INTO rights_jobs(owner,receipt,namespace,threads,rescan_at)
 VALUES(?,?,?,?,DATE_ADD(NOW(3),INTERVAL 65 MINUTE))`, id, receipt, s.Namespace, string(raw)).Error; err != nil {
		return err
	}
	// Ordered RESTRICT edges. All other private children cascade, including
	// snapshots, sources, layers, refresh credentials and export grants.
	for _, q := range []string{
		"DELETE FROM privacy_events WHERE user_id=?",
		"DELETE FROM memories WHERE user_id=?",
		"DELETE FROM training_cycles WHERE user_id=?",
		"DELETE FROM workouts WHERE user_id=?",
		"DELETE FROM journal_pages WHERE user_id=?",
		"DELETE FROM food_checkins WHERE user_id=?",
		"DELETE FROM chat_sessions WHERE user_id=?",
		"DELETE FROM files WHERE owner_user_id=? AND parent_file_id IS NOT NULL",
		"DELETE FROM files WHERE owner_user_id=?",
	} {
		if err := tx.Exec(q, id).Error; err != nil {
			return err
		}
	}
	return changed(tx.Exec("DELETE FROM users WHERE id=? AND status=1", id))
}

func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.step(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("rights cleanup pending")
			}
		}
	}
}

// Lease expires on crash. Compare-and-swap protects a successor from stale
// completions. No open transaction during external operations.
func (s *Service) step(ctx context.Context) error {
	db := s.DB.WithContext(ctx)
	if err := db.Exec("DELETE FROM rights_exports WHERE expires_at<=NOW(3) LIMIT 100").Error; err != nil {
		return err
	}
	var j Job
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw(`SELECT * FROM rights_jobs WHERE stage IN ('private','objects','rescan')
 AND due<=NOW(3) AND (stage!='rescan' OR rescan_at<=NOW(3)) ORDER BY due,id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&j).Error; err != nil || j.ID == 0 {
			return err
		}
		j.Attempts++
		return tx.Exec("UPDATE rights_jobs SET attempts=?,due=DATE_ADD(NOW(3),INTERVAL 5 MINUTE),last_error='' WHERE id=?", j.Attempts, j.ID).Error
	})
	if err != nil || j.ID == 0 {
		return err
	}
	next := "objects"
	task, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	if j.Stage == "private" {
		err = s.private(task, j)
		// A cache/index outage must not postpone an initial object sweep.
		if err != nil && task.Err() == nil {
			_ = s.objects(task, j)
		}
	} else {
		next = "rescan"
		if j.Stage == "rescan" {
			next = "review"
		}
		err = s.objects(task, j)
		if err == nil && j.Stage == "rescan" {
			err = s.private(task, j)
		}
	}
	update := db.Table("rights_jobs").Where("id=? AND stage=? AND attempts=?", j.ID, j.Stage, j.Attempts)
	if err != nil {
		return update.Updates(map[string]any{"last_error": j.Stage + "_unverified", "due": gorm.Expr("DATE_ADD(NOW(3),INTERVAL ? SECOND)", min(3600, 30<<min(j.Attempts-1, 7)))}).Error
	}
	changes := map[string]any{"stage": next, "due": gorm.Expr("NOW(3)")}
	if next == "rescan" {
		changes["due"] = gorm.Expr("rescan_at")
	}
	if next == "review" {
		changes["threads"] = "[]"
	}
	return update.Updates(changes).Error
}

func (s *Service) objects(ctx context.Context, j Job) error {
	if j.Namespace != s.Namespace || !safeEnv.MatchString(j.Namespace) || j.Owner == 0 {
		return review
	}
	prefix := fmt.Sprintf("%s/%d/", j.Namespace, j.Owner)
	var n int64
	if err := s.DB.WithContext(ctx).Raw(`SELECT COUNT(*) FROM files WHERE
 LEFT(object_key,?)=? OR LEFT(object_key,?)=?`, len(prefix), prefix, len(prefix)+8, "staging/"+prefix).Scan(&n).Error; err != nil {
		return err
	}
	if n != 0 {
		return review
	}
	return s.Sweep(ctx, j.Namespace, j.Owner)
}

func (s *Service) private(ctx context.Context, j Job) error {
	var refs []locator
	if err := json.Unmarshal([]byte(j.Threads), &refs); err != nil {
		return err
	}
	id := strconv.FormatUint(j.Owner, 10)
	keys := []string{"lefit:cache:profile:ai-context:v1:" + id, "lefit:rl:budget:chat:user:" + id}
	for _, scope := range []string{"rights-action", "rights-download", "session", "chat", "vision", "polish", "confirm", "workout", "sticker", "memory-index", "memory-write", "file:presign", "file:sign"} {
		k := "lefit:rl:budget:" + scope + ":" + id
		keys = append(keys, k, k+":active")
	}
	for _, scope := range []string{"verify", "ticket", "download"} {
		k := "lefit:rl:rights:" + scope + ":user:" + id
		keys = append(keys, k+":window", k+":lock")
	}
	threads := []string{}
	for _, ref := range refs {
		keys = append(keys, fmt.Sprintf("lefit:rl:budget:chat:session:%d", ref.ID))
		threads = append(threads, ref.ThreadID)
	}
	for _, pattern := range []string{"lefit:rl:file:daily:" + id + ":*", "lefit:rl:pose:events:user:" + id + ":session:*"} {
		iter := s.Redis.Scan(ctx, 0, pattern, 100).Iterator()
		for iter.Next(ctx) {
			keys = append(keys, iter.Val())
		}
		if err := iter.Err(); err != nil {
			return err
		}
	}
	if err := s.Redis.Del(ctx, keys...).Err(); err != nil {
		return err
	}
	n, err := s.Redis.Exists(ctx, keys...).Result()
	if err != nil || n != 0 {
		return errors.New("cache pending")
	}
	for {
		size := min(50, len(threads))
		if err := s.Purge(ctx, j.Owner, threads[:size]); err != nil {
			return err
		}
		threads = threads[size:]
		if len(threads) == 0 {
			return nil
		}
	}
}
