package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/pagination"
	"lefit/backend/internal/equipment/dto"
	"lefit/backend/internal/equipment/model"
	"lefit/backend/internal/equipment/repository"
	filemodel "lefit/backend/internal/file/model"
	filerepo "lefit/backend/internal/file/repository"
	"lefit/backend/internal/platform/cache"
)

const equipmentEpochKey = "lefit:cache:equipment:epoch"

type FileReader interface {
	FindByID(ctx context.Context, id uint64) (*filemodel.File, error)
}

type FileDeleter interface {
	DeleteSystem(ctx context.Context, fileID uint64) error
}

type VersionBumper interface {
	BumpVersion(ctx context.Context) error
}

type Service struct {
	repo          repository.Repository
	files         FileReader
	deleter       FileDeleter
	cache         *cache.Cache
	versionBumper VersionBumper
	categoriesTTL time.Duration
	listTTL       time.Duration
	detailTTL     time.Duration
	log           *slog.Logger
}

func New(repo repository.Repository, files FileReader, deleter FileDeleter, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{repo: repo, files: files, deleter: deleter, log: log}
}

func (s *Service) WithCache(
	cacheClient *cache.Cache,
	categoriesTTL, listTTL, detailTTL time.Duration,
) *Service {
	s.cache = cacheClient
	s.categoriesTTL = categoriesTTL
	s.listTTL = listTTL
	s.detailTTL = detailTTL
	return s
}

func (s *Service) WithKnowledgeVersionBumper(bumper VersionBumper) *Service {
	s.versionBumper = bumper
	return s
}

func (s *Service) epoch(ctx context.Context) int64 {
	if s.cache == nil {
		return 0
	}
	value, err := s.cache.GetInt64(ctx, equipmentEpochKey)
	if err != nil {
		s.log.Warn("load equipment cache epoch failed", "error", apperr.LogValue(err))
		return 0
	}
	return value
}

func (s *Service) invalidateCache(ctx context.Context) {
	if s.cache == nil {
		return
	}
	if _, err := s.cache.Incr(ctx, equipmentEpochKey); err != nil {
		s.log.Warn("invalidate equipment cache failed", "error", apperr.LogValue(err))
	}
}

func (s *Service) invalidateKnowledge(ctx context.Context) {
	if s.versionBumper == nil {
		return
	}
	if err := s.versionBumper.BumpVersion(ctx); err != nil {
		s.log.Warn("bump knowledge version after equipment change failed", "error", apperr.LogValue(err))
	}
}

func (s *Service) ListCategories(ctx context.Context) ([]dto.CategoryView, error) {
	key := fmt.Sprintf("lefit:cache:equipment:categories:v2:%s", s.revision(ctx))
	return cache.GetOrLoad(ctx, s.cache, key, s.categoriesTTL, func(
		loadCtx context.Context,
	) ([]dto.CategoryView, error) {
		rows, err := s.repo.ListCategories(loadCtx, true)
		if err != nil {
			return nil, apperr.ErrInternal.WithCause(err)
		}
		return categoryViews(rows), nil
	})
}

func (s *Service) ListAllCategories(ctx context.Context) ([]dto.CategoryView, error) {
	rows, err := s.repo.ListCategories(ctx, false)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return categoryViews(rows), nil
}

