package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"lefit/backend/internal/privacy"
	"lefit/backend/internal/safety"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/chat/dto"
	chatlimiter "lefit/backend/internal/chat/limiter"
	"lefit/backend/internal/chat/model"
	"lefit/backend/internal/chat/repository"
	"lefit/backend/internal/common/apperr"
)

const (
	contextMessageLimit = 100
	contextRoundLimit   = 10
)

type AIClient interface {
	StreamChat(ctx context.Context, payload ai.StreamRequest, onEvent func(ai.Event) error) error
	GenerateTitle(ctx context.Context, payload ai.TitleRequest) (string, error)
	Summarize(ctx context.Context, payload ai.SummaryRequest) (string, error)
	DeleteThread(ctx context.Context, threadID, requestID string) error
}

type StreamInput struct {
	origin           string
	advice           string
	authorization    context.Context
	Resource         *ai.ResourceFacts
	Session          *model.Session
	UserMessage      *model.Message
	AssistantMessage *model.Message
	History          []ai.HistoryMessage
	HistorySummary   *string
	FallbackTitle    *string
	EquipmentID      *uint64
	ImageFileID      *uint64
	RequestID        string
	Replay           bool

	release   func()
	closeOnce sync.Once
}

func (i *StreamInput) Close() {
	i.closeOnce.Do(func() {
		if i.release != nil {
			i.release()
		}
	})
}

type metaEvent struct {
	MessageID     string `json:"message_id"`
	SessionID     uint64 `json:"session_id"`
	SelectedAgent string `json:"selected_agent"`
	RequestID     string `json:"request_id"`
}

type deltaEvent struct {
	Content string `json:"content"`
}

type resultEvent struct {
	Origin                string          `json:"origin,omitempty"`
	ReviewVersion         string          `json:"review_version,omitempty"`
	Evidence              *dto.Evidence   `json:"evidence,omitempty"`
	Content               string          `json:"content"`
	Intent                string          `json:"intent"`
	NeedsClarification    bool            `json:"needs_clarification"`
	ClarificationQuestion *string         `json:"clarification_question"`
	Structured            json.RawMessage `json:"structured"`
	PlanID                *uint64         `json:"plan_id"`
}

type doneEvent struct {
	MessageID    string `json:"message_id"`
	FinishReason string `json:"finish_reason"`
	InputTokens  *int   `json:"input_tokens"`
	OutputTokens *int   `json:"output_tokens"`
	DurationMS   *int   `json:"duration_ms"`
}

