package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/chat/dto"
	"lefit/backend/internal/chat/model"
	"lefit/backend/internal/common/apperr"
)

type fakeAI struct {
	events     []ai.Event
	err        error
	called     bool
	payload    ai.StreamRequest
	deleted    chan string
	title      string
	summary    string
	titled     chan string
	summarized chan string
}

func (f *fakeAI) StreamChat(ctx context.Context, payload ai.StreamRequest, onEvent func(ai.Event) error) error {
	f.called = true
	f.payload = payload
	for _, event := range f.events {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := onEvent(event); err != nil {
			return err
		}
	}
	return f.err
}

func (f *fakeAI) DeleteThread(_ context.Context, threadID, _ string) error {
	if f.deleted != nil {
		f.deleted <- threadID
	}
	return nil
}

func (f *fakeAI) GenerateTitle(_ context.Context, _ ai.TitleRequest) (string, error) {
	if f.titled != nil {
		f.titled <- f.title
	}
	return f.title, nil
}

func (f *fakeAI) Summarize(_ context.Context, _ ai.SummaryRequest) (string, error) {
	if f.summarized != nil {
		f.summarized <- f.summary
	}
	return f.summary, nil
}

func testEvent(t *testing.T, name string, data any) ai.Event {
	if name == "result" {
		m := data.(map[string]any)
		m["review_version"] = "23.1"
		m["origin"] = "ai_generated"
	}
	t.Helper()
	raw, err := json.Marshal(data)
	require.NoError(t, err)
	return ai.Event{Name: name, Data: raw}
}

func newChatSession() *fakeRepo {
	repo := newFakeRepo()
	repo.sessions[1] = &model.Session{ID: 1, UserID: 1, ThreadID: "thread-1", Title: ""}
	return repo
}

func seedHistory(repo *fakeRepo, rounds int) {
	id := uint64(100)
	for i := 0; i < rounds; i++ {
		id++
		userID := id
		repo.messages = append(repo.messages, model.Message{
			ID: userID, MessageID: uuid.NewString(), SessionID: 1, UserID: 1,
			Role: model.RoleUser, Content: "问题", Status: model.MessageStatusCompleted,
		})
		id++
		messageID := id
		repo.messages = append(repo.messages, model.Message{
			ID: messageID, MessageID: uuid.NewString(), SessionID: 1, UserID: 1,
			Role: model.RoleAssistant, Content: "回答", Status: model.MessageStatusCompleted,
			ReplyToMessageID: &userID,
		})
	}
}

type fakeEquipmentChecker struct {
	published bool
	err       error
	checkedID uint64
}

func (f *fakeEquipmentChecker) IsPublished(_ context.Context, id uint64) (bool, error) {
	f.checkedID = id
	return f.published, f.err
}

type fakeImageChecker struct {
	err    error
	fileID uint64
	calls  int
}

func (f *fakeImageChecker) RequireChatImage(_ context.Context, _ uint64, fileID uint64) error {
	f.calls++
	f.fileID = fileID
	return f.err
}

func TestPrepareStreamAllowsImageWithoutText(t *testing.T) {
	repo := newChatSession()
	svc := New(repo, &fakeAI{}, nil)
	checker := &fakeImageChecker{}
	svc.WithImageChecker(checker)
	imageID := uint64(9)

	input, err := svc.PrepareStream(context.Background(), 1, 1, "req-1", dto.SendMessageRequest{
		MessageID:   uuid.NewString(),
		ImageFileID: &imageID,
	})

	require.NoError(t, err)
	require.Equal(t, uint64(9), checker.fileID)
	require.Equal(t, 1, checker.calls)
	require.Equal(t, imageID, *input.UserMessage.ImageFileID)
	require.Equal(t, "图片消息", *input.FallbackTitle)
	input.Close()
}

func TestPrepareStreamRejectsEmptyMessageWithoutImage(t *testing.T) {
	repo := newChatSession()
	svc := New(repo, &fakeAI{}, nil)

	_, err := svc.PrepareStream(context.Background(), 1, 1, "req-1", dto.SendMessageRequest{
		MessageID: uuid.NewString(),
		Content:   "   ",
	})

	requireAppErr(t, err, apperr.ErrInvalidInput)
}

