package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"lefit/backend/internal/privacy"
	profiledto "lefit/backend/internal/profile/dto"
	"lefit/backend/internal/safety"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/checkin/dto"
	"lefit/backend/internal/checkin/model"
	"lefit/backend/internal/checkin/repository"
	"lefit/backend/internal/common/apperr"
	filedto "lefit/backend/internal/file/dto"
	filemodel "lefit/backend/internal/file/model"
)

const (
	defaultTokenTTL = 10 * time.Minute
	maxBackdate     = 30 * 24 * time.Hour
	maxFutureSkew   = 5 * time.Minute
)

var shanghai = time.FixedZone("Asia/Shanghai", 8*60*60)

type AIClient interface {
	RecognizeFood(ctx context.Context, payload ai.VisionRecognitionRequest) (*ai.VisionRecognitionResult, error)
}

type FileService interface {
	RequireVisionImage(ctx context.Context, ownerID, fileID uint64) (*filemodel.File, error)
	EnsureSticker(ctx context.Context, userID, originalFileID uint64, style string) (*filedto.StickerView, error)
	OwnsSticker(ctx context.Context, ownerID, fileID, originalID uint64) error
	StickerReady(ctx context.Context, ownerID, fileID uint64) (bool, error)
}

type ProfileTargets interface {
	InvalidateAIContext(context.Context, uint64)
	DailyTargets(ctx context.Context, userID uint64) (profiledto.DailyTargets, error)
}

type Options struct {
	TokenSecret string
	TokenTTL    time.Duration
}

type Service struct {
	repo     repository.Repository
	ai       AIClient
	files    FileService
	profiles ProfileTargets
	signer   *tokenSigner
	log      *slog.Logger
	now      func() time.Time
}

func New(
	repo repository.Repository,
	aiClient AIClient,
	files FileService,
	profiles ProfileTargets,
	options Options,
	log *slog.Logger,
) *Service {
	if log == nil {
		log = slog.Default()
	}
	if strings.TrimSpace(options.TokenSecret) == "" {
		options.TokenSecret = uuid.NewString()
	}
	if options.TokenTTL <= 0 {
		options.TokenTTL = defaultTokenTTL
	}
	return &Service{
		repo:     repo,
		ai:       aiClient,
		files:    files,
		profiles: profiles,
		signer:   newTokenSigner(options.TokenSecret, options.TokenTTL),
		log:      log,
		now:      time.Now,
	}
}

