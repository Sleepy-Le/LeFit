package main

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"strings"
	"time"

	"lefit/backend/internal/auth/password"
	"lefit/backend/internal/platform/config"
	"lefit/backend/internal/platform/database"
	usermodel "lefit/backend/internal/user/model"
	userrepo "lefit/backend/internal/user/repository"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "adminseed failed: check credentials, role conflict and database")
		os.Exit(1)
	}
}

func run() error {
	username := strings.TrimSpace(os.Getenv("ADMIN_USERNAME"))
	plainPassword := os.Getenv("ADMIN_PASSWORD")
	email := strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))
	if username == "" || plainPassword == "" {
		return errors.New("ADMIN_USERNAME and ADMIN_PASSWORD are required")
	}
	if len(plainPassword) < 16 || len(plainPassword) > 72 || strings.HasPrefix(plainPassword, "replace-") {
		return errors.New("ADMIN_PASSWORD must be 16–72 bytes and not a placeholder")
	}
	if email == "" {
		email = username + "@lefit.local"
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return fmt.Errorf("ADMIN_EMAIL is not a valid email: %w", err)
	}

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
	users := userrepo.New(db)

	existing, err := users.FindByUsername(ctx, username)
	if err == nil {
		if len(existing.Roles) != 1 || existing.RoleCode() != "ADMIN" {
			return errors.New("refusing to elevate an existing account")
		}
		fmt.Println("admin already initialized, credentials unchanged")
		return nil
	}
	if !errors.Is(err, userrepo.ErrNotFound) {
		return err
	}

	hash, err := password.Hash(plainPassword, 12)
	if err != nil {
		return err
	}
	admin := &usermodel.User{
		Username:     username,
		Email:        strings.ToLower(email),
		PasswordHash: hash,
		Status:       usermodel.StatusActive,
	}
	if err := users.CreateWithRole(ctx, admin, "ADMIN"); err != nil {
		return err
	}
	fmt.Println("admin created")
	return nil
}