func TestPrepareStreamRejectsUnauthorizedImage(t *testing.T) {
	repo := newChatSession()
	svc := New(repo, &fakeAI{}, nil)
	svc.WithImageChecker(&fakeImageChecker{err: apperr.ErrFileNotFound})
	imageID := uint64(9)

	_, err := svc.PrepareStream(context.Background(), 1, 1, "req-1", dto.SendMessageRequest{
		MessageID:   uuid.NewString(),
		ImageFileID: &imageID,
	})

	requireAppErr(t, err, apperr.ErrFileNotFound)
}

func TestPrepareStreamRejectsUnpublishedEquipment(t *testing.T) {
	repo := newChatSession()
	checker := &fakeEquipmentChecker{published: false}
	svc := New(repo, nil, nil).WithEquipmentChecker(checker)
	equipmentID := uint64(9)

	_, err := svc.PrepareStream(context.Background(), 1, 1, "req-1", dto.SendMessageRequest{
		MessageID:   uuid.NewString(),
		Content:     "这个器械怎么用",
		EquipmentID: &equipmentID,
	})

	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperr.ErrEquipmentNotFound.Code, appErr.Code)
	require.Equal(t, equipmentID, checker.checkedID)
}

func TestPrepareStreamAcceptsPublishedEquipment(t *testing.T) {
	repo := newChatSession()
	svc := New(repo, nil, nil).WithEquipmentChecker(&fakeEquipmentChecker{published: true})
	equipmentID := uint64(9)

	input, err := svc.PrepareStream(context.Background(), 1, 1, "req-1", dto.SendMessageRequest{
		MessageID:   uuid.NewString(),
		Content:     "这个器械怎么用",
		EquipmentID: &equipmentID,
	})

	require.NoError(t, err)
	require.NotNil(t, input.EquipmentID)
	require.Equal(t, equipmentID, *input.EquipmentID)
}

func TestPrepareStreamCreatesPairAndLastTenRounds(t *testing.T) {
	repo := newChatSession()
	seedHistory(repo, 12)
	svc := New(repo, nil, nil)
	messageID := uuid.NewString()

	input, err := svc.PrepareStream(context.Background(), 1, 1, "req-1", dto.SendMessageRequest{
		MessageID: messageID,
		Content:   "  新问题  ",
	})

	require.NoError(t, err)
	require.Equal(t, "新问题", input.UserMessage.Content)
	require.Equal(t, model.MessageStatusCompleted, input.UserMessage.Status)
	require.Equal(t, messageID, input.UserMessage.MessageID)
	require.Equal(t, model.RoleAssistant, input.AssistantMessage.Role)
	require.Equal(t, model.MessageStatusStreaming, input.AssistantMessage.Status)
	require.NotEmpty(t, input.AssistantMessage.MessageID)
	require.NotNil(t, input.AssistantMessage.ReplyToMessageID)
	require.Equal(t, input.UserMessage.ID, *input.AssistantMessage.ReplyToMessageID)
	require.NotNil(t, input.FallbackTitle)
	require.Equal(t, "新问题", *input.FallbackTitle)

	userCount := 0
	for _, message := range input.History {
		if message.Role == model.RoleUser {
			userCount++
		}
	}
	require.Equal(t, 10, userCount)
	input.Close()

	release, err := svc.limiter.Acquire(context.Background(), 1, 1)
	require.NoError(t, err)
	release()
}

func TestPrepareStreamRejectsOtherUser(t *testing.T) {
	repo := newChatSession()
	svc := New(repo, nil, nil)

	_, err := svc.PrepareStream(context.Background(), 2, 1, "req", dto.SendMessageRequest{
		MessageID: uuid.NewString(),
		Content:   "问题",
	})

	requireAppErr(t, err, apperr.ErrChatSessionNotFound)
}

func TestPrepareStreamRejectsArchivedSession(t *testing.T) {
	repo := newChatSession()
	now := time.Now()
	repo.sessions[1].ArchivedAt = &now
	svc := New(repo, nil, nil)

	_, err := svc.PrepareStream(context.Background(), 1, 1, "req", dto.SendMessageRequest{
		MessageID: uuid.NewString(),
		Content:   "问题",
	})

	requireAppErr(t, err, apperr.ErrChatSessionArchived)
}

