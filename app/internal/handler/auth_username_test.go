package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"gaze/internal/application/service"
	apperrors "gaze/internal/errors"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

type stubUsernameUserService struct {
	interfaces.UserService
	user     *types.User
	username string
	err      error
}

func (s *stubUsernameUserService) GetCurrentUser(context.Context) (*types.User, error) {
	return s.user, nil
}

func (s *stubUsernameUserService) UpdateUsername(_ context.Context, _, username string) error {
	if s.err != nil {
		return s.err
	}
	s.username = username
	return nil
}

func newUsernameTestRouter(h *AuthHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Next()
		if len(c.Errors) == 0 {
			return
		}
		err := c.Errors.Last().Err
		if appErr, ok := err.(*apperrors.AppError); ok {
			c.JSON(appErr.HTTPCode, gin.H{"success": false, "error": gin.H{"code": appErr.Code, "message": appErr.Message}})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	})
	r.PUT("/auth/me/username", h.UpdateUsername)
	return r
}

func doUpdateUsername(t *testing.T, r *gin.Engine, body any) *httptest.ResponseRecorder {
	t.Helper()
	buf, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, "/auth/me/username", bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestUpdateUsername_StoresNewName(t *testing.T) {
	svc := &stubUsernameUserService{user: &types.User{ID: "user-1", Username: "old"}}
	h := &AuthHandler{userService: svc}

	w := doUpdateUsername(t, newUsernameTestRouter(h), map[string]string{"username": "新名字"})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if svc.username != "新名字" {
		t.Fatalf("username not stored: %q", svc.username)
	}
}

func TestUpdateUsername_RejectsDuplicate(t *testing.T) {
	svc := &stubUsernameUserService{user: &types.User{ID: "user-1"}, err: service.ErrUserUsernameExists}
	h := &AuthHandler{userService: svc}

	w := doUpdateUsername(t, newUsernameTestRouter(h), map[string]string{"username": "taken"})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestUpdateUsername_RejectsTooShort(t *testing.T) {
	svc := &stubUsernameUserService{user: &types.User{ID: "user-1"}}
	h := &AuthHandler{userService: svc}

	w := doUpdateUsername(t, newUsernameTestRouter(h), map[string]string{"username": "a"})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}
