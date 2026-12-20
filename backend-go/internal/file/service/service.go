package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"io"
	"lefit/backend/internal/privacy"
	"log/slog"
	"mime"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/file/dto"
	"lefit/backend/internal/file/model"
	"lefit/backend/internal/file/repository"
	"lefit/backend/internal/platform/ossstore"
	"lefit/backend/internal/platform/ratelimit"
)

const (
	PurposeEquipmentImage    = model.PurposeEquipmentImage
	PurposeLifeImage         = model.PurposeLifeImage
	PurposeFoodImage         = model.PurposeFoodImage
	PurposeChatImage         = model.PurposeChatImage
	PurposeKnowledgeDocument = model.PurposeKnowledgeDocument
	PurposeFoodSticker       = model.PurposeFoodSticker
)

const (
	DefaultStickerStyleVersionPixel  = "u2netp-pixel-v1"
	DefaultStickerStyleVersionCutout = "u2netp-cutout-v1"
)

type PublishedEquipmentChecker interface {
	IsFileInPublishedEquipment(ctx context.Context, fileID uint64) (bool, error)
}

type StickerStyleProvider interface {
	StickerStyle(ctx context.Context, userID uint64) (string, error)
}

type StickerBackfiller interface {
	BackfillSticker(ctx context.Context, userID, originalFileID, stickerID uint64) error
}

type DocumentValidator interface {
	ValidateDocument(ctx context.Context, filename, mimeType string, data []byte) error
}

type RateLimiter interface {
	Acquire(context.Context, ...ratelimit.Bucket) (ratelimit.Admission, error)
	ReserveDaily(
		ctx context.Context,
		key string,
		amount, limit int64,
		ttl time.Duration,
	) (ratelimit.Result, error)
	ReleaseDaily(ctx context.Context, key string, amount int64) error
}

type ObjectStore interface {
	Bucket() string
	PublicEndpoint() string
	PresignTTL() time.Duration
	AssumePutObject(
		ctx context.Context,
		objectKey, sessionName string,
		ttl time.Duration,
	) (*ossstore.TemporaryCredentials, error)
	HeadObject(ctx context.Context, objectKey string) (*ossstore.ObjectMeta, error)
	ReadObject(ctx context.Context, objectKey string) (io.ReadCloser, error)
	DeleteObject(ctx context.Context, objectKey string) error
	PutObject(ctx context.Context, objectKey string, reader io.Reader, size int64, contentType string) error
	SignGetURL(ctx context.Context, objectKey string, ttl time.Duration) (string, error)
	ImageInfo(ctx context.Context, objectKey string) (*ossstore.ImageInfo, error)
}

type Options struct {
	Env                       string
	MaxImageBytes             int64
	MaxDocBytes               int64
	MaxImagePixels            int
	PresignTTL                time.Duration
	PresignLimitPerHour       int
	SignURLLimitPerHour       int
	GlobalMultiplier          int
	GlobalDailyQuotaBytes     int64
	DailyQuotaBytes           int64
	RateLimiter               RateLimiter
	PendingExpireAfter        time.Duration
	CleanupInterval           time.Duration
	StickerStyleVersionPixel  string
	StickerStyleVersionCutout string
	StickerWorkerInterval     time.Duration
	StickerWorkerLease        time.Duration
	StickerRetryBase          time.Duration
	StickerMaxAttempts        int
	StickerTimeout            time.Duration
	StickerDailyLimit         int
	StickerUserConcurrency    int
	StickerGlobalConcurrency  int
}

func (s *Service) WithPrivacy(db *gorm.DB) *Service { s.privacyDB = db; return s }

type Service struct {
	privacyDB                 *gorm.DB
	repo                      repository.Repository
	store                     ObjectStore
	refs                      PublishedEquipmentChecker
	validator                 DocumentValidator
	styles                    StickerStyleProvider
	backfiller                StickerBackfiller
	renderer                  StickerRenderer
	env                       string
	maxImageBytes             int64
	maxDocBytes               int64
	maxImagePixels            int
	presignTTL                time.Duration
	limits                    *Limits
	rateLimiter               RateLimiter
	globalMultiplier          int
	globalDailyQuotaBytes     int64
	dailyQuotaBytes           int64
	presignLimitPerHour       int
	signURLLimitPerHour       int
	pendingExpireAfter        time.Duration
	cleanupInterval           time.Duration
	stickerStyleVersionPixel  string
	stickerStyleVersionCutout string
	stickerWorkerInterval     time.Duration
	stickerWorkerLease        time.Duration
	stickerRetryBase          time.Duration
	stickerMaxAttempts        int
	stickerTimeout            time.Duration
	stickerDailyLimit         int
	stickerUserConcurrency    int
	stickerGlobalConcurrency  int
	log                       *slog.Logger
	now                       func() time.Time
}

