package service

import (
	"encoding/json"
	"lefit/backend/internal/ai"
	"lefit/backend/internal/chat/dto"
	"lefit/backend/internal/chat/model"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Versioned storage only. Clients and the plan service keep their old schemas.
type storedResult struct {
	Origin        string          `json:"origin,omitempty"`
	ReviewVersion string          `json:"review_version,omitempty"`
	Format        string          `json:"format"`
	Structured    json.RawMessage `json:"structured"`
	Evidence      *dto.Evidence   `json:"evidence"`
	Clarify       bool            `json:"needs_clarification"`
	Question      *string         `json:"clarification_question"`
}

func unpack(raw json.RawMessage) storedResult {
	var saved storedResult
	if json.Unmarshal(raw, &saved) == nil && saved.Format == "chat.v1" {
		return saved
	}
	return storedResult{Structured: raw}
}
func validEvidence(e *dto.Evidence, intent string, structured, clarify bool) bool {
	if e == nil {
		return true
	}
	switch e.Kind {
	case "adjust":
		if intent != model.IntentTrainingPlan || structured {
			return false
		}
	case "review":
		if structured || (!clarify && intent == model.IntentTrainingPlan) {
			return false
		}
	case "context":
		if !structured {
			return false
		}
	default:
		return false
	}
	if len(e.Items) > 8 || len(e.Missing) > 8 || len(e.Items)+len(e.Missing) == 0 {
		return false
	}
	for _, x := range e.Items {
		_, a := time.Parse(time.DateOnly, x.From)
		_, b := time.Parse(time.DateOnly, x.To)
		if a != nil || b != nil || x.From > x.To || utf8.RuneCountInString(x.Summary) > 200 || strings.TrimSpace(x.Summary) == "" ||
			!slices.Contains([]string{"training", "journal", "food", "pose", "state", "cycle", "memory", "profile", "catalog"}, x.Record) ||
			x.ReportID != nil && (x.Record != "pose" || *x.ReportID == 0) {
			return false
		}
	}
	for _, m := range e.Missing {
		if strings.TrimSpace(m) == "" || utf8.RuneCountInString(m) > 120 {
			return false
		}
	}
	return true
}

// Older AI services must not silently answer a different question or create a plan.
func validResourceResult(r *ai.ResourceFacts, e *dto.Evidence, intent string, structured bool) bool {
	if intent == model.IntentRiskCheck {
		return true
	}
	if intent != model.IntentGeneral || structured || e == nil || e.Kind != "review" || len(e.Items) != 1 {
		return false
	}
	item := e.Items[0]
	record := r.Kind
	if record == "equipment" {
		record = "catalog"
	}
	return item.Record == record && item.From == r.Date && item.To == r.Date && (record != "pose" || item.ReportID != nil && *item.ReportID == r.ID)
}
