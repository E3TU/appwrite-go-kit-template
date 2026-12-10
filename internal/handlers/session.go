package handlers

import (
	"net/http"
	"strings"

	"github.com/appwrite/sdk-for-go/v7/account"
	"github.com/appwrite/sdk-for-go/v7/client"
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
//
// The request may already carry a session cookie. Appwrite refuses to mint a
// second session while one is presented, so this call deliberately ignores any
// incoming cookie: the per-request client gets no Cookie header at all.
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

	if session.Secret == "" {
		// Appwrite omits the secret unless the call came from a guest client.
		c.JSON(http.StatusBadGateway, gin.H{"error": "Appwrite returned a session without a secret"})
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

	clearSessionCookie(c, h.Session)

	c.Status(http.StatusNoContent)
}

// account returns the SDK account service or writes 503 when auth is disabled.
//
// It uses the anonymous client: the shared client carries the API key, which
// makes Appwrite treat the call as an admin session and refuse to create a
// user session.
func (h *Handlers) account(c *gin.Context) (*account.Account, bool) {
	if _, ok := h.Base.Auth(); !ok {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "auth capability disabled"})
		return nil, false
	}
	return account.New(h.forUser(c)), true
}

// forUser is the client used for account operations on behalf of the caller.
//
// It is a copy of the SDK client with the admin key removed and no forwarded
// credentials: Appwrite treats a keyed client as admin, and an inbound session
// cookie would block creating a new one. The API key is worthless here because
// every account route this uses is user-scoped.
func (h *Handlers) forUser(c *gin.Context) client.Client {
	c.Request.Header.Del("Cookie")
	return anonymousClient(h.Base.Client())
}

// anonymousClient is a copy of c with the API key removed.
//
// The SDK client is a value, so the header map has to be copied too; deleting
// from the shared map would strip the key from the admin client as well.
func anonymousClient(c client.Client) client.Client {
	headers := make(map[string]string, len(c.Headers))
	for k, v := range c.Headers {
		if strings.EqualFold(k, "X-Appwrite-Key") {
			continue
		}
		headers[k] = v
	}
	c.Headers = headers
	return c
}

// clearSessionCookie expires the session cookie in the caller's browser.
func clearSessionCookie(c *gin.Context, opts SessionOptions) {
	if opts.CookieName == "" {
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     opts.CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   opts.Secure,
		SameSite: opts.SameSite,
	})
}

// isSessionActive reports Appwrite's "session already exists" rejection.
//
// The SDK exposes the status code but not a typed error, so the message is the
// only signal available.
func isSessionActive(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "session is active") ||
		strings.Contains(msg, "user_session_already_exists")
}

// deleteCurrentSession removes the session that authenticated this request.
//
// The secret is read from the same extraction path the middleware uses, then
// forwarded as the session cookie, so logout never relies on whatever
// Appwrite's own cookie handling does at the edge.
func (h *Handlers) deleteCurrentSession(c *gin.Context) error {
	sess, err := auth.ExtractSession(c.Request, h.Session.Header, h.Session.CookieName)
	if err != nil {
		return err
	}

	cl := anonymousClient(h.Base.Client())
	cl.AddHeader("Cookie", h.Session.CookieName+"="+sess.Secret)

	_, err = account.New(cl).DeleteSession(sess.Secret)
	if err != nil {
		_, err = account.New(cl).DeleteSessions()
	}
	return err
}
