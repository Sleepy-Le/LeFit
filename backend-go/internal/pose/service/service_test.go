package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/pose/dto"
	"lefit/backend/internal/pose/model"
	"lefit/backend/internal/pose/repository"
	profiledto "lefit/backend/internal/profile/dto"
)

type fakeRepo struct {
	current       *model.RuleConfig
	currentErr    error
	session       *model.Session
	sessionErr    error
	created       *model.Session
	published     *model.RuleConfig
	publishErr    error
	ruleConfig    *model.RuleConfig
	ruleConfigErr error
	createErr     error
	updateErr     error
	updateJSON    string
	savedComment  string
	savedModel    string
}

func (f *fakeRepo) CurrentPublishedRuleConfig(
	context.Context,
	string,
) (*model.RuleConfig, error) {
	return f.current, f.currentErr
}

func (f *fakeRepo) ListRuleConfigs(
	context.Context,
	string,
	string,
) ([]model.RuleConfig, error) {
	return nil, nil
}

func (f *fakeRepo) GetRuleConfig(context.Context, uint64) (*model.RuleConfig, error) {
	return f.ruleConfig, f.ruleConfigErr
}

func (f *fakeRepo) GetRuleConfigByVersion(
	context.Context,
	string,
	string,
) (*model.RuleConfig, error) {
	return f.current, f.currentErr
}

func (f *fakeRepo) CreateRuleConfig(context.Context, *model.RuleConfig) error {
	return f.createErr
}

func (f *fakeRepo) UpdateDraftRuleConfig(
	_ context.Context,
	_ uint64,
	configJSON string,
) error {
	f.updateJSON = configJSON
	return f.updateErr
}

func (f *fakeRepo) PublishRuleConfig(
	context.Context,
	uint64,
	time.Time,
) (*model.RuleConfig, error) {
	return f.published, f.publishErr
}

func (f *fakeRepo) CreateSession(_ context.Context, session *model.Session) error {
	f.created = session
	session.ID = 42
	return nil
}

func (f *fakeRepo) GetSession(context.Context, uint64, uint64) (*model.Session, error) {
	return f.session, f.sessionErr
}

func TestCreateSessionBindsPublishedRuleVersion(t *testing.T) {
	repo := &fakeRepo{current: &model.RuleConfig{
		ActionType: model.ActionSquat,
		Version:    "squat-v1",
		ConfigJSON: `{"schema_version":1,"action_type":"squat","display_name":"深蹲"}`,
	}}
	svc := New(repo, nil)
	session, err := svc.CreateSession(context.Background(), 7, dto.CreateSessionRequest{
		ActionType: model.ActionSquat,
		ViewAngle:  model.ViewFront,
	})
	require.NoError(t, err)
	require.Equal(t, uint64(42), session.ID)
	require.Equal(t, "squat-v1", session.RuleVersion)
	require.Nil(t, session.PlannedDurationMS)
	require.Equal(t, 7, int(repo.created.UserID))
	require.Equal(t, model.SessionStatusActive, repo.created.Status)
}

func TestCreatePlankSessionDefaultsAndValidatesDuration(t *testing.T) {
	repo := &fakeRepo{current: &model.RuleConfig{
		ActionType: model.ActionPlank,
		Version:    "plank-v1",
		ConfigJSON: `{"schema_version":1,"action_type":"plank","display_name":"平板支撑"}`,
	}}
	svc := New(repo, nil)
	session, err := svc.CreateSession(context.Background(), 7, dto.CreateSessionRequest{
		ActionType: model.ActionPlank,
		ViewAngle:  model.ViewSide,
	})
	require.NoError(t, err)
	require.NotNil(t, session.PlannedDurationMS)
	require.Equal(t, 60000, *session.PlannedDurationMS)

	bad := 9000
	_, err = svc.CreateSession(context.Background(), 7, dto.CreateSessionRequest{
		ActionType:        model.ActionPlank,
		ViewAngle:         model.ViewSide,
		PlannedDurationMS: &bad,
	})
	require.Error(t, err)
	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, "AUTH_INVALID_INPUT", appErr.Key)
}

func TestCreateSessionRejectsMissingRuleConfig(t *testing.T) {
	repo := &fakeRepo{currentErr: repository.ErrRuleConfigNotFound}
	svc := New(repo, nil)
	_, err := svc.CreateSession(context.Background(), 7, dto.CreateSessionRequest{
		ActionType: model.ActionSquat,
		ViewAngle:  model.ViewFront,
	})
	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, "POSE_RULE_CONFIG_NOT_FOUND", appErr.Key)
}

