package service

import (
	"context"
	"encoding/json"
	"lefit/backend/internal/privacy"
	"lefit/backend/internal/safety"
	"time"

	"github.com/google/uuid"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/pose/model"
)

var actionLabels = map[string]string{
	model.ActionSquat:  "深蹲",
	model.ActionPushup: "俯卧撑",
	model.ActionPlank:  "平板支撑",
}

func (s *Service) generateComment(
	ctx context.Context,
	userID uint64,
	report *model.Report,
) {
	if privacy.Bound(ctx) && !privacy.Allowed(ctx, "ai", "health") {
		return
	}
	if safety.Disabled("pose") || s.ai == nil || s.profiles == nil {
		return
	}
	if report.DataStatus != model.DataStatusComplete {
		return
	}
	if report.AIComment != nil && *report.AIComment != "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var stats reportAction
	if err := json.Unmarshal([]byte(report.StatsJSON), &stats); err != nil {
		s.log.Warn("pose report stats unreadable", "report_id", report.ID, "error", err)
		return
	}
	profile, err := s.profiles.AIContext(ctx, userID)
	if err != nil {
		s.log.Warn("pose profile snapshot failed", "user_id", userID, "error", apperr.LogValue(err))
		return
	}
	if profile == nil || profile.InjuryStatus == "has_conditions" {
		return
	}
	profileJSON, err := json.Marshal(map[string]string{"injury_status": profile.InjuryStatus})
	if err != nil {
		s.log.Warn("pose profile snapshot encode failed", "user_id", userID, "error", err)
		return
	}
	query := actionLabels[stats.ActionType] + " 动作要点 常见错误"
	search, err := s.ai.SearchKnowledge(ctx, ai.KnowledgeSearchRequest{
		RequestID: uuid.NewString(),
		Query:     query,
		TopK:      5,
	})
	if err != nil {
		s.log.Warn("pose action points search failed", "report_id", report.ID, "error", apperr.LogValue(err))
		return
	}
	points := make([]ai.PoseActionPoint, 0, len(search.Items))
	for _, item := range search.Items {
		points = append(points, ai.PoseActionPoint{
			Title:       item.Title,
			SectionPath: item.SectionPath,
			Text:        truncateRunes(item.Text, 1200),
		})
	}
	result, err := s.ai.GeneratePoseComment(ctx, ai.PoseCommentRequest{
		RequestID:    uuid.NewString(),
		UserID:       userID,
		ActionType:   stats.ActionType,
		ViewAngle:    stats.ViewAngle,
		RuleVersion:  stats.RuleVersion,
		Stats:        json.RawMessage(report.StatsJSON),
		Profile:      profileJSON,
		ActionPoints: points,
	})
	if err != nil {
		s.log.Warn("pose comment generation failed", "report_id", report.ID, "error", apperr.LogValue(err))
		return
	}
	raw, err := json.Marshal(result.Comment)
	if err != nil {
		s.log.Warn("pose comment encode failed", "report_id", report.ID, "error", err)
		return
	}
	if privacy.Bound(ctx) && privacy.Check(ctx) != nil {
		return
	}
	if !safety.Approved(raw) {
		return
	}
	comment := string(raw)
	modelName := result.Model
	if err := s.repo.SaveReportComment(ctx, report.ID, comment, modelName); err != nil {
		s.log.Warn("pose comment save failed", "report_id", report.ID, "error", err)
		return
	}
	report.AIComment = &comment
	report.ModelName = &modelName
}

type reportAction struct {
	ActionType  string `json:"action_type"`
	ViewAngle   string `json:"view_angle"`
	RuleVersion string `json:"rule_version"`
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}
