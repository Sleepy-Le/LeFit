package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/knowledge/model"
	"lefit/backend/internal/knowledge/repository"
)

type IndexClient interface {
	IndexKnowledge(ctx context.Context, payload ai.KnowledgeIndexRequest) (int, error)
}

type WorkerOptions struct {
	WorkerID  string
	Interval  time.Duration
	Lease     time.Duration
	RetryBase time.Duration
}

type Worker struct {
	repo      repository.Repository
	ai        IndexClient
	log       *slog.Logger
	workerID  string
	interval  time.Duration
	lease     time.Duration
	retryBase time.Duration
	now       func() time.Time
}

func NewWorker(
	repo repository.Repository,
	aiClient IndexClient,
	options WorkerOptions,
	log *slog.Logger,
) *Worker {
	if log == nil {
		log = slog.Default()
	}
	if options.WorkerID == "" {
		options.WorkerID = uuid.NewString()
	}
	if options.Interval <= 0 {
		options.Interval = 2 * time.Second
	}
	if options.Lease <= 0 {
		options.Lease = 5 * time.Minute
	}
	if options.RetryBase <= 0 {
		options.RetryBase = 5 * time.Second
	}
	return &Worker{
		repo:      repo,
		ai:        aiClient,
		log:       log,
		workerID:  options.WorkerID,
		interval:  options.Interval,
		lease:     options.Lease,
		retryBase: options.RetryBase,
		now:       time.Now,
	}
}

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := w.ProcessOne(ctx); err != nil {
				w.log.Warn("knowledge index worker tick failed", "error", err)
			}
		}
	}
}

func (w *Worker) ProcessOne(ctx context.Context) error {
	task, err := w.repo.ClaimTask(ctx, w.workerID, w.now(), w.lease)
	if errors.Is(err, repository.ErrNoTask) {
		return nil
	}
	if err != nil {
		return err
	}
	if task.Attempts > task.MaxAttempts {
		w.failTask(ctx, task, "索引重试次数已用尽", false)
		return nil
	}

	document, err := w.repo.FindDocument(ctx, task.DocumentID)
	if err != nil {
		w.failTask(ctx, task, fmt.Sprintf("读取文档失败: %v", err), true)
		return nil
	}
	version, err := w.repo.FindVersion(ctx, task.DocID, task.DocVersion)
	if err != nil {
		w.failTask(ctx, task, fmt.Sprintf("读取文档版本失败: %v", err), true)
		return nil
	}

	request := ai.KnowledgeIndexRequest{
		RequestID:  uuid.NewString(),
		DocID:      task.DocID,
		DocVersion: task.DocVersion,
		FileID:     version.FileID,
		Title:      document.Title,
		SourceName: document.SourceName,
		PublishedAt: func() int64 {
			if version.PublishedAt == nil {
				return 0
			}
			return version.PublishedAt.Unix()
		}(),
	}
	if document.Tags != nil {
		request.Tags = *document.Tags
	}

	renewCtx, cancelRenew := context.WithCancel(ctx)
	defer cancelRenew()
	go w.renewLease(renewCtx, task.ID)

	chunkCount, err := w.ai.IndexKnowledge(ctx, request)
	cancelRenew()
	if err != nil {
		w.failTask(ctx, task, err.Error(), task.Attempts < task.MaxAttempts)
		return nil
	}
	if err := w.repo.MarkTaskSucceeded(
		context.WithoutCancel(ctx),
		task.ID,
		task.DocID,
		task.DocVersion,
		uint32(chunkCount),
		w.now(),
	); err != nil {
		w.log.Error("mark knowledge index task succeeded failed", "task_id", task.ID, "error", err)
		return err
	}
	w.log.Info(
		"knowledge index task succeeded",
		"task_id", task.ID,
		"doc_id", task.DocID,
		"doc_version", task.DocVersion,
		"chunk_count", chunkCount,
	)
	return nil
}

func (w *Worker) failTask(ctx context.Context, task *model.Task, message string, retry bool) {
	var retryAt *time.Time
	if retry {
		next := w.now().Add(w.retryBase << (task.Attempts - 1))
		retryAt = &next
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := w.repo.MarkTaskFailed(
		cleanupCtx,
		task.ID,
		task.DocID,
		task.DocVersion,
		message,
		retryAt,
		w.now(),
	); err != nil {
		w.log.Error("mark knowledge index task failed failed", "task_id", task.ID, "error", err)
		return
	}
	w.log.Warn(
		"knowledge index task failed",
		"task_id", task.ID,
		"doc_id", task.DocID,
		"doc_version", task.DocVersion,
		"retry", retry,
		"error", message,
	)
}

func (w *Worker) renewLease(ctx context.Context, taskID uint64) {
	interval := w.lease / 3
	if interval < 10*time.Second {
		interval = 10 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := w.repo.RenewLease(ctx, taskID, w.workerID, w.now().Add(w.lease)); err != nil {
				w.log.Warn("renew knowledge index task lease failed", "task_id", taskID, "error", err)
			}
		}
	}
}
