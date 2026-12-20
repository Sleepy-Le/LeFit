package main

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"lefit/backend/internal/platform/database"
	"lefit/backend/internal/user/model"
	"lefit/backend/internal/user/repository"
)

func TestSeedNeverPromotesUser(t *testing.T) {
	dsn := os.Getenv("LEFIT_PHASE25_TEST_DSN")
	if dsn == "" {
		t.Skip("isolated phase25_blank required")
	}
	require.Regexp(t, regexp.MustCompile(`@tcp\(127\.0\.0\.1:[0-9]+\)/phase25_blank\?`), dsn)
	ctx := context.Background()
	db, err := database.Open(ctx, database.Options{DSN: dsn, MaxOpenConns: 2})
	require.NoError(t, err)
	pool, _ := db.DB()
	defer pool.Close()
	users := repository.New(db)
	name := "seed" + time.Now().Format("150405.000000000")
	t.Setenv("LEFIT_DATABASE_DSN", dsn)
	t.Setenv("ADMIN_EMAIL", "")
	t.Setenv("ADMIN_USERNAME", name)
	t.Setenv("ADMIN_PASSWORD", "replace-with-random-password")
	require.Error(t, run())
	t.Setenv("ADMIN_PASSWORD", strings.Repeat("x", 20))
	u := &model.User{Username: name, Email: name + "@example.invalid", PasswordHash: "!", Status: 1}
	require.NoError(t, users.CreateWithRole(ctx, u, "USER"))
	require.ErrorContains(t, run(), "refusing")
	got, err := users.FindByUsername(ctx, name)
	require.NoError(t, err)
	require.Len(t, got.Roles, 1)
	require.Equal(t, "USER", got.RoleCode())
	t.Setenv("ADMIN_USERNAME", name+"a")
	require.NoError(t, run())
	require.NoError(t, run())
	a, err := users.FindByUsername(ctx, name+"a")
	require.NoError(t, err)
	require.Len(t, a.Roles, 1)
	require.Equal(t, "ADMIN", a.RoleCode())
}
