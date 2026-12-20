package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/pose/dto"
	"lefit/backend/internal/pose/model"
	"lefit/backend/internal/pose/repository"
)

var versionPattern = regexp.MustCompile(`^(squat|pushup|plank)-v[0-9]+$`)

var requiredRules = map[string][]string{
	model.ActionSquat:  {"knee_valgus", "shallow_depth", "torso_lean", "asymmetry", "heel_lift"},
	model.ActionPushup: {"sagging_hip", "piked_hip", "shallow_rep", "forward_head", "flare_elbow"},
	model.ActionPlank:  {"hip_sag", "hip_pike", "instability", "head_drop"},
}

func (s *Service) ListRuleConfigs(
	ctx context.Context,
	actionType, status string,
) ([]dto.RuleConfigView, error) {
	if actionType != "" && !validAction(actionType) {
		return nil, invalidField("action_type", "动作类型不合法")
	}
	if status != "" &&
		status != model.RuleStatusDraft &&
		status != model.RuleStatusPublished &&
		status != model.RuleStatusArchived {
		return nil, invalidField("status", "规则状态不合法")
	}
	configs, err := s.repo.ListRuleConfigs(ctx, actionType, status)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	views := make([]dto.RuleConfigView, 0, len(configs))
	for i := range configs {
		view, err := s.ruleConfigView(&configs[i])
		if err != nil {
			return nil, err
		}
		views = append(views, *view)
	}
	return views, nil
}

