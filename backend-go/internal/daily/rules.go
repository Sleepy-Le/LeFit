package daily

import (
	"fmt"
	"math"
	"slices"
)

const ruleVersion = "daily-v1"

var parts = []string{"肩", "手臂", "胸", "背", "腰", "髋", "大腿", "膝", "小腿", "足踝", "其他"}

func (a Answers) valid() bool {
	if a.SleepHours != nil && (*a.SleepHours < 0 || *a.SleepHours > 24 || math.Mod(*a.SleepHours, 0.5) != 0) ||
		a.Fatigue != nil && (*a.Fatigue < 0 || *a.Fatigue > 3) ||
		a.Minutes != nil && (*a.Minutes < 0 || *a.Minutes > 600) || len(a.Equipment) > 50 {
		return false
	}
	for i, p := range a.Soreness {
		if !slices.Contains(parts, p) || slices.Contains(a.Soreness[:i], p) {
			return false
		}
	}
	for i, id := range a.Equipment {
		if id == 0 || slices.Contains(a.Equipment[:i], id) {
			return false
		}
	}
	return true
}

// Ordered gates. No physiological cutoffs, treatment advice or progression.
func decide(a Answers, p Baseline, w Window) Decision {
	d := Decision{RuleVersion: ruleVersion, Missing: []string{}, Allowed: []string{"review"}}
	missing := func(absent bool, label string) {
		if absent {
			d.Missing = append(d.Missing, label)
		}
	}
	unknown := p.InjuryStatus != "none" && p.InjuryStatus != "has_conditions"
	missing(unknown, "档案伤病确认")
	missing(a.Discomfort == nil, "明显不适")
	missing(a.Fatigue == nil, "疲劳")
	missing(a.Soreness == nil, "局部酸痛")
	missing(a.SleepHours == nil, "睡眠")
	missing(a.Minutes == nil, "可用时间")
	missing(a.Equipment == nil, "可用器械")
	missing(!p.Adopted, "已采纳计划")
	requiredMissing := len(d.Missing) > 0
	missing(!w.Training.Available, "近 7 天结束训练")
	missing(w.Training.AvgRPE == nil, "有效组用力反馈")
	missing(w.Food.CompleteDays < 7 || w.Food.KcalMin == nil, "连续 7 天记全并有热量的饮食")
	missing(!w.Pose.Available, "完整有分姿态报告")
	reason := func(s string) { d.Reasons = append(d.Reasons, s) }
	if a.Discomfort != nil && *a.Discomfort {
		reason("你报告了明显不适，请先暂停并进一步确认。")
	}
	if p.Active > 0 || p.InjuryStatus == "has_conditions" {
		reason("当前档案有伤病或限制，请先核对档案中的限制。")
	}
	pause := len(d.Reasons) > 0
	if unknown || a.Discomfort == nil {
		reason("风险信息尚未确认，暂不建议按计划训练。")
	}
	if a.Fatigue != nil && *a.Fatigue >= 2 {
		reason("你反馈疲劳已影响训练意愿，请重新考虑本次安排。")
	}
	if len(a.Soreness) > 0 {
		reason("你记录了局部酸痛，请核对相关动作。")
	}
	if a.Minutes != nil && (*a.Minutes == 0 || *a.Minutes < p.Minutes) {
		reason("可用时间为零或少于档案中的单次时长。")
	}
	for _, id := range p.Equipment {
		if a.Equipment != nil && !slices.Contains(a.Equipment, id) {
			reason("本次缺少档案中的常用器械，请核对动作所需器械。")
			break
		}
	}
	switch {
	case pause:
		d.State = "pause"
		d.Allowed = append(d.Allowed, "confirm_limits")
	case unknown || a.Discomfort == nil:
		d.State = "insufficient"
		d.Allowed = append(d.Allowed, "complete_info")
	case len(d.Reasons) > 0:
		d.State = "adjust"
		d.Allowed = append(d.Allowed, "review_options")
	case requiredMissing || !w.Training.Available || a.SleepHours != nil && *a.SleepHours == 0:
		d.State = "insufficient"
		d.Allowed = append(d.Allowed, "complete_info")
		if a.SleepHours != nil && *a.SleepHours == 0 {
			reason("睡眠记录为 0 小时，请先核对本次状态。")
		} else {
			reason("请核对问卷、计划与近期训练记录，现有信息不足以建议照常训练。")
		}
	default:
		d.State = "as_planned"
		d.Allowed = append(d.Allowed, "follow_original")
		reason("问卷和当前档案未提示需要调整的事项，可沿用原计划，不增加负荷。")
	}
	if w.Training.Available {
		record := fmt.Sprintf("近 7 天有 %d 次已结束训练，记录了 %d 个有效组", w.Training.Sessions, w.Training.Effective)
		if w.Training.Completion != nil {
			record += fmt.Sprintf("，计划组完成率 %.1f%%", *w.Training.Completion)
		}
		if w.Training.AvgRPE != nil {
			record += fmt.Sprintf("，已填组平均用力 %.1f / 10", *w.Training.AvgRPE)
		}
		reason(record + "。")
	}
	if w.Food.CompleteDays < 7 || w.Food.KcalMin == nil {
		reason("饮食记录覆盖有限，无法据此判断摄入是否充足。")
	} else {
		reason("近 7 天饮食均已声明记全，热量为记录估算区间。")
	}
	if w.Pose.Usable > 0 {
		reason(fmt.Sprintf("近 7 天有 %d 份完整有分的姿态报告，记录了 %d 类动作问题。", w.Pose.Usable, len(w.Pose.Issues)))
	}
	if w.Pose.Degraded > 0 {
		reason("降级报告只计份数，未用于动作判断。")
	}
	return d
}

func compare(a, b Nutrition) string {
	if a.CompleteDays != 7 || b.CompleteDays != 7 || a.KcalMin == nil || b.KcalMin == nil {
		return "insufficient"
	}
	if *a.KcalMin > *b.KcalMax {
		return "higher"
	}
	if *a.KcalMax < *b.KcalMin {
		return "lower"
	}
	return "overlap"
}
