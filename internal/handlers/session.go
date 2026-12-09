package handlers

import (
	"net/http"
	"strings"

	"github.com/appwrite/sdk-for-go/v7/account"
	"github.com/appwrite/sdk-for-go/v7/id"
	"github.com/e3tu/appwrite-base/auth"
	"github.com/gin-gonic/gin"
)

// SessionOptions carries the cookie attributes login writes.
type SessionOptions struct {
	// CookieName is the session cookie name, a_session_<project> by default.
	CookieName string
	// Secure adds the Secure attribute.
	Secure bool
	// SameSite is http.SameSiteLaxMode or http.SameSiteNoneMode.
	SameSite http.SameSite
	// Header is the optional custom session header, mirrored from middleware.
	Header string
}

// Credentials is the shared request body for login and register.
type Credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

// Register creates a user account.
//
// It does not log the caller in: Appwrite may require email verification first,
// and a separate session call keeps that decision with the client. The frontend
// redirects to /login on success.
func (h *Handlers) Register(c *gin.Context) {
	acc, ok := h.account(c)
	if !ok {
		return
	}

	var in Credentials
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(in.Email) == "" || in.Password == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email and password are required"})
		return
	}
	if len(in.Password) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "password must be at least 8 characters"})
		return
	}

	opts := []account.CreateOption{}
	if name := strings.TrimSpace(in.Name); name != "" {
		opts = append(opts, acc.WithCreateName(name))
	}

	user, err := acc.Create(id.Unique(), strings.TrimSpace(in.Email), in.Password, opts...)
	if err != nil {
		writeSDKError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"id":    user.Id,
		"email": user.Email,
		"name":  user.Name,
	})
}

// Login exchanges email and password for a session and sets the session cookie.
func (h *Handlers) Login(c *gin.Context) {
	acc, ok := h.account(c)
	if !ok {
		return
	}

	var in Credentials
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	session, err := acc.CreateEmailPasswordSession(strings.TrimSpace(in.Email), in.Password)
	if err != nil {
		writeSDKError(c, err)
		return
	}

	http.SetCookie(c.Writer, &http.Cookie{
		Name:     h.Session.CookieName,
		Value:    session.Secret,
		Path:     "/",
		HttpOnly: true,
		Secure:   h.Session.Secure,
		SameSite: h.Session.SameSite,
	})

	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// Logout deletes the current session and clears the cookie.
//
// It is mounted behind the auth middleware, so a caller without a session is
// rejected before reaching here.
func (h *Handlers) Logout(c *gin.Context) {
	// Delete through a per-request client carrying the caller's session: the
	// shared admin client must never be given a user secret.
	if err := h.deleteCurrentSession(c); err != nil {
		writeSDKError(c, err)
		return
	}

	http.SetCookie(c.Writer, &http.Cookie{
		Name:     h.Session.CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.Session.Secure,
		SameSite: h.Session.SameSite,
	})

	c.Status(http.StatusNoContent)
}

// account returns the SDK account service or writes 503 when auth is disabled.
func (h *Handlers) account(c *gin.Context) (*account.Account, bool) {
	if _, ok := h.Base.Auth(); !ok {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "auth capability disabled"})
		return nil, false
	}
	return account.New(h.Base.Client()), true
}

// deleteCurrentSession removes the session that authenticated this request.
//
// The secret is read from the same extraction path the middleware uses, then
// sent as X-Appwrite-Session, so logout never relies on whatever Appwrite's
// own cookie handling does at the edge.
func (h *Handlers) deleteCurrentSession(c *gin.Context) error {
	sess, err := auth.ExtractSession(c.Request, h.Session.Header, h.Session.CookieName)
	if err != nil {
		return err
	}

	client := h.Base.Client()
	client.AddHeader("X-Appwrite-Session", sess.Secret)

	_, err = account.New(client).DeleteSessions()
	return err
}
