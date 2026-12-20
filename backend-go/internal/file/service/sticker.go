package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"image/png"
	"lefit/backend/internal/privacy"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/file/dto"
	"lefit/backend/internal/file/model"
	"lefit/backend/internal/file/repository"
)

const (
	stickerLongEdge = 512
	stickerMaxBytes = 204800
)

type StickerRenderer interface {
	RenderSticker(ctx context.Context, payload ai.StickerRenderRequest) (*ai.StickerRenderResult, error)
}

func (s *Service) WithStickerRenderer(renderer StickerRenderer) *Service {
	s.renderer = renderer
	return s
}

func (s *Service) EnsureSticker(
	ctx context.Context,
	userID, originalFileID uint64,
	style string,
) (*dto.StickerView, error) {
	file, err := s.repo.FindByID(ctx, originalFileID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.ErrFileNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if file.OwnerUserID != userID || file.Kind != model.KindImage ||
		file.Status != model.StatusReady {
		return nil, apperr.ErrFileNotFound
	}
	if file.Purpose != model.PurposeLifeImage && file.Purpose != model.PurposeFoodImage && file.Purpose != model.PurposeChatImage {
		return nil, apperr.ErrFileNotFound
	}
	sticker, err := s.ensureSticker(ctx, file, style, true)
	if err != nil {
		return nil, err
	}
	if sticker == nil {
		return nil, apperr.ErrFileNotFound
	}
	return stickerView(sticker), nil
}

func (s *Service) StickerStatus(
	ctx context.Context,
	userID, stickerID uint64,
) (*dto.StickerView, error) {
	sticker, err := s.repo.FindByID(ctx, stickerID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.ErrFoodStickerNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if sticker.OwnerUserID != userID || sticker.Variant != model.VariantSticker {
		return nil, apperr.ErrFoodStickerNotFound
	}
	return stickerView(sticker), nil
}

func (s *Service) RetrySticker(
	ctx context.Context,
	userID, stickerID uint64,
) (*dto.StickerView, error) {
	sticker, err := s.repo.FindByID(ctx, stickerID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.ErrFoodStickerNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if sticker.OwnerUserID != userID || sticker.Variant != model.VariantSticker {
		return nil, apperr.ErrFoodStickerNotFound
	}
	if sticker.Status != model.StatusFailed {
		return nil, apperr.ErrFoodStickerNotFailed
	}
	if err := s.repo.ResetSticker(ctx, sticker.ID, s.now()); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, apperr.ErrFoodStickerNotFailed
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	sticker.Status = model.StatusPending
	sticker.ErrorKey = ""
	return stickerView(sticker), nil
}

func (s *Service) RunStickerWorker(ctx context.Context) {
	workers := s.stickerGlobalConcurrency
	if workers <= 0 {
		workers = 4
	}
	var group sync.WaitGroup
	for i := 0; i < workers; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			s.runStickerWorkerLoop(ctx)
		}()
	}
	group.Wait()
}

func (s *Service) runStickerWorkerLoop(ctx context.Context) {
	s.processStickerTasks(ctx)
	ticker := time.NewTicker(s.stickerWorkerInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.processStickerTasks(ctx)
		}
	}
}

func (s *Service) processStickerTasks(ctx context.Context) {
	for {
		sticker, err := s.repo.ClaimStickerTask(
			ctx,
			"go-sticker-"+uuid.NewString()[:8],
			s.now(),
			s.stickerWorkerLease,
			s.stickerUserConcurrency,
		)
		if err != nil {
			s.log.Warn("claim sticker task failed", "error", apperr.LogValue(err))
			return
		}
		if sticker == nil {
			return
		}
		s.processSticker(ctx, sticker)
		if ctx.Err() != nil {
			return
		}
	}
}

func (s *Service) processSticker(ctx context.Context, sticker *model.File) {
	if ctx.Err() != nil {
		s.releaseStickerForShutdown(ctx, sticker)
		return
	}
	if s.privacyDB != nil {
		bound, err := privacy.Bind(ctx, s.privacyDB, sticker.OwnerUserID)
		if err != nil || !privacy.Allowed(bound, "photo") {
			s.failSticker(ctx, sticker, apperr.ErrFoodStickerRenderFailed)
			return
		}
		ctx = bound
	}
	if s.renderer == nil {
		s.failSticker(ctx, sticker, apperr.ErrAIStickerRenderFailed)
		return
	}
	runCtx, cancel := context.WithTimeout(ctx, s.stickerTimeout)
	defer cancel()

	result, err := s.generateSticker(runCtx, sticker)
	if err != nil {
		if ctx.Err() != nil {
			s.releaseStickerForShutdown(ctx, sticker)
			return
		}
		appErr := apperr.ErrFoodStickerRenderFailed
		var typed *apperr.Error
		if errors.As(err, &typed) {
			appErr = typed
		}
		s.log.Warn(
			"sticker generation failed",
			"file_id", sticker.ID,
			"attempt", sticker.StickerAttempts,
			"error_key", appErr.Key,
		)
		s.retryOrFailSticker(ctx, sticker, appErr)
		return
	}
	if privacy.Bound(ctx) && privacy.Check(ctx) != nil {
		_ = s.store.DeleteObject(ctx, sticker.ObjectKey)
		s.failSticker(ctx, sticker, apperr.ErrFoodStickerRenderFailed)
		return
	}
	if err := s.repo.MarkStickerReady(
		ctx,
		sticker.ID,
		int64(len(result.data)),
		result.width,
		result.height,
		result.sha256,
		result.lowConfidence,
		s.now(),
	); err != nil {
		_ = s.store.DeleteObject(ctx, sticker.ObjectKey)
		s.log.Error("persist ready sticker failed", "file_id", sticker.ID, "error", apperr.LogValue(err))
		return
	}
	if s.backfiller != nil && sticker.ParentFileID != nil {
		if err := s.backfiller.BackfillSticker(
			ctx, sticker.OwnerUserID, *sticker.ParentFileID, sticker.ID,
		); err != nil {
			s.log.Warn("backfill sticker to checkins failed", "file_id", sticker.ID, "error", apperr.LogValue(err))
		}
	}
}

