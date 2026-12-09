// Package middleware holds HTTP middleware owned by the template, not by the
// library. CORS lives here because the library never sees a router.
package middleware

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// CORS allows credentialed requests from an explicit set of origins.
//
// Rules that matter for cookie sessions:
//   - the origin is echoed back, never "*", because "*" cannot be combined
//     with credentials;
//   - Vary: Origin so caches do not serve one origin's response to another;
//   - preflight OPTIONS is answered here, not by a route.
//
// An empty allow list disables CORS: same-origin requests only. That is the
// safe default, and an app that forgot to configure origins stays closed
// rather than open.
func CORS(allowedOrigins []string, allowedHeaders []string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allowed[strings.ToLower(strings.TrimSpace(o))] = struct{}{}
	}

	headers := "Content-Type, Accept"
	for _, h := range allowedHeaders {
		if h = strings.TrimSpace(h); h != "" {
			headers += ", " + h
		}
	}

	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		c.Header("Vary", "Origin")

		if origin == "" {
			c.Next()
			return
		}

		if _, ok := allowed[strings.ToLower(origin)]; !ok {
			// Not an allowed origin: no CORS headers, so the browser blocks
			// it. Log the origin because the browser hides the reason and the
			// port is usually the culprit.
			fmt.Printf("cors: rejected origin %q (allowed: %s)\n", origin, strings.Join(allowedOrigins, ", "))
			if c.Request.Method == http.MethodOptions {
				c.AbortWithStatus(http.StatusForbidden)
				return
			}
			c.Next()
			return
		}

		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Access-Control-Expose-Headers", "Content-Length, Content-Type")

		if c.Request.Method == http.MethodOptions {
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers", headers)
			c.Header("Access-Control-Max-Age", "600")
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}