func TestGetSessionHidesOtherUsersSession(t *testing.T) {
	repo := &fakeRepo{sessionErr: repository.ErrSessionNotFound}
	svc := New(repo, nil)
	_, err := svc.GetSession(context.Background(), 7, 1)
	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, "POSE_SESSION_NOT_FOUND", appErr.Key)
}

func TestPublishRejectsNonDraft(t *testing.T) {
	repo := &fakeRepo{publishErr: repository.ErrRuleConfigImmutable}
	svc := New(repo, nil)
	_, err := svc.PublishRuleConfig(context.Background(), 3)
	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, "POSE_RULE_CONFIG_IMMUTABLE", appErr.Key)
}

func TestValidateSquatRuleConfig(t *testing.T) {
	payload := squatPayload()
	require.NoError(t, validateRuleConfig(payload, "squat-v1"))

	payload.Counting.UpAngle = 150
	err := validateRuleConfig(payload, "squat-v1")
	require.Error(t, err)
	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, "AUTH_INVALID_INPUT", appErr.Key)
	require.Len(t, appErr.Fields, 1)
	require.Equal(t, "config.counting.up_angle", appErr.Fields[0].Field)
}

func TestValidateRuleConfigRejectsWrongVersionPrefix(t *testing.T) {
	err := validateRuleConfig(squatPayload(), "pushup-v1")
	require.Error(t, err)
	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, "AUTH_INVALID_INPUT", appErr.Key)
	require.Equal(t, "version", appErr.Fields[0].Field)
}

func TestCreateRuleConfigValidatesConfig(t *testing.T) {
	repo := &fakeRepo{}
	svc := New(repo, nil)
	payload := squatPayload()
	raw, err := marshalPayload(payload)
	require.NoError(t, err)
	_, err = svc.CreateRuleConfig(context.Background(), 1, dto.RuleConfigCreateRequest{
		Version: "squat-v2",
		Config:  raw,
	})
	require.NoError(t, err)
}

func TestUpdateDraftPropagatesImmutable(t *testing.T) {
	repo := &fakeRepo{
		ruleConfig: &model.RuleConfig{
			ID:         9,
			ActionType: model.ActionSquat,
			Version:    "squat-v1",
			Status:     model.RuleStatusPublished,
		},
	}
	svc := New(repo, nil)
	_, err := svc.UpdateRuleConfig(context.Background(), 9, dto.RuleConfigUpdateRequest{
		Config: []byte(`{}`),
	})
	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, "POSE_RULE_CONFIG_IMMUTABLE", appErr.Key)
}

func TestSessionRepositoryErrorIsInternal(t *testing.T) {
	repo := &fakeRepo{currentErr: errors.New("boom")}
	svc := New(repo, nil)
	_, err := svc.CreateSession(context.Background(), 7, dto.CreateSessionRequest{
		ActionType: model.ActionSquat,
		ViewAngle:  model.ViewFront,
	})
	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, "SYSTEM_INTERNAL", appErr.Key)
}
func squatPayload() dto.RuleConfigPayload {
	depth := 100.0
	abandon := 8000
	return dto.RuleConfigPayload{
		SchemaVersion: 1,
		ActionType:    model.ActionSquat,
		DisplayName:   "深蹲",
		View:          dto.RuleViewConfig{Recommended: model.ViewFront, Hint: "建议正面偏 30–45°"},
		Setup:         dto.SetupConfig{VisibilityMin: 0.6, HoldSeconds: 3, FrameMargin: 0.05},
		Counting: &dto.CountingConfig{
			UpAngle:           160,
			DownAngle:         110,
			ConsecutiveFrames: 3,
		},
		DepthThresholdAngle: &depth,
		AbandonAfterMS:      &abandon,
		Rules: map[string]dto.RuleEntry{
			"knee_valgus": {
				Severity:       model.SeverityHigh,
				Message:        "膝盖向内扣",
				Frames:         intPtr(4),
				ThresholdRatio: floatPtr(0.35),
			},
			"shallow_depth": {
				Severity:          model.SeverityMedium,
				Message:           "下蹲深度不足",
				MinAngleExclusive: floatPtr(100),
				MaxAngleInclusive: floatPtr(110),
			},
			"torso_lean": {
				Severity:     model.SeverityMedium,
				Message:      "躯干前倾过多",
				Frames:       intPtr(6),
				ThresholdDeg: floatPtr(45),
			},
			"asymmetry": {
				Severity:     model.SeverityMedium,
				Message:      "左右膝角度差异较大",
				Frames:       intPtr(6),
				ThresholdDeg: floatPtr(15),
			},
			"heel_lift": {
				Severity:       model.SeverityLow,
				Message:        "脚跟抬起",
				Frames:         intPtr(5),
				ThresholdRatio: floatPtr(0.08),
			},
		},
	}
}