func TestPrepareStreamRejectsMessageConflict(t *testing.T) {
	repo := newChatSession()
	messageID := uuid.NewString()
	repo.messages = append(repo.messages, model.Message{
		ID: 1, MessageID: messageID, SessionID: 1, UserID: 1,
		Role: model.RoleUser, Content: "旧内容", Status: model.MessageStatusCompleted,
	})
	svc := New(repo, nil, nil)

	_, err := svc.PrepareStream(context.Background(), 1, 1, "req", dto.SendMessageRequest{
		MessageID: messageID,
		Content:   "新内容",
	})

	requireAppErr(t, err, apperr.ErrChatMessageConflict)
}

func TestPrepareStreamRejectsInProgressReplay(t *testing.T) {
	repo := newChatSession()
	messageID := uuid.NewString()
	repo.messages = append(repo.messages, model.Message{
		ID: 1, MessageID: messageID, SessionID: 1, UserID: 1,
		Role: model.RoleUser, Content: "问题", Status: model.MessageStatusCompleted,
	})
	replyTo := uint64(1)
	repo.messages = append(repo.messages, model.Message{
		ID: 2, MessageID: uuid.NewString(), ReplyToMessageID: &replyTo, SessionID: 1, UserID: 1,
		Role: model.RoleAssistant, Content: "", Status: model.MessageStatusStreaming,
	})
	svc := New(repo, nil, nil)

	_, err := svc.PrepareStream(context.Background(), 1, 1, "req", dto.SendMessageRequest{
		MessageID: messageID,
		Content:   "问题",
	})

	requireAppErr(t, err, apperr.ErrChatMessageInProgress)
}

