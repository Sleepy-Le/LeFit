package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"lefit/backend/internal/common/apperr"
	usermodel "lefit/backend/internal/user/model"
	"lefit/backend/internal/user/repository"
)

type fakeAdminRepo struct {
	users    []repository.AdminUser
	total    int64
	status   *int8
	keyword  string
	action   string
	detail   string
	targetID uint64
	setErr   error
}

func (f *fakeAdminRepo) ListUsers(_ context.Context, status *int8, keyword string, _, _ int) ([]repository.AdminUser, int64, error) {
	f.status = status
	f.keyword = keyword
	return f.users, f.total, nil
}

func (f *fakeAdminRepo) SetStatusWithAudit(_ context.Context, _, targetID uint64, status int8, action, detail string) (*repository.AdminUser, error) {
	if f.setErr != nil {
		return nil, f.setErr
	}
	f.targetID = targetID
	f.action = action
	f.detail = detail
	return &repository.AdminUser{ID: targetID, Username: "u", Email: "u@test.local", Status: status, CreatedAt: time.Now()}, nil
}

func TestAdminListMapsStatusAndPagination(t *testing.T) {
	repo := &fakeAdminRepo{
		users: []repository.AdminUser{
			{ID: 2, Username: "a", Status: usermodel.StatusActive},
			{ID: 1, Username: "b", Status: usermodel.StatusDisabled},
		},
		total: 2,
	}
	svc := NewAdmin(repo, nil)

	result, err := svc.List(context.Background(), 0, 500, "disabled", "ali")

	require.NoError(t, err)
	require.Equal(t, 1, result.Page)
	require.Equal(t, 100, result.Size)
	require.Equal(t, "active", result.Items[0].Status)
	require.Equal(t, "disabled", result.Items[1].Status)
	require.NotNil(t, repo.status)
	require.Equal(t, usermodel.StatusDisabled, *repo.status)
	require.Equal(t, "ali", repo.keyword)
}

func TestAdminCannotDisableSelf(t *testing.T) {
	svc := NewAdmin(&fakeAdminRepo{}, nil)

	_, err := svc.UpdateStatus(context.Background(), 5, 5, "disabled")

	requireAppErr(t, err, apperr.ErrAdminCannotDisableSelf)
}

func TestAdminDisableTargetNotUser(t *testing.T) {
	svc := NewAdmin(&fakeAdminRepo{setErr: repository.ErrAdminTargetNotUser}, nil)

	_, err := svc.UpdateStatus(context.Background(), 5, 6, "disabled")

	requireAppErr(t, err, apperr.ErrAdminTargetNotUser)
}

func TestAdminDisableWritesActionAndReturnsDisabled(t *testing.T) {
	repo := &fakeAdminRepo{}
	svc := NewAdmin(repo, nil)

	view, err := svc.UpdateStatus(context.Background(), 5, 6, "disabled")

	require.NoError(t, err)
	require.Equal(t, "user.disable", repo.action)
	require.Equal(t, "disabled", view.Status)
	require.Equal(t, `{"new_status":"disabled"}`, repo.detail)
}

func TestAdminEnableWritesAction(t *testing.T) {
	repo := &fakeAdminRepo{}
	svc := NewAdmin(repo, nil)

	view, err := svc.UpdateStatus(context.Background(), 5, 6, "active")

	require.NoError(t, err)
	require.Equal(t, "user.enable", repo.action)
	require.Equal(t, "active", view.Status)
}

func requireAppErr(t *testing.T, err error, target *apperr.Error) {
	t.Helper()
	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, target.Code, appErr.Code)
	require.Equal(t, target.Key, appErr.Key)
}