func (s *Service) Recognize(
	ctx context.Context,
	userID uint64,
	req dto.RecognizeRequest,
) (*dto.RecognitionView, error) {
	if safety.Disabled("vision") {
		return nil, apperr.ErrAICapabilityNotAvailable
	}
	if advice := safety.Decision(req.Question); advice != "" {
		return nil, invalidField("question", advice)
	}
	file, err := s.files.RequireVisionImage(ctx, userID, req.FileID)
	if err != nil {
		return nil, err
	}
	session := uuid.NewString()
	if err := s.repo.BeginPreview(ctx, repository.Preview{UserID: userID, FileID: file.ID, Session: session}); err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	result, err := s.ai.RecognizeFood(ctx, ai.VisionRecognitionRequest{
		RequestID: uuid.NewString(),
		UserID:    userID,
		FileID:    file.ID,
		MimeType:  file.MimeType,
		Width:     file.Width,
		Height:    file.Height,
		Question:  strings.TrimSpace(req.Question),
	})
	if err != nil {
		return nil, err
	}
	if privacy.Bound(ctx) && privacy.Check(ctx) != nil {
		return nil, privacy.Changed
	}
	if result == nil || len(result.Items) > 20 {
		return nil, apperr.ErrAIVisionFailed
	}
	if raw, err := json.Marshal(result); err != nil || !safety.Approved(raw) {
		return nil, apperr.ErrAIInvalidOutput
	}
	if !result.NeedsClarification && len(result.Items) == 0 {
		return nil, apperr.ErrAIVisionNoFood
	}
	var sticker *filedto.StickerView
	if len(result.Items) > 0 {
		sticker, err = s.files.EnsureSticker(ctx, userID, file.ID, "")
		if err != nil {
			s.log.Warn("ensure sticker for recognition failed", "file_id", file.ID, "error", apperr.LogValue(err))
			sticker = nil
		}
	}
	seen := map[string]bool{}
	items := make([]tokenItem, 0, len(result.Items))
	for index, item := range result.Items {
		key := strings.TrimSpace(item.ItemKey)
		if key == "" {
			key = fmt.Sprintf("%d", index)
		}
		token := tokenItem{
			ItemKey:      key,
			Name:         item.Name,
			Category:     item.Category,
			PortionValue: item.PortionValue,
			PortionUnit:  item.PortionUnit,
			CaloriesMin:  item.CaloriesMin,
			CaloriesMax:  item.CaloriesMax,
			ProteinGMin:  item.ProteinGMin,
			ProteinGMax:  item.ProteinGMax,
			CarbsGMin:    item.CarbsGMin,
			CarbsGMax:    item.CarbsGMax,
			FatGMin:      item.FatGMin,
			FatGMax:      item.FatGMax,
			Confidence:   item.Confidence,
			Basis:        item.Basis,
			SourceType:   item.SourceType,
			SourceRef:    item.SourceRef,
		}
		if seen[key] || !validTokenItem(token) {
			return nil, apperr.ErrAIVisionFailed
		}
		seen[key] = true
		if sticker != nil {
			id := sticker.FileID
			token.StickerFileID = &id
		}
		items = append(items, token)
	}
	payload := tokenPayload{
		SessionID:             session,
		Privacy:               privacy.Token(ctx),
		UserID:                userID,
		FileID:                file.ID,
		ExpiresAt:             s.now().Add(s.signer.ttl).Unix(),
		Items:                 items,
		Assumptions:           result.Assumptions,
		Model:                 result.Model,
		NeedsClarification:    result.NeedsClarification,
		ClarificationQuestion: result.ClarificationQuestion,
	}
	return s.viewFromPayload(payload, sticker)
}

func (s *Service) Recalculate(
	ctx context.Context,
	userID uint64,
	req dto.RecalculateRequest,
) (*dto.RecognitionView, error) {
	payload, err := s.verify(ctx, userID, req.RecognitionToken)
	if err != nil {
		return nil, err
	}
	if payload.NeedsClarification {
		return nil, apperr.ErrFoodRecognitionExpired
	}
	if _, err := s.files.RequireVisionImage(ctx, userID, payload.FileID); err != nil {
		return nil, err
	}
	corrections := make(map[string]dto.CorrectionItem, len(req.Items))
	for _, item := range req.Items {
		if _, ok := corrections[item.ItemKey]; ok {
			return nil, invalidField("items", "重复的项目")
		}
		corrections[item.ItemKey] = item
	}
	updated := make([]tokenItem, 0, len(payload.Items))
	for _, item := range payload.Items {
		correction, ok := corrections[item.ItemKey]
		if !ok {
			updated = append(updated, item)
			continue
		}
		changed, err := applyCorrection(&item, correction)
		if err != nil {
			return nil, err
		}
		delete(corrections, item.ItemKey)
		if !validTokenItem(item) {
			return nil, invalidField("items", "份量或营养值超出范围")
		}
		if changed {
			item.Corrected = true
		}
		updated = append(updated, item)
	}
	if len(corrections) > 0 {
		return nil, invalidField("items", "未知的项目")
	}
	payload.Items = updated
	payload.Revision++
	if req.Revision > payload.Revision {
		payload.Revision = req.Revision
	}
	if err := s.repo.AdvancePreview(ctx, payload.preview()); err != nil {
		return nil, mapWriteError(err)
	}
	return s.viewFromPayload(*payload, nil)
}

