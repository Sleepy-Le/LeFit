package service

import (
	"context"
	"log/slog"
	"time"

	"lefit/backend/internal/pose/dto"
	"lefit/backend/internal/pose/repository"
)

const maxSessionDuration = 60 * time.Minute

type Worker struct {
	service  *Service
	interval time.Duration
	log      *slog.Logger
}

func NewWorker(service *Service, interval time.Duration, log *slog.Logger) *Worker {
	if interval <= 0 {
		interval = time.Minute
	}
	if log == nil {
		log = slog.Default()
	}
	return &Worker{service: service, interval: interval, log: log}
}

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.expire(ctx)
		}
	}
}

func (w *Worker) expire(ctx context.Context) {
	now := w.service.now()
	sessions, err := w.service.repo.StaleActiveSessions(
		ctx,
		now.Add(-maxSessionDuration),
		50,
	)
	if err != nil {
		w.log.Warn("pose expiry scan failed", "error", err)
		return
	}
	for _, session := range sessions {
		config := dto.RuleConfigPayload{}
		if configModel, err := w.service.repo.GetRuleConfigByVersion(
			ctx,
			session.ActionType,
			session.RuleVersion,
		); err == nil {
			if parsed, err := parseRuleConfig(configModel.ConfigJSON); err == nil {
				config = parsed
			}
		}
		err := w.service.repo.ExpireSession(
			ctx,
			session.ID,
			now,
			func(input repository.FinishInput) (repository.FinishOutput, error) {
				return buildFinish(input, config)
			},
		)
		if err != nil {
			w.log.Warn("pose session expiry failed", "session_id", session.ID, "error", err)
			continue
		}
		if w.service.invalidate != nil {
			w.service.invalidate(ctx, session.UserID)
		}
		w.log.Info("pose session expired", "session_id", session.ID)
	}
}
