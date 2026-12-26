// Package config reads all settings from the environment (12-factor). See .env.example.
package config

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	QPay        QPay
	Env         string // dev | staging | prod
	Addr        string // ":8080"
	MetricsAddr string // separate listener; empty disables Prometheus

	DatabaseURL string

	// Auth: this API issues its own tokens (modules/authn), signed with JWTSecret (HS256).
	JWTSecret   string
	JWTIssuer   string
	JWTAudience string

	ChatRetentionDays int    // zero keeps chat history until an explicit deletion
	ChatServiceEmail  string // dashboard service account authorized to forward the staff identity

	// Bitrix24 inbound webhook (a password: never log it) and the outbound-event application token.
	BitrixWebhookURL  string
	BitrixAppToken    string
	BitrixRatePerSec  float64
	BitrixCacheTTL    time.Duration
	BitrixWriteEnable bool // false = never create contacts/deals (safe default outside prod)
	// BitrixDemo answers every Bitrix24 call from a made-up portal (internal/bitrix/demo) instead of the real one.
	// On by default in dev (BITRIX_DEMO=0 turns it off). Refused in prod: the student app shares this API.
	BitrixDemo bool
	// CRMMirror keeps a copy of the CRM (without the Customer Center) in our database (internal/crmsync). Off by default: the copy is every
	// real student, so a developer's computer with the live webhook shouldn't make one.
	CRMMirror bool
	// CRMSaveFirst: which dashboard changes are saved in our copy first and sent to Bitrix24 in the background
	// (internal/crmsync/save.go). Empty = all when CRMMirror is on; off = none; test = [ТЕСТ] students; fields =
	// also everyone's fields and notes; all = also stage moves. Needs CRMMirror.
	CRMSaveFirst string
	// CRMWonItems: when a dashboard move confirms a D2 deal (C7:WON, C9:WON), we create the school items Bitrix24's
	// robots 355 and 415 would, and set their "item created" flags so the robots skip that step and only send their
	// e-mails (crm/won_items.go). "" = off (the robots do it); test = students with an @example.com contact e-mail; all = everyone.
	CRMWonItems string
	// CRMContracts: when a dashboard move takes a D2 deal to its contract stage (4.1), we put the registration fee and
	// the contract on it instead of Bitrix24's robots 349 and 413 (crm/contract_fee.go). "" = off; test = students
	// with an @example.com contact e-mail; all = everyone. Needs the robots' "made by app" condition in Bitrix24 before it goes past test.
	CRMContracts string
	// ToPDFURL: the service that turns our filled-in Word contracts into PDFs (cmd/topdf), e.g. http://topdf:8070. Empty =
	// a simple layout of our own, with the contract's wording but not its columns, tables and numbering.
	ToPDFURL string
	// CRMEmails: when a dashboard move takes a deal or a 1042/1046/1050 item to a stage where Bitrix24's robots
	// e-mail the student, our app sends that e-mail instead (crm/emails.go), through MAIL_DRIVER. "" = off; test =
	// students with an @example.com contact e-mail (logged, not sent); all = everyone. Needs each robot step's "…EMAIL_BY_APP" condition in Bitrix24 first.
	CRMEmails string
	// CRMInvoices: when a dashboard move reaches a stage where Bitrix24's robots make a smart invoice (C3 ТӨЛБӨР
	// НЭХЭМЖЛЭХ 555, C5 4.2 263, C7 4.2 351, 1042 ЗУУЧЛАЛЫН ХӨЛС 479), our app makes it and sets the robot's own "invoice
	// made" flag, so the robot skips it (crm/invoices.go). "" = off; test = students with an @example.com contact
	// e-mail; all = everyone. Needs nothing changed in Bitrix24: the robots already check their flags.
	CRMInvoices string
	// CRMRules: the robot engine (modules/crm/stage_rules.go, bizproc.go): empty = runs nothing, test = only records
	// whose contact e-mail ends in @example.com (other records in a pipeline switched on are only previewed), all =
	// every record. The course rules (data/robots/course.json) follow it alone; Bitrix24's robots for those stages
	// skip what we run (UF_CRM_7_RULES_BY_APP). The other pipelines also need their switch in Settings → Automation.
	CRMRules string
	// CRMOwnIDs: records our app makes (school items, invoices) get our own number from
	// 90,000,000 at once, and Bitrix24's number is mapped to it once Bitrix24 has made them (crmsync/ids.go).
	// empty = off (they wait for Bitrix24's number), test = test students' records, all = every record. Needs CRM_MIRROR=1.
	CRMOwnIDs string
	// The registration forms (crm/forms.go, /v1/forms/…), in place of eduline-forms. FormsIssueKey is the key
	// Bitrix24's robot sends to /v1/forms/issue for a deal's personal link (eduline-forms' ISSUE_KEY); empty = that
	// route refuses everyone. FormsPrivacyURL is linked under the consent box. FormsMinFillSeconds: a form sent
	// sooner is taken for a bot.
	// FormsEnabled (FORMS_ENABLED=1) opens the forms; off, every form route answers 404.
	FormsEnabled        bool
	FormsIssueKey       string
	FormsPrivacyURL     string
	FormsMinFillSeconds float64

	// Staff sign in to the dashboard with Bitrix24 (a local application: Developer resources → Other →
	// Local application, server-side, redirect URL = PublicURL + /v1/auth/staff/bitrix/callback).
	// The same sign-in lets the dashboard make changes as that person. Tokens are sealed with CRMTokenKey.
	BitrixPortalURL     string // https://eduline.bitrix24.com
	BitrixClientID      string
	BitrixClientSecret  string
	BitrixOAuthTokenURL string // https://oauth.bitrix.info/oauth/token/ (tests point it elsewhere)
	CRMTokenKey         string // base64url, 32 bytes: openssl rand -base64 32 | tr '+/' '-_' | tr -d '='
	PublicURL           string // this API's public address, e.g. https://api.eduline.mn
	AdminPath           string // where the dashboard is served; sign-in returns here ("/admin")
	AdminWebDir         string // the dashboard's built files (apps/admin, npm run build:go); empty = not served here
	StaffPasswordLogin  bool   // e-mail + password staff sign-in (dev and demo only; never in prod)
	// StaffEmailCodes: staff may sign in with a code sent to their e-mail (STAFF_EMAIL_CODES=1), for when Bitrix24
	// sign-in goes. Off by default: the mail must really be sent (MAIL_DRIVER=resend) for anyone to get in.
	StaffEmailCodes bool

	// Facebook Messenger and Instagram Direct (modules/social). Off while META_APP_SECRET and META_VERIFY_TOKEN are empty;
	// with BITRIX_DEMO the module runs against a made-up Meta instead, whatever is set here.
	MetaAppID       string // only to see when a page's key ends
	MetaAppSecret   string // checks that a webhook call really is from Meta
	MetaVerifyToken string // our own word, typed in Meta's webhook form
	MetaGraphURL    string // Meta's API with its version; tests point it at a fake

	// S3-compatible storage (R2, S3…; off while S3_ENDPOINT is empty).
	StorageConfig

	// Push: "log" (dev) or "expo" (Expo Push Service → APNs/FCM).
	PushDriver     string
	ExpoPushToken  string
	SentryDSN      string
	AdminSentryDSN string
	MailDriver     string // "log" (nothing delivered) or "resend"
	MailAuthFrom   string // Sender for authentication codes only.
	MailFrom       string // "Eduline <info@mail.eduline.mn>"
	ResendAPIKey   string // RESEND_API_KEY, for MAIL_DRIVER=resend
	CORSOrigins    []string
	// The phone app's builds (platform/appversion): below Min a build is told to update, below Latest that an
	// update exists. All empty = every build is served.
	AppMinIOS, AppLatestIOS, AppStoreURLIOS             string
	AppMinAndroid, AppLatestAndroid, AppStoreURLAndroid string
	WorkerInline                                        bool // run the job worker inside the API process (dev, small deploys)
	MigrateOnStart                                      bool // `serve` applies migrations first (Docker dev; run `migrate` as a release step in prod)
	SeedDemo                                            bool // `serve` creates the demo students (never in prod)
	DevToolsEnabled                                     bool // /dev/bitrix stage tool for test deals (never in prod)
}