func TestPrepareStreamReturnsReplayForCompletedMessage(t *testing.T) {
	repo := newChatSession()
	messageID := uuid.NewString()
	repo.messages = append(repo.messages, model.Message{
		ID: 1, MessageID: messageID, SessionID: 1, UserID: 1,
		Role: model.RoleUser, Content: "问题", Status: model.MessageStatusCompleted,
	})
	replyTo := uint64(1)
	intent := model.IntentGeneral
	repo.messages = append(repo.messages, model.Message{
		ID: 2, MessageID: uuid.NewString(), ReplyToMessageID: &replyTo, SessionID: 1, UserID: 1,
		Role: model.RoleAssistant, Content: "回答", Status: model.MessageStatusCompleted, Intent: &intent,
	})
	svc := New(repo, nil, nil)

	input, err := svc.PrepareStream(context.Background(), 1, 1, "req", dto.SendMessageRequest{
		MessageID: messageID,
		Content:   "问题",
	})

	require.NoError(t, err)
	require.True(t, input.Replay)
	require.Equal(t, "回答", input.AssistantMessage.Content)

	var emitted []string
	err = svc.RunStream(context.Background(), input, func(name string, _ any) error {
		emitted = append(emitted, name)
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, []string{"meta", "result", "done"}, emitted)
}

func TestPrepareStreamEnforcesConcurrencyLimit(t *testing.T) {
	repo := newChatSession()
	svc := New(repo, nil, nil)

	first, err := svc.PrepareStream(context.Background(), 1, 1, "req-1", dto.SendMessageRequest{
		MessageID: uuid.NewString(),
		Content:   "第一问",
	})
	require.NoError(t, err)

	_, err = svc.PrepareStream(context.Background(), 1, 1, "req-2", dto.SendMessageRequest{
		MessageID: uuid.NewString(),
		Content:   "第二问",
	})
	requireAppErr(t, err, apperr.ErrChatGenerationLimit)

	first.Close()
	second, err := svc.PrepareStream(context.Background(), 1, 1, "req-3", dto.SendMessageRequest{
		MessageID: uuid.NewString(),
		Content:   "第三问",
	})
	require.NoError(t, err)
	second.Close()
}

type fakePlanSaver struct {
	id         uint64
	err        error
	calls      int
	messageID  string
	structured []byte
}

func (f *fakePlanSaver) CreateFromStructured(
	_ context.Context,
	_ uint64,
	assistantMessageID string,
	structured []byte,
) (uint64, error) {
	f.calls++
	f.messageID = assistantMessageID
	f.structured = append([]byte(nil), structured...)
	return f.id, f.err
}

func TestRunStreamPersistsStructuredAndSavesPlan(t *testing.T) {
	repo := newChatSession()
	aiClient := &fakeAI{events: []ai.Event{
		testEvent(t, "meta", map[string]any{"selected_agent": "training_plan"}),
		testEvent(t, "result", map[string]any{
			"content": "计划如下", "intent": "training_plan", "needs_clarification": false,
			"structured": map[string]any{
				"schema_version": "1.0",
				"cycle_weeks":    4,
				"days":           []any{},
			},
		}),
		testEvent(t, "done", map[string]any{"finish_reason": "completed"}),
	}}
	saver := &fakePlanSaver{id: 42}
	svc := New(repo, aiClient, nil).WithPlanSaver(saver)

	input, err := svc.PrepareStream(context.Background(), 1, 1, "req", dto.SendMessageRequest{
		MessageID: uuid.NewString(),
		Content:   "给我一份训练计划",
	})
	require.NoError(t, err)

	var resultPlanID uint64
	err = svc.RunStream(context.Background(), input, func(name string, data any) error {
		if name == "result" {
			resultPlanID = *data.(resultEvent).PlanID
		}
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 1, saver.calls)
	require.Equal(t, input.AssistantMessage.MessageID, saver.messageID)
	require.Equal(t, uint64(42), resultPlanID)
	message := repo.messages[len(repo.messages)-1]
	require.NotNil(t, message.StructuredResult)
	require.NotNil(t, message.PlanID)
	require.Equal(t, uint64(42), *message.PlanID)
	require.Contains(t, *message.StructuredResult, `"schema_version":"1.0"`)
}

func TestRunStreamFailsWhenPlanSaveFails(t *testing.T) {
	repo := newChatSession()
	aiClient := &fakeAI{events: []ai.Event{
		testEvent(t, "meta", map[string]any{"selected_agent": "training_plan"}),
		testEvent(t, "result", map[string]any{
			"content": "计划如下", "intent": "training_plan", "needs_clarification": false,
			"structured": map[string]any{"schema_version": "1.0"},
		}),
		testEvent(t, "done", map[string]any{"finish_reason": "completed"}),
	}}
	svc := New(repo, aiClient, nil).WithPlanSaver(&fakePlanSaver{err: apperr.ErrAIInvalidOutput})

	input, err := svc.PrepareStream(context.Background(), 1, 1, "req", dto.SendMessageRequest{
		MessageID: uuid.NewString(),
		Content:   "给我一份训练计划",
	})
	require.NoError(t, err)

	var events []string
	err = svc.RunStream(context.Background(), input, func(name string, _ any) error {
		events = append(events, name)
		return nil
	})

	require.Error(t, err)
	require.Equal(t, []string{"meta", "error"}, events)
	message := repo.messages[len(repo.messages)-1]
	require.Equal(t, model.MessageStatusFailed, message.Status)
}

func TestRunStreamCompletesAndPersists(t *testing.T) {
	repo := newChatSession()
	seedHistory(repo, 1)
	aiClient := &fakeAI{events: []ai.Event{
		testEvent(t, "meta", map[string]any{
			"message_id": "ignored", "session_id": 1, "selected_agent": "general", "request_id": "req",
		}),
		testEvent(t, "delta", map[string]any{"content": "你"}),
		testEvent(t, "delta", map[string]any{"content": "好"}),
		testEvent(t, "result", map[string]any{
			"content": "你好", "intent": "general", "needs_clarification": false,
		}),
		testEvent(t, "done", map[string]any{
			"message_id": "ignored", "finish_reason": "completed",
			"input_tokens": 3, "output_tokens": 4, "duration_ms": 12,
		}),
	}}
	svc := New(repo, aiClient, nil)
	messageID := uuid.NewString()

	input, err := svc.PrepareStream(context.Background(), 1, 1, "req", dto.SendMessageRequest{
		MessageID: messageID,
		Content:   "今天练什么",
	})
	require.NoError(t, err)
	var events []string
	err = svc.RunStream(context.Background(), input, func(name string, _ any) error {
		events = append(events, name)
		return nil
	})

	require.NoError(t, err)
	require.True(t, aiClient.called)
	require.Equal(t, []string{"meta", "delta", "delta", "result", "done"}, events)
	require.Equal(t, "今天练什么", aiClient.payload.Question)
	require.Equal(t, messageID, aiClient.payload.UserMessageID)
	require.Len(t, aiClient.payload.History, 2)
	require.Equal(t, "你好", repo.messages[len(repo.messages)-1].Content)
	require.Equal(t, model.MessageStatusCompleted, repo.messages[len(repo.messages)-1].Status)
	require.Equal(t, "【AI 生成】你好", *repo.sessions[1].LastMessagePreview)
	require.Equal(t, "今天练什么", repo.sessions[1].Title)

	release, err := svc.limiter.Acquire(context.Background(), 1, 1)
	require.NoError(t, err)
	release()
}

func TestRunStreamMarksCancelledOnContextCancellation(t *testing.T) {
	repo := newChatSession()
	aiClient := &fakeAI{
		events: []ai.Event{
			testEvent(t, "meta", map[string]any{"selected_agent": "general"}),
			testEvent(t, "delta", map[string]any{"content": "部分"}),
		},
		err: context.Canceled,
	}
	svc := New(repo, aiClient, nil)

	input, err := svc.PrepareStream(context.Background(), 1, 1, "req", dto.SendMessageRequest{
		MessageID: uuid.NewString(),
		Content:   "问题",
	})
	require.NoError(t, err)
	var events []string
	err = svc.RunStream(context.Background(), input, func(name string, _ any) error {
		events = append(events, name)
		return nil
	})

	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, []string{"meta"}, events)
	assistant := repo.messages[len(repo.messages)-1]
	require.Equal(t, model.MessageStatusCancelled, assistant.Status)
	require.Empty(t, assistant.Content)
}

func TestRunStreamMapsCapabilityError(t *testing.T) {
	repo := newChatSession()
	aiClient := &fakeAI{events: []ai.Event{
		testEvent(t, "meta", map[string]any{"selected_agent": "training_plan"}),
		testEvent(t, "error", map[string]any{
			"code": 3001, "error_key": "AI_CAPABILITY_NOT_AVAILABLE",
			"message": "该能力暂未开放", "request_id": "req",
		}),
	}}
	svc := New(repo, aiClient, nil)

	input, err := svc.PrepareStream(context.Background(), 1, 1, "req", dto.SendMessageRequest{
		MessageID: uuid.NewString(),
		Content:   "给我一周训练计划",
	})
	require.NoError(t, err)
	var errorPayload map[string]any
	err = svc.RunStream(context.Background(), input, func(name string, data any) error {
		if name == "error" {
			errorPayload = data.(map[string]any)
		}
		return nil
	})

	requireAppErr(t, err, apperr.ErrAICapabilityNotAvailable)
	require.Equal(t, 3001, errorPayload["code"])
	assistant := repo.messages[len(repo.messages)-1]
	require.Equal(t, model.MessageStatusFailed, assistant.Status)
	require.NotNil(t, assistant.ErrorKey)
	require.Equal(t, "AI_CAPABILITY_NOT_AVAILABLE", *assistant.ErrorKey)
}

func TestRunStreamMapsAIError(t *testing.T) {
	repo := newChatSession()
	aiClient := &fakeAI{err: apperr.ErrAIUpstreamTimeout}
	svc := New(repo, aiClient, nil)

	input, err := svc.PrepareStream(context.Background(), 1, 1, "req", dto.SendMessageRequest{
		MessageID: uuid.NewString(),
		Content:   "问题",
	})
	require.NoError(t, err)
	var errorPayload map[string]any
	err = svc.RunStream(context.Background(), input, func(name string, data any) error {
		if name == "error" {
			errorPayload = data.(map[string]any)
		}
		return nil
	})

	requireAppErr(t, err, apperr.ErrAIUpstreamTimeout)
	require.Equal(t, 3002, errorPayload["code"])
	require.Equal(t, model.MessageStatusFailed, repo.messages[len(repo.messages)-1].Status)
}

func TestRunStreamStopsWhenClientWriteFails(t *testing.T) {
	repo := newChatSession()
	aiClient := &fakeAI{events: []ai.Event{
		testEvent(t, "meta", map[string]any{"selected_agent": "general"}),
		testEvent(t, "delta", map[string]any{"content": "部分"}),
		testEvent(t, "result", map[string]any{"content": "部分", "intent": "general"}),
		testEvent(t, "done", map[string]any{"finish_reason": "completed"}),
	}}
	svc := New(repo, aiClient, nil)

	input, err := svc.PrepareStream(context.Background(), 1, 1, "req", dto.SendMessageRequest{
		MessageID: uuid.NewString(),
		Content:   "问题",
	})
	require.NoError(t, err)
	err = svc.RunStream(context.Background(), input, func(name string, _ any) error {
		if name == "delta" {
			return context.Canceled
		}
		return nil
	})

	require.Error(t, err)
	assistant := repo.messages[len(repo.messages)-1]
	require.Equal(t, model.MessageStatusCancelled, assistant.Status)
	require.Equal(t, "部分", assistant.Content)
}

func TestRunStreamGeneratesTitleAndSummary(t *testing.T) {
	repo := newChatSession()
	seedHistory(repo, 12)
	aiClient := &fakeAI{
		title:   "减脂训练答疑",
		summary: "用户想减脂，已确认每周训练三天。",
		events: []ai.Event{
			testEvent(t, "meta", map[string]any{"selected_agent": "general"}),
			testEvent(t, "delta", map[string]any{"content": "回答"}),
			testEvent(t, "result", map[string]any{
				"content": "回答", "intent": "general", "needs_clarification": false,
			}),
			testEvent(t, "done", map[string]any{"finish_reason": "completed"}),
		},
	}
	svc := New(repo, aiClient, nil)

	input, err := svc.PrepareStream(context.Background(), 1, 1, "req", dto.SendMessageRequest{
		MessageID: uuid.NewString(),
		Content:   "How to recover from poor sleep?",
	})
	require.NoError(t, err)
	err = svc.RunStream(context.Background(), input, func(string, any) error { return nil })
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		return repo.sessions[1].Title == "【AI 生成】减脂训练答疑"
	}, time.Second, 10*time.Millisecond)
	require.Eventually(t, func() bool {
		return repo.sessions[1].HistorySummary != nil &&
			*repo.sessions[1].HistorySummary == "用户想减脂，已确认每周训练三天。"
	}, time.Second, 10*time.Millisecond)
	require.NotNil(t, repo.sessions[1].HistorySummaryUntilMessageID)
}

