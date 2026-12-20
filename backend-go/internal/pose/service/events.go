package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/pagination"
	"lefit/backend/internal/pose/dto"
	"lefit/backend/internal/pose/model"
	"lefit/backend/internal/pose/repository"
)

func (s *Service) ReportEvents(
	ctx context.Context,
	userID, sessionID uint64,
	req dto.ReportEventsRequest,
) (*dto.ReportEventsResponse, error) {
	session, err := s.repo.GetSession(ctx, userID, sessionID)
	if errors.Is(err, repository.ErrSessionNotFound) {
		return nil, apperr.ErrPoseSessionNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if session.Status != model.SessionStatusActive {
		return nil, apperr.ErrPoseSessionNotActive
	}
	configModel, err := s.repo.GetRuleConfigByVersion(ctx, session.ActionType, session.RuleVersion)
	if errors.Is(err, repository.ErrRuleConfigNotFound) {
		return nil, apperr.ErrPoseRuleConfigNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	config, err := parseRuleConfig(configModel.ConfigJSON)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if err := validateEventPayload(session.ActionType, session.ViewAngle, config, req); err != nil {
		return nil, err
	}

	payload, err := json.Marshal(req)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	digest := sha256.Sum256(payload)
	reps := make([]model.RepEvent, 0, len(req.Reps))
	for _, rep := range req.Reps {
		codes, err := json.Marshal(rep.IssueCodes)
		if err != nil {
			return nil, apperr.ErrInternal.WithCause(err)
		}
		reps = append(reps, model.RepEvent{
			SetIndex:   req.SetIndex,
			RepIndex:   rep.RepIndex,
			MinAngle:   rep.MinAngle,
			DurationMS: rep.DurationMS,
			HitHigh:    rep.HitHigh,
			IssueCodes: string(codes),
		})
	}
	issues := make([]model.IssueEvent, 0, len(req.Issues))
	for _, issue := range req.Issues {
		issues = append(issues, model.IssueEvent{
			Code:           issue.Code,
			Severity:       issue.Severity,
			StartedAtMS:    issue.StartedAtMS,
			DurationFrames: issue.DurationFrames,
			SetIndex:       req.SetIndex,
			RepIndex:       issue.RepIndex,
		})
	}
	batch := model.EventBatch{
		Seq:             req.Seq,
		SetIndex:        req.SetIndex,
		PayloadSHA256:   hex.EncodeToString(digest[:]),
		ValidDurationMS: req.ValidDurationMS,
		RepCount:        len(req.Reps),
		IssueCount:      len(req.Issues),
		AbandonedCount:  req.Abandoned,
	}
	lastSeq, duplicate, err := s.repo.AppendEvents(
		ctx,
		userID,
		sessionID,
		s.now(),
		batch,
		reps,
		issues,
	)
	if errors.Is(err, repository.ErrSessionNotFound) {
		return nil, apperr.ErrPoseSessionNotFound
	}
	if errors.Is(err, repository.ErrSessionNotActive) ||
		errors.Is(err, repository.ErrSessionExpired) {
		return nil, apperr.ErrPoseSessionNotActive
	}
	if errors.Is(err, repository.ErrEventSeqConflict) {
		return nil, apperr.ErrPoseEventSeqConflict
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return &dto.ReportEventsResponse{
		Accepted:  true,
		Duplicate: duplicate,
		Seq:       req.Seq,
		LastSeq:   lastSeq,
	}, nil
}

func (s *Service) Finish(
	ctx context.Context,
	userID, sessionID uint64,
) (*dto.ReportView, error) {
	return s.FinishWithStatus(ctx, userID, sessionID, false)
}
func (s *Service) FinishWithStatus(ctx context.Context, userID, sessionID uint64, incomplete bool) (*dto.ReportView, error) {
	session, err := s.repo.GetSession(ctx, userID, sessionID)
	if errors.Is(err, repository.ErrSessionNotFound) {
		return nil, apperr.ErrPoseSessionNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	configModel, err := s.repo.GetRuleConfigByVersion(ctx, session.ActionType, session.RuleVersion)
	if errors.Is(err, repository.ErrRuleConfigNotFound) {
		return nil, apperr.ErrPoseRuleConfigNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	config, err := parseRuleConfig(configModel.ConfigJSON)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	report, err := s.repo.FinalizeSession(
		ctx,
		userID,
		sessionID,
		s.now(),
		maxSessionDuration,
		func(input repository.FinishInput) (repository.FinishOutput, error) {
			if incomplete {
				input.Session.DataStatus = model.DataStatusDegraded
			}
			return buildFinish(input, config)
		},
	)
	if errors.Is(err, repository.ErrSessionNotFound) {
		return nil, apperr.ErrPoseSessionNotFound
	}
	if errors.Is(err, repository.ErrSessionNotActive) {
		return nil, apperr.ErrPoseSessionNotActive
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if session.Status == model.SessionStatusActive && s.invalidate != nil {
		s.invalidate(context.WithoutCancel(ctx), userID)
	}
	if session.Status == model.SessionStatusActive && report.DataStatus == model.DataStatusComplete {
		s.generateComment(ctx, userID, report)
	}
	return s.GetReport(ctx, userID, report.ID)
}

func (s *Service) ListSessions(
	ctx context.Context,
	userID uint64,
	actionType string,
	page, size int,
) (*pagination.Page[dto.SessionSummary], error) {
	if actionType != "" && !validAction(actionType) {
		return nil, invalidField("action_type", "动作类型不合法")
	}
	page, size = pagination.Normalize(page, size)
	sessions, total, err := s.repo.ListSessions(
		ctx,
		userID,
		actionType,
		(page-1)*size,
		size,
	)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	items := make([]dto.SessionSummary, 0, len(sessions))
	for _, session := range sessions {
		items = append(items, dto.SessionSummary{
			ID:              session.ID,
			ActionType:      session.ActionType,
			ViewAngle:       session.ViewAngle,
			RuleVersion:     session.RuleVersion,
			StartedAt:       session.StartedAt,
			EndedAt:         session.EndedAt,
			Status:          session.Status,
			TotalReps:       session.TotalReps,
			ValidDurationMS: session.ValidDurationMS,
			QualityScore:    session.QualityScore,
			DataStatus:      session.DataStatus,
		})
	}
	return &pagination.Page[dto.SessionSummary]{
		Page:  page,
		Size:  size,
		Total: total,
		Items: items,
	}, nil
}

func (s *Service) ListReports(
	ctx context.Context,
	userID uint64,
	actionType string,
	page, size int,
) (*pagination.Page[dto.ReportSummary], error) {
	if actionType != "" && !validAction(actionType) {
		return nil, invalidField("action_type", "动作类型不合法")
	}
	page, size = pagination.Normalize(page, size)
	rows, total, err := s.repo.ListReports(
		ctx,
		userID,
		actionType,
		(page-1)*size,
		size,
	)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	items := make([]dto.ReportSummary, 0, len(rows))
	for _, row := range rows {
		items = append(items, dto.ReportSummary{
			ID:           row.ReportID,
			SessionID:    row.SessionID,
			ActionType:   row.ActionType,
			ViewAngle:    row.ViewAngle,
			RuleVersion:  row.RuleVersion,
			StartedAt:    row.StartedAt,
			EndedAt:      row.EndedAt,
			QualityScore: row.QualityScore,
			DataStatus:   row.DataStatus,
			CreatedAt:    row.CreatedAt,
		})
	}
	return &pagination.Page[dto.ReportSummary]{
		Page:  page,
		Size:  size,
		Total: total,
		Items: items,
	}, nil
}

func (s *Service) GetReport(
	ctx context.Context,
	userID, reportID uint64,
) (*dto.ReportView, error) {
	row, err := s.repo.GetReport(ctx, userID, reportID)
	if errors.Is(err, repository.ErrReportNotFound) {
		return nil, apperr.ErrPoseReportNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	view, err := reportViewFromModel(&model.Report{
		ID: row.ReportID, SessionID: row.SessionID, StatsJSON: row.StatsJSON,
		CreatedAt: row.CreatedAt, DataStatus: row.DataStatus, AIComment: row.AIComment, ModelName: row.ModelName,
	})
	if err != nil {
		return nil, err
	}
	view.WorkoutID, view.MoveID, view.Trend = row.WorkoutID, row.MoveID, row.Trend
	// Rebuild old as well as new reports from their original events.
	counts := map[int]int{}
	view.ValidReps = 0
	for _, r := range row.Reps {
		if !r.HitHigh {
			counts[r.SetIndex]++
			view.ValidReps++
		}
		var codes []string
		if err := json.Unmarshal([]byte(r.IssueCodes), &codes); err != nil {
			return nil, apperr.ErrInternal.WithCause(err)
		}
		view.RepEvents = append(view.RepEvents, dto.TimelineRep{SetIndex: r.SetIndex, RepEventInput: dto.RepEventInput{RepIndex: r.RepIndex, MinAngle: r.MinAngle, DurationMS: r.DurationMS, HitHigh: r.HitHigh, IssueCodes: codes}})
	}
	for i, set := range view.Sets {
		view.Sets[i].ValidReps = counts[set.SetIndex]
	}
	for _, e := range row.Issues {
		view.IssueEvents = append(view.IssueEvents, dto.TimelineIssue{SetIndex: e.SetIndex, IssueEventInput: dto.IssueEventInput{Code: e.Code, Severity: e.Severity, StartedAtMS: e.StartedAtMS, DurationFrames: e.DurationFrames, RepIndex: e.RepIndex}})
	}
	return view, nil
}

func reportViewFromModel(report *model.Report) (*dto.ReportView, error) {
	var stats dto.ReportStats
	if err := json.Unmarshal([]byte(report.StatsJSON), &stats); err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	stats.DataStatus = report.DataStatus
	if report.DataStatus == model.DataStatusDegraded {
		if stats.GapReason == "" {
			stats.GapReason = "会话过期或历史事件缺失"
		}
		stats.QualityScore = nil
		stats.ScoreBreakdown = nil
	}
	view := &dto.ReportView{
		ID:          report.ID,
		SessionID:   report.SessionID,
		CreatedAt:   report.CreatedAt,
		ReportStats: stats,
		ModelName:   report.ModelName,
	}
	if report.DataStatus == model.DataStatusComplete && report.AIComment != nil && *report.AIComment != "" {
		var comment dto.PoseComment
		if err := json.Unmarshal([]byte(*report.AIComment), &comment); err != nil {
			return nil, apperr.ErrInternal.WithCause(err)
		}
		view.AIComment = &comment
	}
	return view, nil
}

func validateEventPayload(
	actionType, view string,
	config dto.RuleConfigPayload,
	req dto.ReportEventsRequest,
) error {
	if actionType == model.ActionPlank && len(req.Reps) > 0 {
		return apperr.ErrPoseEventInvalid.WithFields([]apperr.FieldError{
			{Field: "reps", Message: "平板支撑不记录次数事件"},
		})
	}
	seenReps := make(map[int]struct{}, len(req.Reps))
	for _, rep := range req.Reps {
		if _, exists := seenReps[rep.RepIndex]; exists {
			return apperr.ErrPoseEventInvalid.WithFields([]apperr.FieldError{
				{Field: "reps", Message: "同一批次内 rep_index 不能重复"},
			})
		}
		seenReps[rep.RepIndex] = struct{}{}
		for _, code := range rep.IssueCodes {
			if rule, ok := config.Rules[code]; !ok || slices.Contains(rule.UnsupportedViews, view) {
				return apperr.ErrPoseEventInvalid.WithFields([]apperr.FieldError{
					{Field: "reps.issue_codes", Message: fmt.Sprintf("未知规则 %s", code)},
				})
			}
		}
	}
	for _, issue := range req.Issues {
		rule, ok := config.Rules[issue.Code]
		if !ok || slices.Contains(rule.UnsupportedViews, view) {
			return apperr.ErrPoseEventInvalid.WithFields([]apperr.FieldError{
				{Field: "issues.code", Message: fmt.Sprintf("未知规则 %s", issue.Code)},
			})
		}
		if rule.Severity != issue.Severity {
			return apperr.ErrPoseEventInvalid.WithFields([]apperr.FieldError{
				{Field: "issues.severity", Message: "问题严重级别与规则配置不一致"},
			})
		}
	}
	return nil
}
