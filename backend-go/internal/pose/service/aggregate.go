package service

import (
	"encoding/json"
	"math"
	"sort"
	"time"

	"lefit/backend/internal/pose/dto"
	"lefit/backend/internal/pose/model"
	"lefit/backend/internal/pose/repository"
)

func buildFinish(
	input repository.FinishInput,
	config dto.RuleConfigPayload,
) (repository.FinishOutput, error) {
	gapReason := ""
	if len(input.Batches) == 0 {
		gapReason = "未收到事件批次"
	}
	if input.Session.DataStatus == model.DataStatusDegraded {
		gapReason = "会话中断，无法核实未同步片段"
	}
	if input.Session.ActionType != model.ActionPushup && input.Session.ViewAngle != recommendedView(input.Session.ActionType) {
		gapReason = "当前动作不支持此视角"
	}
	for i, batch := range input.Batches {
		if batch.Seq != i+1 {
			gapReason = "事件批次序号不连续"
			break
		}
	}

	var validDurationMS int64
	var abandonedCount int
	for _, batch := range input.Batches {
		validDurationMS += batch.ValidDurationMS
		abandonedCount += batch.AbandonedCount
	}

	setMap := make(map[int]*dto.ReportSet)
	for _, batch := range input.Batches {
		item := ensureSet(setMap, batch.SetIndex)
		if input.Session.ActionType == model.ActionPlank {
			item.DurationMS += batch.ValidDurationMS
		}
	}
	for _, rep := range input.Reps {
		item := ensureSet(setMap, rep.SetIndex)
		item.Reps += 1
		if rep.RepIndex != item.Reps {
			gapReason = "动作次数序号不连续"
		}
		if !rep.HitHigh {
			item.ValidReps++
		}
		item.DurationMS += rep.DurationMS
		if item.MinAngle == nil || rep.MinAngle < *item.MinAngle {
			value := rep.MinAngle
			item.MinAngle = &value
		}
	}
	sets := make([]dto.ReportSet, 0, len(setMap))
	for _, item := range setMap {
		sets = append(sets, *item)
	}
	sort.Slice(sets, func(i, j int) bool { return sets[i].SetIndex < sets[j].SetIndex })

	validReps := 0
	for i, item := range sets {
		if item.SetIndex != i {
			gapReason = "组号不连续"
		}
		validReps += item.ValidReps
	}
	issues, _ := aggregateIssues(input.Issues)
	totalReps := len(input.Reps)
	if input.Session.ActionType == model.ActionPlank {
		totalReps = 0
	}
	if input.Session.Status == model.SessionStatusExpired {
		gapReason = "会话超过 60 分钟，无法确认最后一批记录"
	}
	dataStatus := model.DataStatusComplete
	if gapReason != "" {
		dataStatus = model.DataStatusDegraded
	}

	endedAt := input.Session.StartedAt
	if input.Session.EndedAt != nil {
		endedAt = *input.Session.EndedAt
	}
	stats := dto.ReportStats{
		GapReason:         gapReason,
		ActionType:        input.Session.ActionType,
		ViewAngle:         input.Session.ViewAngle,
		RuleVersion:       input.Session.RuleVersion,
		StartedAt:         input.Session.StartedAt,
		EndedAt:           endedAt,
		DurationMS:        maxInt64(0, endedAt.Sub(input.Session.StartedAt).Milliseconds()),
		TotalReps:         totalReps,
		ValidReps:         validReps,
		ValidDurationMS:   validDurationMS,
		PlannedDurationMS: input.Session.PlannedDurationMS,
		AbandonedCount:    abandonedCount,
		Sets:              sets,
		Issues:            issues,
		DataStatus:        dataStatus,
	}
	stats.QualityScore, stats.ScoreBreakdown = qualityScore(
		input.Session.ActionType,
		input.Reps,
		input.Issues,
		config,
		validDurationMS,
		input.Session.PlannedDurationMS,
		dataStatus,
	)
	raw, err := json.Marshal(stats)
	if err != nil {
		return repository.FinishOutput{}, err
	}
	return repository.FinishOutput{
		Sets:            toSets(sets, endedAt),
		Report:          &model.Report{StatsJSON: string(raw)},
		TotalReps:       totalReps,
		ValidDurationMS: validDurationMS,
		QualityScore:    stats.QualityScore,
		DataStatus:      dataStatus,
	}, nil
}

