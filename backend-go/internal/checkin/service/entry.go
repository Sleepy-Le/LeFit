package service

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"lefit/backend/internal/checkin/dto"
	"lefit/backend/internal/checkin/model"
	"lefit/backend/internal/checkin/repository"
	"lefit/backend/internal/common/apperr"
)

func (p tokenPayload) preview() repository.Preview {
	return repository.Preview{UserID: p.UserID, FileID: p.FileID, Session: p.SessionID, Revision: p.Revision}
}

func same[T comparable](a, b *T) bool { return a == b || (a != nil && b != nil && *a == *b) }

func mapWriteError(err error) error {
	if errors.Is(err, repository.ErrStale) {
		return apperr.ErrFoodRecognitionExpired
	}
	if errors.Is(err, repository.ErrNotFound) {
		return apperr.ErrFoodCheckinNotFound
	}
	var app *apperr.Error
	if errors.As(err, &app) {
		return app
	}
	return apperr.ErrInternal.WithCause(err)
}

func validMacro(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a >= 0 && *a <= *b && *b <= 49999 && math.Round(*a*10) == *a*10 && math.Round(*b*10) == *b*10
}

func validEntry(i dto.EntryItem) bool {
	if strings.TrimSpace(i.Name) == "" {
		return false
	}
	if i.PortionValue != nil {
		v := *i.PortionValue
		if v <= 0 || v > 999999.99 || math.Abs(math.Round(v*100)-v*100) > 1e-7 {
			return false
		}
	}
	if i.Category == model.CategoryNonFood {
		return i.CaloriesMin == nil && i.CaloriesMax == nil && i.ProteinGMin == nil && i.ProteinGMax == nil && i.CarbsGMin == nil && i.CarbsGMax == nil && i.FatGMin == nil && i.FatGMax == nil
	}
	return i.Category == model.CategoryFood && i.PortionValue != nil && strings.TrimSpace(valueOf(i.PortionUnit)) != "" &&
		i.CaloriesMin != nil && i.CaloriesMax != nil && *i.CaloriesMin >= 0 && *i.CaloriesMax >= *i.CaloriesMin && *i.CaloriesMax <= 1000000 &&
		validMacro(i.ProteinGMin, i.ProteinGMax) && validMacro(i.CarbsGMin, i.CarbsGMax) && validMacro(i.FatGMin, i.FatGMax)
}

func validTokenItem(i tokenItem) bool {
	return validEntry(dto.EntryItem{Name: i.Name, Category: i.Category, PortionValue: i.PortionValue, PortionUnit: i.PortionUnit,
		CaloriesMin: i.CaloriesMin, CaloriesMax: i.CaloriesMax, ProteinGMin: i.ProteinGMin, ProteinGMax: i.ProteinGMax,
		CarbsGMin: i.CarbsGMin, CarbsGMax: i.CarbsGMax, FatGMin: i.FatGMin, FatGMax: i.FatGMax})
}

func (s *Service) invalidate(ctx context.Context, u uint64) {
	if s.profiles != nil {
		s.profiles.InvalidateAIContext(context.WithoutCancel(ctx), u)
	}
}

func updateTotals(c *model.FoodCheckin, items []model.FoodItem) {
	t := totalsFromItems(items)
	c.CheckinDate = c.OccurredAt.In(shanghai).Format(time.DateOnly)
	c.TotalCaloriesMin, c.TotalCaloriesMax = t.caloriesMin, t.caloriesMax
	c.ProteinGMin, c.ProteinGMax = t.proteinMin, t.proteinMax
	c.CarbsGMin, c.CarbsGMax = t.carbsMin, t.carbsMax
	c.FatGMin, c.FatGMax = t.fatMin, t.fatMax
}

func (s *Service) create(ctx context.Context, c *model.FoodCheckin, items []model.FoodItem, p *repository.Preview) (*dto.CheckinView, error) {
	updateTotals(c, items)
	if err := s.repo.Create(ctx, c, items, p); err != nil {
		// A concurrent retry can see the consumed preview before the unique request key.
		if errors.Is(err, repository.ErrDuplicateRequest) || errors.Is(err, repository.ErrStale) {
			existing, e := s.repo.FindByRequestID(ctx, c.UserID, c.RequestID)
			if e == nil {
				if !same(existing.OriginalFileID, c.OriginalFileID) {
					return nil, invalidField("request_id", "请求标识已使用")
				}
				return toCheckinView(existing), nil
			}
			if !errors.Is(e, repository.ErrNotFound) {
				return nil, mapWriteError(e)
			}
		}
		return nil, mapWriteError(err)
	}
	s.invalidate(ctx, c.UserID)
	return toCheckinView(c), nil
}