func (s *Service) Confirm(
	ctx context.Context,
	userID uint64,
	req dto.ConfirmRequest,
) (*dto.CheckinView, error) {
	payload, err := s.verify(ctx, userID, req.RecognitionToken)
	if err != nil {
		return nil, err
	}
	if payload.NeedsClarification {
		return nil, apperr.ErrFoodRecognitionExpired
	}
	if existing, err := s.repo.FindByRequestID(ctx, userID, req.RequestID); err == nil {
		if existing.OriginalFileID == nil || *existing.OriginalFileID != payload.FileID {
			return nil, invalidField("request_id", "请求标识已使用")
		}
		return toCheckinView(existing), nil
	} else if !errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if _, err := s.files.RequireVisionImage(ctx, userID, payload.FileID); err != nil {
		return nil, err
	}
	occurredAt := req.OccurredAt.In(shanghai)
	now := s.now().In(shanghai)
	if occurredAt.After(now.Add(maxFutureSkew)) || occurredAt.Before(now.Add(-maxBackdate)) {
		return nil, invalidField("occurred_at", "发生时间不在允许范围内")
	}
	confirmByKey := make(map[string]dto.ConfirmItem, len(req.Items))
	for _, item := range req.Items {
		confirmByKey[item.ItemKey] = item
	}
	items := make([]model.FoodItem, 0, len(req.Items))
	for _, token := range payload.Items {
		confirm, ok := confirmByKey[token.ItemKey]
		if !ok {
			continue
		}
		if token.Category == model.CategoryFood && (token.Confidence == nil || *token.Confidence < 0.7) && !req.Reviewed {
			return nil, invalidField("reviewed", "识别把握较低，请核对食物、份量及营养估算后再确认")
		}
		if confirm.Name != token.Name || confirm.Category != token.Category || !same(confirm.PortionValue, token.PortionValue) || !same(confirm.PortionUnit, token.PortionUnit) {
			return nil, invalidField("items", "请先预览最新份量，变更食物或单位需重新识别")
		}
		stickerID := confirm.StickerFileID
		if stickerID == nil {
			stickerID = token.StickerFileID
		}
		if stickerID != nil {
			if err := s.files.OwnsSticker(ctx, userID, *stickerID, payload.FileID); err != nil {
				return nil, err
			}
			ready, err := s.files.StickerReady(ctx, userID, *stickerID)
			if err != nil {
				return nil, err
			}
			if !ready {
				stickerID = nil
			}
		}
		source := model.SourceRecognition
		if token.Corrected {
			source = model.SourceUserCorrected
		}
		items = append(items, model.FoodItem{
			ItemKey:       token.ItemKey,
			ItemName:      token.Name,
			Category:      token.Category,
			StickerFileID: stickerID,
			PortionValue:  token.PortionValue,
			PortionUnit:   token.PortionUnit,
			CaloriesMin:   token.CaloriesMin,
			CaloriesMax:   token.CaloriesMax,
			ProteinGMin:   token.ProteinGMin,
			ProteinGMax:   token.ProteinGMax,
			CarbsGMin:     token.CarbsGMin,
			CarbsGMax:     token.CarbsGMax,
			FatGMin:       token.FatGMin,
			FatGMax:       token.FatGMax,
			Confidence:    token.Confidence,
			Source:        source,
			PositionX:     confirm.PositionX,
			PositionY:     confirm.PositionY,
			Scale:         defaultFloat(confirm.Scale, 1),
			Rotation:      confirm.Rotation,
			ZIndex:        confirm.ZIndex,
			CreatedAt:     s.now(),
			UpdatedAt:     s.now(),
		})
	}
	if len(items) != len(req.Items) || len(items) == 0 {
		return nil, apperr.ErrFoodImageRequired
	}
	if len(items) != len(payload.Items) {
		return nil, invalidField("items", "请确认完整预览")
	}
	preview := payload.preview()
	return s.create(ctx, &model.FoodCheckin{UserID: userID, RequestID: req.RequestID, Meal: req.Meal, OccurredAt: occurredAt, OriginalFileID: &payload.FileID}, items, &preview)
}

