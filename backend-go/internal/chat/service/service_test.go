package service

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"lefit/backend/internal/chat/dto"
	"lefit/backend/internal/chat/model"
	"lefit/backend/internal/chat/repository"
	"lefit/backend/internal/common/apperr"
)

type fakeRepo struct {
	sessions  map[uint64]*model.Session
	messages  []model.Message
	sources   map[uint64][]model.Source
	createErr error
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{sessions: make(map[uint64]*model.Session)}
}

func (f *fakeRepo) CreateSession(_ context.Context, session *model.Session) error {
	if f.createErr != nil {
		return f.createErr
	}
	session.ID = uint64(len(f.sessions) + 1)
	copy := *session
	f.sessions[session.ID] = &copy
	return nil
}

func (f *fakeRepo) FindSession(_ context.Context, userID, sessionID uint64) (*model.Session, error) {
	session, ok := f.sessions[sessionID]
	if !ok || session.UserID != userID {
		return nil, repository.ErrSessionNotFound
	}
	copy := *session
	return &copy, nil
}

func (f *fakeRepo) ListSessions(_ context.Context, userID uint64, archived bool, offset, limit int) ([]model.Session, int64, error) {
	rows := make([]model.Session, 0)
	for _, session := range f.sessions {
		if session.UserID != userID || (session.ArchivedAt != nil) != archived {
			continue
		}
		rows = append(rows, *session)
	}
	sort.Slice(rows, func(i, j int) bool {
		if (rows[i].PinnedAt != nil) != (rows[j].PinnedAt != nil) {
			return rows[i].PinnedAt != nil
		}
		return rows[i].ID > rows[j].ID
	})
	total := int64(len(rows))
	if offset >= len(rows) {
		return []model.Session{}, total, nil
	}
	end := offset + limit
	if end > len(rows) {
		end = len(rows)
	}
	return rows[offset:end], total, nil
}

func (f *fakeRepo) UpdateSession(_ context.Context, userID, sessionID uint64, updates map[string]any) error {
	session, ok := f.sessions[sessionID]
	if !ok || session.UserID != userID {
		return repository.ErrSessionNotFound
	}
	if value, ok := updates["title"]; ok {
		session.Title = value.(string)
	}
	if value, ok := updates["pinned_at"]; ok {
		session.PinnedAt = timePointer(value)
	}
	if value, ok := updates["archived_at"]; ok {
		session.ArchivedAt = timePointer(value)
	}
	if value, ok := updates["updated_at"]; ok {
		session.UpdatedAt = value.(time.Time)
	}
	return nil
}

func (f *fakeRepo) DeleteSession(_ context.Context, userID, sessionID uint64) error {
	session, ok := f.sessions[sessionID]
	if !ok || session.UserID != userID {
		return repository.ErrSessionNotFound
	}
	delete(f.sessions, sessionID)
	return nil
}

func (f *fakeRepo) ListMessages(_ context.Context, userID, sessionID uint64, beforeID *uint64, limit int) ([]model.Message, bool, error) {
	rows := make([]model.Message, 0)
	for _, message := range f.messages {
		if message.SessionID != sessionID || message.UserID != userID {
			continue
		}
		if beforeID != nil && message.ID >= *beforeID {
			continue
		}
		rows = append(rows, message)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID > rows[j].ID })
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	return rows, hasMore, nil
}

func (f *fakeRepo) CreateMessagePair(_ context.Context, userMessage, assistantMessage *model.Message) error {
	nextID := uint64(1)
	for _, message := range f.messages {
		if message.ID >= nextID {
			nextID = message.ID + 1
		}
	}
	userMessage.ID = nextID
	assistantMessage.ID = nextID + 1
	assistantMessage.ReplyToMessageID = &userMessage.ID
	f.messages = append(f.messages, *userMessage, *assistantMessage)
	return nil
}

func (f *fakeRepo) FindMessageByMessageID(_ context.Context, _ uint64, messageID string) (*model.Message, error) {
	for i := range f.messages {
		if f.messages[i].MessageID == messageID {
			copy := f.messages[i]
			return &copy, nil
		}
	}
	return nil, repository.ErrMessageNotFound
}