func (s *Service) CreateCategory(ctx context.Context, req dto.CategoryRequest) (*dto.CategoryView, error) {
	category := &model.Category{Name: strings.TrimSpace(req.Name), SortOrder: req.SortOrder}
	if err := s.repo.CreateCategory(ctx, category); err != nil {
		if errors.Is(err, repository.ErrCategoryNameTaken) {
			return nil, apperr.ErrEquipmentCategoryNameTaken
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	s.invalidateCache(ctx)
	return &dto.CategoryView{ID: category.ID, Name: category.Name, SortOrder: category.SortOrder}, nil
}

func (s *Service) UpdateCategory(ctx context.Context, id uint64, req dto.CategoryRequest) (*dto.CategoryView, error) {
	category := &model.Category{ID: id, Name: strings.TrimSpace(req.Name), SortOrder: req.SortOrder}
	if err := s.repo.UpdateCategory(ctx, category); err != nil {
		switch {
		case errors.Is(err, repository.ErrCategoryNotFound):
			return nil, apperr.ErrEquipmentCategoryNotFound
		case errors.Is(err, repository.ErrCategoryNameTaken):
			return nil, apperr.ErrEquipmentCategoryNameTaken
		default:
			return nil, apperr.ErrInternal.WithCause(err)
		}
	}
	s.invalidateCache(ctx)
	return &dto.CategoryView{ID: category.ID, Name: category.Name, SortOrder: category.SortOrder}, nil
}

func (s *Service) DeleteCategory(ctx context.Context, id uint64) error {
	if err := s.repo.DeleteCategory(ctx, id); err != nil {
		switch {
		case errors.Is(err, repository.ErrCategoryNotFound):
			return apperr.ErrEquipmentCategoryNotFound
		case errors.Is(err, repository.ErrCategoryInUse):
			return apperr.ErrEquipmentCategoryInUse
		default:
			return apperr.ErrInternal.WithCause(err)
		}
	}
	s.invalidateCache(ctx)
	return nil
}

func (s *Service) ListPublished(ctx context.Context, categoryID *uint64, page, size int) (*pagination.Page[dto.EquipmentCardView], error) {
	return s.Search(ctx, model.Filter{CategoryID: categoryID}, page, size)
}

func (s *Service) revision(ctx context.Context) string {
	if s.cache == nil {
		return ""
	}
	rev, err := s.repo.Revision(ctx)
	if err != nil {
		return uuid.NewString()
	}
	return fmt.Sprintf("%s:%d", rev, s.epoch(ctx))
}

func (s *Service) Search(ctx context.Context, f model.Filter, page, size int) (*pagination.Page[dto.EquipmentCardView], error) {
	page, size = pagination.Normalize(page, size)
	raw, _ := json.Marshal(f)
	key := fmt.Sprintf("lefit:cache:equipment:list:v2:%s:%x:%d:%d", s.revision(ctx), sha256.Sum256(raw), page, size)
	return cache.GetOrLoad(ctx, s.cache, key, s.listTTL, func(ctx context.Context) (*pagination.Page[dto.EquipmentCardView], error) {
		result, err := s.SearchDetails(ctx, f, page, size)
		if err != nil {
			return nil, err
		}
		cards := make([]dto.EquipmentCardView, 0, len(result.Items))
		for _, v := range result.Items {
			cards = append(cards, dto.EquipmentCardView{ID: v.ID, Name: v.Name, CategoryID: v.CategoryID, CategoryName: v.CategoryName, Summary: v.Summary, ImageFileID: v.ImageFileID})
		}
		return &pagination.Page[dto.EquipmentCardView]{Page: page, Size: size, Total: result.Total, Items: cards}, nil
	})
}

func (s *Service) SearchDetails(ctx context.Context, f model.Filter, page, size int) (*pagination.Page[dto.EquipmentDetailView], error) {
	status := model.StatusPublished
	f.Public = true
	return s.list(ctx, &status, f, page, size)
}

func (s *Service) ListAll(ctx context.Context, status *string, categoryID *uint64, page, size int) (*pagination.Page[dto.EquipmentDetailView], error) {
	return s.list(ctx, status, model.Filter{CategoryID: categoryID}, page, size)
}

func (s *Service) list(ctx context.Context, status *string, f model.Filter, page, size int) (*pagination.Page[dto.EquipmentDetailView], error) {
	page, size = pagination.Normalize(page, size)
	rows, total, err := s.repo.ListEquipment(ctx, status, f, (page-1)*size, size)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	items := make([]dto.EquipmentDetailView, 0, len(rows))
	for i := range rows {
		items = append(items, *toDetailView(&rows[i]))
	}
	return &pagination.Page[dto.EquipmentDetailView]{Page: page, Size: size, Total: total, Items: items}, nil
}

func (s *Service) GetPublished(ctx context.Context, id uint64) (*dto.EquipmentDetailView, error) {
	key := fmt.Sprintf("lefit:cache:equipment:detail:v2:%s:%d", s.revision(ctx), id)
	return cache.GetOrLoad(ctx, s.cache, key, s.detailTTL, func(
		loadCtx context.Context,
	) (*dto.EquipmentDetailView, error) {
		record, err := s.repo.FindEquipment(loadCtx, id, true)
		if errors.Is(err, repository.ErrEquipmentNotFound) {
			return nil, apperr.ErrEquipmentNotFound
		}
		if err != nil {
			return nil, apperr.ErrInternal.WithCause(err)
		}
		return toDetailView(record), nil
	})
}

func (s *Service) IsPublished(ctx context.Context, id uint64) (bool, error) {
	_, err := s.repo.FindEquipment(ctx, id, true)
	if errors.Is(err, repository.ErrEquipmentNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) GetAny(ctx context.Context, id uint64) (*dto.EquipmentDetailView, error) {
	record, err := s.repo.FindEquipment(ctx, id, false)
	if errors.Is(err, repository.ErrEquipmentNotFound) {
		return nil, apperr.ErrEquipmentNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return toDetailView(record), nil
}

func (s *Service) CreateEquipment(ctx context.Context, adminID uint64, req dto.EquipmentRequest) (*dto.EquipmentDetailView, error) {
	if err := s.validateReferences(ctx, adminID, req, nil); err != nil {
		return nil, err
	}
	equipment := equipmentFromRequest(req)
	equipment.Status = model.StatusDraft
	if err := s.repo.CreateEquipment(ctx, equipment); err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return s.GetAny(ctx, equipment.ID)
}

func (s *Service) UpdateEquipment(ctx context.Context, adminID, id uint64, req dto.EquipmentRequest) (*dto.EquipmentDetailView, error) {
	existing, err := s.GetAny(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.validateReferences(ctx, adminID, req, existing.ImageFileID); err != nil {
		return nil, err
	}
	equipment := equipmentFromRequest(req)
	equipment.ID = id
	if req.SaveAsDraft {
		equipment.Status = model.StatusDraft
	}
	if err := s.repo.UpdateEquipment(ctx, equipment); err != nil {
		if errors.Is(err, repository.ErrEquipmentNotFound) {
			return nil, apperr.ErrEquipmentNotFound
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	s.invalidateCache(ctx)
	s.invalidateKnowledge(ctx)
	return s.GetAny(ctx, id)
}

func (s *Service) UpdateStatus(ctx context.Context, id uint64, status string) (*dto.EquipmentDetailView, error) {
	record, err := s.repo.FindEquipment(ctx, id, false)
	if errors.Is(err, repository.ErrEquipmentNotFound) {
		return nil, apperr.ErrEquipmentNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	clearImage := false
	if status == model.StatusDraft &&
		record.Status == model.StatusPublished &&
		record.ImageFileID != nil {
		shared, err := s.repo.SharedImage(ctx, id, *record.ImageFileID)
		if err != nil {
			return nil, apperr.ErrInternal.WithCause(err)
		}
		if !shared {
			if s.deleter == nil {
				return nil, apperr.ErrInternal.WithCause(errors.New("file deleter is not configured"))
			}
			if err := s.deleter.DeleteSystem(ctx, *record.ImageFileID); err != nil {
				s.log.Error("delete equipment image failed",
					"error", apperr.LogValue(err),
					"equipment_id", id,
					"file_id", *record.ImageFileID,
				)
				return nil, err
			}
		}
		clearImage = true
	}
	if err := s.repo.UpdateEquipmentStatus(ctx, id, status, clearImage); err != nil {
		if errors.Is(err, repository.ErrEquipmentNotFound) {
			return nil, apperr.ErrEquipmentNotFound
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	s.invalidateCache(ctx)
	s.invalidateKnowledge(ctx)
	return s.GetAny(ctx, id)
}

func (s *Service) DeleteEquipment(ctx context.Context, id uint64) error {
	record, err := s.repo.FindEquipment(ctx, id, false)
	if errors.Is(err, repository.ErrEquipmentNotFound) {
		return apperr.ErrEquipmentNotFound
	}
	if err != nil {
		return apperr.ErrInternal.WithCause(err)
	}
	if record.ImageFileID != nil {
		shared, err := s.repo.SharedImage(ctx, id, *record.ImageFileID)
		if err != nil {
			return apperr.ErrInternal.WithCause(err)
		}
		if !shared {
			if s.deleter == nil {
				return apperr.ErrInternal.WithCause(errors.New("file deleter is not configured"))
			}
			if err := s.deleter.DeleteSystem(ctx, *record.ImageFileID); err != nil {
				s.log.Error("delete equipment image failed",
					"error", apperr.LogValue(err),
					"equipment_id", id,
					"file_id", *record.ImageFileID,
				)
				return err
			}
		}
	}
	if err := s.repo.DeleteEquipment(ctx, id); err != nil {
		if errors.Is(err, repository.ErrEquipmentNotFound) {
			return apperr.ErrEquipmentNotFound
		}
		return apperr.ErrInternal.WithCause(err)
	}
	s.invalidateCache(ctx)
	s.invalidateKnowledge(ctx)
	return nil
}

func (s *Service) validateReferences(ctx context.Context, adminID uint64, req dto.EquipmentRequest, previousCover *uint64) error {
	if _, err := s.repo.FindCategory(ctx, req.CategoryID); err != nil {
		if errors.Is(err, repository.ErrCategoryNotFound) {
			return apperr.ErrEquipmentCategoryNotFound
		}
		return apperr.ErrInternal.WithCause(err)
	}
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Summary) == "" {
		return apperr.ErrInvalidInput
	}
	if len(req.ExerciseIDs) > 0 {
		all, err := s.repo.Exercises(ctx, false)
		if err != nil {
			return apperr.ErrInternal.WithCause(err)
		}
		found := map[uint64]bool{}
		for _, x := range all {
			found[x.ID] = true
		}
		for _, id := range req.ExerciseIDs {
			if !found[id] {
				return apperr.ErrInvalidInput
			}
		}
	}
	if g := req.Guide; g != nil {
		if len(g.StepImages) > len(req.UsageSteps) {
			return apperr.ErrInvalidInput
		}
		for _, code := range g.Muscles {
			if !model.ValidMuscle(code) {
				return apperr.ErrInvalidInput
			}
		}
		for _, id := range g.StepImages {
			if err := s.image(ctx, adminID, id, false); err != nil {
				return err
			}
		}
	}
	return s.image(ctx, adminID, req.ImageFileID, previousCover != nil && req.ImageFileID != nil && *previousCover == *req.ImageFileID)
}

func (s *Service) image(ctx context.Context, adminID uint64, id *uint64, unchangedCover bool) error {
	if id == nil {
		return nil
	}
	file, err := s.files.FindByID(ctx, *id)
	if errors.Is(err, filerepo.ErrNotFound) {
		return apperr.ErrFileNotFound
	}
	if err != nil {
		return apperr.ErrInternal.WithCause(err)
	}
	if file.OwnerUserID != adminID ||
		file.Kind != filemodel.KindImage || (file.Purpose != filemodel.PurposeEquipmentImage && !(unchangedCover && file.Purpose == filemodel.PurposeLegacy)) || file.DeletedAt != nil ||
		file.Status != filemodel.StatusReady {
		return apperr.ErrFileNotFound
	}
	return nil
}

func equipmentFromRequest(req dto.EquipmentRequest) *model.Equipment {
	var guide *string
	if req.Guide != nil {
		b, _ := json.Marshal(req.Guide)
		raw := string(b)
		guide = &raw
	}
	return &model.Equipment{
		Guide: guide, ExerciseIDs: req.ExerciseIDs,
		CategoryID:     req.CategoryID,
		Name:           strings.TrimSpace(req.Name),
		Summary:        strings.TrimSpace(req.Summary),
		ImageFileID:    req.ImageFileID,
		UsageSteps:     marshalStrings(req.UsageSteps),
		TargetMuscles:  marshalStrings(req.TargetMuscles),
		CommonMistakes: marshalStrings(req.CommonMistakes),
		Precautions:    marshalStrings(req.Precautions),
	}
}

func categoryViews(rows []repository.CategoryCount) []dto.CategoryView {
	views := make([]dto.CategoryView, 0, len(rows))
	for _, row := range rows {
		views = append(views, dto.CategoryView{
			ID:             row.ID,
			Name:           row.Name,
			SortOrder:      row.SortOrder,
			EquipmentCount: row.EquipmentCount,
		})
	}
	return views
}

func toDetailView(record *repository.EquipmentRecord) *dto.EquipmentDetailView {
	var guide model.Guide
	if record.Guide != nil {
		_ = json.Unmarshal([]byte(*record.Guide), &guide)
	}
	if guide.Aliases == nil {
		guide.Aliases = []string{}
	}
	if guide.Muscles == nil {
		guide.Muscles = []string{}
	}
	if guide.Preparation == nil {
		guide.Preparation = []string{}
	}
	if guide.StepImages == nil {
		guide.StepImages = []*uint64{}
	}
	return &dto.EquipmentDetailView{
		Guide: guide, Exercises: record.Exercises,
		ID:             record.ID,
		Name:           record.Name,
		CategoryID:     record.CategoryID,
		CategoryName:   record.CategoryName,
		Summary:        record.Summary,
		ImageFileID:    record.ImageFileID,
		UsageSteps:     unmarshalStrings(record.UsageSteps),
		TargetMuscles:  unmarshalStrings(record.TargetMuscles),
		CommonMistakes: unmarshalStrings(record.CommonMistakes),
		Precautions:    unmarshalStrings(record.Precautions),
		Status:         record.Status,
		CreatedAt:      record.CreatedAt,
		UpdatedAt:      record.UpdatedAt,
	}
}

func marshalStrings(values []string) *string {
	if values == nil {
		return nil
	}
	encoded, _ := json.Marshal(values)
	raw := string(encoded)
	return &raw
}

func unmarshalStrings(raw *string) []string {
	values := make([]string, 0)
	if raw == nil || *raw == "" {
		return values
	}
	_ = json.Unmarshal([]byte(*raw), &values)
	return values
}
