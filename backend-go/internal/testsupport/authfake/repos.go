package authfake

import (
	"context"
	"sync"
	"time"

	authmodel "lefit/backend/internal/auth/model"
	refreshrepo "lefit/backend/internal/auth/repository"
	"lefit/backend/internal/terms"
	usermodel "lefit/backend/internal/user/model"
	userrepo "lefit/backend/internal/user/repository"
)

type UserRepo struct {
	mu     sync.Mutex
	nextID uint64
	users  map[uint64]*usermodel.User
}

func (r *UserRepo) Pending(context.Context, uint64) (terms.Versions, error) { return nil, nil }
func NewUserRepo() *UserRepo {
	return &UserRepo{users: make(map[uint64]*usermodel.User)}
}

func (r *UserRepo) CreateRegistered(ctx context.Context, user *usermodel.User, _ terms.Versions) error {
	return r.CreateWithRole(ctx, user, "USER")
}
func (r *UserRepo) CreateWithRole(_ context.Context, user *usermodel.User, roleCode string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.users {
		if existing.Username == user.Username {
			return &userrepo.DuplicateError{Constraint: "uq_users_username"}
		}
		if existing.Email == user.Email {
			return &userrepo.DuplicateError{Constraint: "uq_users_email"}
		}
	}
	r.nextID++
	user.ID = r.nextID
	role := usermodel.Role{ID: 1, Code: roleCode, Name: roleCode}
	if roleCode == "ADMIN" {
		role.ID = 2
	}
	user.Roles = []usermodel.Role{role}
	copied := *user
	r.users[user.ID] = &copied
	return nil
}

func (r *UserRepo) FindByUsernameOrEmail(_ context.Context, identifier string) (*usermodel.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, user := range r.users {
		if user.Username == identifier || user.Email == identifier {
			return cloneUser(user), nil
		}
	}
	return nil, userrepo.ErrNotFound
}

func (r *UserRepo) FindByUsername(_ context.Context, username string) (*usermodel.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, user := range r.users {
		if user.Username == username {
			return cloneUser(user), nil
		}
	}
	return nil, userrepo.ErrNotFound
}

func (r *UserRepo) FindByID(_ context.Context, id uint64) (*usermodel.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	user, ok := r.users[id]
	if !ok {
		return nil, userrepo.ErrNotFound
	}
	return cloneUser(user), nil
}

func (r *UserRepo) AddRole(_ context.Context, userID uint64, roleCode string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	user, ok := r.users[userID]
	if !ok {
		return userrepo.ErrNotFound
	}
	for _, role := range user.Roles {
		if role.Code == roleCode {
			return nil
		}
	}
	role := usermodel.Role{Code: roleCode, Name: roleCode}
	if roleCode == "ADMIN" {
		role.ID = 2
	} else {
		role.ID = 1
	}
	user.Roles = append(user.Roles, role)
	return nil
}

func (r *UserRepo) SetStatus(userID uint64, status int8) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if user, ok := r.users[userID]; ok {
		user.Status = status
	}
}

func (r *UserRepo) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.users)
}

func cloneUser(user *usermodel.User) *usermodel.User {
	copied := *user
	copied.Roles = append([]usermodel.Role(nil), user.Roles...)
	return &copied
}

type RefreshRepo struct {
	mu     sync.Mutex
	nextID uint64
	tokens map[uint64]*authmodel.RefreshToken
}

func NewRefreshRepo() *RefreshRepo {
	return &RefreshRepo{tokens: make(map[uint64]*authmodel.RefreshToken)}
}

func (r *RefreshRepo) Create(_ context.Context, token *authmodel.RefreshToken) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	token.ID = r.nextID
	copied := *token
	r.tokens[token.ID] = &copied
	return nil
}

func (r *RefreshRepo) FindByHash(_ context.Context, hash string) (*authmodel.RefreshToken, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, token := range r.tokens {
		if token.TokenHash == hash {
			copied := *token
			return &copied, nil
		}
	}
	return nil, refreshrepo.ErrNotFound
}

func (r *RefreshRepo) Rotate(_ context.Context, oldID uint64, newToken *authmodel.RefreshToken) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	old, ok := r.tokens[oldID]
	if !ok {
		return refreshrepo.ErrNotFound
	}
	if old.RevokedAt != nil {
		return refreshrepo.ErrAlreadyRevoked
	}
	r.nextID++
	newToken.ID = r.nextID
	copied := *newToken
	r.tokens[newToken.ID] = &copied
	revokedAt := newToken.CreatedAt
	replacedBy := newToken.ID
	old.RevokedAt = &revokedAt
	old.ReplacedBy = &replacedBy
	return nil
}

func (r *RefreshRepo) RevokeByID(_ context.Context, id uint64, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if token, ok := r.tokens[id]; ok && token.RevokedAt == nil {
		revoked := now
		token.RevokedAt = &revoked
	}
	return nil
}

func (r *RefreshRepo) RevokeAllForUser(_ context.Context, userID uint64, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, token := range r.tokens {
		if token.UserID == userID && token.RevokedAt == nil {
			revoked := now
			token.RevokedAt = &revoked
		}
	}
	return nil
}

func (r *RefreshRepo) ActiveCount(userID uint64) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	count := 0
	for _, token := range r.tokens {
		if token.UserID == userID && token.RevokedAt == nil {
			count++
		}
	}
	return count
}

func (r *RefreshRepo) All() []authmodel.RefreshToken {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]authmodel.RefreshToken, 0, len(r.tokens))
	for _, token := range r.tokens {
		out = append(out, *token)
	}
	return out
}