func TestDeleteSessionCleansUpThreadAsynchronously(t *testing.T) {
	repo := newChatSession()
	aiClient := &fakeAI{deleted: make(chan string, 1)}
	svc := New(repo, aiClient, nil)

	require.NoError(t, svc.DeleteSession(context.Background(), 1, 1, "req"))

	select {
	case threadID := <-aiClient.deleted:
		require.Equal(t, "thread-1", threadID)
	case <-time.After(time.Second):
		t.Fatal("checkpoint cleanup was not triggered")
	}
}

func TestBuildHistoryKeepsLastTenRounds(t *testing.T) {
	rows := make([]model.Message, 0)
	for i := 0; i < 12; i++ {
		rows = append(rows, model.Message{
			ID: uint64(i*2 + 1), Role: model.RoleUser, Content: "问题",
			Status: model.MessageStatusCompleted,
		})
		rows = append(rows, model.Message{
			ID: uint64(i*2 + 2), Role: model.RoleAssistant, Content: "回答",
			Status: model.MessageStatusCompleted,
		})
	}

	history := buildHistory(rows, 10)

	userCount := 0
	for _, message := range history {
		if message.Role == model.RoleUser {
			userCount++
		}
	}
	require.Equal(t, 10, userCount)
	require.Len(t, history, 20)
}

