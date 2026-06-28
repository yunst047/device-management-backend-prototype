package middleware

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/yunst047/device-management-backend-prototype/internal/models"
	"github.com/yunst047/device-management-backend-prototype/internal/repository"
	"github.com/yunst047/device-management-backend-prototype/internal/session"
)

// Context keys for values stored by the auth middleware.
const (
	ctxUser      = "currentUser"
	ctxSessionID = "sessionID"
)

// Auth holds dependencies for the authentication middleware.
type Auth struct {
	Sessions   *session.Manager
	Users      *repository.UserRepo
	CookieName string
}

// RequireAuth validates the session cookie, loads the user, and stores it in the
// gin context. Aborts with 401 if unauthenticated.
func (a *Auth) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		sid, err := c.Cookie(a.CookieName)
		if err != nil || sid == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			return
		}
		data, err := a.Sessions.Get(c.Request.Context(), sid)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired session"})
			return
		}
		user, err := a.Users.GetByID(c.Request.Context(), data.UserID)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "user no longer exists"})
				return
			}
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to load user"})
			return
		}
		c.Set(ctxUser, user)
		c.Set(ctxSessionID, sid)
		c.Next()
	}
}

// RequireRole ensures the current user has one of the allowed roles.
func (a *Auth) RequireRole(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(roles))
	for _, r := range roles {
		allowed[r] = struct{}{}
	}
	return func(c *gin.Context) {
		user := CurrentUser(c)
		if user == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			return
		}
		if _, ok := allowed[user.Role]; !ok {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "insufficient permissions"})
			return
		}
		c.Next()
	}
}

// CurrentUser returns the authenticated user from the context, or nil.
func CurrentUser(c *gin.Context) *models.User {
	v, ok := c.Get(ctxUser)
	if !ok {
		return nil
	}
	u, ok := v.(*models.User)
	if !ok {
		return nil
	}
	return u
}

// SessionID returns the current session id from the context.
func SessionID(c *gin.Context) string {
	v, ok := c.Get(ctxSessionID)
	if !ok {
		return ""
	}
	s, _ := v.(string)
	return s
}
