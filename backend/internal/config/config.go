// Package config reads all settings from the environment (12-factor). See .env.example.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env  string // dev | staging | prod
	Addr string // ":8080"

	DatabaseURL string

	// Auth: this API issues its own tokens (modules/authn), signed with JWTSecret (HS256).
	JWTSecret   string
	JWTIssuer   string
	JWTAudience string

	// Bitrix24 inbound webhook (a password: never log it) and the outbound-event application token.
	BitrixWebhookURL  string
	BitrixAppToken    string
	BitrixRatePerSec  float64
	BitrixCacheTTL    time.Duration
	BitrixWriteEnable bool // false = never create contacts/deals (safe default outside prod)

	// S3-compatible storage (R2, S3…; off while S3_ENDPOINT is empty).
	S3Endpoint  string
	S3Region    string
	S3Bucket    string
	S3AccessKey string
	S3SecretKey string
	S3UseSSL    bool

	// Push: "log" (dev) or "expo" (Expo Push Service → APNs/FCM).
	PushDriver      string
	ExpoPushToken   string
	SentryDSN       string
	MailDriver      string // "log" until an e-mail provider is chosen
	MailFrom        string
	CORSOrigins     []string
	WorkerInline    bool // run the job worker inside the API process (dev, small deploys)
	MigrateOnStart  bool // `serve` applies migrations first (Docker dev; run `migrate` as a release step in prod)
	SeedDemo        bool // `serve` creates the demo students (never in prod)
	DevToolsEnabled bool // /dev/bitrix stage tool for test deals (never in prod)
}

func Load() (Config, error) {
	c := Config{
		Env:               get("APP_ENV", "dev"),
		Addr:              get("ADDR", ":8080"),
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		JWTSecret:         os.Getenv("AUTH_JWT_SECRET"),
		JWTIssuer:         get("AUTH_JWT_ISSUER", "eduline"),
		JWTAudience:       get("AUTH_JWT_AUDIENCE", "eduline-app"),
		MailDriver:        get("MAIL_DRIVER", "log"),
		MailFrom:          get("MAIL_FROM", "no-reply@eduline.mn"),
		BitrixWebhookURL:  os.Getenv("BITRIX_WEBHOOK_URL"),
		BitrixAppToken:    os.Getenv("BITRIX_APP_TOKEN"),
		BitrixRatePerSec:  getFloat("BITRIX_RATE_PER_SEC", 2),
		BitrixCacheTTL:    getDuration("BITRIX_CACHE_TTL", 60*time.Second),
		BitrixWriteEnable: get("BITRIX_WRITE_ENABLED", "false") == "true",
		S3Endpoint:        os.Getenv("S3_ENDPOINT"),
		S3Region:          get("S3_REGION", "ap-northeast-1"),
		S3Bucket:          get("S3_BUCKET", "eduline"),
		S3AccessKey:       os.Getenv("S3_ACCESS_KEY"),
		S3SecretKey:       os.Getenv("S3_SECRET_KEY"),
		S3UseSSL:          get("S3_USE_SSL", "true") == "true",
		PushDriver:        get("PUSH_DRIVER", "log"),
		ExpoPushToken:     os.Getenv("EXPO_ACCESS_TOKEN"),
		SentryDSN:         os.Getenv("SENTRY_DSN"),
		CORSOrigins:       split(get("CORS_ORIGINS", "*")),
		WorkerInline:      get("WORKER_INLINE", "true") == "true",
		MigrateOnStart:    get("MIGRATE_ON_START", "false") == "true",
		SeedDemo:          get("SEED_DEMO", "false") == "true",
		DevToolsEnabled:   get("DEV_TOOLS_ENABLED", "false") == "true",
	}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("DATABASE_URL is required")
	}
	if len(c.JWTSecret) < 32 {
		return c, fmt.Errorf("AUTH_JWT_SECRET must be set (32+ random characters: openssl rand -hex 32)")
	}
	return c, nil
}

func (c Config) IsProd() bool { return c.Env == "prod" }

func get(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func getFloat(k string, def float64) float64 {
	if v, err := strconv.ParseFloat(os.Getenv(k), 64); err == nil {
		return v
	}
	return def
}

func getDuration(k string, def time.Duration) time.Duration {
	if v, err := time.ParseDuration(os.Getenv(k)); err == nil {
		return v
	}
	return def
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