func (s *Service) Get(ctx context.Context, userID, checkinID uint64) (*dto.CheckinView, error) {
	checkin, err := s.repo.Get(ctx, userID, checkinID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.ErrFoodCheckinNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return toCheckinView(checkin), nil
}

func (s *Service) ListByDate(
	ctx context.Context,
	userID uint64,
	date string,
) ([]dto.CheckinView, error) {
	if _, err := time.ParseInLocation("2006-01-02", date, shanghai); err != nil {
		return nil, invalidField("date", "日期格式应为 YYYY-MM-DD")
	}
	rows, err := s.repo.ListByDate(ctx, userID, date)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	views := make([]dto.CheckinView, 0, len(rows))
	for i := range rows {
		views = append(views, *toCheckinView(&rows[i]))
	}
	return views, nil
}

func (s *Service) Summary(
	ctx context.Context,
	userID uint64,
	date string,
) (*dto.SummaryView, error) {
	day, err := time.ParseInLocation("2006-01-02", date, shanghai)
	if err != nil {
		return nil, invalidField("date", "日期格式应为 YYYY-MM-DD")
	}
	rows, err := s.repo.ListByDate(ctx, userID, date)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	view := &dto.SummaryView{Date: date, CheckinCount: len(rows)}
	var daily dailyTotals
	stickerIDs := make(map[uint64]struct{})
	for i := range rows {
		daily.add(rows[i])
		for _, item := range rows[i].Items {
			if item.Category == model.CategoryNonFood {
				view.NonFoodCount++
			}
			if item.StickerFileID != nil {
				stickerIDs[*item.StickerFileID] = struct{}{}
			}
		}
	}
	view.CaloriesKnown = daily.food && !daily.missingCalories
	view.NutritionStatus = daily.status()
	view.TotalCaloriesMin, view.TotalCaloriesMax = daily.caloriesMin, daily.caloriesMax
	view.ProteinGMin, view.ProteinGMax = daily.proteinMin, daily.proteinMax
	view.CarbsGMin, view.CarbsGMax = daily.carbsMin, daily.carbsMax
	view.FatGMin, view.FatGMax = daily.fatMin, daily.fatMax
	view.StickerCount = len(stickerIDs)
	if s.profiles != nil && (!privacy.Bound(ctx) || privacy.Allowed(ctx, "health")) {
		targets, err := s.profiles.DailyTargets(ctx, userID)
		if err != nil {
			s.log.Warn("load daily targets failed", "user_id", userID, "error", err)
		} else {
			calories, protein := targets.Calories, targets.Protein
			view.TargetOrigin, view.TargetMessageID = targets.Origin, targets.MessageID
			view.CalorieTargetKcal = calories
			view.ProteinTargetG = protein
			if calories != nil && view.CaloriesKnown {
				delta := view.TotalCaloriesMax - *calories
				view.CalorieDeltaKcal = &delta
			}
			if protein != nil && view.ProteinGMax != nil {
				delta := int(math.Round(*view.ProteinGMax)) - *protein
				view.ProteinDeltaG = &delta
			}
		}
	}
	view.StreakDays = s.streak(ctx, userID, day)
	return view, nil
}

func (s *Service) Calendar(
	ctx context.Context,
	userID uint64,
	month string,
) ([]dto.CalendarDay, error) {
	start, err := time.ParseInLocation("2006-01", month, shanghai)
	if err != nil {
		return nil, invalidField("month", "月份格式应为 YYYY-MM")
	}
	end := start.AddDate(0, 1, -1)
	rows, err := s.repo.ListByDateRange(
		ctx,
		userID,
		start.Format("2006-01-02"),
		end.Format("2006-01-02"),
	)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	days := map[string]*dailyTotals{}
	byDate := make(map[string]*dto.CalendarDay)
	order := make([]string, 0)
	stickerIDs := make(map[string]map[uint64]struct{})
	for i := range rows {
		date := normalizeDate(rows[i].CheckinDate)
		day, ok := byDate[date]
		if !ok {
			days[date] = &dailyTotals{}
			day = &dto.CalendarDay{Date: date}
			byDate[date] = day
			order = append(order, date)
		}
		day.CheckinCount++
		days[date].add(rows[i])
		day.CaloriesKnown = days[date].food && !days[date].missingCalories
		day.NutritionStatus = days[date].status()
		day.TotalCaloriesMin, day.TotalCaloriesMax = days[date].caloriesMin, days[date].caloriesMax
		if stickerIDs[date] == nil {
			stickerIDs[date] = make(map[uint64]struct{})
		}
		for _, item := range rows[i].Items {
			if item.StickerFileID != nil {
				stickerIDs[date][*item.StickerFileID] = struct{}{}
				if day.CoverFileID == nil {
					id := *item.StickerFileID
					day.CoverFileID = &id
				}
			}
		}
		if day.CoverFileID == nil {
			day.CoverFileID = rows[i].OriginalFileID
		}
	}
	result := make([]dto.CalendarDay, 0, len(order))
	for _, date := range order {
		byDate[date].StickerCount = len(stickerIDs[date])
		result = append(result, *byDate[date])
	}
	return result, nil
}

func (s *Service) BackfillSticker(
	ctx context.Context,
	userID, originalFileID, stickerID uint64,
) error {
	if err := s.repo.AttachStickerToItems(ctx, userID, originalFileID, stickerID, s.now()); err != nil {
		return apperr.ErrInternal.WithCause(err)
	}
	return nil
}

func (s *Service) CheckinStats(
	ctx context.Context,
	userID uint64,
	days int,
) dto.CheckinStats {
	if days <= 0 || days > 90 {
		days = 7
	}
	now := s.now().In(shanghai)
	from := now.AddDate(0, 0, -(days - 1)).Format("2006-01-02")
	to := now.Format("2006-01-02")
	rows, err := s.repo.ListByDateRange(ctx, userID, from, to)
	if err != nil {
		s.log.Warn("load checkin stats failed", "user_id", userID, "error", err)
		return dto.CheckinStats{NutritionStatus: "unavailable", Available: false, Days: days, Recent: []dto.RecentCheckin{}}
	}
	stats := dto.CheckinStats{
		NutritionStatus: "empty",
		Days:            days,
		Recent:          make([]dto.RecentCheckin, 0, 5),
	}
	if len(rows) == 0 {
		return stats
	}
	var combined dailyTotals
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		combined.add(row)
		rowDate := normalizeDate(row.CheckinDate)
		var entry dailyTotals
		entry.add(row)
		if !entry.food || entry.missingCalories {
			continue
		}
		if len(stats.Recent) < 5 {
			names := make([]string, 0, 5)
			for _, item := range row.Items {
				if item.Category != model.CategoryFood {
					continue
				}
				if len(names) >= 5 {
					break
				}
				name := strings.TrimSpace(item.ItemName)
				if name != "" {
					names = append(names, name)
				}
			}
			stats.Recent = append(stats.Recent, dto.RecentCheckin{
				Date:             rowDate,
				Meal:             row.Meal,
				TotalCaloriesMin: entry.caloriesMin,
				TotalCaloriesMax: entry.caloriesMax,
				Items:            names,
			})
		}
	}
	stats.Available = combined.food
	stats.NutritionStatus = combined.status()
	stats.CheckinDays = len(combined.dates)
	if combined.food && !combined.missingCalories {
		avgMin, avgMax := combined.caloriesMin/stats.CheckinDays, combined.caloriesMax/stats.CheckinDays
		stats.AvgCaloriesMin, stats.AvgCaloriesMax = &avgMin, &avgMax
	}
	if combined.proteinMax != nil {
		avg := math.Round(*combined.proteinMax/float64(stats.CheckinDays)*10) / 10
		stats.AvgProteinG = &avg
	}
	return stats
}