type renderedSticker struct {
	data          []byte
	width, height int
	sha256        string
	lowConfidence bool
}

func (s *Service) generateSticker(
	ctx context.Context,
	sticker *model.File,
) (*renderedSticker, error) {
	if sticker.ParentFileID == nil || sticker.StickerStyle == nil || sticker.StyleVersion == nil {
		return nil, fmt.Errorf("sticker metadata is incomplete")
	}
	style := *sticker.StickerStyle
	version := *sticker.StyleVersion
	result, err := s.renderer.RenderSticker(ctx, ai.StickerRenderRequest{
		RequestID:      uuid.NewString(),
		UserID:         sticker.OwnerUserID,
		SourceFileID:   *sticker.ParentFileID,
		StickerStyle:   style,
		StyleVersion:   version,
		TargetLongEdge: stickerLongEdge,
		MaxBytes:       stickerMaxBytes,
	})
	if err != nil {
		return nil, err
	}
	data, err := base64.StdEncoding.DecodeString(result.ImageBase64)
	if err != nil {
		return nil, apperr.ErrAIInvalidOutput.WithCause(err)
	}
	if len(data) == 0 || len(data) > stickerMaxBytes {
		return nil, apperr.ErrAIStickerRenderFailed
	}
	if result.MimeType != "image/png" {
		return nil, apperr.ErrAIInvalidOutput
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 ||
		config.Width > stickerLongEdge || config.Height > stickerLongEdge {
		return nil, apperr.ErrAIInvalidOutput.WithCause(err)
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	if !strings.EqualFold(digest, result.Sha256) {
		return nil, apperr.ErrAIInvalidOutput.WithCause(errors.New("sticker sha256 mismatch"))
	}
	if privacy.Bound(ctx) && privacy.Check(ctx) != nil {
		return nil, privacy.Changed
	}
	if err := s.store.PutObject(
		ctx,
		sticker.ObjectKey,
		bytes.NewReader(data),
		int64(len(data)),
		"image/png",
	); err != nil {
		return nil, apperr.ErrFileStorageUnavailable.WithCause(err)
	}
	return &renderedSticker{
		data:          data,
		width:         config.Width,
		height:        config.Height,
		sha256:        digest,
		lowConfidence: result.LowConfidence,
	}, nil
}

func (s *Service) releaseStickerForShutdown(ctx context.Context, sticker *model.File) {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := s.repo.ScheduleStickerRetry(cleanupCtx, sticker.ID, s.now()); err != nil {
		s.log.Warn("release sticker task for shutdown failed", "file_id", sticker.ID, "error", apperr.LogValue(err))
	}
}

func (s *Service) retryOrFailSticker(
	ctx context.Context,
	sticker *model.File,
	appErr *apperr.Error,
) {
	if sticker.StickerAttempts < s.stickerMaxAttempts {
		backoff := s.stickerRetryBase
		for i := 1; i < sticker.StickerAttempts; i++ {
			backoff *= 2
		}
		if err := s.repo.ScheduleStickerRetry(ctx, sticker.ID, s.now().Add(backoff)); err != nil {
			s.log.Error("schedule sticker retry failed", "file_id", sticker.ID, "error", apperr.LogValue(err))
		}
		return
	}
	if err := s.repo.MarkStickerFailed(ctx, sticker.ID, apperr.ErrFoodStickerRenderFailed.Key); err != nil {
		s.log.Error("mark sticker failed failed", "file_id", sticker.ID, "error", apperr.LogValue(err))
	}
}

func (s *Service) failSticker(ctx context.Context, sticker *model.File, appErr *apperr.Error) {
	if err := s.repo.MarkStickerFailed(ctx, sticker.ID, appErr.Key); err != nil {
		s.log.Error("mark sticker failed failed", "file_id", sticker.ID, "error", apperr.LogValue(err))
	}
}