func marshalPayload(payload dto.RuleConfigPayload) (json.RawMessage, error) {
	raw, err := json.Marshal(payload)
	return raw, err
}

func intPtr(value int) *int { return &value }

func (f *fakeRepo) ListSessions(context.Context, uint64, string, int, int) ([]model.Session, int64, error) {
	return nil, 0, nil
}

func (f *fakeRepo) AppendEvents(
	context.Context,
	uint64,
	uint64,
	time.Time,
	model.EventBatch,
	[]model.RepEvent,
	[]model.IssueEvent,
) (int, bool, error) {
	return 0, false, nil
}

func (f *fakeRepo) FinalizeSession(
	context.Context,
	uint64,
	uint64,
	time.Time,
	time.Duration,
	repository.FinishBuilder,
) (*model.Report, error) {
	return nil, nil
}

func (f *fakeRepo) ListReports(
	context.Context,
	uint64,
	string,
	int,
	int,
) ([]repository.ReportWithSession, int64, error) {
	return nil, 0, nil
}

func (f *fakeRepo) GetReport(
	context.Context,
	uint64,
	uint64,
) (*repository.ReportWithSession, error) {
	return nil, repository.ErrReportNotFound
}

func (f *fakeRepo) SaveReportComment(
	_ context.Context,
	_ uint64,
	comment, modelName string,
) error {
	f.savedComment = comment
	f.savedModel = modelName
	return nil
}

func (f *fakeRepo) RecentFinishedSessions(context.Context, uint64, int) ([]model.Session, error) {
	return nil, nil
}

func (f *fakeRepo) IssueCodesForSessions(
	context.Context,
	[]uint64,
) (map[uint64][]string, error) {
	return map[uint64][]string{}, nil
}

func (f *fakeRepo) StaleActiveSessions(context.Context, time.Time, int) ([]model.Session, error) {
	return nil, nil
}

func (f *fakeRepo) ExpireSession(
	context.Context,
	uint64,
	time.Time,
	repository.FinishBuilder,
) error {
	return nil
}

type fakePoseAI struct {
	search  *ai.KnowledgeSearchResult
	comment *ai.PoseCommentResult
}

func (f *fakePoseAI) SearchKnowledge(
	context.Context,
	ai.KnowledgeSearchRequest,
) (*ai.KnowledgeSearchResult, error) {
	return f.search, nil
}

func (f *fakePoseAI) GeneratePoseComment(
	context.Context,
	ai.PoseCommentRequest,
) (*ai.PoseCommentResult, error) {
	return f.comment, nil
}

type fakeProfileProvider struct{}

func (fakeProfileProvider) AIContext(
	context.Context,
	uint64,
) (*profiledto.AIContext, error) {
	return &profiledto.AIContext{UserID: 1}, nil
}

func TestGenerateCommentSavesStructuredComment(t *testing.T) {
	repo := &fakeRepo{}
	client := &fakePoseAI{
		search: &ai.KnowledgeSearchResult{Items: []ai.KnowledgeSearchItem{{
			Title: "深蹲", SectionPath: "动作要点", Text: "膝盖与脚尖一致",
		}}},
		comment: &ai.PoseCommentResult{
			Comment: ai.PoseComment{
				Summary:           "本次整体稳定。",
				MainIssues:        []string{"膝内扣"},
				Suggestions:       []string{"降低重量"},
				NextSessionAdvice: "下次先热身。",
			},
			Model: "deepseek-chat",
		},
	}
	svc := New(repo, nil).
		WithAIClient(client).
		WithProfileProvider(fakeProfileProvider{})
	report := &model.Report{
		ID:         11,
		StatsJSON:  `{"action_type":"squat","view_angle":"front","rule_version":"squat-v1"}`,
		DataStatus: model.DataStatusComplete,
	}
	svc.generateComment(context.Background(), 1, report)
	require.NotNil(t, report.AIComment)
	require.Equal(t, "deepseek-chat", *report.ModelName)
	require.Contains(t, repo.savedComment, "本次整体稳定")
	require.Equal(t, "deepseek-chat", repo.savedModel)
}

func TestGenerateCommentSkipsDegradedReport(t *testing.T) {
	repo := &fakeRepo{}
	svc := New(repo, nil).
		WithAIClient(&fakePoseAI{}).
		WithProfileProvider(fakeProfileProvider{})
	report := &model.Report{
		ID:         12,
		StatsJSON:  `{"action_type":"squat"}`,
		DataStatus: model.DataStatusDegraded,
	}
	svc.generateComment(context.Background(), 1, report)
	require.Nil(t, report.AIComment)
	require.Empty(t, repo.savedComment)
}
