package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"

	gomysql "github.com/go-sql-driver/mysql"
	"github.com/golang-migrate/migrate/v4"
	migratemysql "github.com/golang-migrate/migrate/v4/database/mysql"
	_ "github.com/golang-migrate/migrate/v4/source/file"

	"lefit/backend/internal/platform/config"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "migration failed (%T), inspect version and dirty state\n", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) < 2 {
		return errors.New("usage: migrate <up|down [steps|all]|version>")
	}

	dsn, err := config.LoadDSN()
	if err != nil {
		return err
	}
	parsed, err := gomysql.ParseDSN(dsn)
	if err != nil {
		return fmt.Errorf("parse dsn: %w", err)
	}
	parsed.MultiStatements = true

	db, err := sql.Open("mysql", parsed.FormatDSN())
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()

	driver, err := migratemysql.WithInstance(db, &migratemysql.Config{})
	if err != nil {
		return fmt.Errorf("init migrate driver: %w", err)
	}
	m, err := migrate.NewWithDatabaseInstance("file://"+migrationsDir(), "mysql", driver)
	if err != nil {
		return fmt.Errorf("init migrator: %w", err)
	}

	switch os.Args[1] {
	case "up":
		if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			return err
		}
		return reportVersion(m)
	case "down":
		steps := -1
		if len(os.Args) > 2 && os.Args[2] != "all" {
			steps, err = strconv.Atoi(os.Args[2])
			if err != nil || steps < 1 {
				return errors.New("down steps must be a positive integer or 'all'")
			}
		}
		var downErr error
		if steps > 0 {
			downErr = m.Steps(-steps)
		} else {
			downErr = m.Down()
		}
		if downErr != nil && !errors.Is(downErr, migrate.ErrNoChange) {
			return downErr
		}
		return reportVersion(m)
	case "version":
		return reportVersion(m)
	default:
		return fmt.Errorf("unknown command %q", os.Args[1])
	}
}

func reportVersion(m *migrate.Migrate) error {
	version, dirty, err := m.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		fmt.Println("version: none")
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Printf("version: %d dirty: %t\n", version, dirty)
	return nil
}

func migrationsDir() string {
	if dir := os.Getenv("MIGRATIONS_DIR"); dir != "" {
		return dir
	}
	if _, err := os.Stat("migrations"); err == nil {
		return "migrations"
	}
	return "../migrations"
}