func New(
	repo repository.Repository,
	store ObjectStore,
	refs PublishedEquipmentChecker,
	validator DocumentValidator,
	options Options,
	log *slog.Logger,
) *Service {
	if log == nil {
		log = slog.Default()
	}
	if options.Env == "" {
		options.Env = "dev"
	}
	if options.MaxImageBytes <= 0 {
		options.MaxImageBytes = 8 << 20
	}
	if options.MaxDocBytes <= 0 {
		options.MaxDocBytes = 20 << 20
	}
	if options.MaxImagePixels <= 0 {
		options.MaxImagePixels = 25_000_000
	}
	if options.PresignTTL <= 0 || options.PresignTTL > 15*time.Minute {
		options.PresignTTL = 15 * time.Minute
	}
	if options.PresignLimitPerHour <= 0 {
		options.PresignLimitPerHour = 30
	}
	if options.SignURLLimitPerHour <= 0 {
		options.SignURLLimitPerHour = 300
	}
	if options.GlobalMultiplier <= 0 {
		options.GlobalMultiplier = 10
	}
	if options.GlobalDailyQuotaBytes <= 0 {
		options.GlobalDailyQuotaBytes = 2048 << 20
	}
	if options.DailyQuotaBytes <= 0 {
		options.DailyQuotaBytes = 200 << 20
	}
	if options.PendingExpireAfter < 15*time.Minute {
		options.PendingExpireAfter = time.Hour
	}
	if options.CleanupInterval <= 0 {
		options.CleanupInterval = 10 * time.Minute
	}
	if strings.TrimSpace(options.StickerStyleVersionPixel) == "" {
		options.StickerStyleVersionPixel = DefaultStickerStyleVersionPixel
	}
	if strings.TrimSpace(options.StickerStyleVersionCutout) == "" {
		options.StickerStyleVersionCutout = DefaultStickerStyleVersionCutout
	}
	if options.StickerWorkerInterval <= 0 {
		options.StickerWorkerInterval = 2 * time.Second
	}
	if options.StickerWorkerLease <= 0 {
		options.StickerWorkerLease = 5 * time.Minute
	}
	if options.StickerRetryBase <= 0 {
		options.StickerRetryBase = 5 * time.Second
	}
	if options.StickerMaxAttempts <= 0 {
		options.StickerMaxAttempts = 2
	}
	if options.StickerTimeout <= 0 {
		options.StickerTimeout = 60 * time.Second
	}
	if options.StickerDailyLimit <= 0 {
		options.StickerDailyLimit = 100
	}
	if options.StickerUserConcurrency <= 0 {
		options.StickerUserConcurrency = 2
	}
	if options.StickerGlobalConcurrency <= 0 {
		options.StickerGlobalConcurrency = 4
	}
	service := &Service{
		repo:                      repo,
		store:                     newLoggedStore(store, log),
		refs:                      refs,
		validator:                 validator,
		env:                       options.Env,
		maxImageBytes:             options.MaxImageBytes,
		maxDocBytes:               options.MaxDocBytes,
		maxImagePixels:            options.MaxImagePixels,
		presignTTL:                options.PresignTTL,
		rateLimiter:               options.RateLimiter,
		globalMultiplier:          options.GlobalMultiplier,
		globalDailyQuotaBytes:     options.GlobalDailyQuotaBytes,
		dailyQuotaBytes:           options.DailyQuotaBytes,
		presignLimitPerHour:       options.PresignLimitPerHour,
		signURLLimitPerHour:       options.SignURLLimitPerHour,
		pendingExpireAfter:        options.PendingExpireAfter,
		cleanupInterval:           options.CleanupInterval,
		stickerStyleVersionPixel:  options.StickerStyleVersionPixel,
		stickerStyleVersionCutout: options.StickerStyleVersionCutout,
		stickerWorkerInterval:     options.StickerWorkerInterval,
		stickerWorkerLease:        options.StickerWorkerLease,
		stickerRetryBase:          options.StickerRetryBase,
		stickerMaxAttempts:        options.StickerMaxAttempts,
		stickerTimeout:            options.StickerTimeout,
		stickerDailyLimit:         options.StickerDailyLimit,
		stickerUserConcurrency:    options.StickerUserConcurrency,
		stickerGlobalConcurrency:  options.StickerGlobalConcurrency,
		log:                       log,
		now:                       time.Now,
	}
	service.limits = newLimits(
		options.PresignLimitPerHour,
		options.SignURLLimitPerHour,
		options.DailyQuotaBytes,
		service.now,
	)
	return service
}

func (s *Service) MaxImageBytes() int64 { return s.maxImageBytes }

func (s *Service) MaxDocBytes() int64 { return s.maxDocBytes }

func (s *Service) signBudget(ctx context.Context, uid uint64, upload bool) (func(), error) {
	scope, n, local := "file:sign", s.signURLLimitPerHour, s.limits.AllowSignURL
	if upload {
		scope, n, local = "file:presign", s.presignLimitPerHour, s.limits.AllowPresign
	}
	if s.rateLimiter == nil {
		if !local(uid) {
			return nil, apperr.ErrFilePresignLimit.WithRetryAfter(time.Hour)
		}
		return func() {}, nil
	}
	policy := ratelimit.Resource{Scope: scope, User: n, Global: n * s.globalMultiplier, Window: time.Hour, ActiveUser: 4, ActiveGlobal: 16, Timeout: time.Minute}
	a, err := policy.Take(ctx, s.rateLimiter, uid)
	if err != nil {
		return nil, apperr.ErrNotReady.WithCause(err)
	}
	if a.Blocked != "" {
		return nil, apperr.ErrFilePresignLimit.WithRetryAfter(a.RetryAfter)
	}
	return a.Release, nil
}