func (f *fakeRepo) FindReply(_ context.Context, userID, userMessageID uint64) (*model.Message, error) {
	for i := range f.messages {
		message := f.messages[i]
		if message.UserID == userID && message.Role == model.RoleAssistant &&
			message.ReplyToMessageID != nil && *message.ReplyToMessageID == userMessageID {
			copy := message
			return &copy, nil
		}
	}
	return nil, repository.ErrMessageNotFound
}

func (f *fakeRepo) UpdateMessage(_ context.Context, userID, messageID uint64, updates map[string]any) error {
	for i := range f.messages {
		if f.messages[i].ID != messageID || f.messages[i].UserID != userID {
			continue
		}
		message := &f.messages[i]
		if value, ok := updates["content"]; ok {
			message.Content = value.(string)
		}
		if value, ok := updates["status"]; ok {
			message.Status = value.(string)
		}
		if value, ok := updates["intent"]; ok {
			intent := value.(string)
			message.Intent = &intent
		}
		if value, ok := updates["structured_result"]; ok {
			message.StructuredResult = optionalString(value)
		}
		if value, ok := updates["plan_id"]; ok {
			message.PlanID = optionalUint64(value)
		}
		if value, ok := updates["error_key"]; ok {
			message.ErrorKey = optionalString(value)
		}
		if value, ok := updates["error_message"]; ok {
			message.ErrorMessage = optionalString(value)
		}
		if value, ok := updates["input_tokens"]; ok {
			message.InputTokens = optionalInt(value)
		}
		if value, ok := updates["output_tokens"]; ok {
			message.OutputTokens = optionalInt(value)
		}
		if value, ok := updates["duration_ms"]; ok {
			message.DurationMS = optionalInt(value)
		}
		if value, ok := updates["updated_at"]; ok {
			message.UpdatedAt = value.(time.Time)
		}
		if value, ok := updates["completed_at"]; ok {
			completed := value.(time.Time)
			message.CompletedAt = &completed
		}
		return nil
	}
	return repository.ErrMessageNotFound
}

