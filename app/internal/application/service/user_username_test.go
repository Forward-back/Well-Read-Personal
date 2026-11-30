package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apprepo "gaze/internal/application/repository"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

type stubUsernameRepository struct {
	interfaces.UserRepository
	byUsername map[string]*types.User
	byID       map[string]*types.User
	updated    *types.User
}

func (r *stubUsernameRepository) GetUserByUsername(_ context.Context, username string) (*types.User, error) {
	if user, ok := r.byUsername[username]; ok {
		return user, nil
	}
	return nil, apprepo.ErrUserNotFound
}

func (r *stubUsernameRepository) GetUserByID(_ context.Context, id string) (*types.User, error) {
	if user, ok := r.byID[id]; ok {
		return user, nil
	}
	return nil, apprepo.ErrUserNotFound
}

func (r *stubUsernameRepository) UpdateUser(_ context.Context, user *types.User) error {
	copied := *user
	r.updated = &copied
	return nil
}

func TestUpdateUsername_Success(t *testing.T) {
	repo := &stubUsernameRepository{
		byUsername: map[string]*types.User{},
		byID:       map[string]*types.User{"user-1": {ID: "user-1", Username: "old"}},
	}
	svc := &userService{userRepo: repo}

	err := svc.UpdateUsername(context.Background(), "user-1", "  新名字  ")
	require.NoError(t, err)
	require.NotNil(t, repo.updated)
	assert.Equal(t, "新名字", repo.updated.Username)
}

func TestUpdateUsername_RejectsDuplicate(t *testing.T) {
	repo := &stubUsernameRepository{
		byUsername: map[string]*types.User{"taken": {ID: "user-2", Username: "taken"}},
		byID:       map[string]*types.User{"user-1": {ID: "user-1", Username: "old"}},
	}
	svc := &userService{userRepo: repo}

	err := svc.UpdateUsername(context.Background(), "user-1", "taken")
	assert.ErrorIs(t, err, ErrUserUsernameExists)
	assert.Nil(t, repo.updated)
}

func TestUpdateUsername_RejectsOutOfRange(t *testing.T) {
	repo := &stubUsernameRepository{
		byUsername: map[string]*types.User{},
		byID:       map[string]*types.User{"user-1": {ID: "user-1", Username: "old"}},
	}
	svc := &userService{userRepo: repo}
	assert.ErrorIs(t, svc.UpdateUsername(context.Background(), "user-1", "a"), ErrInvalidUsername)
	assert.NoError(t, svc.UpdateUsername(context.Background(), "user-1", "ab"))
}

func TestUpdateUsername_SameNameIsNoop(t *testing.T) {
	repo := &stubUsernameRepository{
		byUsername: map[string]*types.User{"same": {ID: "user-1", Username: "same"}},
		byID:       map[string]*types.User{"user-1": {ID: "user-1", Username: "same"}},
	}
	svc := &userService{userRepo: repo}

	require.NoError(t, svc.UpdateUsername(context.Background(), "user-1", "same"))
	assert.Nil(t, repo.updated)
}