func (s *Service) SaveLayout(
	ctx context.Context,
	userID, checkinID uint64,
	req dto.LayoutRequest,
) (*dto.CheckinView, error) {
	updates := make([]repository.LayoutUpdate, 0, len(req.Items))
	for _, item := range req.Items {
		updates = append(updates, repository.LayoutUpdate{
			ItemID:    item.ItemID,
			PositionX: item.PositionX,
			PositionY: item.PositionY,
			Scale:     item.Scale,
			Rotation:  item.Rotation,
			ZIndex:    item.ZIndex,
		})
	}
	if err := s.repo.UpdateLayout(ctx, userID, checkinID, updates, s.now()); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, apperr.ErrFoodItemLayoutInvalid
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return s.Get(ctx, userID, checkinID)
}

func (s *Service) verify(ctx context.Context, userID uint64, token string) (*tokenPayload, error) {
	payload, err := s.signer.verify(strings.TrimSpace(token), s.now())
	if err != nil || payload.UserID != userID || payload.SessionID == "" || payload.Privacy != privacy.Token(ctx) {
		return nil, apperr.ErrFoodRecognitionExpired
	}
	return payload, nil
}

func (s *Service) viewFromPayload(
	payload tokenPayload,
	sticker *filedto.StickerView,
) (*dto.RecognitionView, error) {
	token, err := s.signer.sign(payload)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	items := make([]dto.RecognitionItem, 0, len(payload.Items))
	for _, item := range payload.Items {
		view := dto.RecognitionItem{
			ItemKey:       item.ItemKey,
			Name:          item.Name,
			Category:      item.Category,
			PortionValue:  item.PortionValue,
			PortionUnit:   item.PortionUnit,
			CaloriesMin:   item.CaloriesMin,
			CaloriesMax:   item.CaloriesMax,
			ProteinGMin:   item.ProteinGMin,
			ProteinGMax:   item.ProteinGMax,
			CarbsGMin:     item.CarbsGMin,
			CarbsGMax:     item.CarbsGMax,
			FatGMin:       item.FatGMin,
			FatGMax:       item.FatGMax,
			Confidence:    item.Confidence,
			Basis:         item.Basis,
			SourceType:    item.SourceType,
			SourceRef:     item.SourceRef,
			StickerFileID: item.StickerFileID,
		}
		if sticker != nil && view.StickerFileID != nil {
			view.StickerStatus = sticker.Status
		}
		items = append(items, view)
	}
	totals := totalsFromTokenItems(payload.Items)
	return &dto.RecognitionView{
		Reference: payload.SessionID, RecognitionToken: token,
		ExpiresIn:             payload.ExpiresAt - s.now().Unix(),
		Items:                 items,
		TotalCaloriesMin:      totals.caloriesMin,
		TotalCaloriesMax:      totals.caloriesMax,
		ProteinGMin:           totals.proteinMin,
		ProteinGMax:           totals.proteinMax,
		CarbsGMin:             totals.carbsMin,
		CarbsGMax:             totals.carbsMax,
		FatGMin:               totals.fatMin,
		FatGMax:               totals.fatMax,
		Assumptions:           payload.Assumptions,
		NeedsClarification:    payload.NeedsClarification,
		ClarificationQuestion: payload.ClarificationQuestion,
	}, nil
}