func ensureSet(sets map[int]*dto.ReportSet, setIndex int) *dto.ReportSet {
	item, ok := sets[setIndex]
	if !ok {
		item = &dto.ReportSet{SetIndex: setIndex}
		sets[setIndex] = item
	}
	return item
}

func aggregateIssues(events []model.IssueEvent) ([]dto.ReportIssue, int) {
	type aggregate struct {
		severity string
		count    int
		frames   int
	}
	byCode := make(map[string]*aggregate)
	total := 0
	for _, event := range events {
		item, ok := byCode[event.Code]
		if !ok {
			item = &aggregate{severity: event.Severity}
			byCode[event.Code] = item
		}
		item.count += 1
		item.frames += event.DurationFrames
		total += 1
	}
	issues := make([]dto.ReportIssue, 0, len(byCode))
	for code, item := range byCode {
		ratio := 0.0
		if total > 0 {
			ratio = float64(item.count) / float64(total)
		}
		issues = append(issues, dto.ReportIssue{
			Code:              code,
			Severity:          item.severity,
			Count:             item.count,
			Ratio:             round3(ratio),
			AvgDurationFrames: round2(float64(item.frames) / float64(item.count)),
		})
	}
	sort.Slice(issues, func(i, j int) bool {
		if issues[i].Count != issues[j].Count {
			return issues[i].Count > issues[j].Count
		}
		return issues[i].Code < issues[j].Code
	})
	return issues, total
}

func qualityScore(
	action string,
	reps []model.RepEvent,
	issues []model.IssueEvent,
	config dto.RuleConfigPayload,
	validDurationMS int64,
	plannedDurationMS *int,
	dataStatus string,
) (*float64, *dto.ScoreBreakdown) {
	if dataStatus == model.DataStatusDegraded {
		return nil, nil
	}
	postureCount := 0
	for _, issue := range issues {
		if issue.Severity == model.SeverityHigh {
			continue
		}
		if action != model.ActionPlank &&
			(issue.Code == "shallow_depth" || issue.Code == "shallow_rep") {
			continue
		}
		postureCount += 1
	}
	postureScore := math.Max(0, 100-float64(postureCount)*2)

	if action == model.ActionPlank {
		if plannedDurationMS == nil || *plannedDurationMS <= 0 {
			return nil, nil
		}
		rate := math.Min(1, float64(validDurationMS)/float64(*plannedDurationMS))
		score := rate*70 + postureScore/100*30
		value := round2(score)
		return &value, &dto.ScoreBreakdown{
			ValidDurationRate: floatPtrValue(rate),
			PostureIssueCount: postureCount,
			PostureScore:      round2(postureScore),
		}
	}

	total := len(reps)
	if total == 0 {
		return nil, nil
	}
	validReps := 0
	depthReps := 0
	depthThreshold := 100.0
	if action == model.ActionPushup {
		depthThreshold = 90
	}
	if config.DepthThresholdAngle != nil {
		depthThreshold = *config.DepthThresholdAngle
	}
	for _, rep := range reps {
		if !rep.HitHigh {
			validReps += 1
		}
		if rep.MinAngle <= depthThreshold {
			depthReps += 1
		}
	}
	validRate := float64(validReps) / float64(total)
	depthRate := float64(depthReps) / float64(total)
	score := validRate*40 + depthRate*30 + postureScore/100*30
	value := round2(score)
	return &value, &dto.ScoreBreakdown{
		ValidRepRate:      floatPtrValue(validRate),
		DepthRate:         floatPtrValue(depthRate),
		PostureIssueCount: postureCount,
		PostureScore:      round2(postureScore),
	}
}

func toSets(sets []dto.ReportSet, createdAt time.Time) []model.SessionSet {
	result := make([]model.SessionSet, 0, len(sets))
	for _, item := range sets {
		result = append(result, model.SessionSet{
			SetIndex:   item.SetIndex,
			Reps:       item.Reps,
			MinAngle:   item.MinAngle,
			DurationMS: item.DurationMS,
			CreatedAt:  createdAt,
		})
	}
	return result
}

func floatPtrValue(value float64) *float64 {
	return &value
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}

func round3(value float64) float64 {
	return math.Round(value*1000) / 1000
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
