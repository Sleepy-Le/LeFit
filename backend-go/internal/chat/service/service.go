package service

import (
	"context"
	"encoding/json"
	"errors"
	"lefit/backend/internal/safety"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/chat/dto"
	chatlimiter "lefit/backend/internal/chat/limiter"
	"lefit/backend/internal/chat/model"
	"lefit/backend/internal/chat/repository"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/pagination"
	"lefit/backend/internal/platform/lifecycle"
)

const (
	defaultMessageLimit = 30
	maxMessageLimit     = 100
)

type ResourceResolver func(context.Context, uint64, dto.Resource) (*ai.ResourceFacts, error)

func (s *Service) WithResources(resolve ResourceResolver) *Service { s.resolve = resolve; return s }

type Service struct {
	resolve   ResourceResolver
	repo      repository.Repository
	ai        AIClient
	equipment EquipmentChecker
	images    ImageChecker
	plans     PlanSaver
	limiter   *chatlimiter.Limiter
	tracker   *lifecycle.Tracker
	log       *slog.Logger
	now       func() time.Time
}

type EquipmentChecker interface {
	IsPublished(ctx context.Context, id uint64) (bool, error)
}

type ImageChecker interface {
	RequireChatImage(ctx context.Context, ownerID, fileID uint64) error
}

type PlanSaver interface {
	CreateFromStructured(
		ctx context.Context,
		userID uint64,
		assistantMessageID string,
		structured []byte,
	) (uint64, error)
}

func New(repo repository.Repository, aiClient AIClient, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		repo:    repo,
		ai:      aiClient,
		limiter: chatlimiter.New(),
		tracker: lifecycle.NewTracker(),
		log:     log,
		now:     time.Now,
	}
}

func (s *Service) WithEquipmentChecker(checker EquipmentChecker) *Service {
	s.equipment = checker
	return s
}

func (s *Service) WithPlanSaver(saver PlanSaver) *Service {
	s.plans = saver
	return s
}

func (s *Service) WithImageChecker(checker ImageChecker) *Service {
	s.images = checker
	return s
}

func (s *Service) WithLimiter(limiter *chatlimiter.Limiter) *Service {
	if limiter != nil {
		s.limiter = limiter
	}
	return s
}

func (s *Service) WithTracker(tracker *lifecycle.Tracker) *Service {
	if tracker != nil {
		s.tracker = tracker
	}
	return s
}