func (s *Service) reserveDaily(
	ctx context.Context,
	now time.Time,
	userID uint64,
	sizeBytes int64,
) (bool, time.Duration, error) {
	if s.rateLimiter == nil {
		return s.limits.ReserveDaily(userID, sizeBytes), 0, nil
	}
	key := dailyQuotaKey(userID, now)
	result, err := s.rateLimiter.ReserveDaily(
		ctx,
		key,
		sizeBytes,
		s.dailyQuotaBytes,
		untilNextDay(now),
	)
	if err != nil || !result.Allowed {
		return false, result.RetryAfter, err
	}
	global, err := s.rateLimiter.ReserveDaily(ctx, dailyQuotaKey(0, now), sizeBytes, s.globalDailyQuotaBytes, untilNextDay(now))
	if err != nil || !global.Allowed {
		s.releaseDaily(ctx, now, userID, sizeBytes)
	}
	return global.Allowed, global.RetryAfter, err
}

func (s *Service) releaseDaily(ctx context.Context, now time.Time, userID uint64, sizeBytes int64) {
	if s.rateLimiter == nil {
		s.limits.ReleaseDaily(userID, sizeBytes)
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	key := dailyQuotaKey(userID, now)
	if err := s.rateLimiter.ReleaseDaily(ctx, key, sizeBytes); err != nil {
		s.log.Warn("release daily upload quota failed", "user_id", userID, "error", apperr.LogValue(err))
	}
}

func dailyQuotaKey(userID uint64, now time.Time) string {
	return "file:daily:" + strconv.FormatUint(userID, 10) + ":" +
		now.In(stickerQuotaLocation).Format("2006-01-02")
}

func untilNextDay(now time.Time) time.Duration {
	local := now.In(stickerQuotaLocation)
	next := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, stickerQuotaLocation)
	ttl := next.Sub(now)
	if ttl <= 0 {
		return time.Minute
	}
	return ttl
}

func (s *Service) WithStickerStyleProvider(provider StickerStyleProvider) *Service {
	s.styles = provider
	return s
}

func (s *Service) WithStickerBackfiller(backfiller StickerBackfiller) *Service {
	s.backfiller = backfiller
	return s
}