type errorEvent struct {
	Code      int    `json:"code"`
	ErrorKey  string `json:"error_key"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
}

type sourceItem struct {
	SourceType  string   `json:"source_type"`
	SourceID    string   `json:"source_id"`
	DocID       *string  `json:"doc_id"`
	SectionPath *string  `json:"section_path"`
	Title       *string  `json:"title"`
	Snippet     *string  `json:"snippet"`
	URL         *string  `json:"url"`
	Score       *float64 `json:"score"`
}

type sourcesEvent struct {
	Items []sourceItem `json:"items"`
}

func (s *Service) PrepareStream(ctx context.Context, userID, sessionID uint64, requestID string, req dto.SendMessageRequest) (*StreamInput, error) {
	if req.ImageFileID != nil && privacy.Bound(ctx) && !privacy.Allowed(ctx, "photo", "vision") {
		return nil, privacy.Denied
	}
	content := strings.TrimSpace(req.Content)
	if content == "" && req.ImageFileID == nil {
		return nil, invalidField("content", "消息内容或图片不能同时为空")
	}
	if utf8.RuneCountInString(content) > 8000 {
		return nil, invalidField("content", "消息内容不能超过 8000 个字符")
	}
	messageID := strings.TrimSpace(req.MessageID)
	if _, err := uuid.Parse(messageID); err != nil {
		return nil, invalidField("message_id", "message_id 必须是 UUID")
	}

	session, err := s.repo.FindSession(ctx, userID, sessionID)
	if errors.Is(err, repository.ErrSessionNotFound) {
		return nil, apperr.ErrChatSessionNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if privacy.Bound(ctx) && (session.HistorySummaryUpdatedAt == nil || !session.HistorySummaryUpdatedAt.After(privacy.Since(ctx))) {
		session.HistorySummary = nil
		session.HistorySummaryUntilMessageID = nil
	}
	if session.ArchivedAt != nil {
		return nil, apperr.ErrChatSessionArchived
	}

	// Revalidate before replay too. Store only a digest on the user row.
	var resource *ai.ResourceFacts
	var marker *string
	if r := req.Resource; r != nil {
		if r.ID == 0 || r.ID > 9007199254740991 || req.EquipmentID != nil || req.ImageFileID != nil || s.resolve == nil {
			return nil, invalidField("resource", "引用参数不正确")
		}
		resource, err = s.resolve(ctx, userID, *r)
		if err != nil {
			return nil, apperr.ErrInternal.WithCause(err)
		}
		if resource == nil {
			return nil, invalidField("resource", "引用不可用或已更新，请重新加载原页面")
		}
		raw, _ := json.Marshal(r)
		value := fmt.Sprintf(`{"format":"chat.v1","reference":"%x"}`, sha256.Sum256(raw))
		marker = &value
	}
	advice := safety.Decision(content)
	if advice != "" {
		fingerprint := fmt.Sprintf(`{"format":"chat.v1","reference":"%x"}`, sha256.Sum256([]byte(messageID+content+deref(marker))))
		marker = &fingerprint
		content = "【已隐藏受限问题】"
	}
	existing, err := s.repo.FindMessageByMessageID(ctx, userID, messageID)
	if err == nil {
		if !sameResource(existing.StructuredResult, marker) || existing.UserID != userID || existing.SessionID != sessionID ||
			existing.Role != model.RoleUser || existing.Content != content || !sameOptionalID(existing.ImageFileID, req.ImageFileID) {
			return nil, apperr.ErrChatMessageConflict
		}
		reply, replyErr := s.repo.FindReply(ctx, userID, existing.ID)
		if errors.Is(replyErr, repository.ErrMessageNotFound) {
			return nil, apperr.ErrChatMessageInProgress
		}
		if replyErr != nil {
			return nil, apperr.ErrInternal.WithCause(replyErr)
		}
		if reply.Status == model.MessageStatusStreaming {
			return nil, apperr.ErrChatMessageInProgress
		}
		return &StreamInput{authorization: ctx,
			Session:          session,
			UserMessage:      existing,
			AssistantMessage: reply,
			RequestID:        requestID,
			Replay:           true,
		}, nil
	}
	if !errors.Is(err, repository.ErrMessageNotFound) {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if advice == "" && (safety.Disabled("chat") || req.ImageFileID != nil && safety.Disabled("vision")) {
		return nil, apperr.ErrAICapabilityNotAvailable
	}
	if req.ImageFileID != nil {
		if s.images == nil {
			return nil, apperr.ErrInternal.WithCause(fmt.Errorf("image checker is not configured"))
		}
		if err := s.images.RequireChatImage(ctx, userID, *req.ImageFileID); err != nil {
			return nil, err
		}
	}
	if req.EquipmentID != nil {
		if s.equipment == nil {
			return nil, apperr.ErrInternal.WithCause(fmt.Errorf("equipment checker is not configured"))
		}
		published, err := s.equipment.IsPublished(ctx, *req.EquipmentID)
		if err != nil {
			return nil, apperr.ErrInternal.WithCause(err)
		}
		if !published {
			return nil, apperr.ErrEquipmentNotFound
		}
	}

	release, err := s.limiter.Acquire(ctx, sessionID, userID)
	if errors.Is(err, chatlimiter.ErrSessionBusy) || errors.Is(err, chatlimiter.ErrUserBusy) {
		return nil, apperr.ErrChatGenerationLimit.WithRetryAfter(3 * time.Second)
	}
	if err != nil {
		return nil, apperr.ErrNotReady.WithCause(err)
	}
	ok := false
	defer func() {
		if !ok {
			release()
		}
	}()

	rows, err := s.repo.ListContextMessages(ctx, userID, sessionID, contextMessageLimit)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	now := s.now()
	userMessage := &model.Message{
		StructuredResult: marker,
		MessageID:        messageID,
		SessionID:        sessionID,
		UserID:           userID,
		Role:             model.RoleUser,
		Content:          content,
		ImageFileID:      req.ImageFileID,
		Status:           model.MessageStatusCompleted,
		RequestID:        &requestID,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	assistantMessage := &model.Message{
		MessageID: uuid.NewString(),
		SessionID: sessionID,
		UserID:    userID,
		Role:      model.RoleAssistant,
		Content:   "",
		Status:    model.MessageStatusStreaming,
		RequestID: &requestID,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.repo.CreateMessagePair(ctx, userMessage, assistantMessage); err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}

	var fallbackTitle *string
	if strings.TrimSpace(session.Title) == "" {
		title := truncateRunes(content, 20)
		if resource != nil {
			title = map[string]string{"journal": "手帐回顾", "pose": "姿态报告", "cycle": "调课差异", "equipment": "器械指导"}[resource.Kind] + " · " + resource.Date
		}
		if strings.TrimSpace(title) == "" {
			title = "图片消息"
		}
		fallbackTitle = &title
	}
	ok = true
	return &StreamInput{authorization: ctx,
		Session:          session,
		UserMessage:      userMessage,
		AssistantMessage: assistantMessage,
		Resource:         resource, advice: advice,
		History:        buildHistory(authorizedRows(ctx, rows), contextRoundLimit),
		HistorySummary: session.HistorySummary,
		FallbackTitle:  fallbackTitle,
		EquipmentID:    req.EquipmentID,
		ImageFileID:    req.ImageFileID,
		RequestID:      requestID,
		release:        release,
	}, nil
}

func (s *Service) RunStream(ctx context.Context, input *StreamInput, emit func(name string, data any) error) error {
	defer input.Close()
	if input.Replay {
		return s.replay(ctx, input, emit)
	}
	if s.ai == nil && input.advice == "" {
		appErr := apperr.ErrAIConfigMissing
		s.finalize(ctx, input, model.MessageStatusFailed, "", "", appErr.Key, appErr.Message, nil, nil, nil)
		_ = emitError(emit, appErr, appErr.Message, input.RequestID)
		return appErr
	}

	runCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	var (
		resultSeen   bool
		terminal     bool
		terminalErr  *apperr.Error
		writeErr     error
		content      strings.Builder
		finalContent string
		intent       string
		candidate    resultEvent
		pending      sourcesEvent
		chunks       []string
		size         int
		approved     string
	)

	emitSafe := func(name string, data any) error {
		if err := emit(name, data); err != nil {
			writeErr = err
			cancel()
			return err
		}
		return nil
	}

	callback := func(event ai.Event) error {
		if event.Name != "token" && event.Name != "delta" && privacy.Bound(ctx) && privacy.Check(ctx) != nil {
			return privacy.Changed
		}
		if terminal {
			return nil
		}
		size += len(event.Data)
		if size > safety.Limit || (intent == "" && event.Name != "meta" && event.Name != "error") {
			return apperr.ErrAIInvalidOutput
		}
		if resultSeen && event.Name != "done" && event.Name != "error" {
			return apperr.ErrAIInvalidOutput
		}
		switch event.Name {
		case "meta":
			if intent != "" {
				return apperr.ErrAIInvalidOutput
			}
			var payload metaEvent
			if err := json.Unmarshal(event.Data, &payload); err != nil {
				return apperr.ErrAIInvalidOutput.WithCause(err)
			}
			intent = strings.TrimSpace(payload.SelectedAgent)
			switch intent {
			case "", model.IntentGeneral, model.IntentNutrition, model.IntentTrainingPlan, model.IntentRiskCheck, model.IntentExerciseGuide:
			default:
				return apperr.ErrAIInvalidOutput
			}
			if intent == "" {
				intent = model.IntentGeneral
			}
			if err := s.repo.UpdateMessage(ctx, input.UserMessage.UserID, input.AssistantMessage.ID, map[string]any{
				"intent":     intent,
				"updated_at": s.now(),
			}); err != nil {
				s.log.Warn("persist intent failed", "request_id", input.RequestID, "error", err)
			}
			return emitSafe("meta", map[string]any{
				"message_id":     input.AssistantMessage.MessageID,
				"session_id":     input.Session.ID,
				"selected_agent": intent,
				"request_id":     input.RequestID,
			})
		case "progress":
			return apperr.ErrAIInvalidOutput
		case "delta":
			var payload deltaEvent
			if err := json.Unmarshal(event.Data, &payload); err != nil {
				return apperr.ErrAIInvalidOutput.WithCause(err)
			}
			if payload.Content == "" {
				return nil
			}
			content.WriteString(payload.Content)
			if len(chunks) >= 4096 {
				return apperr.ErrAIInvalidOutput
			}
			chunks = append(chunks, payload.Content)
			return nil
		case "sources":
			var payload sourcesEvent
			if err := json.Unmarshal(event.Data, &payload); err != nil {
				return apperr.ErrAIInvalidOutput.WithCause(err)
			}
			if pending.Items != nil || !safety.Approved(event.Data) {
				return apperr.ErrAIInvalidOutput
			}
			pending = payload
			return nil
		case "result":
			if intent == "" {
				return apperr.ErrAIInvalidOutput
			}
			resultSeen = true
			payload := &candidate
			if err := json.Unmarshal(event.Data, payload); err != nil {
				return apperr.ErrAIInvalidOutput
			}
			if payload.Origin == "rule" && len(payload.Structured) > 0 && string(payload.Structured) != "null" {
				return apperr.ErrAIInvalidOutput
			}
			if payload.Intent != intent || payload.ReviewVersion != safety.Version || !safety.Approved(event.Data) {
				return apperr.ErrAIInvalidOutput
			}
			switch payload.Origin {
			case "ai_generated", "ai_estimate", "rule":
			default:
				return apperr.ErrAIInvalidOutput
			}
			finalContent = payload.Content
			if finalContent == "" {
				return apperr.ErrAIInvalidOutput
			}
			if intent != "" && payload.Intent != "" && intent != payload.Intent {
				return apperr.ErrAIInvalidOutput
			}
			if strings.TrimSpace(payload.Intent) != "" {
				intent = payload.Intent
			}
			structured := payload.Structured
			if strings.TrimSpace(string(structured)) == "null" {
				structured = nil
			}
			if len(structured) > 0 && !json.Valid(structured) {
				return apperr.ErrAIInvalidOutput.WithCause(fmt.Errorf("invalid structured result"))
			}
			isProfessional := intent == model.IntentTrainingPlan ||
				intent == model.IntentExerciseGuide ||
				intent == model.IntentRiskCheck
			payload.PlanID = nil
			if input.Resource != nil && !validResourceResult(input.Resource, payload.Evidence, intent, len(structured) > 0) {
				return apperr.ErrAIInvalidOutput
			}
			if !validEvidence(payload.Evidence, intent, len(structured) > 0, payload.NeedsClarification) || (payload.NeedsClarification && len(structured) > 0) {
				return apperr.ErrAIInvalidOutput
			}
			if intent == model.IntentRiskCheck && !payload.NeedsClarification && len(structured) == 0 && payload.Origin != "rule" {
				return apperr.ErrAIInvalidOutput
			}
			if isProfessional && len(structured) == 0 && !payload.NeedsClarification && payload.Evidence == nil && !(intent == model.IntentRiskCheck && payload.Origin == "rule") {
				return apperr.ErrAIInvalidOutput.WithCause(fmt.Errorf("structured result is required"))
			}
			if strings.TrimSpace(finalContent) == "" || (len(chunks) > 0 && content.String() != finalContent) {
				return apperr.ErrAIInvalidOutput
			}
			candidate.Structured = structured
			return nil
		case "done":
			var payload doneEvent
			if !resultSeen || json.Unmarshal(event.Data, &payload) != nil || payload.FinishReason != "completed" {
				return apperr.ErrAIInvalidOutput
			}
			if err := runCtx.Err(); err != nil {
				return err
			}
			if candidate.Origin != "rule" {
				if safety.Disabled(intent) {
					return apperr.ErrAICapabilityNotAvailable
				}
				restricted, err := s.repo.Restricted(ctx, input.UserMessage.UserID)
				if err != nil {
					return apperr.ErrNotReady
				}
				if restricted && !safeWithRestrictions(candidate) {
					return apperr.ErrAIInvalidOutput
				}
			}
			structured := candidate.Structured
			updates := map[string]any{
				"content":           finalContent,
				"intent":            intent,
				"structured_result": nil,
				"plan_id":           nil,
				"updated_at":        s.now(),
			}
			raw, err := json.Marshal(storedResult{Format: "chat.v1", Origin: candidate.Origin, ReviewVersion: candidate.ReviewVersion, Structured: structured, Evidence: candidate.Evidence, Clarify: candidate.NeedsClarification, Question: candidate.ClarificationQuestion})
			if err != nil {
				return apperr.ErrAIInvalidOutput
			}
			updates["structured_result"] = string(raw)
			if intent == model.IntentTrainingPlan && len(structured) > 0 {
				if s.plans == nil {
					return apperr.ErrInternal.WithCause(fmt.Errorf("plan saver is not configured"))
				}
				planID, err := s.plans.CreateFromStructured(
					ctx,
					input.UserMessage.UserID,
					input.AssistantMessage.MessageID,
					structured,
				)
				if err != nil {
					terminal = true
					terminalErr = apperr.ErrInternal
					var typed *apperr.Error
					if errors.As(err, &typed) {
						terminalErr = typed
					}
					s.finalize(
						ctx, input, model.MessageStatusFailed, "", intent,
						terminalErr.Key, terminalErr.Message, nil, nil, nil,
					)
					return emitError(emitSafe, terminalErr, terminalErr.Message, input.RequestID)
				}
				candidate.PlanID = &planID
				updates["plan_id"] = planID
			}
			if err := s.repo.UpdateMessage(ctx, input.UserMessage.UserID, input.AssistantMessage.ID, updates); err != nil {
				return apperr.ErrInternal.WithCause(err)
			}
			approved = finalContent
			input.origin = candidate.Origin
			if len(pending.Items) > 0 {
				s.persistSources(ctx, input, pending.Items)
				if err := emitSafe("sources", pending); err != nil {
					return err
				}
			}
			for _, chunk := range chunks {
				if err := emitSafe("delta", deltaEvent{Content: chunk}); err != nil {
					return err
				}
			}
			if err := emitSafe("result", candidate); err != nil {
				return err
			}
			status := model.MessageStatusCompleted

			s.finalize(ctx, input, status, finalContent, intent, "", "", payload.InputTokens, payload.OutputTokens, payload.DurationMS)
			if status == model.MessageStatusCompleted && input.advice == "" && candidate.Origin != "rule" {
				s.maybeGenerateTitle(input)
				s.maybeSummarize(input)
			}
			s.log.Info(
				"ai_model_usage", "purpose", "review", "review_version", safety.Version, "action", "release",
				"request_id", input.RequestID,
				"message_id", input.AssistantMessage.MessageID,
				"intent", intent,
				"tokens_in", intValue(payload.InputTokens),
				"tokens_out", intValue(payload.OutputTokens),
				"duration_ms", intValue(payload.DurationMS),
			)
			terminal = true
			return emitSafe("done", map[string]any{
				"message_id":    input.AssistantMessage.MessageID,
				"finish_reason": status,
				"input_tokens":  payload.InputTokens,
				"output_tokens": payload.OutputTokens,
				"duration_ms":   payload.DurationMS,
			})
		case "error":
			var payload errorEvent
			if err := json.Unmarshal(event.Data, &payload); err != nil {
				return apperr.ErrAIInvalidOutput.WithCause(err)
			}
			appErr := appErrFromEvent(payload)
			message := appErr.Message
			terminal = true
			terminalErr = appErr
			s.finalize(ctx, input, model.MessageStatusFailed, approved, intent, appErr.Key, message, nil, nil, nil)
			return emitError(emitSafe, appErr, message, input.RequestID)
		default:
			return apperr.ErrAIInvalidOutput.WithCause(fmt.Errorf("unsupported event %q", event.Name))
		}
	}

	var err error
	if input.advice != "" {
		for _, e := range []struct {
			name string
			data any
		}{
			{"meta", metaEvent{SelectedAgent: model.IntentRiskCheck}},
			{"result", resultEvent{Origin: "rule", ReviewVersion: safety.Version, Content: input.advice, Intent: model.IntentRiskCheck}},
			{"done", doneEvent{FinishReason: "completed"}},
		} {
			raw, _ := json.Marshal(e.data)
			if err = callback(ai.Event{Name: e.name, Data: raw}); err != nil {
				break
			}
		}
	} else {
		err = s.ai.StreamChat(runCtx, ai.StreamRequest{
			Resource:           input.Resource,
			RequestID:          input.RequestID,
			UserID:             input.UserMessage.UserID,
			SessionID:          input.Session.ID,
			ThreadID:           input.Session.ThreadID,
			UserMessageID:      input.UserMessage.MessageID,
			AssistantMessageID: input.AssistantMessage.MessageID,
			Question:           input.UserMessage.Content,
			EquipmentID:        input.EquipmentID,
			ImageFileID:        input.ImageFileID,
			HistorySummary:     input.HistorySummary,
			History:            input.History,
		}, callback)
	}

	if errors.Is(err, context.DeadlineExceeded) {
		err = apperr.ErrAIUpstreamTimeout.WithCause(err)
	}
	if writeErr != nil {
		if !terminal {
			s.finalize(ctx, input, model.MessageStatusCancelled, approved, intent, "", "", nil, nil, nil)
		}
		return writeErr
	}
	if err != nil {
		if errors.Is(err, context.Canceled) {
			if !terminal {
				s.finalize(ctx, input, model.MessageStatusCancelled, approved, intent, "", "", nil, nil, nil)
			}
			return err
		}
		var appErr *apperr.Error
		if !errors.As(err, &appErr) {
			appErr = apperr.ErrAIUpstreamError.WithCause(err)
		}
		if !terminal {
			terminal = true
			terminalErr = appErr
			s.finalize(ctx, input, model.MessageStatusFailed, approved, intent, appErr.Key, appErr.Message, nil, nil, nil)
			_ = emitError(emit, appErr, appErr.Message, input.RequestID)
		}
		return appErr
	}
	if !terminal {
		appErr := apperr.ErrAIInvalidOutput
		s.finalize(ctx, input, model.MessageStatusFailed, approved, intent, appErr.Key, appErr.Message, nil, nil, nil)
		_ = emitError(emit, appErr, appErr.Message, input.RequestID)
		return appErr
	}
	if terminalErr == nil {
		return nil
	}
	return terminalErr
}

func safeWithRestrictions(candidate resultEvent) bool {
	if candidate.Intent == model.IntentNutrition {
		return true
	}
	var risk struct {
		Level        string
		SeeDoctor    bool `json:"see_doctor"`
		Alternatives []any
	}
	return candidate.Intent == model.IntentRiskCheck && json.Unmarshal(candidate.Structured, &risk) == nil && (risk.Level == "high" || risk.Level == "contraindicated") && risk.SeeDoctor && len(risk.Alternatives) == 0
}

func (s *Service) replay(ctx context.Context, input *StreamInput, emit func(name string, data any) error) error {
	intent := model.IntentGeneral
	if input.AssistantMessage.Intent != nil && strings.TrimSpace(*input.AssistantMessage.Intent) != "" {
		intent = *input.AssistantMessage.Intent
	}
	if err := emit("meta", map[string]any{
		"message_id":     input.AssistantMessage.MessageID,
		"session_id":     input.Session.ID,
		"selected_agent": intent,
		"request_id":     input.RequestID,
	}); err != nil {
		return err
	}

	status := input.AssistantMessage.Status
	if status == model.MessageStatusFailed {
		appErr := appErrForKey(deref(input.AssistantMessage.ErrorKey))
		message := appErr.Message
		return emitError(emit, appErr, message, input.RequestID)
	}
	finishReason := status
	if status == model.MessageStatusCompleted {
		finishReason = model.MessageStatusCompleted
	}
	var structured json.RawMessage
	if input.AssistantMessage.StructuredResult != nil &&
		strings.TrimSpace(*input.AssistantMessage.StructuredResult) != "" {
		structured = json.RawMessage(*input.AssistantMessage.StructuredResult)
	}
	saved := unpack(structured)
	sources, err := s.repo.ListSourcesByMessageIDs(ctx, []uint64{input.AssistantMessage.ID})
	views := toSourceViews(sources[input.AssistantMessage.ID])
	if err != nil || !canDisplay(*input.AssistantMessage, views) {
		return emitError(emit, apperr.ErrAIInvalidOutput, apperr.ErrAIInvalidOutput.Message, input.RequestID)
	}
	if len(views) > 0 {
		if err := emit("sources", map[string]any{"items": views}); err != nil {
			return err
		}
	}
	if err := emit("result", map[string]any{
		"origin": saved.Origin, "review_version": saved.ReviewVersion, "evidence": saved.Evidence,
		"content":                input.AssistantMessage.Content,
		"intent":                 intent,
		"needs_clarification":    saved.Clarify,
		"clarification_question": saved.Question,
		"structured":             saved.Structured,
		"plan_id":                input.AssistantMessage.PlanID,
	}); err != nil {
		return err
	}
	return emit("done", map[string]any{
		"message_id":    input.AssistantMessage.MessageID,
		"finish_reason": finishReason,
		"input_tokens":  input.AssistantMessage.InputTokens,
		"output_tokens": input.AssistantMessage.OutputTokens,
		"duration_ms":   input.AssistantMessage.DurationMS,
	})
}

func (s *Service) finalize(
	ctx context.Context,
	input *StreamInput,
	status, content, intent, errorKey, errorMessage string,
	inputTokens, outputTokens, durationMS *int,
) {
	if privacy.Bound(ctx) && privacy.Check(context.WithoutCancel(ctx)) != nil {
		content = ""
		status = "failed"
		errorKey = "PRIVACY_CHANGED"
		errorMessage = privacy.Changed.Message
		input.FallbackTitle = nil
	}
	if status != model.MessageStatusCompleted {
		s.log.Warn("chat_stream_end", "purpose", "review", "review_version", safety.Version, "action", "withhold",
			"request_id", input.RequestID, "message_id", input.AssistantMessage.MessageID,
			"status", status, "error_key", errorKey)
	}
	now := s.now()
	updates := map[string]any{
		"status":        status,
		"content":       content,
		"updated_at":    now,
		"completed_at":  now,
		"error_key":     nil,
		"error_message": nil,
		"input_tokens":  inputTokens,
		"output_tokens": outputTokens,
		"duration_ms":   durationMS,
	}
	if intent != "" {
		updates["intent"] = intent
	}
	if errorKey != "" {
		updates["error_key"] = errorKey
	}
	if errorMessage != "" {
		updates["error_message"] = errorMessage
	}

	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.repo.UpdateMessage(cleanupCtx, input.UserMessage.UserID, input.AssistantMessage.ID, updates); err != nil {
		s.log.Error("finalize assistant message failed", "request_id", input.RequestID, "error", err)
	}

	if errorKey == "PRIVACY_CHANGED" {
		return
	}
	prefix := map[string]string{"ai_generated": "【AI 生成】", "ai_estimate": "【AI 估算】", "rule": "【规则提示】"}[input.origin]
	preview := truncateRunes(prefix+content, 200)
	if preview == "" {
		preview = truncateRunes(input.UserMessage.Content, 200)
	}
	if err := s.repo.UpdateSessionAfterTurn(
		cleanupCtx,
		input.UserMessage.UserID,
		input.Session.ID,
		preview,
		input.FallbackTitle,
		now,
	); err != nil {
		s.log.Error("finalize session preview failed", "request_id", input.RequestID, "error", err)
	}
}

func (s *Service) maybeGenerateTitle(input *StreamInput) {
	if safety.Disabled("title") || input.Resource != nil || s.ai == nil || input.FallbackTitle == nil {
		return
	}
	s.tracker.Go(func(base context.Context) {
		if input.authorization != nil {
			base = privacy.Copy(base, input.authorization)
		}
		if privacy.Bound(base) && privacy.Check(base) != nil {
			return
		}
		ctx, cancel := context.WithTimeout(base, 3*time.Second)
		defer cancel()
		title, err := s.ai.GenerateTitle(ctx, ai.TitleRequest{
			RequestID: input.RequestID,
			UserID:    input.UserMessage.UserID,
			SessionID: input.Session.ID,
			Question:  input.UserMessage.Content,
		})
		if err != nil {
			s.log.Warn("generate chat title failed", "request_id", input.RequestID, "error", err)
			return
		}
		if strings.TrimSpace(title) == "" || safety.Decision(title) != "" {
			return
		}
		title = truncateRunes("【AI 生成】"+title, 100)
		current, err := s.repo.FindSession(ctx, input.UserMessage.UserID, input.Session.ID)
		if privacy.Bound(ctx) && privacy.Check(ctx) != nil {
			return
		}
		if err != nil || strings.TrimSpace(current.Title) != strings.TrimSpace(*input.FallbackTitle) {
			return
		}
		if err := s.repo.UpdateSession(ctx, input.UserMessage.UserID, input.Session.ID, map[string]any{
			"title":      title,
			"updated_at": s.now(),
		}); err != nil {
			s.log.Warn("persist chat title failed", "request_id", input.RequestID, "error", err)
		}
	})
}

func (s *Service) maybeSummarize(input *StreamInput) {
	if safety.Disabled("summary") || s.ai == nil {
		return
	}
	s.tracker.Go(func(base context.Context) {
		if input.authorization != nil {
			base = privacy.Copy(base, input.authorization)
		}
		if privacy.Bound(base) && privacy.Check(base) != nil {
			return
		}
		ctx, cancel := context.WithTimeout(base, 10*time.Second)
		defer cancel()
		rows, err := s.repo.ListContextMessages(ctx, input.UserMessage.UserID, input.Session.ID, 200)
		if err != nil {
			s.log.Warn("load summary candidates failed", "request_id", input.RequestID, "error", err)
			return
		}
		rows = authorizedRows(ctx, rows)
		history := buildHistory(rows, contextRoundLimit)
		olderCount := len(rows) - len(history)
		if olderCount <= 0 {
			return
		}
		selected := make([]model.Message, 0, olderCount)
		for _, message := range rows[:olderCount] {
			if input.Session.HistorySummaryUntilMessageID != nil &&
				message.ID <= *input.Session.HistorySummaryUntilMessageID {
				continue
			}
			selected = append(selected, message)
		}
		if len(selected) == 0 {
			return
		}
		messages := make([]ai.HistoryMessage, 0, len(selected))
		for i := range selected {
			createdAt := selected[i].CreatedAt
			messages = append(messages, ai.HistoryMessage{
				MessageID: selected[i].MessageID,
				Role:      selected[i].Role,
				Content:   selected[i].Content,
				CreatedAt: &createdAt,
			})
		}
		summary, err := s.ai.Summarize(ctx, ai.SummaryRequest{
			RequestID:       input.RequestID,
			UserID:          input.UserMessage.UserID,
			SessionID:       input.Session.ID,
			PreviousSummary: input.Session.HistorySummary,
			Messages:        messages,
		})
		if err != nil {
			s.log.Warn("summarize chat history failed", "request_id", input.RequestID, "error", err)
			return
		}
		if safety.Decision(summary) != "" {
			return
		}
		summary = truncateRunes(summary, 300)
		if summary == "" {
			return
		}
		if privacy.Bound(ctx) && privacy.Check(ctx) != nil {
			return
		}
		if err := s.repo.UpdateSessionSummary(
			ctx,
			input.UserMessage.UserID,
			input.Session.ID,
			summary,
			selected[len(selected)-1].ID,
			s.now(),
		); err != nil {
			s.log.Warn("persist chat summary failed", "request_id", input.RequestID, "error", err)
		}
	})
}

func (s *Service) persistSources(ctx context.Context, input *StreamInput, items []sourceItem) {
	sources := make([]model.Source, 0, len(items))
	for _, item := range items {
		sources = append(sources, model.Source{
			SourceType:  item.SourceType,
			SourceID:    item.SourceID,
			DocID:       item.DocID,
			SectionPath: item.SectionPath,
			Title:       item.Title,
			Snippet:     item.Snippet,
			URL:         item.URL,
			Score:       item.Score,
			CreatedAt:   s.now(),
		})
	}
	if err := s.repo.ReplaceSources(ctx, input.AssistantMessage.ID, sources); err != nil {
		s.log.Warn("persist sources failed", "request_id", input.RequestID, "error", err)
	}
}

func buildHistory(rows []model.Message, maxRounds int) []ai.HistoryMessage {
	start := 0
	users := 0
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].Role != model.RoleUser {
			continue
		}
		users++
		if users == maxRounds {
			start = i
			break
		}
	}
	if users < maxRounds {
		start = 0
	}
	history := make([]ai.HistoryMessage, 0, len(rows)-start)
	for i := start; i < len(rows); i++ {
		createdAt := rows[i].CreatedAt
		history = append(history, ai.HistoryMessage{
			MessageID: rows[i].MessageID,
			Role:      rows[i].Role,
			Content:   rows[i].Content,
			CreatedAt: &createdAt,
		})
	}
	return history
}

func emitError(emit func(name string, data any) error, appErr *apperr.Error, message, requestID string) error {
	if message == "" {
		message = appErr.Message
	}
	return emit("error", map[string]any{
		"code":       appErr.Code,
		"error_key":  appErr.Key,
		"message":    message,
		"request_id": requestID,
	})
}

func appErrFromEvent(payload errorEvent) *apperr.Error {
	switch payload.Code {
	case apperr.ErrAICapabilityNotAvailable.Code:
		return apperr.ErrAICapabilityNotAvailable
	case apperr.ErrAIUpstreamTimeout.Code:
		return apperr.ErrAIUpstreamTimeout
	case apperr.ErrAIInvalidOutput.Code:
		return apperr.ErrAIInvalidOutput
	case apperr.ErrAIConfigMissing.Code:
		return apperr.ErrAIConfigMissing
	case apperr.ErrAIRoutingFailed.Code:
		return apperr.ErrAIRoutingFailed
	case apperr.ErrAIEmbeddingFailed.Code:
		return apperr.ErrAIEmbeddingFailed
	case apperr.ErrAIRetrievalFailed.Code:
		return apperr.ErrAIRetrievalFailed
	default:
		return apperr.ErrAIUpstreamError
	}
}

func appErrForKey(key string) *apperr.Error {
	switch key {
	case apperr.ErrAICapabilityNotAvailable.Key:
		return apperr.ErrAICapabilityNotAvailable
	case apperr.ErrAIUpstreamTimeout.Key:
		return apperr.ErrAIUpstreamTimeout
	case apperr.ErrAIInvalidOutput.Key:
		return apperr.ErrAIInvalidOutput
	case apperr.ErrAIConfigMissing.Key:
		return apperr.ErrAIConfigMissing
	case apperr.ErrAIRoutingFailed.Key:
		return apperr.ErrAIRoutingFailed
	case apperr.ErrAIEmbeddingFailed.Key:
		return apperr.ErrAIEmbeddingFailed
	case apperr.ErrAIRetrievalFailed.Key:
		return apperr.ErrAIRetrievalFailed
	default:
		return apperr.ErrAIUpstreamError
	}
}

func truncateRunes(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func intValue(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func sameOptionalID(a, b *uint64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func sameResource(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	var x, y struct {
		Reference string `json:"reference"`
	}
	return json.Unmarshal([]byte(*a), &x) == nil && json.Unmarshal([]byte(*b), &y) == nil && x.Reference != "" && x.Reference == y.Reference
}

func authorizedRows(ctx context.Context, rows []model.Message) []model.Message {
	if !privacy.Bound(ctx) {
		return rows
	}
	out := make([]model.Message, 0, len(rows))
	for _, m := range rows {
		if m.CreatedAt.After(privacy.Since(ctx)) {
			out = append(out, m)
		}
	}
	return out
}