func (s *Service) CreateSession(ctx context.Context, userID uint64) (*dto.SessionView, error) {
	now := s.now()
	session := &model.Session{
		UserID:    userID,
		ThreadID:  uuid.NewString(),
		Title:     "",
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.repo.CreateSession(ctx, session); err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return toSessionView(session), nil
}

func (s *Service) ListSessions(ctx context.Context, userID uint64, archived bool, page, size int) (*pagination.Page[dto.SessionView], error) {
	page, size = pagination.Normalize(page, size)
	rows, total, err := s.repo.ListSessions(ctx, userID, archived, (page-1)*size, size)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	items := make([]dto.SessionView, 0, len(rows))
	for i := range rows {
		items = append(items, *toSessionView(&rows[i]))
	}
	return &pagination.Page[dto.SessionView]{Page: page, Size: size, Total: total, Items: items}, nil
}

func (s *Service) GetSession(ctx context.Context, userID, sessionID uint64) (*dto.SessionView, error) {
	session, err := s.repo.FindSession(ctx, userID, sessionID)
	if errors.Is(err, repository.ErrSessionNotFound) {
		return nil, apperr.ErrChatSessionNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return toSessionView(session), nil
}

func (s *Service) UpdateSession(ctx context.Context, userID, sessionID uint64, req dto.SessionUpdateRequest) (*dto.SessionView, error) {
	now := s.now()
	updates := make(map[string]any, 4)

	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" {
			return nil, invalidField("title", "标题不能为空")
		}
		if utf8.RuneCountInString(title) > 100 {
			return nil, invalidField("title", "标题不能超过 100 个字符")
		}
		updates["title"] = title
	}
	if req.Pinned != nil {
		if *req.Pinned {
			updates["pinned_at"] = now
		} else {
			updates["pinned_at"] = nil
		}
	}
	if req.Archived != nil {
		if *req.Archived {
			updates["archived_at"] = now
		} else {
			updates["archived_at"] = nil
		}
	}
	if len(updates) == 0 {
		return nil, invalidField("body", "至少提供 title、pinned 或 archived 中的一项")
	}
	updates["updated_at"] = now

	if err := s.repo.UpdateSession(ctx, userID, sessionID, updates); err != nil {
		if errors.Is(err, repository.ErrSessionNotFound) {
			return nil, apperr.ErrChatSessionNotFound
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return s.GetSession(ctx, userID, sessionID)
}

func (s *Service) DeleteSession(ctx context.Context, userID, sessionID uint64, requestID string) error {
	session, err := s.repo.FindSession(ctx, userID, sessionID)
	if errors.Is(err, repository.ErrSessionNotFound) {
		return apperr.ErrChatSessionNotFound
	}
	if err != nil {
		return apperr.ErrInternal.WithCause(err)
	}
	if err := s.repo.DeleteSession(ctx, userID, sessionID); err != nil {
		if errors.Is(err, repository.ErrSessionNotFound) {
			return apperr.ErrChatSessionNotFound
		}
		return apperr.ErrInternal.WithCause(err)
	}
	s.cleanupThread(session.ThreadID, requestID)
	return nil
}

func (s *Service) cleanupThread(threadID, requestID string) {
	if s.ai == nil || threadID == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.ai.DeleteThread(ctx, threadID, requestID); err != nil {
			s.log.Warn("cleanup chat checkpoint failed", "thread_id", threadID, "error", err)
		}
	}()
}

func (s *Service) ListMessages(ctx context.Context, userID, sessionID uint64, beforeID *uint64, limit int) (*dto.MessageList, error) {
	if beforeID != nil && *beforeID == 0 {
		return nil, apperr.ErrChatInvalidCursor
	}
	if limit <= 0 {
		limit = defaultMessageLimit
	}
	if limit > maxMessageLimit {
		limit = maxMessageLimit
	}

	if _, err := s.repo.FindSession(ctx, userID, sessionID); err != nil {
		if errors.Is(err, repository.ErrSessionNotFound) {
			return nil, apperr.ErrChatSessionNotFound
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}

	rows, hasMore, err := s.repo.ListMessages(ctx, userID, sessionID, beforeID, limit)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	items := make([]dto.MessageView, 0, len(rows))
	ids := make([]uint64, 0, len(rows))
	for i := range rows {
		items = append(items, *toMessageView(&rows[i]))
		ids = append(ids, rows[i].ID)
	}
	sourcesByMessage, err := s.repo.ListSourcesByMessageIDs(ctx, ids)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	for i := range items {
		items[i].Sources = toSourceViews(sourcesByMessage[rows[i].ID])
		if rows[i].Role == model.RoleAssistant && !canDisplay(rows[i], items[i].Sources) {
			items[i].Content = "此历史结果未通过当前安全检查，已隐藏。"
			items[i].Structured = nil
			items[i].Evidence = nil
			items[i].PlanID = nil
			items[i].Sources = []dto.SourceView{}
			items[i].Origin = "rule"
		}
	}
	var nextBeforeID *uint64
	if hasMore && len(items) > 0 {
		id := items[0].ID
		nextBeforeID = &id
	}
	return &dto.MessageList{Items: items, NextBeforeID: nextBeforeID, HasMore: hasMore}, nil
}

func canDisplay(m model.Message, sources []dto.SourceView) bool {
	if safety.Decision(m.Content) != "" {
		return false
	}
	if m.StructuredResult != nil && *m.StructuredResult != "" && !safety.Approved([]byte(*m.StructuredResult)) {
		return false
	}
	raw, err := json.Marshal(sources)
	return err == nil && safety.Approved(raw)
}
func toSessionView(session *model.Session) *dto.SessionView {
	title, preview := session.Title, session.LastMessagePreview
	if safety.Decision(title) != "" {
		title = "会话标题已隐藏"
	}
	if preview != nil && safety.Decision(*preview) != "" {
		preview = nil
	}
	return &dto.SessionView{
		ID:                 session.ID,
		Title:              title,
		LastMessagePreview: preview,
		LastMessageAt:      session.LastMessageAt,
		Pinned:             session.PinnedAt != nil,
		Archived:           session.ArchivedAt != nil,
		CreatedAt:          session.CreatedAt,
		UpdatedAt:          session.UpdatedAt,
	}
}

func toMessageView(message *model.Message) *dto.MessageView {
	var structured json.RawMessage
	if message.StructuredResult != nil && strings.TrimSpace(*message.StructuredResult) != "" {
		structured = json.RawMessage(*message.StructuredResult)
	}
	saved := unpack(structured)
	return &dto.MessageView{Origin: saved.Origin, ReviewVersion: saved.ReviewVersion,
		ID:          message.ID,
		MessageID:   message.MessageID,
		Role:        message.Role,
		Content:     message.Content,
		ImageFileID: message.ImageFileID,
		Structured:  saved.Structured, Evidence: saved.Evidence,
		PlanID:      message.PlanID,
		Status:      message.Status,
		Intent:      message.Intent,
		ErrorKey:    message.ErrorKey,
		CreatedAt:   message.CreatedAt,
		CompletedAt: message.CompletedAt,
		Sources:     make([]dto.SourceView, 0),
	}
}

func toSourceViews(sources []model.Source) []dto.SourceView {
	views := make([]dto.SourceView, 0, len(sources))
	for i := range sources {
		views = append(views, dto.SourceView{
			SourceType:  sources[i].SourceType,
			SourceID:    sources[i].SourceID,
			DocID:       sources[i].DocID,
			SectionPath: sources[i].SectionPath,
			Title:       sources[i].Title,
			Snippet:     sources[i].Snippet,
			URL:         sources[i].URL,
			Score:       sources[i].Score,
		})
	}
	return views
}

func invalidField(field, message string) *apperr.Error {
	return apperr.ErrInvalidInput.WithFields([]apperr.FieldError{{Field: field, Message: message}})
}
