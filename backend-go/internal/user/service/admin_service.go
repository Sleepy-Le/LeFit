package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/pagination"
	"lefit/backend/internal/user/dto"
	usermodel "lefit/backend/internal/user/model"
	"lefit/backend/internal/user/repository"
)

type AdminService struct {
	repo repository.AdminRepository
	log  *slog.Logger
}

func NewAdmin(repo repository.AdminRepository, log *slog.Logger) *AdminService {
	if log == nil {
		log = slog.Default()
	}
	return &AdminService{repo: repo, log: log}
}

func (s *AdminService) List(ctx context.Context, page, size int, status, keyword string) (*pagination.Page[dto.AdminUserView], error) {
	page, size = pagination.Normalize(page, size)
	var statusFilter *int8
	switch status {
	case "active":
		value := usermodel.StatusActive
		statusFilter = &value
	case "disabled":
		value := usermodel.StatusDisabled
		statusFilter = &value
	}
	users, total, err := s.repo.ListUsers(ctx, statusFilter, keyword, (page-1)*size, size)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	items := make([]dto.AdminUserView, 0, len(users))
	for _, user := range users {
		items = append(items, toAdminUserView(user))
	}
	return &pagination.Page[dto.AdminUserView]{Page: page, Size: size, Total: total, Items: items}, nil
}

func (s *AdminService) UpdateStatus(ctx context.Context, actorID, targetID uint64, status string) (*dto.AdminUserView, error) {
	var newStatus int8
	action := "user.enable"
	if status == "disabled" {
		if actorID == targetID {
			return nil, apperr.ErrAdminCannotDisableSelf
		}
		newStatus = usermodel.StatusDisabled
		action = "user.disable"
	} else {
		newStatus = usermodel.StatusActive
	}
	detail, _ := json.Marshal(map[string]string{"new_status": status})
	user, err := s.repo.SetStatusWithAudit(ctx, actorID, targetID, newStatus, action, string(detail))
	if err != nil {
		if errors.Is(err, repository.ErrAdminUserNotFound) || errors.Is(err, repository.ErrAdminTargetNotUser) {
			return nil, apperr.ErrAdminTargetNotUser
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	view := toAdminUserView(*user)
	return &view, nil
}

func toAdminUserView(user repository.AdminUser) dto.AdminUserView {
	status := "disabled"
	if user.Status == usermodel.StatusActive {
		status = "active"
	}
	return dto.AdminUserView{
		ID:        user.ID,
		Username:  user.Username,
		Email:     user.Email,
		Status:    status,
		CreatedAt: user.CreatedAt,
	}
}