func Load() (Config, error) {
	c := Config{
		Env:                 get("APP_ENV", "dev"),
		Addr:                get("ADDR", ":8080"),
		MetricsAddr:         os.Getenv("METRICS_ADDR"),
		DatabaseURL:         os.Getenv("DATABASE_URL"),
		JWTSecret:           os.Getenv("AUTH_JWT_SECRET"),
		JWTIssuer:           get("AUTH_JWT_ISSUER", "eduline"),
		JWTAudience:         get("AUTH_JWT_AUDIENCE", "eduline-app"),
		MailDriver:          get("MAIL_DRIVER", "log"),
		MailAuthFrom:        get("MAIL_AUTH_FROM", "Eduline <noreply@contact.eduline.mn>"),
		MailFrom:            get("MAIL_FROM", "no-reply@eduline.mn"),
		ResendAPIKey:        os.Getenv("RESEND_API_KEY"),
		BitrixWebhookURL:    os.Getenv("BITRIX_WEBHOOK_URL"),
		BitrixAppToken:      os.Getenv("BITRIX_APP_TOKEN"),
		BitrixRatePerSec:    getFloat("BITRIX_RATE_PER_SEC", 2),
		BitrixCacheTTL:      getDuration("BITRIX_CACHE_TTL", 60*time.Second),
		BitrixWriteEnable:   get("BITRIX_WRITE_ENABLED", "false") == "true",
		CRMMirror:           get("CRM_MIRROR", "") == "1",
		CRMSaveFirst:        os.Getenv("CRM_SAVE_FIRST"),
		CRMWonItems:         os.Getenv("CRM_WON_ITEMS"),
		CRMContracts:        os.Getenv("CRM_CONTRACTS"),
		ToPDFURL:            os.Getenv("TOPDF_URL"),
		CRMEmails:           os.Getenv("CRM_EMAILS"),
		CRMInvoices:         os.Getenv("CRM_INVOICES"),
		CRMRules:            os.Getenv("CRM_RULES"),
		CRMOwnIDs:           os.Getenv("CRM_OWN_IDS"),
		FormsEnabled:        get("FORMS_ENABLED", "0") == "1",
		FormsIssueKey:       os.Getenv("FORMS_ISSUE_KEY"),
		FormsPrivacyURL:     os.Getenv("FORMS_PRIVACY_URL"),
		FormsMinFillSeconds: getFloat("FORMS_MIN_FILL_SECONDS", 8),
		BitrixPortalURL:     strings.TrimRight(os.Getenv("BITRIX_PORTAL_URL"), "/"),
		BitrixClientID:      os.Getenv("BITRIX_CLIENT_ID"),
		BitrixClientSecret:  os.Getenv("BITRIX_CLIENT_SECRET"),
		BitrixOAuthTokenURL: get("BITRIX_OAUTH_TOKEN_URL", "https://oauth.bitrix.info/oauth/token/"),
		CRMTokenKey:         os.Getenv("CRM_TOKEN_KEY"),
		PublicURL:           strings.TrimRight(get("PUBLIC_URL", "http://localhost:8080"), "/"),
		AdminPath:           get("ADMIN_PATH", "/admin"),
		MetaAppID:           os.Getenv("META_APP_ID"),
		MetaAppSecret:       os.Getenv("META_APP_SECRET"),
		MetaVerifyToken:     os.Getenv("META_VERIFY_TOKEN"),
		MetaGraphURL:        "https://graph.facebook.com/" + get("META_GRAPH_VERSION", "v26.0"),
		AdminWebDir:         os.Getenv("ADMIN_WEB_DIR"),
		StorageConfig:       LoadStorage(),
		PushDriver:          get("PUSH_DRIVER", "log"),
		ExpoPushToken:       os.Getenv("EXPO_ACCESS_TOKEN"),
		SentryDSN:           os.Getenv("SENTRY_DSN"),
		AdminSentryDSN:      os.Getenv("ADMIN_SENTRY_DSN"),
		CORSOrigins:         split(get("CORS_ORIGINS", "*")),
		AppMinIOS:           os.Getenv("APP_MIN_VERSION_IOS"),
		AppLatestIOS:        os.Getenv("APP_LATEST_VERSION_IOS"),
		AppStoreURLIOS:      os.Getenv("APP_STORE_URL_IOS"),
		AppMinAndroid:       os.Getenv("APP_MIN_VERSION_ANDROID"),
		AppLatestAndroid:    os.Getenv("APP_LATEST_VERSION_ANDROID"),
		AppStoreURLAndroid:  os.Getenv("APP_STORE_URL_ANDROID"),
		WorkerInline:        get("WORKER_INLINE", "true") == "true",
		MigrateOnStart:      get("MIGRATE_ON_START", "false") == "true",
		SeedDemo:            get("SEED_DEMO", "false") == "true",
		DevToolsEnabled:     get("DEV_TOOLS_ENABLED", "false") == "true",
	}
	qpay, err := readQPay(c.Env)
	if err != nil {
		return c, err
	}
	c.QPay = qpay
	retention, err := strconv.Atoi(get("CHAT_RETENTION_DAYS", "0"))
	if err != nil || retention < 0 || retention > 36500 {
		return c, fmt.Errorf("CHAT_RETENTION_DAYS must be between 0 and 36500")
	}
	c.ChatRetentionDays = retention
	c.ChatServiceEmail = os.Getenv("CHAT_SERVICE_EMAIL")
	if c.ChatServiceEmail == "" && c.Env == "dev" {
		c.ChatServiceEmail = "dashboard@example.com"
	}
	c.StaffPasswordLogin = !c.IsProd() && get("STAFF_PASSWORD_LOGIN", "true") == "true"
	c.StaffEmailCodes = get("STAFF_EMAIL_CODES", "0") == "1"
	demoDefault := "0"
	if c.Env == "dev" { // a developer's computer reaches the real portal only when asked to
		demoDefault = "1"
	}
	c.BitrixDemo = get("BITRIX_DEMO", demoDefault) == "1"
	if c.BitrixDemo && c.IsProd() {
		return c, fmt.Errorf("BITRIX_DEMO=1 is not allowed in prod: the student app would see made-up students")
	}
	if c.BitrixDemo { // no robots there: our app makes test students' contracts, school items and e-mails
		for _, mode := range []*string{&c.CRMWonItems, &c.CRMContracts, &c.CRMEmails} {
			if *mode == "" {
				*mode = "test"
			}
		}
	}
	// The demo portal on a developer's computer: without a key, no register or passport number can be saved there, so no
	// contract could be tried. Anywhere else a missing key stays missing.
	if c.BitrixDemo && c.Env == "dev" && c.CRMTokenKey == "" {
		c.CRMTokenKey = devTokenKey
	}
	// Our database is where changes are made: with the copy on, everything is saved here first unless told otherwise.
	switch {
	case c.CRMSaveFirst == "off":
		c.CRMSaveFirst = ""
	case c.CRMSaveFirst == "" && c.CRMMirror:
		c.CRMSaveFirst = "all"
	}
	if !slices.Contains([]string{"", "test", "fields", "all"}, c.CRMSaveFirst) {
		return c, fmt.Errorf("CRM_SAVE_FIRST must be empty, off, test, fields or all")
	}
	if !slices.Contains([]string{"", "test", "all"}, c.CRMWonItems) {
		return c, fmt.Errorf("CRM_WON_ITEMS must be empty, test or all")
	}
	if !slices.Contains([]string{"", "test", "all"}, c.CRMContracts) {
		return c, fmt.Errorf("CRM_CONTRACTS must be empty, test or all")
	}
	if !slices.Contains([]string{"", "test", "all"}, c.CRMEmails) {
		return c, fmt.Errorf("CRM_EMAILS must be empty, test or all")
	}
	if !slices.Contains([]string{"", "test", "all"}, c.CRMInvoices) {
		return c, fmt.Errorf("CRM_INVOICES must be empty, test or all")
	}
	if !slices.Contains([]string{"", "test", "all"}, c.CRMRules) {
		return c, fmt.Errorf("CRM_RULES must be empty, test or all")
	}
	if !slices.Contains([]string{"", "test", "all"}, c.CRMOwnIDs) {
		return c, fmt.Errorf("CRM_OWN_IDS must be empty, test or all")
	}
	if c.StaffEmailCodes && c.IsProd() && c.MailDriver != "resend" {
		return c, fmt.Errorf("STAFF_EMAIL_CODES needs MAIL_DRIVER=resend in prod: the sign-in codes must reach people")
	}
	if c.FormsEnabled && !c.CRMMirror {
		return c, fmt.Errorf("FORMS_ENABLED needs CRM_MIRROR=1: the forms save in our copy")
	}
	if c.CRMOwnIDs != "" && !c.CRMMirror {
		return c, fmt.Errorf("CRM_OWN_IDS needs CRM_MIRROR=1: records made here live in our copy")
	}
	if c.CRMSaveFirst != "" && !c.CRMMirror {
		return c, fmt.Errorf("CRM_SAVE_FIRST needs CRM_MIRROR=1: changes are saved in our copy")
	}
	for k, v := range map[string]string{
		"APP_MIN_VERSION_IOS": c.AppMinIOS, "APP_LATEST_VERSION_IOS": c.AppLatestIOS,
		"APP_MIN_VERSION_ANDROID": c.AppMinAndroid, "APP_LATEST_VERSION_ANDROID": c.AppLatestAndroid,
	} {
		if v != "" && !appVersionRe.MatchString(v) {
			return c, fmt.Errorf("%s must look like 1.3.0", k)
		}
	}
	// A build told to update needs somewhere to get the update.
	if (c.AppMinIOS != "" && c.AppStoreURLIOS == "") || (c.AppMinAndroid != "" && c.AppStoreURLAndroid == "") {
		return c, fmt.Errorf("APP_MIN_VERSION_IOS / _ANDROID need APP_STORE_URL_IOS / _ANDROID: the app's update button opens it")
	}
	if (c.MetaAppSecret == "") != (c.MetaVerifyToken == "") {
		return c, fmt.Errorf("META_APP_SECRET and META_VERIFY_TOKEN go together: set both or neither")
	}
	if c.MetaAppSecret != "" && c.CRMTokenKey == "" {
		return c, fmt.Errorf("META_APP_SECRET needs CRM_TOKEN_KEY: the pages' keys are kept sealed with it")
	}
	if !graphVersionRe.MatchString(c.MetaGraphURL) {
		return c, fmt.Errorf("META_GRAPH_VERSION must look like v26.0")
	}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("DATABASE_URL is required")
	}
	if len(c.JWTSecret) < 32 {
		return c, fmt.Errorf("AUTH_JWT_SECRET must be set (32+ random characters: openssl rand -hex 32)")
	}
	return c, nil
}