func (s *Service) Presign(ctx context.Context, userID uint64, req dto.PresignRequest) (*dto.PresignView, error) {
	req.Purpose = strings.TrimSpace(req.Purpose)
	if model.IsPrivateImagePurpose(req.Purpose) && s.privacyDB != nil {
		if !privacy.Allowed(ctx, "photo") || req.Purpose != PurposeLifeImage && !privacy.Allowed(ctx, "vision") {
			return nil, privacy.Denied
		}
	}
	rule, err := s.presignRule(req)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	release, err := s.signBudget(ctx, userID, true)
	if err != nil {
		return nil, err
	}
	defer release()
	now := s.now()
	reserved, retryAfter, err := s.reserveDaily(ctx, now, userID, req.SizeBytes)
	if err != nil {
		return nil, apperr.ErrNotReady.WithCause(err)
	}
	if !reserved {
		return nil, apperr.ErrFilePresignLimit.WithRetryAfter(retryAfter)
	}
	extension := strings.ToLower(filepath.Ext(sanitizeName(req.Filename)))
	objectKey := fmt.Sprintf(
		"%s/%d/%s/%s/%s%s",
		s.env,
		userID,
		now.Format("2006"),
		now.Format("01"),
		uuid.NewString(),
		extension,
	)
	if model.IsPrivateImagePurpose(req.Purpose) {
		objectKey = "staging/" + objectKey
	}
	sessionName := fmt.Sprintf("lefit-%d-%s-%s", userID, req.Purpose, uuid.NewString()[:8])
	if len(sessionName) > 64 {
		sessionName = sessionName[:64]
	}
	credentials, err := s.store.AssumePutObject(ctx, objectKey, sessionName, s.presignTTL)
	if err != nil {
		s.releaseDaily(ctx, now, userID, req.SizeBytes)
		if s.rateLimiter != nil {
			s.releaseDaily(ctx, now, 0, req.SizeBytes)
		}
		s.log.Error("assume oss role", "error", apperr.LogValue(err), "user_id", userID, "purpose", req.Purpose)
		return nil, apperr.ErrFileStorageUnavailable.WithCause(err)
	}
	file := &model.File{
		OwnerUserID:  userID,
		ObjectKey:    objectKey,
		OriginalName: sanitizeName(req.Filename),
		MimeType:     rule.mimeType,
		Kind:         rule.kind,
		Variant:      model.VariantOriginal,
		Purpose:      strings.TrimSpace(req.Purpose),
		SizeBytes:    req.SizeBytes,
		Status:       model.StatusPending,
		CreatedAt:    now,
	}
	if err := s.repo.Create(ctx, file); err != nil {
		s.releaseDaily(ctx, now, userID, req.SizeBytes)
		if s.rateLimiter != nil {
			s.releaseDaily(ctx, now, 0, req.SizeBytes)
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if privacy.Bound(ctx) && privacy.Check(ctx) != nil {
		return nil, privacy.Changed
	}
	return &dto.PresignView{
		FileID:          file.ID,
		ObjectKey:       objectKey,
		Endpoint:        s.store.PublicEndpoint(),
		Bucket:          s.store.Bucket(),
		AccessKeyID:     credentials.AccessKeyID,
		AccessKeySecret: credentials.AccessKeySecret,
		SecurityToken:   credentials.SecurityToken,
		Expiration:      credentials.Expiration,
	}, nil
}

func (s *Service) Confirm(
	ctx context.Context,
	userID, fileID uint64,
	req dto.ConfirmRequest,
) (*dto.ConfirmView, error) {
	file, err := s.repo.FindByID(ctx, fileID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.ErrFileNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if file.OwnerUserID != userID {
		return nil, apperr.ErrFileNotFound
	}
	if model.IsPrivateImagePurpose(file.Purpose) && s.privacyDB != nil && (!privacy.Allowed(ctx, "photo") || file.Purpose != PurposeLifeImage && !privacy.Allowed(ctx, "vision")) {
		return nil, privacy.Denied
	}
	if req.StickerStyle != "" && file.Purpose != model.PurposeLifeImage && file.Purpose != model.PurposeFoodImage {
		return nil, apperr.ErrFileUploadInvalid.WithCause(
			errors.New("sticker_style 仅适用于打卡图片"),
		)
	}
	switch file.Status {
	case model.StatusReady:
		view := confirmView(file)
		sticker, err := s.ensureStickerForConfirm(ctx, file, req.StickerStyle)
		if err != nil {
			s.log.Warn("create sticker for confirmed image failed", "file_id", file.ID, "error", apperr.LogValue(err))
			return view, nil
		}
		view.Sticker = stickerView(sticker)
		return view, nil
	case model.StatusPending:
	default:
		return nil, apperr.ErrFileNotConfirmed
	}

	meta, err := s.store.HeadObject(ctx, file.ObjectKey)
	if errors.Is(err, ossstore.ErrObjectNotFound) {
		return nil, s.failConfirm(ctx, file, apperr.ErrFileUploadInvalid.WithCause(err))
	}
	if err != nil {
		return nil, apperr.ErrFileStorageUnavailable.WithCause(err)
	}
	if meta.SizeBytes != file.SizeBytes || normalizeMediaType(meta.ContentType) != file.MimeType {
		return nil, s.failConfirm(ctx, file, apperr.ErrFileUploadInvalid.WithCause(
			fmt.Errorf("object metadata mismatch: size=%d type=%s", meta.SizeBytes, meta.ContentType),
		))
	}

	width, height := 0, 0
	if file.Kind == model.KindImage {
		info, err := s.store.ImageInfo(ctx, file.ObjectKey)
		if errors.Is(err, ossstore.ErrObjectNotFound) || errors.Is(err, ossstore.ErrImageInvalid) {
			return nil, s.failConfirm(ctx, file, apperr.ErrFileUploadInvalid.WithCause(err))
		}
		if err != nil {
			return nil, apperr.ErrFileStorageUnavailable.WithCause(err)
		}
		if info.Width <= 0 || info.Height <= 0 || info.Width > s.maxImagePixels/info.Height ||
			!formatMatches(file.MimeType, info.Format) {
			return nil, s.failConfirm(ctx, file, apperr.ErrFileUploadInvalid.WithCause(
				fmt.Errorf("invalid image: %dx%d %s", info.Width, info.Height, info.Format),
			))
		}
		width, height = info.Width, info.Height
	} else {
		data, err := s.readObjectLimited(ctx, file.ObjectKey, s.maxDocBytes)
		if errors.Is(err, ossstore.ErrObjectNotFound) {
			return nil, s.failConfirm(ctx, file, apperr.ErrFileUploadInvalid.WithCause(err))
		}
		if errors.Is(err, apperr.ErrKnowledgeFileTooLarge) {
			return nil, s.failConfirm(ctx, file, apperr.ErrFileUploadInvalid.WithCause(err))
		}
		if err != nil {
			return nil, apperr.ErrFileStorageUnavailable.WithCause(err)
		}
		if err := s.validator.ValidateDocument(ctx, file.OriginalName, file.MimeType, data); err != nil {
			var appErr *apperr.Error
			if errors.As(err, &appErr) && appErr.Code >= 3000 && appErr.Code < 4000 {
				return nil, apperr.ErrFileStorageUnavailable.WithCause(err)
			}
			return nil, s.failConfirm(ctx, file, apperr.ErrFileUploadInvalid.WithCause(err))
		}
	}

	// The browser can still PUT to its temporary key. Only serve a new server-owned key.
	staging := file.ObjectKey
	if model.IsPrivateImagePurpose(file.Purpose) && s.privacyDB != nil {
		raw, err := s.readObjectLimited(ctx, staging, s.maxImageBytes)
		if err != nil {
			return nil, apperr.ErrFileStorageUnavailable
		}
		clean, err := canonicalImage(raw, file.MimeType, width, height, s.maxImagePixels)
		if err != nil || int64(len(clean)) > s.maxImageBytes {
			return nil, s.failConfirm(ctx, file, apperr.ErrFileUploadInvalid)
		}
		if err = privacy.Check(ctx); err != nil {
			return nil, err
		}
		file.ObjectKey = fmt.Sprintf("%s/%d/private/%s%s", s.env, userID, uuid.NewString(), filepath.Ext(staging))
		meta.SizeBytes = int64(len(clean))
		if err = s.store.PutObject(ctx, file.ObjectKey, bytes.NewReader(clean), meta.SizeBytes, file.MimeType); err != nil {
			return nil, apperr.ErrFileStorageUnavailable
		}
		if err = privacy.Check(ctx); err != nil {
			_ = s.store.DeleteObject(ctx, file.ObjectKey)
			return nil, err
		}
	}
	if err := s.repo.MarkReady(ctx, file.ID, file.ObjectKey, meta.SizeBytes, width, height, s.now()); err != nil {
		if staging != file.ObjectKey {
			_ = s.store.DeleteObject(ctx, file.ObjectKey)
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if staging != file.ObjectKey {
		_ = s.store.DeleteObject(ctx, staging)
	}
	file.Status = model.StatusReady
	file.SizeBytes = meta.SizeBytes
	file.Width = width
	file.Height = height
	view := confirmView(file)
	sticker, err := s.ensureStickerForConfirm(ctx, file, req.StickerStyle)
	if err != nil {
		s.log.Warn("create sticker for confirmed image failed", "file_id", file.ID, "error", apperr.LogValue(err))
		return view, nil
	}
	view.Sticker = stickerView(sticker)
	return view, nil
}

func (s *Service) SignURL(
	ctx context.Context,
	requesterID, fileID uint64,
	isAdmin bool,
	ttl time.Duration,
) (*dto.SignedURLView, error) {
	file, err := s.findAccessible(ctx, requesterID, fileID, isAdmin)
	if err != nil {
		return nil, err
	}
	if file.Status != model.StatusReady {
		return nil, apperr.ErrFileNotConfirmed
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	release, err := s.signBudget(ctx, requesterID, false)
	if err != nil {
		return nil, err
	}
	defer release()
	if ttl <= 0 {
		ttl = s.presignTTL
	}
	if ttl > 15*time.Minute {
		return nil, apperr.ErrFileUploadInvalid.WithCause(errors.New("签名有效期不能超过 15 分钟"))
	}
	signed, err := s.store.SignGetURL(ctx, file.ObjectKey, ttl)
	if err != nil {
		return nil, apperr.ErrFileStorageUnavailable.WithCause(err)
	}
	if privacy.Bound(ctx) && privacy.Check(ctx) != nil {
		return nil, privacy.Changed
	}
	return &dto.SignedURLView{URL: signed, ExpiresIn: int64(ttl / time.Second)}, nil
}

func (s *Service) Delete(ctx context.Context, requesterID, fileID uint64, isAdmin bool) error {
	file, err := s.findAccessible(ctx, requesterID, fileID, isAdmin)
	if err != nil {
		return err
	}
	if file.OwnerUserID != requesterID && !isAdmin {
		return apperr.ErrFileNotFound
	}
	referenced, err := s.repo.IsReferenced(ctx, file.ID)
	if err != nil {
		return apperr.ErrInternal.WithCause(err)
	}
	if referenced {
		return apperr.ErrFileInUse
	}
	return s.deleteRecordAndObject(ctx, file)
}

// DeleteSystem deletes a file for a server-side business operation. The caller
// must verify that no other business record still references the file.
func (s *Service) DeleteSystem(ctx context.Context, fileID uint64) error {
	file, err := s.repo.FindByID(ctx, fileID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return apperr.ErrInternal.WithCause(err)
	}
	return s.deleteRecordAndObject(ctx, file)
}

func (s *Service) deleteRecordAndObject(ctx context.Context, file *model.File) error {
	if err := s.store.DeleteObject(ctx, file.ObjectKey); err != nil &&
		!errors.Is(err, ossstore.ErrObjectNotFound) {
		return apperr.ErrFileStorageUnavailable.WithCause(err)
	}
	if err := s.repo.SoftDelete(ctx, file.ID, s.now()); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return apperr.ErrFileNotFound
		}
		return apperr.ErrInternal.WithCause(err)
	}
	return nil
}

func (s *Service) RequireVisionImage(
	ctx context.Context,
	ownerID, fileID uint64,
) (*model.File, error) {
	file, err := s.RequireReadyFile(ctx, ownerID, fileID, model.KindImage)
	if err != nil {
		return nil, err
	}
	if file.Purpose != model.PurposeFoodImage && file.Purpose != model.PurposeChatImage {
		return nil, apperr.ErrFileNotFound
	}
	return file, nil
}

func (s *Service) StickerReady(ctx context.Context, ownerID, fileID uint64) (bool, error) {
	file, err := s.repo.FindByID(ctx, fileID)
	if errors.Is(err, repository.ErrNotFound) {
		return false, apperr.ErrFoodStickerNotFound
	}
	if err != nil {
		return false, apperr.ErrInternal.WithCause(err)
	}
	if file.OwnerUserID != ownerID || file.Variant != model.VariantSticker {
		return false, apperr.ErrFoodStickerNotFound
	}
	return file.Status == model.StatusReady, nil
}

func (s *Service) OwnsSticker(ctx context.Context, ownerID, fileID, originalID uint64) error {
	file, err := s.repo.FindByID(ctx, fileID)
	if errors.Is(err, repository.ErrNotFound) {
		return apperr.ErrFoodStickerNotFound
	}
	if err != nil {
		return apperr.ErrInternal.WithCause(err)
	}
	if file.OwnerUserID != ownerID || file.Variant != model.VariantSticker || file.ParentFileID == nil || *file.ParentFileID != originalID {
		return apperr.ErrFoodStickerNotFound
	}
	return nil
}

func (s *Service) RequireChatImage(
	ctx context.Context,
	ownerID, fileID uint64,
) error {
	file, err := s.RequireReadyFile(ctx, ownerID, fileID, model.KindImage)
	if err != nil {
		return err
	}
	if file.Purpose != model.PurposeChatImage && file.Purpose != model.PurposeFoodImage {
		return apperr.ErrFileNotFound
	}
	return nil
}

func (s *Service) OpenImageInternal(
	ctx context.Context,
	fileID uint64,
) (*model.File, io.ReadCloser, error) {
	file, err := s.repo.FindByID(ctx, fileID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil, apperr.ErrFileNotFound
	}
	if err != nil {
		return nil, nil, apperr.ErrInternal.WithCause(err)
	}
	if file.Kind != model.KindImage || file.Status != model.StatusReady ||
		(file.Purpose != model.PurposeLifeImage && file.Purpose != model.PurposeFoodImage && file.Purpose != model.PurposeChatImage) {
		return nil, nil, apperr.ErrFileNotFound
	}
	reader, err := s.store.ReadObject(ctx, file.ObjectKey)
	if errors.Is(err, ossstore.ErrObjectNotFound) {
		return nil, nil, apperr.ErrFileNotFound
	}
	if err != nil {
		return nil, nil, apperr.ErrFileStorageUnavailable.WithCause(err)
	}
	return file, reader, nil
}

func (s *Service) OpenInternal(ctx context.Context, fileID uint64) (*model.File, io.ReadCloser, error) {
	file, err := s.repo.FindByID(ctx, fileID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil, apperr.ErrFileNotFound
	}
	if err != nil {
		return nil, nil, apperr.ErrInternal.WithCause(err)
	}
	if file.Status != model.StatusReady {
		return nil, nil, apperr.ErrFileNotConfirmed
	}
	reader, err := s.store.ReadObject(ctx, file.ObjectKey)
	if errors.Is(err, ossstore.ErrObjectNotFound) {
		return nil, nil, apperr.ErrFileNotFound
	}
	if err != nil {
		return nil, nil, apperr.ErrFileStorageUnavailable.WithCause(err)
	}
	return file, reader, nil
}

const cleanupBatchSize = 200

func (s *Service) CleanupPending(ctx context.Context) (int, error) {
	files, err := s.repo.ListPendingBefore(
		ctx,
		s.now().Add(-s.pendingExpireAfter),
		cleanupBatchSize,
	)
	if err != nil {
		return 0, err
	}
	expired := 0
	for i := range files {
		file := &files[i]
		if err := s.store.DeleteObject(ctx, file.ObjectKey); err != nil &&
			!errors.Is(err, ossstore.ErrObjectNotFound) {
			s.log.Warn("delete expired pending object failed", "error", apperr.LogValue(err), "file_id", file.ID)
			continue
		}
		if err := s.repo.MarkExpired(ctx, file.ID); err != nil {
			s.log.Warn("mark pending file expired failed", "error", apperr.LogValue(err), "file_id", file.ID)
			continue
		}
		expired++
	}
	return expired, nil
}

func (s *Service) RunCleanup(ctx context.Context) {
	s.cleanupOnce(ctx)
	ticker := time.NewTicker(s.cleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.cleanupOnce(ctx)
		}
	}
}

func (s *Service) cleanupOnce(ctx context.Context) {
	count, err := s.CleanupPending(ctx)
	if err != nil {
		s.log.Warn("cleanup pending files failed", "error", apperr.LogValue(err))
		return
	}
	if count > 0 {
		s.log.Info("expired pending files", "count", count)
	}
	orphans, err := s.cleanupOrphans(ctx)
	if err != nil {
		s.log.Warn("cleanup orphan files failed", "error", apperr.LogValue(err))
		return
	}
	if orphans > 0 {
		s.log.Info("removed orphan private files", "count", orphans)
	}
}

func (s *Service) cleanupOrphans(ctx context.Context) (int, error) {
	const orphanGrace = 24 * time.Hour
	files, err := s.repo.ListUnreferencedPrivateFiles(
		ctx,
		s.now().Add(-orphanGrace),
		cleanupBatchSize,
	)
	if err != nil {
		return 0, err
	}
	removed := 0
	for i := range files {
		file := &files[i]
		if err := s.store.DeleteObject(ctx, file.ObjectKey); err != nil &&
			!errors.Is(err, ossstore.ErrObjectNotFound) {
			s.log.Warn("delete orphan object failed", "file_id", file.ID, "error", apperr.LogValue(err))
			continue
		}
		if err := s.repo.SoftDelete(ctx, file.ID, s.now()); err != nil {
			s.log.Warn("soft delete orphan file failed", "file_id", file.ID, "error", apperr.LogValue(err))
			continue
		}
		removed++
	}
	return removed, nil
}

func (s *Service) RequireReadyFile(
	ctx context.Context,
	ownerID, fileID uint64,
	kind string,
) (*model.File, error) {
	file, err := s.repo.FindByID(ctx, fileID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.ErrFileNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if file.OwnerUserID != ownerID {
		return nil, apperr.ErrFileNotFound
	}
	if file.Kind != kind {
		return nil, apperr.ErrFileUploadInvalid
	}
	if file.Status != model.StatusReady {
		return nil, apperr.ErrFileNotConfirmed
	}
	return file, nil
}

type presignRule struct {
	kind     string
	mimeType string
}

func (s *Service) presignRule(req dto.PresignRequest) (presignRule, error) {
	if req.SizeBytes <= 0 {
		return presignRule{}, apperr.ErrFileUploadInvalid.WithCause(errors.New("文件大小必须为正数"))
	}
	mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(req.ContentType))
	if err != nil || mediaType == "" {
		return presignRule{}, apperr.ErrFileUploadInvalid.WithCause(errors.New("Content-Type 不合法"))
	}
	mediaType = strings.ToLower(mediaType)
	extension := strings.ToLower(filepath.Ext(req.Filename))
	switch strings.TrimSpace(req.Purpose) {
	case PurposeEquipmentImage, PurposeLifeImage, PurposeFoodImage, PurposeChatImage:
		expected := ""
		switch extension {
		case ".jpg", ".jpeg":
			expected = "image/jpeg"
		case ".png":
			expected = "image/png"
		}
		if expected == "" || mediaType != expected {
			return presignRule{}, apperr.ErrFileUploadInvalid.WithCause(errors.New("图片类型不支持"))
		}
		if req.SizeBytes > s.maxImageBytes {
			return presignRule{}, apperr.ErrFileTooLarge
		}
		return presignRule{kind: model.KindImage, mimeType: expected}, nil
	case PurposeKnowledgeDocument:
		expected := ""
		switch extension {
		case ".pdf":
			expected = "application/pdf"
		case ".txt":
			expected = "text/plain"
		case ".md", ".markdown":
			expected = "text/markdown"
		}
		if expected == "" || mediaType != expected {
			return presignRule{}, apperr.ErrFileUploadInvalid.WithCause(errors.New("文档类型不支持"))
		}
		if req.SizeBytes > s.maxDocBytes {
			return presignRule{}, apperr.ErrKnowledgeFileTooLarge
		}
		return presignRule{kind: model.KindDocument, mimeType: expected}, nil
	default:
		return presignRule{}, apperr.ErrFileUploadInvalid.WithCause(errors.New("未知上传用途"))
	}
}

func (s *Service) findAccessible(
	ctx context.Context,
	requesterID, fileID uint64,
	isAdmin bool,
) (*model.File, error) {
	file, err := s.repo.FindByID(ctx, fileID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.ErrFileNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if file.OwnerUserID == requesterID {
		return file, nil
	}
	if isAdmin && !model.IsPrivateImagePurpose(file.Purpose) {
		return file, nil
	}
	if file.Kind == model.KindImage {
		allowed, err := s.refs.IsFileInPublishedEquipment(ctx, fileID)
		if err != nil {
			return nil, apperr.ErrInternal.WithCause(err)
		}
		if allowed {
			return file, nil
		}
	}
	return nil, apperr.ErrFileNotFound
}

func (s *Service) ensureStickerForConfirm(
	ctx context.Context,
	file *model.File,
	override string,
) (*model.File, error) {
	return s.ensureSticker(ctx, file, override, false)
}

func (s *Service) ensureSticker(
	ctx context.Context,
	file *model.File,
	override string,
	allowChat bool,
) (*model.File, error) {
	if file.Kind != model.KindImage {
		return nil, nil
	}
	if file.Purpose != model.PurposeLifeImage && file.Purpose != model.PurposeFoodImage &&
		!(allowChat && file.Purpose == model.PurposeChatImage) {
		return nil, nil
	}
	style, err := s.resolveStickerStyle(ctx, file.OwnerUserID, override)
	if err != nil {
		return nil, err
	}
	version := s.stickerStyleVersion(style)
	existing, err := s.repo.FindSticker(ctx, file.ID, style, version)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	startOfDay := s.now().In(stickerQuotaLocation)
	startOfDay = time.Date(
		startOfDay.Year(), startOfDay.Month(), startOfDay.Day(),
		0, 0, 0, 0, stickerQuotaLocation,
	)
	count, err := s.repo.CountStickersCreatedSince(ctx, file.OwnerUserID, startOfDay)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if count >= int64(s.stickerDailyLimit) {
		return nil, apperr.ErrFoodStickerQuotaExceeded.WithRetryAfter(untilNextDay(s.now()))
	}

	now := s.now()
	styleValue := style
	versionValue := version
	parentID := file.ID
	sticker := &model.File{
		OwnerUserID:          file.OwnerUserID,
		ParentFileID:         &parentID,
		ObjectKey:            s.stickerObjectKey(file.OwnerUserID, now),
		OriginalName:         "sticker.png",
		MimeType:             "image/png",
		Kind:                 model.KindImage,
		Variant:              model.VariantSticker,
		Purpose:              model.PurposeFoodSticker,
		StickerStyle:         &styleValue,
		StyleVersion:         &versionValue,
		SizeBytes:            0,
		StickerNextAttemptAt: &now,
		Status:               model.StatusPending,
		CreatedAt:            now,
	}
	created, err := s.repo.CreateSticker(ctx, sticker)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return created, nil
}

func (s *Service) resolveStickerStyle(
	ctx context.Context,
	userID uint64,
	override string,
) (string, error) {
	style := strings.TrimSpace(override)
	if style == "" && s.styles != nil {
		preferred, err := s.styles.StickerStyle(ctx, userID)
		if err != nil {
			s.log.Warn("load sticker style preference failed", "user_id", userID, "error", err)
		} else {
			style = strings.TrimSpace(preferred)
		}
	}
	if style == "" {
		style = model.StickerStylePixel
	}
	if style != model.StickerStylePixel && style != model.StickerStyleCutout {
		return "", apperr.ErrFileUploadInvalid.WithCause(
			fmt.Errorf("unsupported sticker style %q", style),
		)
	}
	return style, nil
}

func (s *Service) stickerStyleVersion(style string) string {
	if style == model.StickerStyleCutout {
		return s.stickerStyleVersionCutout
	}
	return s.stickerStyleVersionPixel
}

func (s *Service) stickerObjectKey(userID uint64, now time.Time) string {
	return fmt.Sprintf(
		"%s/%d/%s/%s/%s.png",
		s.env,
		userID,
		now.Format("2006"),
		now.Format("01"),
		uuid.NewString(),
	)
}

func (s *Service) readObjectLimited(ctx context.Context, objectKey string, limit int64) ([]byte, error) {
	reader, err := s.store.ReadObject(ctx, objectKey)
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, apperr.ErrKnowledgeFileTooLarge
	}
	return data, nil
}

func (s *Service) failConfirm(ctx context.Context, file *model.File, failure *apperr.Error) error {
	if err := s.store.DeleteObject(ctx, file.ObjectKey); err != nil &&
		!errors.Is(err, ossstore.ErrObjectNotFound) {
		s.log.Error("delete rejected object", "error", apperr.LogValue(err), "file_id", file.ID)
	}
	if err := s.repo.MarkFailed(ctx, file.ID, failure.Key); err != nil {
		s.log.Error("mark file failed", "error", apperr.LogValue(err), "file_id", file.ID)
	}
	return failure
}

func confirmView(file *model.File) *dto.ConfirmView {
	return &dto.ConfirmView{
		FileID:    file.ID,
		Status:    file.Status,
		MimeType:  file.MimeType,
		SizeBytes: file.SizeBytes,
		Width:     file.Width,
		Height:    file.Height,
	}
}

func stickerView(file *model.File) *dto.StickerView {
	if file == nil {
		return nil
	}
	style := ""
	if file.StickerStyle != nil {
		style = *file.StickerStyle
	}
	version := ""
	if file.StyleVersion != nil {
		version = *file.StyleVersion
	}
	var originalID uint64
	if file.ParentFileID != nil {
		originalID = *file.ParentFileID
	}
	return &dto.StickerView{
		FileID:         file.ID,
		OriginalFileID: originalID,
		Status:         file.Status,
		StickerStyle:   style,
		StyleVersion:   version,
		ErrorKey:       file.ErrorKey,
		LowConfidence:  file.StickerLowConfidence,
	}
}

func normalizeMediaType(value string) string {
	mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(value))
	if err == nil {
		return strings.ToLower(mediaType)
	}
	return strings.ToLower(strings.TrimSpace(strings.SplitN(value, ";", 2)[0]))
}

func formatMatches(mimeType, format string) bool {
	format = strings.ToLower(strings.TrimSpace(format))
	switch normalizeMediaType(mimeType) {
	case "image/jpeg":
		return format == "jpg" || format == "jpeg"
	case "image/png":
		return format == "png"
	default:
		return false
	}
}

func sanitizeName(name string) string {
	base := filepath.Base(name)
	if base == "." || base == string(filepath.Separator) || base == "" {
		return "file"
	}
	runes := []rune(base)
	if len(runes) > 200 {
		runes = runes[:200]
	}
	return string(runes)
}

var stickerQuotaLocation = time.FixedZone("Asia/Shanghai", 8*60*60)