func (f *fakeRepo) Restricted(context.Context, uint64) (bool, error) { return false, nil }
func (f *fakeRepo) ListContextMessages(_ context.Context, userID, sessionID uint64, limit int) ([]model.Message, error) {
	rows := make([]model.Message, 0)
	for _, message := range f.messages {
		if message.SessionID != sessionID || message.UserID != userID || message.Content == "" {
			continue
		}
		if message.Status != model.MessageStatusCompleted && message.Status != model.MessageStatusCancelled {
			continue
		}
		rows = append(rows, message)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	if len(rows) > limit {
		rows = rows[len(rows)-limit:]
	}
	return rows, nil
}

func (f *fakeRepo) UpdateSessionAfterTurn(_ context.Context, userID, sessionID uint64, preview string, title *string, at time.Time) error {
	session, ok := f.sessions[sessionID]
	if !ok || session.UserID != userID {
		return repository.ErrSessionNotFound
	}
	session.LastMessagePreview = &preview
	session.LastMessageAt = &at
	session.UpdatedAt = at
	if title != nil {
		session.Title = *title
	}
	return nil
}

func (f *fakeRepo) ReplaceSources(context.Context, uint64, []model.Source) error {
	return nil
}

func (f *fakeRepo) ListSourcesByMessageIDs(context.Context, []uint64) (map[uint64][]model.Source, error) {
	if f.sources == nil {
		return map[uint64][]model.Source{}, nil
	}
	return f.sources, nil
}

func (f *fakeRepo) UpdateSessionSummary(_ context.Context, userID, sessionID uint64, summary string, untilMessageID uint64, at time.Time) error {
	session, ok := f.sessions[sessionID]
	if !ok || session.UserID != userID {
		return repository.ErrSessionNotFound
	}
	session.HistorySummary = &summary
	session.HistorySummaryUntilMessageID = &untilMessageID
	session.HistorySummaryUpdatedAt = &at
	return nil
}

func (f *fakeRepo) MarkStaleStreamingFailed(context.Context, time.Time) (int64, error) {
	return 0, nil
}

func optionalString(value any) *string {
	if value == nil {
		return nil
	}
	text := value.(string)
	return &text
}

func optionalInt(value any) *int {
	if value == nil {
		return nil
	}
	switch typed := value.(type) {
	case int:
		return &typed
	case *int:
		return typed
	default:
		return nil
	}
}

func optionalUint64(value any) *uint64 {
	if value == nil {
		return nil
	}
	switch typed := value.(type) {
	case uint64:
		return &typed
	case *uint64:
		return typed
	default:
		return nil
	}
}

func timePointer(value any) *time.Time {
	if value == nil {
		return nil
	}
	t := value.(time.Time)
	return &t
}

func TestCreateSessionGeneratesThreadIDAndOwner(t *testing.T) {
	repo := newFakeRepo()
	svc := New(repo, nil, nil)

	view, err := svc.CreateSession(context.Background(), 7)

	require.NoError(t, err)
	require.Equal(t, uint64(1), view.ID)
	session := repo.sessions[view.ID]
	require.Equal(t, uint64(7), session.UserID)
	require.NotEmpty(t, session.ThreadID)
	_, parseErr := uuid.Parse(session.ThreadID)
	require.NoError(t, parseErr)
}

func TestGetSessionRejectsOtherUser(t *testing.T) {
	repo := newFakeRepo()
	repo.sessions[1] = &model.Session{ID: 1, UserID: 1}
	svc := New(repo, nil, nil)

	_, err := svc.GetSession(context.Background(), 2, 1)

	requireAppErr(t, err, apperr.ErrChatSessionNotFound)
}

func TestListMessagesChecksSessionOwnership(t *testing.T) {
	repo := newFakeRepo()
	repo.sessions[1] = &model.Session{ID: 1, UserID: 1}
	repo.messages = []model.Message{{ID: 1, SessionID: 1, UserID: 1, Role: model.RoleUser}}
	svc := New(repo, nil, nil)

	_, err := svc.ListMessages(context.Background(), 2, 1, nil, 30)

	requireAppErr(t, err, apperr.ErrChatSessionNotFound)
}

func TestListMessagesCursorAndOrder(t *testing.T) {
	repo := newFakeRepo()
	repo.sessions[1] = &model.Session{ID: 1, UserID: 1}
	for i := uint64(1); i <= 5; i++ {
		repo.messages = append(repo.messages, model.Message{
			ID:        i,
			MessageID: uuid.NewString(),
			SessionID: 1,
			UserID:    1,
			Role:      model.RoleUser,
			Status:    model.MessageStatusCompleted,
		})
	}
	svc := New(repo, nil, nil)

	first, err := svc.ListMessages(context.Background(), 1, 1, nil, 2)
	require.NoError(t, err)
	require.Len(t, first.Items, 2)
	require.Equal(t, uint64(4), first.Items[0].ID)
	require.Equal(t, uint64(5), first.Items[1].ID)
	require.True(t, first.HasMore)
	require.NotNil(t, first.NextBeforeID)
	require.Equal(t, uint64(4), *first.NextBeforeID)

	second, err := svc.ListMessages(context.Background(), 1, 1, first.NextBeforeID, 2)
	require.NoError(t, err)
	require.Len(t, second.Items, 2)
	require.Equal(t, uint64(2), second.Items[0].ID)
	require.Equal(t, uint64(3), second.Items[1].ID)
	require.True(t, second.HasMore)
	require.Equal(t, uint64(2), *second.NextBeforeID)

	third, err := svc.ListMessages(context.Background(), 1, 1, second.NextBeforeID, 2)
	require.NoError(t, err)
	require.Len(t, third.Items, 1)
	require.Equal(t, uint64(1), third.Items[0].ID)
	require.False(t, third.HasMore)
	require.Nil(t, third.NextBeforeID)
}

func TestListMessagesRejectsZeroCursor(t *testing.T) {
	svc := New(newFakeRepo(), nil, nil)
	zero := uint64(0)

	_, err := svc.ListMessages(context.Background(), 1, 1, &zero, 30)

	requireAppErr(t, err, apperr.ErrChatInvalidCursor)
}

func TestUpdateSessionRejectsEmptyPatch(t *testing.T) {
	svc := New(newFakeRepo(), nil, nil)

	_, err := svc.UpdateSession(context.Background(), 1, 1, dto.SessionUpdateRequest{})

	requireAppErr(t, err, apperr.ErrInvalidInput)
}

func TestUpdateSessionRejectsBlankTitle(t *testing.T) {
	repo := newFakeRepo()
	repo.sessions[1] = &model.Session{ID: 1, UserID: 1}
	svc := New(repo, nil, nil)
	blank := "   "

	_, err := svc.UpdateSession(context.Background(), 1, 1, dto.SessionUpdateRequest{Title: &blank})

	requireAppErr(t, err, apperr.ErrInvalidInput)
}

func TestUpdateSessionSetsPinnedAndArchived(t *testing.T) {
	repo := newFakeRepo()
	repo.sessions[1] = &model.Session{ID: 1, UserID: 1}
	svc := New(repo, nil, nil)
	pinned := true
	archived := true

	view, err := svc.UpdateSession(context.Background(), 1, 1, dto.SessionUpdateRequest{
		Pinned:   &pinned,
		Archived: &archived,
	})

	require.NoError(t, err)
	require.True(t, view.Pinned)
	require.True(t, view.Archived)
}

func TestUpdateSessionMapsMissingSession(t *testing.T) {
	svc := New(newFakeRepo(), nil, nil)
	title := "new title"

	_, err := svc.UpdateSession(context.Background(), 1, 99, dto.SessionUpdateRequest{Title: &title})

	requireAppErr(t, err, apperr.ErrChatSessionNotFound)
}

func TestDeleteSessionMapsMissingSession(t *testing.T) {
	svc := New(newFakeRepo(), nil, nil)

	err := svc.DeleteSession(context.Background(), 1, 99, "req")

	requireAppErr(t, err, apperr.ErrChatSessionNotFound)
}

func TestListSessionsNormalizesPageSize(t *testing.T) {
	repo := newFakeRepo()
	repo.sessions[1] = &model.Session{ID: 1, UserID: 1}
	svc := New(repo, nil, nil)

	result, err := svc.ListSessions(context.Background(), 1, false, 0, 500)

	require.NoError(t, err)
	require.Equal(t, 1, result.Page)
	require.Equal(t, 100, result.Size)
	require.Len(t, result.Items, 1)
}

func requireAppErr(t *testing.T, err error, target *apperr.Error) {
	t.Helper()
	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, target.Code, appErr.Code)
	require.Equal(t, target.Key, appErr.Key)
}

