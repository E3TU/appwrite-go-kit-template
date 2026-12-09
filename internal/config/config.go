// Package config parses the template's environment into a base.Config.
//
// This is the only place in the template that reads environment variables.
// The library itself never touches env, so a real app can replace this file
// with flags, a config file, or a secrets manager without touching handlers.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/e3tu/appwrite-base"
	"github.com/joho/godotenv"
)

// Env is the parsed configuration plus the template-only settings.
type Env struct {
	Base base.Config

	// Listen is the HTTP listen address.
	Listen string
	// TodosTable is the table the todo handlers use.
	TodosTable string
	// AllowedOrigins lists the browser origins permitted to call the API.
	// Empty means same-origin only, except in dev mode where common local
	// frontend ports are allowed.
	AllowedOrigins []string

	// DevMode is enabled by APPWRITE_DEV_MODE. It loosens origin checks for
	// local frontends; never enable it in a deployed service.
	DevMode bool

	// CookieName is the session cookie the API sets on login.
	CookieName string
	// CookieSecure adds the Secure attribute; required when SameSite is none.
	CookieSecure bool
	// CookieSameSite is lax (default) or none.
	CookieSameSite string
}

// Load reads the environment.
//
// A .env file in the working directory is loaded first when present; values
// already exported in the real environment win, so production stays
// authoritative. Required: APPWRITE_PROJECT_ID, APPWRITE_API_KEY,
// APPWRITE_ENDPOINT.
func Load() (Env, error) {
	if err := loadDotEnv(); err != nil {
		return Env{}, err
	}

	cfg := base.Defaults()

	cfg.ProjectID = strings.TrimSpace(os.Getenv("APPWRITE_PROJECT_ID"))
	cfg.APIKey = strings.TrimSpace(os.Getenv("APPWRITE_API_KEY"))
	cfg.Endpoint = strings.TrimSpace(os.Getenv("APPWRITE_ENDPOINT"))
	cfg.CookieName = strings.TrimSpace(os.Getenv("APPWRITE_COOKIE_NAME"))
	if cfg.CookieName == "" && cfg.ProjectID != "" {
		cfg.CookieName = "a_session_" + cfg.ProjectID
	}

	for name, value := range map[string]string{
		"APPWRITE_PROJECT_ID": cfg.ProjectID,
		"APPWRITE_API_KEY":    cfg.APIKey,
		"APPWRITE_ENDPOINT":   cfg.Endpoint,
	} {
		if value == "" {
			return Env{}, fmt.Errorf("%s is required", name)
		}
	}

	if raw := strings.TrimSpace(os.Getenv("APPWRITE_TIMEOUT")); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil {
			return Env{}, fmt.Errorf("APPWRITE_TIMEOUT: %w", err)
		}
		cfg.Timeout = d
	}

	selfSigned, err := envBool("APPWRITE_SELF_SIGNED")
	if err != nil {
		return Env{}, err
	}
	cfg.SelfSigned = selfSigned

	authOn, err := envBool("APPWRITE_AUTH_ENABLED")
	if err != nil {
		return Env{}, err
	}
	if authOn {
		cfg.Auth = &base.AuthConfig{
			SessionHeader: strings.TrimSpace(os.Getenv("APPWRITE_SESSION_HEADER")),
		}
	}

	storageOn, err := envBool("APPWRITE_STORAGE_ENABLED")
	if err != nil {
		return Env{}, err
	}
	if storageOn {
		cfg.Storage = &base.StorageConfig{
			DefaultBucketID: strings.TrimSpace(os.Getenv("APPWRITE_STORAGE_BUCKET")),
		}
	}

	dbOn, err := envBool("APPWRITE_DB_ENABLED")
	if err != nil {
		return Env{}, err
	}
	todosTable := strings.TrimSpace(os.Getenv("APPWRITE_TODOS_TABLE"))
	if dbOn {
		cfg.DB = &base.DBConfig{
			DatabaseID: strings.TrimSpace(os.Getenv("APPWRITE_DATABASE_ID")),
		}
		if cfg.DB.DatabaseID == "" {
			return Env{}, fmt.Errorf("APPWRITE_DATABASE_ID is required when APPWRITE_DB_ENABLED is true")
		}
	}
	if todosTable == "" {
		todosTable = "todos"
	}

	functionsOn, err := envBool("APPWRITE_FUNCTIONS_ENABLED")
	if err != nil {
		return Env{}, err
	}
	if functionsOn {
		cfg.Functions = &base.FunctionsConfig{}
	}

	devMode, err := envBool("APPWRITE_DEV_MODE")
	if err != nil {
		return Env{}, err
	}

	allowedOrigins := splitList(os.Getenv("APPWRITE_ALLOWED_ORIGINS"))
	for _, origin := range allowedOrigins {
		if origin == "*" {
			return Env{}, fmt.Errorf("APPWRITE_ALLOWED_ORIGINS must not contain \"*\" when sessions use cookies")
		}
	}

	if devMode {
		allowedOrigins = append(allowedOrigins, devOrigins...)
	}

	listen := strings.TrimSpace(os.Getenv("APPWRITE_LISTEN"))
	if listen == "" {
		listen = ":8080"
	}

	sameSite := strings.ToLower(strings.TrimSpace(os.Getenv("APPWRITE_COOKIE_SAMESITE")))
	if sameSite == "" {
		sameSite = "lax"
	}
	if sameSite != "lax" && sameSite != "none" {
		return Env{}, fmt.Errorf("APPWRITE_COOKIE_SAMESITE must be lax or none, got %q", sameSite)
	}

	cookieSecure := strings.HasPrefix(strings.ToLower(cfg.Endpoint), "https://")
	if v, err := envBool("APPWRITE_COOKIE_SECURE"); err != nil {
		return Env{}, err
	} else if v {
		cookieSecure = true
	}
	if sameSite == "none" && !cookieSecure {
		return Env{}, fmt.Errorf("APPWRITE_COOKIE_SAMESITE=none requires a Secure cookie: use an https endpoint or set APPWRITE_COOKIE_SECURE=true")
	}

	collection := Env{
		Base:           cfg,
		Listen:         listen,
		TodosTable:     todosTable,
		AllowedOrigins: allowedOrigins,
		DevMode:        devMode,
		CookieName:     cfg.CookieName,
		CookieSecure:   cookieSecure,
		CookieSameSite: sameSite,
	}

	return collection, nil
}

// devOrigins are the local frontend ports allowed when APPWRITE_DEV_MODE is on.
// A dev server that picks a different port shows up in the startup warning
// instead of failing silently at the browser.
var devOrigins = []string{
	"http://localhost:5173",
	"http://127.0.0.1:5173",
	"http://localhost:3000",
	"http://127.0.0.1:3000",
	"http://localhost:4173",
	"http://127.0.0.1:4173",
}

// splitList splits a comma-separated env value, trimming blanks and dropping
// empty entries.
func splitList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// loadDotEnv reads ./.env when it exists.
//
// A missing file is not an error: containers and CI usually inject real
// environment variables instead. A malformed file is an error, because
// silently ignoring it hides typos in secrets.
func loadDotEnv() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf(".env: %w", err)
	}
	return nil
}

// envBool reads an optional boolean. An unset variable is false.
func envBool(key string) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return false, nil
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s: %w", key, err)
	}
	return v, nil
}