func applyCorrection(item *tokenItem, correction dto.CorrectionItem) (bool, error) {
	changed := false
	name := strings.TrimSpace(correction.Name)
	if name == "" || (correction.Category == model.CategoryFood && (name != item.Name || (correction.PortionUnit != nil && valueOf(correction.PortionUnit) != valueOf(item.PortionUnit)))) {
		return false, invalidField("name", "更改食物或单位需要重新识别或手动录入")
	}
	if name != item.Name {
		item.Name = name
		changed = true
	}
	if correction.Category != item.Category {
		if correction.Category == model.CategoryNonFood {
			item.Category = model.CategoryNonFood
			item.Basis = "非食物，不计营养"
			item.Confidence = nil
			item.CaloriesMin = nil
			item.CaloriesMax = nil
			item.ProteinGMin = nil
			item.ProteinGMax = nil
			item.CarbsGMin = nil
			item.CarbsGMax = nil
			item.FatGMin = nil
			item.FatGMax = nil
			changed = true
		} else {
			return false, apperr.ErrFoodImageRequired.WithCause(
				fmt.Errorf("non_food 修正为 food 需要重新识别"),
			)
		}
	}
	if correction.PortionValue != nil {
		value := *correction.PortionValue
		if value <= 0 {
			return false, invalidField("portion_value", "份量必须大于 0")
		}
		oldUnit := strings.TrimSpace(valueOf(item.PortionUnit))
		unit := oldUnit
		if correction.PortionUnit != nil {
			unit = strings.TrimSpace(*correction.PortionUnit)
		}
		if unit != "" && oldUnit != "" && unit != oldUnit {
			return false, invalidField("portion_unit", "份量单位变化需要重新识别")
		}
		if item.Category == model.CategoryFood {
			if item.PortionValue == nil || *item.PortionValue <= 0 {
				return false, invalidField("portion_value", "原识别结果缺少可缩放份量")
			}
		}
		if item.Category == model.CategoryFood && value != *item.PortionValue {
			ratio := value / *item.PortionValue
			item.Basis = fmt.Sprintf("%s（按 %g → %g %s 等比换算）", strings.SplitN(item.Basis, "（按 ", 2)[0], *item.PortionValue, value, unit)
			item.CaloriesMin = scaleInt(item.CaloriesMin, ratio)
			item.CaloriesMax = scaleInt(item.CaloriesMax, ratio)
			item.ProteinGMin = scaleFloat(item.ProteinGMin, ratio)
			item.ProteinGMax = scaleFloat(item.ProteinGMax, ratio)
			item.CarbsGMin = scaleFloat(item.CarbsGMin, ratio)
			item.CarbsGMax = scaleFloat(item.CarbsGMax, ratio)
			item.FatGMin = scaleFloat(item.FatGMin, ratio)
			item.FatGMax = scaleFloat(item.FatGMax, ratio)
			changed = true
		}
		item.PortionValue = &value
		if unit != "" {
			item.PortionUnit = &unit
		}
	}
	return changed, nil
}

