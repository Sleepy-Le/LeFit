package memory

import (
	"context"
	"lefit/backend/internal/privacy"
	"log/slog"
	"time"

	"gorm.io/gorm"
	"lefit/backend/internal/ai"
)

// Each row holds its latest desired state. A new revision supersedes any
// lease immediately. No DB transaction is held across a network call.
func (s *Service) Run(ctx context.Context) {
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			busy, err := s.process(ctx)
			if err != nil && ctx.Err() == nil {
				slog.Warn("memory queue unavailable")
			}
			if busy && err == nil {
				timer.Reset(100 * time.Millisecond)
			} else {
				timer.Reset(2 * time.Second)
			}
		}
	}
}

func (s *Service) process(ctx context.Context) (bool, error) {
	db := s.db.WithContext(ctx)
	var m Item
	var enabled bool
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw(`SELECT * FROM memories WHERE EXISTS(SELECT 1 FROM users WHERE id=memories.user_id AND status=1) AND state IN ('pending','running','retry','failed')
 AND (state<>'failed' OR deleted=1 OR attempts<5 OR NOT EXISTS (SELECT 1 FROM memory_settings ms WHERE ms.user_id=memories.user_id AND ms.enabled=1 AND ms.consent=memories.consent)) AND due<=NOW(3) ORDER BY due,id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&m).Error; err != nil || m.ID == 0 {
			return err
		}
		if err := tx.Raw("SELECT enabled FROM memory_settings WHERE user_id=? AND consent=?", m.UserID, m.Consent).Scan(&enabled).Error; err != nil {
			return err
		}
		m.Attempts++
		return tx.Exec("UPDATE memories SET state='running',attempts=?,due=DATE_ADD(NOW(3),INTERVAL 90 SECOND) WHERE id=?", m.Attempts, m.ID).Error
	})
	if err != nil || m.ID == 0 {
		return false, err
	}
	lease := func(tx *gorm.DB) *gorm.DB {
		return tx.Model(&Item{}).Where("id=? AND user_id=? AND consent=? AND version=? AND attempts=? AND state='running'", m.ID, m.UserID, m.Consent, m.Version, m.Attempts)
	}
	if s.limits != nil {
		a, limitErr := s.index.Take(ctx, s.limits, m.UserID)
		if limitErr != nil || a.Blocked != "" {
			// Deferral is not a failed attempt. Keep removal work eligible for retries.
			delay := max(5, int(a.RetryAfter/time.Second)+1)
			if limitErr != nil {
				delay = 30
			}
			return true, lease(db).Updates(map[string]any{"attempts": m.Attempts - 1, "state": "retry", "due": gorm.Expr("DATE_ADD(NOW(3),INTERVAL ? SECOND)", delay)}).Error
		}
		defer a.Release()
	}
	if enabled && !m.Deleted && s.authorize {
		sourceCtx := ctx
		ctx, err = privacy.Bind(ctx, s.db, m.UserID)
		if err != nil {
			return true, err
		}
		if !privacy.Allowed(ctx, "health", "ai", "memory") {
			enabled = false
			ctx = sourceCtx
		}
	}
	if enabled && m.Dirty && !m.Deleted {
		err = db.Transaction(func(tx *gorm.DB) error {
			if err := summarize(tx, &m); err != nil {
				return err
			}
			return lease(tx).Updates(map[string]any{"dirty": false, "content": m.Content, "cycle_versions": m.CycleVersions}).Error
		})
	}
	remove := !enabled || m.Deleted || m.Content == ""
	if err == nil {
		timeout, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		err = s.client.SyncMemory(timeout, ai.MemoryJob{UserID: m.UserID, ID: m.ID, Consent: m.Consent, Version: m.Version, Remove: remove})
	}
	state := "ready"
	if remove {
		state = "clean"
	}
	updates := map[string]any{}
	if err != nil {
		state = "retry"
		delay := 5 << min(m.Attempts-1, 8)
		if m.Attempts >= 5 {
			state = "failed"
			delay = 3600
		}
		updates["due"] = gorm.Expr("DATE_ADD(NOW(3),INTERVAL ? SECOND)", delay)
	}
	updates["state"] = state
	return true, lease(db).Updates(updates).Error
}
