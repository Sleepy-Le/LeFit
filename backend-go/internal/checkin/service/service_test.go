package service

import (
	"context"
	"errors"
	profiledto "lefit/backend/internal/profile/dto"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/checkin/dto"
	"lefit/backend/internal/checkin/model"
	"lefit/backend/internal/checkin/repository"
	"lefit/backend/internal/common/apperr"
	filedto "lefit/backend/internal/file/dto"
	filemodel "lefit/backend/internal/file/model"
)

type fakeRepo struct {
	checkins []model.FoodCheckin
	nextID   uint64
	preview  repository.Preview
	consumed bool
}

func (f *fakeRepo) Create(_ context.Context, checkin *model.FoodCheckin, items []model.FoodItem, p *repository.Preview) error {
	if p != nil {
		if f.consumed || *p != f.preview {
			return repository.ErrStale
		}
		f.consumed = true
	}
	for i := range f.checkins {
		if f.checkins[i].UserID == checkin.UserID && f.checkins[i].RequestID == checkin.RequestID {
			return repository.ErrDuplicateRequest
		}
	}
	f.nextID++
	checkin.ID = f.nextID
	for i := range items {
		items[i].ID = uint64(i + 1)
		items[i].CheckinID = checkin.ID
	}
	checkin.Items = items
	f.checkins = append(f.checkins, *checkin)
	return nil
}

