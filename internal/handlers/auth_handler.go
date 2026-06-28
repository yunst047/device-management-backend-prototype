package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/yunst047/device-management-backend-prototype/internal/config"
	"github.com/yunst047/device-management-backend-prototype/internal/middleware"
	"github.com/yunst047/device-management-backend-prototype/internal/models"
	"github.com/yunst047/device-management-backend-prototype/internal/repository"
	"github.com/yunst047/device-management-backend-prototype/internal/session"
	"golang.org/x/crypto/bcrypt"
)

// AuthHandler serves authentication endpoints.
type AuthHandler struct {
	users    *repository.UserRepo
	sessions *session.Manager
	cfg      *config.Config
}

// NewAuthHandler constructs an AuthHandler.
func NewAuthHandler(users *repository.UserRepo, sessions *session.Manager, cfg *config.Config) *AuthHandler {
	return &AuthHandler{users: users, sessions: sessions, cfg: cfg}
}

type loginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// Login verifies credentials, creates a Redis session, and sets the cookie.
func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "username and password are required")
		return
	}

	user, err := h.users.GetByUsername(c.Request.Context(), req.Username)
	if err != nil {
		// Avoid leaking which part failed.
		fail(c, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		fail(c, http.StatusUnauthorized, "invalid credentials")
		return
	}

	sid, err := h.sessions.Create(c.Request.Context(), session.Data{UserID: user.ID, Role: user.Role})
	if err != nil {
		fail(c, http.StatusInternalServerError, "failed to create session")
		return
	}

	h.setSessionCookie(c, sid, int(h.sessions.TTL().Seconds()))
	ok(c, user)
}

// Logout deletes the session and clears the cookie.
func (h *AuthHandler) Logout(c *gin.Context) {
	sid := middleware.SessionID(c)
	if sid != "" {
		_ = h.sessions.Delete(c.Request.Context(), sid)
	}
	h.setSessionCookie(c, "", -1)
	ok(c, gin.H{"message": "logged out"})
}

// Me returns the current authenticated user.
func (h *AuthHandler) Me(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		fail(c, http.StatusUnauthorized, "authentication required")
		return
	}
	ok(c, user)
}

type registerRequest struct {
	Username string `json:"username" binding:"required"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=6"`
	Role     string `json:"role" binding:"required"`
}

// Register creates a new user (admin only).
func (h *AuthHandler) Register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid registration payload")
		return
	}
	switch req.Role {
	case models.RoleAdmin, models.RoleStaff, models.RoleViewer:
	default:
		fail(c, http.StatusBadRequest, "role must be one of admin, staff, viewer")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		fail(c, http.StatusInternalServerError, "failed to hash password")
		return
	}

	user, err := h.users.Create(c.Request.Context(), req.Username, req.Email, string(hash), req.Role)
	if err != nil {
		if isUniqueViolation(err) {
			fail(c, http.StatusConflict, "username already exists")
			return
		}
		fail(c, http.StatusInternalServerError, "failed to create user")
		return
	}
	created(c, user)
}

func (h *AuthHandler) setSessionCookie(c *gin.Context, value string, maxAge int) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(
		h.cfg.SessionCookieName,
		value,
		maxAge,
		"/",
		"",
		h.cfg.CookieSecure,
		true, // HttpOnly
	)
}