func applyEntry(item *model.FoodItem, i dto.EntryItem) {
	item.ItemName = strings.TrimSpace(i.Name)
	item.Category = i.Category
	item.PortionValue, item.PortionUnit = i.PortionValue, i.PortionUnit
	item.CaloriesMin, item.CaloriesMax = i.CaloriesMin, i.CaloriesMax
	item.ProteinGMin, item.ProteinGMax = i.ProteinGMin, i.ProteinGMax
	item.CarbsGMin, item.CarbsGMax = i.CarbsGMin, i.CarbsGMax
	item.FatGMin, item.FatGMax = i.FatGMin, i.FatGMax
}

func (s *Service) SaveEntry(ctx context.Context, u, id uint64, r dto.EntryRequest) (*dto.CheckinView, error) {
	now := s.now()
	at := r.OccurredAt.In(shanghai)
	if id == 0 && (at.After(now.Add(maxFutureSkew)) || at.Before(now.Add(-maxBackdate))) {
		return nil, invalidField("occurred_at", "仅支持最近 30 天")
	}
	if len(r.Items) == 0 || len(r.Items) > 20 {
		return nil, invalidField("items", "请输入 1 至 20 项")
	}
	for _, i := range r.Items {
		if !validEntry(i) {
			return nil, invalidField("items", "请填写名称、份量、单位、整数热量区间；宏量须成对填写，最多一位小数")
		}
	}
	if id == 0 {
		items := make([]model.FoodItem, len(r.Items))
		for n, i := range r.Items {
			if i.ID != 0 || i.Category != model.CategoryFood {
				return nil, invalidField("items", "手动新增仅支持食物")
			}
			items[n] = model.FoodItem{ItemKey: strconv.Itoa(n), Source: model.SourceManual, Scale: 1, PositionX: 0.5, PositionY: 0.5}
			applyEntry(&items[n], i)
		}
		return s.create(ctx, &model.FoodCheckin{UserID: u, RequestID: r.RequestID, Meal: r.Meal, OccurredAt: at}, items, nil)
	}
	err := s.repo.Edit(ctx, u, id, func(c *model.FoodCheckin) error {
		if at.Equal(c.OccurredAt.Truncate(time.Minute)) {
			at = c.OccurredAt
		} else if at.After(now.Add(maxFutureSkew)) || at.Before(now.Add(-maxBackdate)) {
			return invalidField("occurred_at", "更改时间仅支持最近 30 天")
		}
		if len(c.Items) != len(r.Items) {
			return invalidField("items", "请提交本记录所有明细")
		}
		for n, i := range r.Items {
			item := &c.Items[n]
			if item.ID != i.ID || (c.OriginalFileID == nil && i.Category != model.CategoryFood) {
				return invalidField("items", "明细与记录不匹配")
			}
			old := *item
			applyEntry(item, i)
			if c.OriginalFileID != nil && (old.ItemName != item.ItemName || old.Category != i.Category || !same(old.PortionValue, i.PortionValue) || !same(old.PortionUnit, i.PortionUnit) ||
				!same(old.CaloriesMin, i.CaloriesMin) || !same(old.CaloriesMax, i.CaloriesMax) || !same(old.ProteinGMin, i.ProteinGMin) || !same(old.ProteinGMax, i.ProteinGMax) ||
				!same(old.CarbsGMin, i.CarbsGMin) || !same(old.CarbsGMax, i.CarbsGMax) || !same(old.FatGMin, i.FatGMin) || !same(old.FatGMax, i.FatGMax)) {
				item.Source = model.SourceUserCorrected
				item.Confidence = nil
			}
		}
		c.Meal, c.OccurredAt = r.Meal, at
		updateTotals(c, c.Items)
		return nil
	})
	if err != nil {
		return nil, mapWriteError(err)
	}
	s.invalidate(ctx, u)
	return s.Get(ctx, u, id)
}

func (s *Service) Delete(ctx context.Context, u, id uint64) error {
	if err := s.repo.Delete(ctx, u, id); err != nil {
		return mapWriteError(err)
	}
	s.invalidate(ctx, u)
	return nil
}