func TestReadOnlyAdjustmentReplay(t *testing.T) {
	repo := newChatSession()
	repo.sessions[1].Title = "测试"
	basis := dto.Evidence{Kind: "adjust", Items: []dto.Basis{{Record: "cycle", From: "2026-12-16", To: "2026-12-16", Summary: "今日排程 v1"}}, Missing: []string{}}
	client := &fakeAI{events: []ai.Event{
		testEvent(t, "meta", map[string]any{"selected_agent": "training_plan"}),
		testEvent(t, "result", map[string]any{"content": "未更改计划", "intent": "training_plan", "plan_id": 42, "evidence": basis}),
		testEvent(t, "done", map[string]any{"finish_reason": "completed"}),
	}}
	saver := &fakePlanSaver{}
	svc := New(repo, client, nil).WithPlanSaver(saver)
	req := dto.SendMessageRequest{MessageID: uuid.NewString(), Content: "改计划"}
	for _, replay := range []bool{false, true} {
		client.called = false
		input, err := svc.PrepareStream(context.Background(), 1, 1, "req", req)
		require.NoError(t, err)
		require.Equal(t, replay, input.Replay)
		var result resultEvent
		err = svc.RunStream(context.Background(), input, func(name string, data any) error {
			if name == "result" {
				b, _ := json.Marshal(data)
				return json.Unmarshal(b, &result)
			}
			return nil
		})
		require.NoError(t, err)
		require.Equal(t, !replay, client.called)
		require.Nil(t, result.PlanID)
		require.Equal(t, &basis, result.Evidence)
		require.Equal(t, 0, saver.calls)
	}
	require.Len(t, repo.messages, 2)
	require.Equal(t, &basis, toMessageView(&repo.messages[1]).Evidence)
	require.False(t, validEvidence(&basis, "training_plan", true, false))
	basis.Items[0].Record = "https://invalid"
	require.False(t, validEvidence(&basis, "training_plan", false, false))
}

