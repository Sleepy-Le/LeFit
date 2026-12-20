package health

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
)

type Checker interface {
	Name() string
	Check(ctx context.Context) error
}

type CheckerFunc struct {
	CheckName string
	Fn        func(ctx context.Context) error
}

func (c CheckerFunc) Name() string { return c.CheckName }

func (c CheckerFunc) Check(ctx context.Context) error {
	if c.Fn == nil {
		return errors.New("checker is not configured")
	}
	return c.Fn(ctx)
}

type SQLChecker struct {
	name     string
	db       *sql.DB
	pgVector bool
}

func MySQL(db *sql.DB) Checker {
	return &SQLChecker{name: "mysql", db: db}
}

func Postgres(db *sql.DB) Checker {
	return &SQLChecker{name: "postgres", db: db, pgVector: true}
}

func (c *SQLChecker) Name() string { return c.name }

func (c *SQLChecker) Check(ctx context.Context) error {
	if c.db == nil {
		return fmt.Errorf("%s is not configured", c.name)
	}
	if err := c.db.PingContext(ctx); err != nil {
		return err
	}
	if !c.pgVector {
		return nil
	}
	var exists bool
	if err := c.db.QueryRowContext(
		ctx,
		"SELECT EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'vector')",
	).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return errors.New("pgvector extension is missing")
	}
	return nil
}

type Handler struct {
	log      *slog.Logger
	checkers []Checker
	draining func() bool
}

func New(log *slog.Logger, checkers ...Checker) *Handler {
	if log == nil {
		log = slog.Default()
	}
	return &Handler{log: log, checkers: checkers}
}

// LogStartup 对每个依赖执行一次启动检查，只记录名称与结果，
// 避免日志中出现 DSN、bucket、object key 或密钥。
func LogStartup(ctx context.Context, log *slog.Logger, checkers ...Checker) {
	if log == nil {
		log = slog.Default()
	}
	var wg sync.WaitGroup
	for _, checker := range checkers {
		checker := checker
		wg.Add(1)
		go func() {
			defer wg.Done()
			checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			if err := checker.Check(checkCtx); err != nil {
				log.Warn("startup dependency check failed", "dependency", checker.Name())
				return
			}
			log.Info("startup dependency check ok", "dependency", checker.Name())
		}()
	}
	wg.Wait()
}

func (h *Handler) WithDrainCheck(check func() bool) *Handler {
	h.draining = check
	return h
}

func (h *Handler) Health(c *gin.Context) {
	response.OK(c, gin.H{"status": "ok"})
}

func (h *Handler) Ready(c *gin.Context) {
	if h.draining != nil && h.draining() {
		c.Error(apperr.ErrShuttingDown)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	checks := make(map[string]string, len(h.checkers))
	failed := make([]string, 0)
	for _, checker := range h.checkers {
		name := checker.Name()
		if err := checker.Check(ctx); err != nil {
			checks[name] = "failed"
			failed = append(failed, name)
			continue
		}
		checks[name] = "ok"
	}
	if len(failed) > 0 {
		h.log.Warn("readiness checks failed", "checks", strings.Join(failed, ","))
		c.Error(apperr.ErrNotReady.WithCause(
			fmt.Errorf("failed checks: %s", strings.Join(failed, ",")),
		))
		return
	}
	response.OK(c, gin.H{"status": "ok", "checks": checks})
}