func TestListMessagesAttachesSources(t *testing.T) {
	repo := newFakeRepo()
	repo.sessions[1] = &model.Session{ID: 1, UserID: 7}
	repo.messages = []model.Message{{
		ID:        10,
		MessageID: "assistant-message",
		SessionID: 1,
		UserID:    7,
		Role:      model.RoleAssistant,
		Content:   "膝盖不要内扣",
		Status:    model.MessageStatusCompleted,
	}}
	repo.sources = map[uint64][]model.Source{
		10: {{
			SourceType:  "knowledge",
			SourceID:    "chunk-1",
			DocID:       stringPointer("doc-1"),
			SectionPath: stringPointer("深蹲/常见错误"),
			Title:       stringPointer("深蹲指南"),
			Snippet:     stringPointer("膝盖内扣是常见错误"),
		}},
	}
	svc := New(repo, nil, nil)

	result, err := svc.ListMessages(context.Background(), 7, 1, nil, 10)

	require.NoError(t, err)
	require.Len(t, result.Items, 1)
	require.Len(t, result.Items[0].Sources, 1)
	require.Equal(t, "chunk-1", result.Items[0].Sources[0].SourceID)
	require.Equal(t, "深蹲指南", *result.Items[0].Sources[0].Title)
}

func stringPointer(value string) *string { return &value }
