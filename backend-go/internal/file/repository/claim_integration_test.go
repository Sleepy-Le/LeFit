package repository

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"lefit/backend/internal/platform/database"
)

func TestClaimStickerSQLExecutesOnMySQL(t *testing.T) {
	dsn := os.Getenv("LEFIT_DATABASE_DSN")
	if dsn == "" {
		t.Skip("LEFIT_DATABASE_DSN is not set")
	}
	db, err := database.Open(context.Background(), database.Options{
		DSN:             dsn,
		MaxOpenConns:    2,
		MaxIdleConns:    1,
		ConnMaxLifetime: time.Minute,
	})
	require.NoError(t, err)

	const query = `SELECT id FROM files WHERE variant = ? AND status = ? AND deleted_at IS NULL ` +
		`AND (sticker_next_attempt_at IS NULL OR sticker_next_attempt_at <= ?) ` +
		`AND (sticker_lease_expires_at IS NULL OR sticker_lease_expires_at <= ?) ` +
		`AND (SELECT COUNT(*) FROM files AS active ` +
		`WHERE active.owner_user_id = files.owner_user_id ` +
		`AND active.variant = ? AND active.deleted_at IS NULL ` +
		`AND active.sticker_lease_expires_at > ?) < ? ` +
		`ORDER BY id ASC LIMIT 1 FOR UPDATE SKIP LOCKED`
	var ids []uint64
	err = db.WithContext(context.Background()).Raw(
		query,
		"sticker",
		"pending",
		time.Now(),
		time.Now(),
		"sticker",
		time.Now(),
		2,
	).Scan(&ids).Error
	require.NoError(t, err)
}
