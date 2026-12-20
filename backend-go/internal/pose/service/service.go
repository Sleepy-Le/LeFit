package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/pose/dto"
	"lefit/backend/internal/pose/model"
	"lefit/backend/internal/pose/repository"
	profiledto "lefit/backend/internal/profile/dto"
)

const defaultPlankDurationMS = 60000

type AIClient interface {
	SearchKnowledge(ctx context.Context, payload ai.KnowledgeSearchRequest) (*ai.KnowledgeSearchResult, error)
	GeneratePoseComment(ctx context.Context, payload ai.PoseCommentRequest) (*ai.PoseCommentResult, error)
}

type ProfileProvider interface {
	AIContext(ctx context.Context, userID uint64) (*profiledto.AIContext, error)
}

type Service struct {
	invalidate func(context.Context, uint64)
	repo       repository.Repository
	ai         AIClient
	profiles   ProfileProvider
	log        *slog.Logger
	now        func() time.Time
}

func (s *Service) WithInvalidator(fn func(context.Context, uint64)) *Service {
	s.invalidate = fn
	return s
}

func New(repo repository.Repository, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{repo: repo, log: log, now: time.Now}
}

func (s *Service) WithAIClient(client AIClient) *Service {
	s.ai = client
	return s
}

func (s *Service) WithProfileProvider(provider ProfileProvider) *Service {
	s.profiles = provider
	return s
}

func (s *Service) CurrentRuleConfig(
	ctx context.Context,
	actionType string,
) (*dto.RuleConfigView, error) {
	if !validAction(actionType) {
		return nil, invalidField("action_type", "动作类型不合法")
	}
	config, err := s.repo.CurrentPublishedRuleConfig(ctx, actionType)
	if errors.Is(err, repository.ErrRuleConfigNotFound) {
		return nil, apperr.ErrPoseRuleConfigNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return s.ruleConfigView(config)
}

func (s *Service) CreateSession(
	ctx context.Context,
	userID uint64,
	req dto.CreateSessionRequest,
) (*dto.SessionView, error) {
	if !validAction(req.ActionType) {
		return nil, invalidField("action_type", "动作类型不合法")
	}
	if !validView(req.ViewAngle) {
		return nil, invalidField("view_angle", "视角不合法")
	}
	if (req.WorkoutID == nil) != (req.MoveID == nil) || req.MoveID != nil && (*req.MoveID == 0 || *req.WorkoutID == 0) {
		return nil, invalidField("move_id", "请提供训练和动作编号")
	}
	config, err := s.repo.CurrentPublishedRuleConfig(ctx, req.ActionType)
	if errors.Is(err, repository.ErrRuleConfigNotFound) {
		return nil, apperr.ErrPoseRuleConfigNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	payload, err := parseRuleConfig(config.ConfigJSON)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	var planned *int
	if req.ActionType == model.ActionPlank {
		value := defaultPlankDurationMS
		if req.PlannedDurationMS != nil {
			value = *req.PlannedDurationMS
		}
		if value < 10000 || value > 600000 {
			return nil, invalidField("planned_duration_ms", "平板支撑计划时长需在 10000–600000 毫秒之间")
		}
		planned = &value
	}
	startedAt := s.now()
	session := &model.Session{
		WorkoutID:         req.WorkoutID,
		MoveID:            req.MoveID,
		UserID:            userID,
		ActionType:        req.ActionType,
		ViewAngle:         req.ViewAngle,
		RuleVersion:       config.Version,
		StartedAt:         startedAt,
		Status:            model.SessionStatusActive,
		DataStatus:        model.DataStatusComplete,
		PlannedDurationMS: planned,
	}
	if err := s.repo.CreateSession(ctx, session); err != nil {
		if errors.Is(err, repository.ErrSessionNotFound) {
			return nil, apperr.ErrNotFound
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return sessionView(session, payload), nil
}

func sessionView(session *model.Session, payload dto.RuleConfigPayload) *dto.SessionView {
	return &dto.SessionView{
		WorkoutID:         session.WorkoutID,
		MoveID:            session.MoveID,
		LastSeq:           session.LastSeq,
		ReportID:          session.ReportID,
		ID:                session.ID,
		ActionType:        session.ActionType,
		ViewAngle:         session.ViewAngle,
		RuleVersion:       session.RuleVersion,
		StartedAt:         session.StartedAt,
		EndedAt:           session.EndedAt,
		Status:            session.Status,
		TotalReps:         session.TotalReps,
		ValidDurationMS:   session.ValidDurationMS,
		PlannedDurationMS: session.PlannedDurationMS,
		QualityScore:      session.QualityScore,
		DataStatus:        session.DataStatus,
		RuleConfig:        payload,
	}
}

func (s *Service) GetSession(
	ctx context.Context,
	userID, id uint64,
) (*dto.SessionView, error) {
	session, err := s.repo.GetSession(ctx, userID, id)
	if errors.Is(err, repository.ErrSessionNotFound) {
		return nil, apperr.ErrPoseSessionNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	config, err := s.repo.GetRuleConfigByVersion(ctx, session.ActionType, session.RuleVersion)
	if errors.Is(err, repository.ErrRuleConfigNotFound) {
		return nil, apperr.ErrPoseRuleConfigNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	payload, err := parseRuleConfig(config.ConfigJSON)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return sessionView(session, payload), nil
}

func (s *Service) ruleConfigView(config *model.RuleConfig) (*dto.RuleConfigView, error) {
	payload, err := parseRuleConfig(config.ConfigJSON)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return &dto.RuleConfigView{
		ID:          config.ID,
		ActionType:  config.ActionType,
		Version:     config.Version,
		Status:      config.Status,
		PublishedAt: config.PublishedAt,
		CreatedBy:   config.CreatedBy,
		CreatedAt:   config.CreatedAt,
		Config:      payload,
	}, nil
}

func parseRuleConfig(raw string) (dto.RuleConfigPayload, error) {
	var payload dto.RuleConfigPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return dto.RuleConfigPayload{}, err
	}
	return payload, nil
}

func validAction(value string) bool {
	return value == model.ActionSquat || value == model.ActionPushup || value == model.ActionPlank
}

func validView(value string) bool {
	return value == model.ViewFront || value == model.ViewSide || value == model.ViewTop
}

func invalidField(field, message string) *apperr.Error {
	return apperr.ErrInvalidInput.WithFields([]apperr.FieldError{{Field: field, Message: message}})
}
