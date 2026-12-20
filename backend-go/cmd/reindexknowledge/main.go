package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"gorm.io/gorm"

	"lefit/backend/internal/platform/config"
	"lefit/backend/internal/platform/database"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "reindexknowledge:", err)
		os.Exit(1)
	}
}

func run() error {
	dsn, err := config.LoadDSN()
	if err != nil {
		return err
	}
	ctx := context.Background()
	db, err := database.Open(ctx, database.Options{
		DSN:             dsn,
		MaxOpenConns:    5,
		MaxIdleConns:    1,
		ConnMaxLifetime: 5 * time.Minute,
	})
	if err != nil {
		return err
	}
	now := time.Now()
	inserted := int64(0)
	requeued := int64(0)
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(`
			INSERT INTO knowledge_index_tasks (
				document_id, doc_id, doc_version, status, attempts, max_attempts,
				next_attempt_at, created_at, updated_at
			)
			SELECT d.id, d.doc_id, d.published_version, 'pending', 0, 3,
			       ?, ?, ?
			FROM knowledge_documents d
			LEFT JOIN knowledge_index_tasks t
			       ON t.doc_id = d.doc_id AND t.doc_version = d.published_version
			WHERE d.status = 'published'
			  AND d.published_version IS NOT NULL
			  AND t.id IS NULL
		`, now, now, now)
		if result.Error != nil {
			return result.Error
		}
		inserted = result.RowsAffected

		result = tx.Exec(`
			UPDATE knowledge_index_tasks t
			JOIN knowledge_documents d
			  ON d.id = t.document_id
			   AND d.published_version = t.doc_version
			SET t.status = 'pending',
			    t.attempts = 0,
			    t.next_attempt_at = ?,
			    t.lease_expires_at = NULL,
			    t.claimed_by = NULL,
			    t.last_error = NULL,
			    t.finished_at = NULL,
			    t.updated_at = ?
			WHERE d.status = 'published'
		`, now, now)
		if result.Error != nil {
			return result.Error
		}
		requeued = result.RowsAffected
		return tx.Exec(
			"UPDATE knowledge_base_state SET version = version + 1, updated_at = ? WHERE id = 1",
			now,
		).Error
	})
	if err != nil {
		return err
	}
	fmt.Printf("requeued=%d inserted=%d\n", requeued, inserted)
	return nil
}