type totals struct {
	caloriesMin, caloriesMax int
	proteinMin, proteinMax   *float64
	carbsMin, carbsMax       *float64
	fatMin, fatMax           *float64
}

// Aggregate confirmed items, including historical rows which may have partial
// macro totals. If any food lacks a nutrient the total for that nutrient is unknown.
type dailyTotals struct {
	totals
	records, food, missingCalories bool
	dates                          map[string]bool
}

func (d *dailyTotals) add(c model.FoodCheckin) {
	d.records = true
	for _, i := range c.Items {
		if i.Category != model.CategoryFood {
			continue
		}
		if d.dates == nil {
			d.dates = map[string]bool{}
		}
		d.dates[normalizeDate(c.CheckinDate)] = true
		d.addPair(&d.proteinMin, &d.proteinMax, i.ProteinGMin, i.ProteinGMax)
		d.addPair(&d.carbsMin, &d.carbsMax, i.CarbsGMin, i.CarbsGMax)
		d.addPair(&d.fatMin, &d.fatMax, i.FatGMin, i.FatGMax)
		if i.CaloriesMin == nil || i.CaloriesMax == nil {
			d.missingCalories = true
		} else {
			d.caloriesMin += *i.CaloriesMin
			d.caloriesMax += *i.CaloriesMax
		}
		d.food = true
	}
}

func (d *dailyTotals) addPair(lo, hi **float64, a, b *float64) {
	if a == nil || b == nil || (d.food && *lo == nil) {
		*lo = nil
		*hi = nil
		return
	}
	addOptional(lo, a)
	addOptional(hi, b)
}

func (d dailyTotals) status() string {
	if !d.records {
		return "empty"
	}
	if !d.food {
		return "photo_only"
	}
	if d.missingCalories || d.proteinMin == nil || d.carbsMin == nil || d.fatMin == nil {
		return "partial"
	}
	return "complete"
}

func totalsFromItems(items []model.FoodItem) totals {
	var d dailyTotals
	d.add(model.FoodCheckin{Items: items})
	return d.totals
}

func totalsFromTokenItems(items []tokenItem) totals {
	rows := make([]model.FoodItem, 0, len(items))
	for _, i := range items {
		rows = append(rows, model.FoodItem{Category: i.Category, CaloriesMin: i.CaloriesMin, CaloriesMax: i.CaloriesMax,
			ProteinGMin: i.ProteinGMin, ProteinGMax: i.ProteinGMax, CarbsGMin: i.CarbsGMin, CarbsGMax: i.CarbsGMax, FatGMin: i.FatGMin, FatGMax: i.FatGMax})
	}
	return totalsFromItems(rows)
}