func (s *Service) GetRuleConfig(
	ctx context.Context,
	id uint64,
) (*dto.RuleConfigView, error) {
	config, err := s.repo.GetRuleConfig(ctx, id)
	if errors.Is(err, repository.ErrRuleConfigNotFound) {
		return nil, apperr.ErrPoseRuleConfigNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return s.ruleConfigView(config)
}

func (s *Service) CreateRuleConfig(
	ctx context.Context,
	adminID uint64,
	req dto.RuleConfigCreateRequest,
) (*dto.RuleConfigView, error) {
	payload, err := parseRuleConfig(string(req.Config))
	if err != nil {
		return nil, invalidField("config", "规则配置不是合法 JSON")
	}
	if err := validateRuleConfig(payload, req.Version); err != nil {
		return nil, err
	}
	config := &model.RuleConfig{
		ActionType: payload.ActionType,
		Version:    req.Version,
		ConfigJSON: string(req.Config),
		Status:     model.RuleStatusDraft,
		CreatedBy:  &adminID,
	}
	if err := s.repo.CreateRuleConfig(ctx, config); err != nil {
		if errors.Is(err, repository.ErrRuleConfigConflict) {
			return nil, invalidField("version", "该动作的规则版本号已存在")
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return s.ruleConfigView(config)
}

func (s *Service) UpdateRuleConfig(
	ctx context.Context,
	id uint64,
	req dto.RuleConfigUpdateRequest,
) (*dto.RuleConfigView, error) {
	existing, err := s.repo.GetRuleConfig(ctx, id)
	if errors.Is(err, repository.ErrRuleConfigNotFound) {
		return nil, apperr.ErrPoseRuleConfigNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if existing.Status != model.RuleStatusDraft {
		return nil, apperr.ErrPoseRuleConfigImmutable
	}
	payload, err := parseRuleConfig(string(req.Config))
	if err != nil {
		return nil, invalidField("config", "规则配置不是合法 JSON")
	}
	if err := validateRuleConfig(payload, existing.Version); err != nil {
		return nil, err
	}
	if payload.ActionType != existing.ActionType {
		return nil, invalidField("config.action_type", "配置动作类型与版本不一致")
	}
	if err := s.repo.UpdateDraftRuleConfig(ctx, id, string(req.Config)); err != nil {
		if errors.Is(err, repository.ErrRuleConfigImmutable) {
			return nil, apperr.ErrPoseRuleConfigImmutable
		}
		if errors.Is(err, repository.ErrRuleConfigNotFound) {
			return nil, apperr.ErrPoseRuleConfigNotFound
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	updated, err := s.repo.GetRuleConfig(ctx, id)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return s.ruleConfigView(updated)
}

func (s *Service) PublishRuleConfig(
	ctx context.Context,
	id uint64,
) (*dto.RuleConfigView, error) {
	config, err := s.repo.PublishRuleConfig(ctx, id, s.now())
	if errors.Is(err, repository.ErrRuleConfigNotFound) {
		return nil, apperr.ErrPoseRuleConfigNotFound
	}
	if errors.Is(err, repository.ErrRuleConfigImmutable) {
		return nil, apperr.ErrPoseRuleConfigImmutable
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return s.ruleConfigView(config)
}

func validateRuleConfig(payload dto.RuleConfigPayload, version string) error {
	fields := make([]apperr.FieldError, 0)
	add := func(field, message string) {
		fields = append(fields, apperr.FieldError{Field: field, Message: message})
	}
	if payload.SchemaVersion != 1 {
		add("config.schema_version", "仅支持 schema_version=1")
	}
	if !validAction(payload.ActionType) {
		add("config.action_type", "动作类型不合法")
		return apperr.ErrInvalidInput.WithFields(fields)
	}
	if !versionPattern.MatchString(version) ||
		!strings.HasPrefix(version, payload.ActionType+"-v") {
		add("version", "版本号须为 {action}-v{n}，且与动作类型一致")
	}
	if strings.TrimSpace(payload.DisplayName) == "" {
		add("config.display_name", "动作名称不能为空")
	}
	if payload.View.Recommended != recommendedView(payload.ActionType) {
		add("config.view.recommended", "建议视角与规范不一致")
	}
	if strings.TrimSpace(payload.View.Hint) == "" {
		add("config.view.hint", "视角提示不能为空")
	}
	if !almostEqual(payload.Setup.VisibilityMin, 0.6) {
		add("config.setup.visibility_min", "可见性阈值固定为 0.6")
	}
	if !almostEqual(payload.Setup.HoldSeconds, 3) {
		add("config.setup.hold_seconds", "就位检测时长固定为 3 秒")
	}
	if payload.Setup.FrameMargin < 0.03 || payload.Setup.FrameMargin > 0.08 {
		add("config.setup.frame_margin", "frame_margin 须在 0.03–0.08 之间")
	}
	if payload.ActionType == model.ActionPlank {
		validatePlankConfig(payload, add)
	} else {
		validateRepetitionConfig(payload, add)
	}
	validateRules(payload, add)
	if len(fields) > 0 {
		return apperr.ErrInvalidInput.WithFields(fields)
	}
	return nil
}

func validateRepetitionConfig(payload dto.RuleConfigPayload, add func(string, string)) {
	if payload.Counting == nil {
		add("config.counting", "缺少计数阈值")
		return
	}
	expectedUp, expectedDown, expectedDepth := 160.0, 110.0, 100.0
	if payload.ActionType == model.ActionPushup {
		expectedDown = 100
		expectedDepth = 90
	}
	if !almostEqual(payload.Counting.UpAngle, expectedUp) {
		add("config.counting.up_angle", fmt.Sprintf("up_angle 固定为 %.0f", expectedUp))
	}
	if !almostEqual(payload.Counting.DownAngle, expectedDown) {
		add("config.counting.down_angle", fmt.Sprintf("down_angle 固定为 %.0f", expectedDown))
	}
	if payload.Counting.ConsecutiveFrames != 3 {
		add("config.counting.consecutive_frames", "连续帧数固定为 3")
	}
	if payload.DepthThresholdAngle == nil || !almostEqual(*payload.DepthThresholdAngle, expectedDepth) {
		add("config.depth_threshold_angle", fmt.Sprintf("深度阈值固定为 %.0f", expectedDepth))
	}
	if payload.AbandonAfterMS == nil || *payload.AbandonAfterMS != 8000 {
		add("config.abandon_after_ms", "无效动作丢弃阈值固定为 8000 毫秒")
	}
	if payload.Hold != nil {
		add("config.hold", "非平板支撑不应包含 hold 配置")
	}
}

func validatePlankConfig(payload dto.RuleConfigPayload, add func(string, string)) {
	if payload.Counting != nil {
		add("config.counting", "平板支撑不应包含计数配置")
	}
	if payload.DepthThresholdAngle != nil || payload.AbandonAfterMS != nil {
		add("config", "平板支撑不应包含计次或丢弃阈值")
	}
	if payload.Hold == nil {
		add("config.hold", "缺少平板保持配置")
		return
	}
	hold := payload.Hold
	if !almostEqual(hold.AngleDeviationDeg, 12) {
		add("config.hold.angle_deviation_deg", "角度偏离阈值固定为 12°")
	}
	if !almostEqual(hold.StabilityWindowSec, 3) {
		add("config.hold.stability_window_seconds", "稳定窗口固定为 3 秒")
	}
	if hold.InstabilityStd < 0.010 || hold.InstabilityStd > 0.025 {
		add("config.hold.instability_std", "instability_std 须在 0.010–0.025 之间")
	}
	if !almostEqual(hold.StartHoldSec, 2) {
		add("config.hold.start_hold_seconds", "稳定保持启动时长固定为 2 秒")
	}
	if !almostEqual(hold.PauseAfterSec, 1.5) {
		add("config.hold.pause_after_seconds", "偏离暂停阈值固定为 1.5 秒")
	}
	if !almostEqual(hold.EvaluateEverySec, 3) {
		add("config.hold.evaluate_every_seconds", "晃动评估间隔固定为 3 秒")
	}
}

func validateRules(payload dto.RuleConfigPayload, add func(string, string)) {
	required := requiredRules[payload.ActionType]
	for _, code := range required {
		rule, ok := payload.Rules[code]
		if !ok {
			add("config.rules."+code, "缺少规则")
			continue
		}
		if rule.Severity != model.SeverityLow &&
			rule.Severity != model.SeverityMedium &&
			rule.Severity != model.SeverityHigh {
			add("config.rules."+code+".severity", "严重级别不合法")
		}
		if strings.TrimSpace(rule.Message) == "" {
			add("config.rules."+code+".message", "提示文案不能为空")
		}
		if rule.Frames != nil && *rule.Frames <= 0 {
			add("config.rules."+code+".frames", "持续帧数必须大于 0")
		}
		if rule.Seconds != nil && *rule.Seconds <= 0 {
			add("config.rules."+code+".seconds", "持续秒数必须大于 0")
		}
	}
	for code := range payload.Rules {
		if !contains(required, code) {
			add("config.rules."+code, "未知规则")
		}
	}
	switch payload.ActionType {
	case model.ActionSquat:
		validateSquatRules(payload.Rules, add)
	case model.ActionPushup:
		validatePushupRules(payload.Rules, add)
	case model.ActionPlank:
		validatePlankRules(payload.Rules, add)
	}
}

func validateSquatRules(rules map[string]dto.RuleEntry, add func(string, string)) {
	checkRule(add, "knee_valgus", rules, model.SeverityHigh, 4, nil, 0.35)
	checkRule(add, "torso_lean", rules, model.SeverityMedium, 6, floatPtr(45), 0)
	checkRule(add, "asymmetry", rules, model.SeverityMedium, 6, floatPtr(15), 0)
	checkRule(add, "heel_lift", rules, model.SeverityLow, 5, nil, 0)
	if rule, ok := rules["heel_lift"]; ok && rule.ThresholdRatio != nil &&
		(*rule.ThresholdRatio < 0.05 || *rule.ThresholdRatio > 0.12) {
		add("config.rules.heel_lift.threshold_ratio", "heel_lift_ratio 须在 0.05–0.12 之间")
	}
	shallow, ok := rules["shallow_depth"]
	if ok {
		if shallow.MinAngleExclusive == nil || !almostEqual(*shallow.MinAngleExclusive, 100) ||
			shallow.MaxAngleInclusive == nil || !almostEqual(*shallow.MaxAngleInclusive, 110) {
			add("config.rules.shallow_depth", "半蹲判定须为 100° < 膝角 ≤ 110°")
		}
	}
}

func validatePushupRules(rules map[string]dto.RuleEntry, add func(string, string)) {
	checkRule(add, "sagging_hip", rules, model.SeverityHigh, 4, floatPtr(160), 0)
	checkRule(add, "piked_hip", rules, model.SeverityMedium, 4, floatPtr(160), 0)
	checkRule(add, "forward_head", rules, model.SeverityLow, 6, nil, 0)
	checkRule(add, "flare_elbow", rules, model.SeverityLow, 4, nil, 0)
	if rule, ok := rules["forward_head"]; ok && rule.ThresholdDeg != nil &&
		(*rule.ThresholdDeg < 140 || *rule.ThresholdDeg > 165) {
		add("config.rules.forward_head.threshold_deg", "forward_head_angle 须在 140–165 之间")
	}
	if rule, ok := rules["flare_elbow"]; ok {
		if rule.ThresholdRatio != nil && (*rule.ThresholdRatio < 0.10 || *rule.ThresholdRatio > 0.20) {
			add("config.rules.flare_elbow.threshold_ratio", "flare_elbow_ratio 须在 0.10–0.20 之间")
		}
		if len(rule.UnsupportedViews) != 1 || rule.UnsupportedViews[0] != model.ViewSide {
			add("config.rules.flare_elbow.unsupported_views", "flare_elbow 仅在侧面视角禁用")
		}
	}
	shallow, ok := rules["shallow_rep"]
	if ok {
		if shallow.MinAngleExclusive == nil || !almostEqual(*shallow.MinAngleExclusive, 90) ||
			shallow.MaxAngleInclusive == nil || !almostEqual(*shallow.MaxAngleInclusive, 100) {
			add("config.rules.shallow_rep", "半程判定须为 90° < 肘角 ≤ 100°")
		}
	}
}

func validatePlankRules(rules map[string]dto.RuleEntry, add func(string, string)) {
	checkRule(add, "hip_sag", rules, model.SeverityHigh, 0, floatPtr(12), 0)
	checkRule(add, "hip_pike", rules, model.SeverityMedium, 0, floatPtr(12), 0)
	checkRule(add, "instability", rules, model.SeverityLow, 0, nil, 0)
	checkRule(add, "head_drop", rules, model.SeverityLow, 0, nil, 0)
	for code, seconds := range map[string]float64{"hip_sag": 1.5, "hip_pike": 1.5, "head_drop": 2} {
		if rule, ok := rules[code]; ok {
			if rule.Seconds == nil || !almostEqual(*rule.Seconds, seconds) {
				add("config.rules."+code+".seconds", fmt.Sprintf("持续时长固定为 %.1f 秒", seconds))
			}
		}
	}
	if rule, ok := rules["instability"]; ok {
		if rule.WindowSeconds == nil || !almostEqual(*rule.WindowSeconds, 3) ||
			rule.EvaluateEverySeconds == nil || !almostEqual(*rule.EvaluateEverySeconds, 3) {
			add("config.rules.instability", "晃动评估窗口与间隔固定为 3 秒")
		}
		if rule.ThresholdStd != nil && (*rule.ThresholdStd < 0.010 || *rule.ThresholdStd > 0.025) {
			add("config.rules.instability.threshold_std", "instability_std 须在 0.010–0.025 之间")
		}
	}
}

func checkRule(
	add func(string, string),
	code string,
	rules map[string]dto.RuleEntry,
	severity string,
	frames int,
	thresholdDeg *float64,
	thresholdRatio float64,
) {
	rule, ok := rules[code]
	if !ok {
		return
	}
	if rule.Severity != severity {
		add("config.rules."+code+".severity", "严重级别与规范不一致")
	}
	if frames > 0 && (rule.Frames == nil || *rule.Frames != frames) {
		add("config.rules."+code+".frames", fmt.Sprintf("持续帧数固定为 %d", frames))
	}
	if thresholdDeg != nil &&
		(rule.ThresholdDeg == nil || !almostEqual(*rule.ThresholdDeg, *thresholdDeg)) {
		add("config.rules."+code+".threshold_deg", fmt.Sprintf("角度阈值固定为 %.0f°", *thresholdDeg))
	}
	if thresholdRatio > 0 &&
		(rule.ThresholdRatio == nil || !almostEqual(*rule.ThresholdRatio, thresholdRatio)) {
		add("config.rules."+code+".threshold_ratio", "比例阈值与规范不一致")
	}
}

func recommendedView(action string) string {
	if action == model.ActionSquat {
		return model.ViewFront
	}
	return model.ViewSide
}

func almostEqual(a, b float64) bool {
	diff := a - b
	if diff < 0 {
		diff = -diff
	}
	return diff < 1e-6
}

func floatPtr(value float64) *float64 {
	return &value
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
