package privacy

import (
	"context"
	"gorm.io/gorm"
)

// Locate returns owner-scoped storage roots, without exporting content, URLs or credentials.
// Its caller must authenticate the data subject. Child rows follow the roots' foreign keys.
type Locations struct {
	Rows       map[string]int64
	ObjectKeys []string
	Threads    []string
	MemoryIDs  []uint64
}

func Locate(db *gorm.DB, uid uint64) (Locations, error) {
	out := Locations{Rows: map[string]int64{}}
	if uid == 0 {
		return out, Denied
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		for _, table := range []string{"refresh_tokens", "user_confirmations", "privacy_events", "user_profiles", "user_conditions", "user_body_metrics", "daily_states", "workouts", "training_cycles", "training_plans", "pose_sessions", "food_checkins", "food_previews", "journal_pages", "journal_polishes", "chat_sessions", "chat_messages", "memory_settings", "memories", "rights_tickets", "rights_exports"} {
			var n int64
			if err := tx.Table(table).Where("user_id=?", uid).Count(&n).Error; err != nil {
				return err
			}
			out.Rows[table] = n
		}
		if err := tx.Table("files").Where("owner_user_id=?", uid).Pluck("object_key", &out.ObjectKeys).Error; err != nil {
			return err
		}
		if err := tx.Table("chat_sessions").Where("user_id=?", uid).Pluck("thread_id", &out.Threads).Error; err != nil {
			return err
		}
		return tx.Table("memories").Where("user_id=?", uid).Pluck("id", &out.MemoryIDs).Error
	})
	return out, err
}

// Fence adds the revision predicate to the same SQL statement as a derived write.
func Fence(ctx context.Context) func(*gorm.DB) *gorm.DB {
	return func(q *gorm.DB) *gorm.DB {
		if g, ok := ctx.Value(key{}).(grant); ok {
			return q.Where("EXISTS (SELECT 1 FROM users WHERE id=? AND status=1) AND NOT EXISTS (SELECT 1 FROM privacy_events WHERE user_id=? AND id>?)", g.uid, g.uid, g.Revision)
		}
		return q
	}
}