func (f *fakeRepo) FindByRequestID(_ context.Context, userID uint64, requestID string) (*model.FoodCheckin, error) {
	for i := range f.checkins {
		if f.checkins[i].UserID == userID && f.checkins[i].RequestID == requestID {
			copy := f.checkins[i]
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (f *fakeRepo) Get(_ context.Context, userID, checkinID uint64) (*model.FoodCheckin, error) {
	for i := range f.checkins {
		if f.checkins[i].ID == checkinID && f.checkins[i].UserID == userID {
			copy := f.checkins[i]
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (f *fakeRepo) ListByDate(_ context.Context, userID uint64, date string) ([]model.FoodCheckin, error) {
	result := make([]model.FoodCheckin, 0)
	for i := range f.checkins {
		if f.checkins[i].UserID == userID && f.checkins[i].CheckinDate == date {
			result = append(result, f.checkins[i])
		}
	}
	return result, nil
}

func (f *fakeRepo) ListByDateRange(_ context.Context, userID uint64, from, to string) ([]model.FoodCheckin, error) {
	result := make([]model.FoodCheckin, 0)
	for i := range f.checkins {
		date := f.checkins[i].CheckinDate
		if f.checkins[i].UserID == userID && date >= from && date <= to {
			result = append(result, f.checkins[i])
		}
	}
	return result, nil
}

func (f *fakeRepo) ListDates(_ context.Context, userID uint64, to string, limit int) ([]string, error) {
	seen := make(map[string]struct{})
	result := make([]string, 0)
	for i := len(f.checkins) - 1; i >= 0; i-- {
		row := f.checkins[i]
		if row.UserID != userID || row.CheckinDate > to {
			continue
		}
		if _, ok := seen[row.CheckinDate]; ok {
			continue
		}
		seen[row.CheckinDate] = struct{}{}
		result = append(result, row.CheckinDate)
		if len(result) >= limit {
			break
		}
	}
	return result, nil
}

func (f *fakeRepo) AttachStickerToItems(
	_ context.Context, _, _, _ uint64, _ time.Time,
) error {
	return nil
}

func (f *fakeRepo) UpdateLayout(
	_ context.Context,
	userID, checkinID uint64,
	updates []repository.LayoutUpdate,
	_ time.Time,
) error {
	for i := range f.checkins {
		if f.checkins[i].ID != checkinID || f.checkins[i].UserID != userID {
			continue
		}
		for _, update := range updates {
			found := false
			for j := range f.checkins[i].Items {
				if f.checkins[i].Items[j].ID == update.ItemID {
					found = true
					f.checkins[i].Items[j].PositionX = update.PositionX
					f.checkins[i].Items[j].PositionY = update.PositionY
					f.checkins[i].Items[j].Scale = update.Scale
					f.checkins[i].Items[j].Rotation = update.Rotation
					f.checkins[i].Items[j].ZIndex = update.ZIndex
				}
			}
			if !found {
				return repository.ErrNotFound
			}
		}
		return nil
	}
	return repository.ErrNotFound
}

type fakeAI struct {
	result ai.VisionRecognitionResult
	err    error
	calls  int
	last   ai.VisionRecognitionRequest
}

func (f *fakeAI) RecognizeFood(
	_ context.Context,
	payload ai.VisionRecognitionRequest,
) (*ai.VisionRecognitionResult, error) {
	f.calls++
	f.last = payload
	if f.err != nil {
		return nil, f.err
	}
	return &f.result, nil
}

type fakeFiles struct {
	sticker     *filedto.StickerView
	ensureCalls int
	ownErr      error
}

func (f *fakeFiles) RequireVisionImage(
	_ context.Context, _ uint64, fileID uint64,
) (*filemodel.File, error) {
	return &filemodel.File{
		ID: fileID, MimeType: "image/jpeg", Width: 800, Height: 600, Status: filemodel.StatusReady,
	}, nil
}

func (f *fakeFiles) EnsureSticker(
	_ context.Context, _, _ uint64, _ string,
) (*filedto.StickerView, error) {
	f.ensureCalls++
	return f.sticker, nil
}

func (f *fakeFiles) OwnsSticker(_ context.Context, _, _, _ uint64) error {
	return f.ownErr
}

func (f *fakeFiles) StickerReady(_ context.Context, _, _ uint64) (bool, error) {
	return true, nil
}

type fakeTargets struct {
	calories *int
	protein  *int
}

func (f *fakeTargets) DailyTargets(context.Context, uint64) (profiledto.DailyTargets, error) {
	return profiledto.DailyTargets{Calories: f.calories, Protein: f.protein}, nil
}

func intPtr(value int) *int           { return &value }
func floatPtr(value float64) *float64 { return &value }
func strPtr(value string) *string     { return &value }

func newService(t *testing.T) (*Service, *fakeRepo, *fakeAI, *fakeFiles) {
	t.Helper()
	repo := &fakeRepo{}
	aiClient := &fakeAI{result: ai.VisionRecognitionResult{
		Items: []ai.VisionItem{
			{
				ItemKey: "0", Name: "米饭", Category: "food",
				PortionValue: floatPtr(150), PortionUnit: strPtr("g"),
				CaloriesMin: intPtr(170), CaloriesMax: intPtr(200),
				ProteinGMin: floatPtr(3.5), ProteinGMax: floatPtr(4.5),
				Confidence: floatPtr(0.82), Basis: "按熟米饭估算",
				SourceType: "model_estimate",
			},
			{
				ItemKey: "1", Name: "水杯", Category: "non_food",
				Confidence: floatPtr(0.7),
			},
		},
		TotalCaloriesMin: 170,
		TotalCaloriesMax: 200,
		ProteinGMin:      floatPtr(3.5),
		ProteinGMax:      floatPtr(4.5),
		Assumptions:      []string{"未识别到烹饪用油"},
		Model:            "qwen-vl-max",
	}}
	files := &fakeFiles{sticker: &filedto.StickerView{FileID: 88, Status: filemodel.StatusPending}}
	svc := New(repo, aiClient, files, &fakeTargets{}, Options{
		TokenSecret: "test-secret-at-least-32-characters",
		TokenTTL:    10 * time.Minute,
	}, nil)
	svc.now = func() time.Time {
		return time.Date(2026, 12, 4, 12, 0, 0, 0, shanghai)
	}
	return svc, repo, aiClient, files
}

func TestRecognizeSignsTokenAndAttachesSticker(t *testing.T) {
	svc, repo, aiClient, files := newService(t)

	view, err := svc.Recognize(context.Background(), 7, dto.RecognizeRequest{FileID: 11})

	require.NoError(t, err)
	require.Len(t, view.Items, 2)
	require.Equal(t, uint64(88), *view.Items[0].StickerFileID)
	require.Equal(t, filemodel.StatusPending, view.Items[0].StickerStatus)
	require.NotEmpty(t, view.RecognitionToken)
	require.Equal(t, 170, view.TotalCaloriesMin)
	require.Equal(t, 1, aiClient.calls)
	require.Equal(t, 1, files.ensureCalls)
	require.Empty(t, repo.checkins)
}

func TestRecalculatePortionDoesNotCallVision(t *testing.T) {
	svc, repo, aiClient, _ := newService(t)
	first, err := svc.Recognize(context.Background(), 7, dto.RecognizeRequest{FileID: 11})
	require.NoError(t, err)

	second, err := svc.Recalculate(context.Background(), 7, dto.RecalculateRequest{
		RecognitionToken: first.RecognitionToken,
		Items: []dto.CorrectionItem{
			{
				ItemKey: "0", Name: "米饭", Category: "food",
				PortionValue: floatPtr(300), PortionUnit: strPtr("g"),
			},
		},
	})

	require.NoError(t, err)
	require.Equal(t, 1, aiClient.calls)
	require.Equal(t, 340, second.TotalCaloriesMin)
	require.Equal(t, 400, second.TotalCaloriesMax)
	require.Equal(t, 300.0, *second.Items[0].PortionValue)
	require.NotEqual(t, first.RecognitionToken, second.RecognitionToken)
	require.Empty(t, repo.checkins)
}

func TestConfirmUsesShanghaiDateAndExcludesNonFood(t *testing.T) {
	svc, repo, _, _ := newService(t)
	first, err := svc.Recognize(context.Background(), 7, dto.RecognizeRequest{FileID: 11})
	require.NoError(t, err)

	view, err := svc.Confirm(context.Background(), 7, dto.ConfirmRequest{
		RequestID:        "0f4f7a5e-6a0b-4f1e-9f0e-5f0c2f6a9b11",
		Meal:             "lunch",
		OccurredAt:       time.Date(2026, 12, 4, 11, 30, 0, 0, shanghai),
		RecognitionToken: first.RecognitionToken,
		Items: []dto.ConfirmItem{
			{
				ItemKey: "0", Name: "米饭", Category: "food",
				PortionValue: floatPtr(150), PortionUnit: strPtr("g"),
				StickerFileID: uint64Ptr(88), PositionX: 0.4, PositionY: 0.5,
				Scale: 1, Rotation: 0, ZIndex: 1,
			},
			{
				ItemKey: "1", Name: "水杯", Category: "non_food",
				StickerFileID: uint64Ptr(88), PositionX: 0.6, PositionY: 0.5,
				Scale: 1, Rotation: 0, ZIndex: 2,
			},
		},
	})

	require.NoError(t, err)
	require.Equal(t, "2026-12-04", view.CheckinDate)
	require.Equal(t, 170, view.TotalCaloriesMin)
	require.Equal(t, 2, len(view.Items))
	require.Nil(t, view.Items[1].CaloriesMin)
	require.Len(t, repo.checkins, 1)

	replay, err := svc.Confirm(context.Background(), 7, dto.ConfirmRequest{
		RequestID:        "0f4f7a5e-6a0b-4f1e-9f0e-5f0c2f6a9b11",
		Meal:             "lunch",
		OccurredAt:       time.Date(2026, 12, 4, 11, 30, 0, 0, shanghai),
		RecognitionToken: first.RecognitionToken,
		Items: []dto.ConfirmItem{
			{
				ItemKey: "0", Name: "米饭", Category: "food",
				PortionValue: floatPtr(150), PortionUnit: strPtr("g"),
				PositionX: 0.4, PositionY: 0.5, Scale: 1,
			},
		},
	})
	require.NoError(t, err)
	require.Equal(t, view.ID, replay.ID)
	require.Len(t, repo.checkins, 1)
}

func TestConfirmRejectsExpiredToken(t *testing.T) {
	svc, _, _, _ := newService(t)
	first, err := svc.Recognize(context.Background(), 7, dto.RecognizeRequest{FileID: 11})
	require.NoError(t, err)
	svc.now = func() time.Time { return time.Date(2026, 12, 4, 12, 11, 0, 0, shanghai) }

	_, err = svc.Recalculate(context.Background(), 7, dto.RecalculateRequest{
		RecognitionToken: first.RecognitionToken,
		Items:            []dto.CorrectionItem{{ItemKey: "0", Name: "米饭", Category: "food"}},
	})
	requireAppErr(t, err, apperr.ErrFoodRecognitionExpired)
}

func TestSummaryAggregatesAndStreak(t *testing.T) {
	svc, repo, _, _ := newService(t)
	repo.checkins = []model.FoodCheckin{
		{
			ID: 1, UserID: 7, RequestID: "a", CheckinDate: "2026-12-04",
			TotalCaloriesMin: 500, TotalCaloriesMax: 600,
			ProteinGMax: floatPtr(30),
			Items: []model.FoodItem{
				{Category: model.CategoryFood, CaloriesMin: intPtr(500), CaloriesMax: intPtr(600), StickerFileID: uint64Ptr(88)},
				{Category: model.CategoryNonFood, StickerFileID: uint64Ptr(88)},
			},
		},
		{
			ID: 2, UserID: 7, RequestID: "b", CheckinDate: "2026-12-03",
			TotalCaloriesMin: 700, TotalCaloriesMax: 800,
			ProteinGMax: floatPtr(40),
		},
	}
	targets := &fakeTargets{calories: intPtr(1800), protein: intPtr(120)}
	svc.profiles = targets

	summary, err := svc.Summary(context.Background(), 7, "2026-12-04")

	require.NoError(t, err)
	require.Equal(t, 1, summary.CheckinCount)
	require.Equal(t, 500, summary.TotalCaloriesMin)
	require.Equal(t, 600, summary.TotalCaloriesMax)
	require.Equal(t, 1, summary.StickerCount)
	require.Equal(t, 1, summary.NonFoodCount)
	require.Equal(t, 2, summary.StreakDays)
	require.Equal(t, -1200, *summary.CalorieDeltaKcal)
}

func TestSaveLayoutRejectsUnknownItem(t *testing.T) {
	svc, repo, _, _ := newService(t)
	repo.checkins = []model.FoodCheckin{{ID: 1, UserID: 7, Items: []model.FoodItem{{ID: 2}}}}

	_, err := svc.SaveLayout(context.Background(), 7, 1, dto.LayoutRequest{
		Items: []dto.LayoutItem{{ItemID: 99, PositionX: 0.5, PositionY: 0.5, Scale: 1}},
	})
	requireAppErr(t, err, apperr.ErrFoodItemLayoutInvalid)
}

func TestCheckinStatsReturnsEmptyAvailability(t *testing.T) {
	svc, _, _, _ := newService(t)

	stats := svc.CheckinStats(context.Background(), 7, 7)

	require.False(t, stats.Available)
	require.Equal(t, 7, stats.Days)
	require.Empty(t, stats.Recent)
}

func uint64Ptr(value uint64) *uint64 { return &value }

func requireAppErr(t *testing.T, err error, target *apperr.Error) {
	t.Helper()
	var typed *apperr.Error
	require.True(t, errors.As(err, &typed))
	require.Equal(t, target.Key, typed.Key)
}

func TestConfirmSplitsDaysInShanghaiTimezone(t *testing.T) {
	svc, _, _, _ := newService(t)
	svc.now = func() time.Time {
		return time.Date(2026, 12, 5, 12, 0, 0, 0, shanghai)
	}
	rec, err := svc.Recognize(context.Background(), 7, dto.RecognizeRequest{FileID: 11})
	require.NoError(t, err)
	item := rec.Items[0]
	base := dto.ConfirmItem{
		ItemKey: item.ItemKey, Name: item.Name, Category: item.Category,
		PortionValue: item.PortionValue, PortionUnit: item.PortionUnit,
		PositionX: 0.5, PositionY: 0.5, Scale: 1,
	}
	before := base
	before.ItemKey = item.ItemKey
	after := base
	for _, tc := range []struct {
		requestID string
		at        time.Time
		want      string
	}{
		{"a36f4cbc-4f9b-4f9c-9d1e-1b7b2c3d4e5f", time.Date(2026, 12, 4, 23, 59, 0, 0, shanghai), "2026-12-04"},
		{"b36f4cbc-4f9b-4f9c-9d1e-1b7b2c3d4e5f", time.Date(2026, 12, 5, 0, 1, 0, 0, shanghai), "2026-12-05"},
	} {
		rec, err = svc.Recognize(context.Background(), 7, dto.RecognizeRequest{FileID: 11})
		require.NoError(t, err)
		view, err := svc.Confirm(context.Background(), 7, dto.ConfirmRequest{
			RequestID:        tc.requestID,
			Meal:             "lunch",
			OccurredAt:       tc.at,
			RecognitionToken: rec.RecognitionToken,
			Items:            []dto.ConfirmItem{before, {ItemKey: "1", Name: "水杯", Category: "non_food", Scale: 1}},
		})
		require.NoError(t, err)
		require.Equal(t, tc.want, view.CheckinDate)
		before = after
	}
}

func (f *fakeTargets) InvalidateAIContext(context.Context, uint64) {}
func (f *fakeRepo) BeginPreview(_ context.Context, p repository.Preview) error {
	f.preview = p
	f.consumed = false
	return nil
}
func (f *fakeRepo) AdvancePreview(_ context.Context, p repository.Preview) error {
	if f.consumed || f.preview.Session != p.Session || p.Revision <= f.preview.Revision {
		return repository.ErrStale
	}
	f.preview = p
	return nil
}
func (f *fakeRepo) Edit(_ context.Context, u, id uint64, fn func(*model.FoodCheckin) error) error {
	for i, r := range f.checkins {
		if r.UserID == u && r.ID == id {
			return fn(&f.checkins[i])
		}
	}
	return repository.ErrNotFound
}
func (f *fakeRepo) Delete(_ context.Context, u, id uint64) error {
	for i, r := range f.checkins {
		if r.UserID == u && r.ID == id {
			f.checkins = append(f.checkins[:i], f.checkins[i+1:]...)
			return nil
		}
	}
	return repository.ErrNotFound
}

func TestPreviewCorrectionsAndClarification(t *testing.T) {
	ctx := context.Background()
	svc, repo, client, files := newService(t)
	sample := client.result
	question := "是什么食物？"
	client.result = ai.VisionRecognitionResult{NeedsClarification: true, ClarificationQuestion: &question}
	for _, desc := range []string{"", "不知道"} {
		ask, err := svc.Recognize(ctx, 7, dto.RecognizeRequest{FileID: 11, Question: desc})
		require.NoError(t, err)
		_, err = svc.Confirm(ctx, 7, dto.ConfirmRequest{RecognitionToken: ask.RecognitionToken})
		requireAppErr(t, err, apperr.ErrFoodRecognitionExpired)
	}
	client.result = sample
	view, err := svc.Recognize(ctx, 7, dto.RecognizeRequest{FileID: 11, Question: "是米饭"})
	require.NoError(t, err)
	require.Equal(t, "是米饭", client.last.Question)
	require.Equal(t, uint64(11), client.last.FileID)
	recalc := func(user uint64, i dto.CorrectionItem) (*dto.RecognitionView, error) {
		return svc.Recalculate(ctx, user, dto.RecalculateRequest{RecognitionToken: view.RecognitionToken, Items: []dto.CorrectionItem{i}})
	}
	for _, i := range []dto.CorrectionItem{
		{ItemKey: "0", Name: "牛肉", Category: "food", PortionUnit: strPtr("g")},
		{ItemKey: "0", Name: "米饭", Category: "food", PortionUnit: strPtr("杯")},
		{ItemKey: "1", Name: "水杯", Category: "food"},
		{ItemKey: "42", Name: "米饭", Category: "food"},
	} {
		_, err := recalc(7, i)
		require.Error(t, err)
	}
	cup := dto.CorrectionItem{ItemKey: "0", Name: "盘子", Category: "non_food"}
	_, err = recalc(8, cup)
	requireAppErr(t, err, apperr.ErrFoodRecognitionExpired)
	result, err := recalc(7, cup)
	require.NoError(t, err)
	require.Nil(t, result.Items[0].CaloriesMax)
	require.Nil(t, result.ProteinGMax)
	require.Equal(t, 0, result.TotalCaloriesMax)
	r := dto.ConfirmRequest{RecognitionToken: result.RecognitionToken, OccurredAt: svc.now(), Meal: "lunch", RequestID: "photo"}
	for _, i := range result.Items {
		r.Items = append(r.Items, dto.ConfirmItem{ItemKey: i.ItemKey, Name: i.Name, Category: i.Category, PortionValue: i.PortionValue, PortionUnit: i.PortionUnit, Scale: 1})
	}
	files.ownErr = apperr.ErrFoodStickerNotFound
	_, err = svc.Confirm(ctx, 7, r)
	requireAppErr(t, err, apperr.ErrFoodStickerNotFound)
	files.ownErr = nil
	_, err = svc.Confirm(ctx, 7, r)
	require.NoError(t, err)
	require.Len(t, repo.checkins, 1)
	summary, err := svc.Summary(ctx, 7, "2026-12-04")
	require.NoError(t, err)
	require.Equal(t, "photo_only", summary.NutritionStatus)
	require.False(t, svc.CheckinStats(ctx, 7, 7).Available)
	svc.now = func() time.Time { return time.Date(2026, 12, 4, 13, 0, 0, 0, shanghai) }
	_, err = svc.Confirm(ctx, 7, r)
	requireAppErr(t, err, apperr.ErrFoodRecognitionExpired)
}

type observedTargets struct {
	fakeTargets
	ids []uint64
}

func (o *observedTargets) InvalidateAIContext(_ context.Context, u uint64) { o.ids = append(o.ids, u) }

func TestManualValidationTotalsAndInvalidation(t *testing.T) {
	svc, _, client, _ := newService(t)
	targets := &observedTargets{}
	svc.profiles = targets
	ctx := context.Background()
	zero := floatPtr(0)
	i := dto.EntryItem{Name: "水", Category: "food", PortionValue: floatPtr(1), PortionUnit: strPtr("杯"), CaloriesMin: intPtr(0), CaloriesMax: intPtr(0), ProteinGMin: zero, ProteinGMax: zero, CarbsGMin: zero, CarbsGMax: zero, FatGMin: zero, FatGMax: zero}
	req := dto.EntryRequest{RequestID: "water", Meal: "lunch", OccurredAt: svc.now(), Items: []dto.EntryItem{i}}
	for _, change := range []func(*dto.EntryItem){
		func(i *dto.EntryItem) { i.CaloriesMin = intPtr(-1) },
		func(i *dto.EntryItem) { i.ProteinGMin = nil },
		func(i *dto.EntryItem) { i.FatGMin = floatPtr(2) },
		func(i *dto.EntryItem) { i.PortionValue = floatPtr(0) },
		func(i *dto.EntryItem) { i.Name = " " },
		func(i *dto.EntryItem) { i.Category = "non_food" },
	} {
		req.Items[0] = i
		change(&req.Items[0])
		_, err := svc.SaveEntry(ctx, 7, 0, req)
		require.Error(t, err)
	}
	req.Items[0] = i
	saved, err := svc.SaveEntry(ctx, 7, 0, req)
	require.NoError(t, err)
	require.Nil(t, saved.OriginalFileID)
	require.Equal(t, model.SourceManual, saved.Items[0].Source)
	summary, err := svc.Summary(ctx, 7, saved.CheckinDate)
	require.NoError(t, err)
	require.Equal(t, "complete", summary.NutritionStatus)
	require.Equal(t, 0.0, *summary.ProteinGMax)
	req.RequestID = "second"
	req.Items[0].ProteinGMin = floatPtr(5)
	req.Items[0].ProteinGMax = floatPtr(7)
	other, err := svc.SaveEntry(ctx, 7, 0, req)
	require.NoError(t, err)
	require.Equal(t, 7.0, *svc.CheckinStats(ctx, 7, 7).AvgProteinG)
	req.Items[0].ID = other.Items[0].ID
	req.Items[0].ProteinGMin = nil
	req.Items[0].ProteinGMax = nil
	_, err = svc.SaveEntry(ctx, 7, other.ID, req)
	require.NoError(t, err)
	require.Nil(t, svc.CheckinStats(ctx, 7, 7).AvgProteinG)
	require.NoError(t, svc.Delete(ctx, 7, saved.ID))
	require.Equal(t, []uint64{7, 7, 7, 7}, targets.ids)
	require.Zero(t, client.calls)
}

func TestLowConfidenceRequiresReview(t *testing.T) {
	for _, confidence := range []*float64{nil, floatPtr(0.3)} {
		svc, repo, client, _ := newService(t)
		client.result.Items = client.result.Items[:1]
		client.result.Items[0].Confidence = confidence
		ctx := context.Background()
		rec, err := svc.Recognize(ctx, 7, dto.RecognizeRequest{FileID: 11})
		require.NoError(t, err)
		item := rec.Items[0]
		req := dto.ConfirmRequest{RecognitionToken: rec.RecognitionToken, OccurredAt: svc.now(), RequestID: "review", Meal: "lunch", Items: []dto.ConfirmItem{{ItemKey: item.ItemKey, Name: item.Name, Category: item.Category, PortionValue: item.PortionValue, PortionUnit: item.PortionUnit, Scale: 1}}}
		_, err = svc.Confirm(ctx, 7, req)
		require.Error(t, err)
		require.Empty(t, repo.checkins)
		req.Reviewed = true
		_, err = svc.Confirm(ctx, 7, req)
		require.NoError(t, err)
		require.Len(t, repo.checkins, 1)
	}
}
