package handlers

import (
	"net/http"
	"time"

	"github.com/appwrite/sdk-for-go/v7/account"
	"github.com/appwrite/sdk-for-go/v7/query"
	"github.com/appwrite/sdk-for-go/v7/users"
	"github.com/gin-gonic/gin"
)

// Diagnose explains, one step at a time, why a session does or does not
// resolve. It is meant for debugging a deployment, not for production.
//
// Every step reports what was tried and what came back, so a failing auth
// chain can be located without reading server logs.
func (h *Handlers) Diagnose(c *gin.Context) {
	report := gin.H{
		"endpoint":    h.Base.Config().Endpoint,
		"project":     h.Base.Config().ProjectID,
		"cookie_name": h.Session.CookieName,
	}
	notes := []string{}

	raw, err := c.Cookie(h.Session.CookieName)
	if err != nil || raw == "" {
		notes = append(notes, "no session cookie on this request")
	} else {
		notes = append(notes, "session cookie present, length "+itoa(len(raw)))
	}

	if svc, ok := h.Base.Auth(); ok && raw != "" {
		if u, err := svc.Verify(raw); err != nil {
			notes = append(notes, "Verify failed: "+describe(err))
		} else {
			report["user"] = gin.H{"id": u.ID, "email": u.Email, "name": u.Name}
			notes = append(notes, "Verify succeeded")
		}
	}

	// The same raw call the verifier makes, reported separately so a library
	// regression and a deployment problem look different.
	if raw != "" {
		keyless := h.Base.Client()
		headers := make(map[string]string, len(keyless.Headers))
		for k, v := range keyless.Headers {
			if k != "X-Appwrite-Key" {
				headers[k] = v
			}
		}
		keyless.Headers = headers
		keyless.AddHeader("Cookie", h.Session.CookieName+"="+raw)

		acc := account.New(keyless)
		if u, err := acc.Get(); err != nil {
			notes = append(notes, "raw /account failed: "+describe(err))
		} else {
			notes = append(notes, "raw /account returned "+u.Email)
		}
	}

	// Prove the admin path independently: if this fails, the API key is wrong
	// and everything downstream of it is noise.
	//
	// Queries must be built with the SDK helpers. Appwrite expects a JSON
	// encoded query, so a hand-written "limit(1)" is rejected as a syntax error.
	svc := users.New(h.Base.Client())
	if _, err := svc.List(svc.WithListQueries([]string{query.Limit(1)})); err != nil {
		notes = append(notes, "admin list users failed: "+describe(err))
	} else {
		notes = append(notes, "admin list users ok")
	}

	report["notes"] = notes
	report["time"] = time.Now().Format(time.RFC3339)

	c.JSON(http.StatusOK, report)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// describe keeps a diagnostic readable even when the error is an SDK error
// wrapping a network failure.
func describe(err error) string {
	if err == nil {
		return ""
	}
	if sdkErr, ok := err.(interface{ GetStatusCode() int }); ok {
		return itoa(sdkErr.GetStatusCode()) + ": " + err.Error()
	}
	return err.Error()
}
