package database

import (
	"context"
	"errors"
	"log/slog"

	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

type slogGormLogger struct {
	log   *slog.Logger
	level gormlogger.LogLevel
	slow  time.Duration
}

func NewSlowLogger(log *slog.Logger, slow time.Duration) gormlogger.Interface {
	if log == nil {
		log = slog.Default()
	}
	if slow <= 0 {
		slow = 500 * time.Millisecond
	}
	return &slogGormLogger{
		log:   log,
		level: gormlogger.Warn,
		slow:  slow,
	}
}

func (l *slogGormLogger) LogMode(level gormlogger.LogLevel) gormlogger.Interface {
	clone := *l
	clone.level = level
	return &clone
}

func (l *slogGormLogger) Info(_ context.Context, msg string, _ ...any) {
	if l.level >= gormlogger.Info {
		l.log.Debug("sql_info")
	}
}

func (l *slogGormLogger) Warn(_ context.Context, msg string, _ ...any) {
	if l.level >= gormlogger.Warn {
		l.log.Warn("sql_warn")
	}
}

func (l *slogGormLogger) Error(_ context.Context, msg string, _ ...any) {
	if l.level >= gormlogger.Error {
		l.log.Error("sql_error")
	}
}

func (l *slogGormLogger) Trace(
	_ context.Context,
	begin time.Time,
	fc func() (string, int64),
	err error,
) {
	if l == nil || l.level == gormlogger.Silent || fc == nil {
		return
	}
	elapsed := time.Since(begin)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) &&
		l.level >= gormlogger.Error {
		_, rows := fc()
		l.log.Error(
			"sql_error",
			"elapsed_ms", elapsed.Milliseconds(),
			"rows", rows,
		)
		return
	}
	if elapsed < l.slow || l.level < gormlogger.Warn {
		return
	}
	_, rows := fc()
	l.log.Warn(
		"slow_sql",
		"elapsed_ms", elapsed.Milliseconds(),
		"rows", rows,
	)
}
