package workout

import (
	"context"
	"fmt"
	"gorm.io/gorm"
	"lefit/backend/internal/ai"
	"lefit/backend/internal/chat/dto"
	"lefit/backend/internal/daily"
	"strings"
	"time"
)

// ResourceFacts returns a narrow projection. Never pass page prose, drafts,
// file IDs, raw pose events or the proposal confirmation key to Python.
func (s *Service) ResourceFacts(ctx context.Context, uid uint64, r dto.Resource) (*ai.ResourceFacts, error) {
	if r.ID == 0 || (r.Kind == "journal") != (r.Version > 0) || (r.Kind == "cycle") != (r.Key != "") {
		return nil, nil
	}
	db := s.db.WithContext(ctx)
	result := &ai.ResourceFacts{Kind: r.Kind, ID: r.ID, Date: s.clock().Format(time.DateOnly)}
	switch r.Kind {
	case "journal":
		err := db.Transaction(func(tx *gorm.DB) error {
			var day string
			if err := tx.Raw("SELECT CAST(journal_date AS CHAR) FROM journal_pages WHERE user_id=? AND id=? AND version=?", uid, r.ID, r.Version).Scan(&day).Error; err != nil || day == "" {
				return err
			}
			w, _, err := daily.MemoryWindow(tx, uid, day, day)
			if err != nil {
				return err
			}
			result.Date = day
			result.Summary = fmt.Sprintf("已确认饮食 %d 条，已结束训练 %d 场，有效 %d 组。", w.Food.Entries, w.Training.Sessions, w.Training.Effective)
			if w.Food.KcalMin != nil && w.Food.KcalMax != nil {
				result.Summary += fmt.Sprintf("记录热量 %v–%v 千卡。", *w.Food.KcalMin, *w.Food.KcalMax)
			}
			if w.Food.CompleteDays == 0 {
				result.Summary += "未声明全天记全，无法判断全天摄入是否足够。"
			}
			return nil
		})
		if err != nil || result.Summary == "" {
			return nil, err
		}
	case "pose":
		row, err := poseFacts(db, uid, "latest", r.ID)
		if err != nil || row == nil {
			return nil, err
		}
		result.Date = row["date"].(string)
		action := map[string]string{"squat": "深蹲", "pushup": "俯卧撑", "plank": "平板支撑"}[row["action"].(string)]
		issues := strings.Join(row["issues"].([]string), "、")
		if issues == "" {
			issues = "没有可识别的问题标签，不能据此认定动作完全正确"
		}
		result.Summary = action + "规则提示：" + issues + "。请结合机位和遮挡情况复核。"
	case "cycle":
		v, err := s.calendar(ctx, uid)
		if err != nil {
			return nil, err
		}
		p, ok := v.Advice[r.ID]
		if !ok || v.Paused || p.Key != r.Key || p.Expires < v.Today {
			return nil, nil
		}
		result.Date = p.Date
		changes := []string{}
		for i, x := range p.Before.Targets {
			y := p.After.Targets[i]
			if x.Name != y.Name || x.Sets != y.Sets {
				changes = append(changes, fmt.Sprintf("%s %d 组 → %s %d 组", x.Name, x.Sets, y.Name, y.Sets))
			}
		}
		result.Summary = strings.Join(p.Reasons, " ") + " " + strings.Join(changes, "；") + "。仅预览，尚未接受。"
	case "equipment":
		var item struct{ Name, Summary, Steps string }
		err := db.Raw("SELECT name,summary,COALESCE(JSON_UNQUOTE(JSON_EXTRACT(usage_steps,'$[0]')),'') steps FROM equipment WHERE id=? AND status='published'", r.ID).Scan(&item).Error
		if err != nil || item.Name == "" {
			return nil, err
		}
		result.Summary = item.Name + " · " + item.Summary
		if item.Steps != "" {
			result.Summary += " 第一步：" + item.Steps
		}
	default:
		return nil, nil
	}
	if text := []rune(result.Summary); len(text) > 1200 {
		result.Summary = string(text[:1190]) + "…详见原页面"
	}
	return result, nil
}