// devTokenKey seals made-up numbers only (32 bytes, base64url).
const devTokenKey = "bG9jYWwtZGV2ZWxvcG1lbnQtb25seS1zZWFsLWtleSE" //nolint:gosec // G101: not a secret, never used outside the local demo

var appVersionRe = regexp.MustCompile(`^\d{1,4}(\.\d{1,4}){0,3}$`)

var graphVersionRe = regexp.MustCompile(`/v\d{1,3}\.\d$`)

func (c Config) IsProd() bool { return c.Env == "prod" }

// SocialDemo: Facebook and Instagram are made up, like the Bitrix24 demo (never in prod).
func (c Config) SocialDemo() bool { return c.BitrixDemo && !c.IsProd() }

// SocialOn: pages can be connected and chats come in.
func (c Config) SocialOn() bool {
	return c.CRMTokenKey != "" && (c.SocialDemo() || (c.MetaAppSecret != "" && c.MetaVerifyToken != ""))
}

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

type StorageConfig struct {
	S3Endpoint  string
	S3Region    string
	S3Bucket    string
	S3AccessKey string
	S3SecretKey string
	S3UseSSL    bool
	// S3PublicEndpoint: host:port clients reach the bucket on, if not S3Endpoint (local Docker + phone).
	S3PublicEndpoint string
	// FileKey encrypts students' files before they reach the bucket (storage/sealed.go): 32 bytes, base64url. Empty =
	// files are stored as they are. Never change or lose it: the files sealed with it can't be read without it.
	FileKey string
}

// LoadStorage also serves the OCR process, which needs no API signing keys.
func LoadStorage() StorageConfig {
	return StorageConfig{
		S3Endpoint:       os.Getenv("S3_ENDPOINT"),
		S3Region:         get("S3_REGION", "ap-northeast-1"),
		S3Bucket:         get("S3_BUCKET", "eduline"),
		S3AccessKey:      os.Getenv("S3_ACCESS_KEY"),
		S3SecretKey:      os.Getenv("S3_SECRET_KEY"),
		S3UseSSL:         get("S3_USE_SSL", "true") == "true",
		S3PublicEndpoint: os.Getenv("S3_PUBLIC_ENDPOINT"),
		FileKey:          os.Getenv("FILE_ENCRYPTION_KEY"),
	}
}