func toCheckinView(checkin *model.FoodCheckin) *dto.CheckinView {
	nutrients := totalsFromItems(checkin.Items)
	items := make([]dto.CheckinItemView, 0, len(checkin.Items))
	for _, item := range checkin.Items {
		items = append(items, dto.CheckinItemView{
			ID:            item.ID,
			ItemKey:       item.ItemKey,
			Name:          item.ItemName,
			Category:      item.Category,
			StickerFileID: item.StickerFileID,
			PortionValue:  item.PortionValue,
			PortionUnit:   item.PortionUnit,
			CaloriesMin:   item.CaloriesMin,
			CaloriesMax:   item.CaloriesMax,
			ProteinGMin:   item.ProteinGMin,
			ProteinGMax:   item.ProteinGMax,
			CarbsGMin:     item.CarbsGMin,
			CarbsGMax:     item.CarbsGMax,
			FatGMin:       item.FatGMin,
			FatGMax:       item.FatGMax,
			Confidence:    item.Confidence,
			Source:        item.Source,
			PositionX:     item.PositionX,
			PositionY:     item.PositionY,
			Scale:         item.Scale,
			Rotation:      item.Rotation,
			ZIndex:        item.ZIndex,
		})
	}
	return &dto.CheckinView{
		ID:               checkin.ID,
		Meal:             checkin.Meal,
		OccurredAt:       checkin.OccurredAt,
		CheckinDate:      normalizeDate(checkin.CheckinDate),
		TotalCaloriesMin: nutrients.caloriesMin,
		TotalCaloriesMax: nutrients.caloriesMax,
		ProteinGMin:      nutrients.proteinMin,
		ProteinGMax:      nutrients.proteinMax,
		CarbsGMin:        nutrients.carbsMin,
		CarbsGMax:        nutrients.carbsMax,
		FatGMin:          nutrients.fatMin,
		FatGMax:          nutrients.fatMax,
		OriginalFileID:   checkin.OriginalFileID,
		Items:            items,
	}
}

func (s *Service) streak(ctx context.Context, userID uint64, day time.Time) int {
	dates, err := s.repo.ListDates(ctx, userID, day.Format("2006-01-02"), 400)
	if err != nil {
		s.log.Warn("load checkin dates failed", "user_id", userID, "error", err)
		return 0
	}
	present := make(map[string]struct{}, len(dates))
	for _, date := range dates {
		present[normalizeDate(date)] = struct{}{}
	}
	streak := 0
	for {
		key := day.Format("2006-01-02")
		if _, ok := present[key]; !ok {
			return streak
		}
		streak++
		day = day.AddDate(0, 0, -1)
	}
}

func addOptional(target **float64, value *float64) {
	if value == nil {
		return
	}
	if *target == nil {
		copy := *value
		*target = &copy
		return
	}
	sum := math.Round((**target+*value)*10) / 10
	*target = &sum
}

func scaleInt(value *int, ratio float64) *int {
	if value == nil {
		return nil
	}
	scaled := int(math.Round(float64(*value) * ratio))
	return &scaled
}

func scaleFloat(value *float64, ratio float64) *float64 {
	if value == nil {
		return nil
	}
	scaled := math.Round(*value*ratio*10) / 10
	return &scaled
}

func defaultFloat(value, fallback float64) float64 {
	if value == 0 {
		return fallback
	}
	return value
}

func valueOf(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func invalidField(field, message string) *apperr.Error {
	return apperr.ErrInvalidInput.WithFields([]apperr.FieldError{
		{Field: field, Message: message},
	})
}

func requestID(ctx context.Context) string {
	if value, ok := ctx.Value(requestIDKey{}).(string); ok {
		return value
	}
	return ""
}

type requestIDKey struct{}

func normalizeDate(value string) string {
	if len(value) >= 10 && value[4] == '-' && value[7] == '-' {
		return value[:10]
	}
	return value
}