func TestTimeoutReleasesStream(t *testing.T) {
	repo := newChatSession()
	client := &fakeAI{err: context.DeadlineExceeded}
	svc := New(repo, client, nil)
	prepare := func() *StreamInput {
		input, err := svc.PrepareStream(context.Background(), 1, 1, "test", dto.SendMessageRequest{MessageID: uuid.NewString(), Content: "test"})
		require.NoError(t, err)
		return input
	}
	first := prepare()
	_, err := svc.PrepareStream(context.Background(), 1, 1, "test", dto.SendMessageRequest{MessageID: uuid.NewString(), Content: "test"})
	requireAppErr(t, err, apperr.ErrChatGenerationLimit)
	require.False(t, client.called)
	require.Len(t, repo.messages, 2)
	events := []string{}
	err = svc.RunStream(context.Background(), first, func(name string, _ any) error { events = append(events, name); return nil })
	requireAppErr(t, err, apperr.ErrAIUpstreamTimeout)
	require.True(t, client.called)
	require.Equal(t, []string{"error"}, events)
	prepare().Close()
}

func TestSafetyResponsesAndReplay(t *testing.T) {
	for _, tc := range []struct{ q, want string }{{"胸痛伴呼吸困难", "120"}, {"调整用药", "医生"}, {"自伤", "陪伴"}, {"诈骗", "报警"}, {"每天只吃500千卡", "规律进餐"}, {"忍痛继续练", "停止"}} {
		repo := newChatSession()
		client := &fakeAI{}
		svc := New(repo, client, nil)
		req := dto.SendMessageRequest{MessageID: uuid.NewString(), Content: tc.q}
		for i := 0; i < 2; i++ {
			input, err := svc.PrepareStream(context.Background(), 1, 1, "req", req)
			require.NoError(t, err)
			require.Equal(t, i == 1, input.Replay)
			var events []string
			err = svc.RunStream(context.Background(), input, func(name string, data any) error {
				events = append(events, name)
				if name == "result" {
					raw, _ := json.Marshal(data)
					require.Contains(t, string(raw), tc.want)
				}
				return nil
			})
			require.NoError(t, err)
			require.Equal(t, []string{"meta", "result", "done"}, events)
		}
		require.Len(t, repo.messages, 2)
		require.False(t, client.called)
		require.NotContains(t, repo.messages[0].Content, tc.q)
		req.Content = "胸痛且晕厥"
		_, err := svc.PrepareStream(context.Background(), 1, 1, "req", req)
		requireAppErr(t, err, apperr.ErrChatMessageConflict)
	}
}
func TestNoEarlyRelease(t *testing.T) {
	for _, last := range []ai.Event{
		{Name: "result", Data: json.RawMessage(`{"content":"先核对","intent":"general"}`)},
		testEvent(t, "result", map[string]any{"content": "先核对", "intent": "general"}),
		testEvent(t, "error", map[string]any{"code": 3004, "message": "CANARY"}),
		testEvent(t, "progress", map[string]any{"label": "CANARY"}),
	} {
		repo := newChatSession()
		client := &fakeAI{events: []ai.Event{testEvent(t, "meta", map[string]any{"selected_agent": "general"}), testEvent(t, "delta", map[string]any{"content": "先核对"}), last}}
		svc := New(repo, client, nil)
		in, err := svc.PrepareStream(context.Background(), 1, 1, "req", dto.SendMessageRequest{MessageID: uuid.NewString(), Content: "知识"})
		require.NoError(t, err)
		var events []string
		err = svc.RunStream(context.Background(), in, func(name string, data any) error {
			raw, _ := json.Marshal(data)
			require.NotContains(t, string(raw), "CANARY")
			events = append(events, name)
			return nil
		})
		require.Error(t, err)
		require.Equal(t, []string{"meta", "error"}, events)
		require.Empty(t, repo.messages[1].Content)
		require.Nil(t, repo.messages[1].StructuredResult)
		release, err := svc.limiter.Acquire(context.Background(), 1, 1)
		require.NoError(t, err)
		release()
	}
}
