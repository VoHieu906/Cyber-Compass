// Package config reads the process configuration from the environment once, at start, into a
// typed struct. A missing or invalid value stops the process. Nothing
// is read from the environment anywhere else.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Environments the application knows. Production enables the strict cookie and header rules.
const (
	EnvLocal      = "local"
	EnvTesting    = "testing"
	EnvStaging    = "staging"
	EnvProduction = "production"
)

// Version is APP_VERSION alone, for `cybercompass version`, which runs without the rest of the
// configuration.
func Version(getenv func(string) string) string {
	if v := getenv("APP_VERSION"); v != "" {
		return v
	}
	return "dev"
}

// CheckEnv fails safe: APP_ENV has no default, and a value that is not one of the four
// environments stops the binary (owner decision, plan J.6). main calls it before every subcommand
// but version and healthcheck.
func CheckEnv(v string) error {
	switch v {
	case EnvLocal, EnvTesting, EnvStaging, EnvProduction:
		return nil
	case "":
		return errors.New("APP_ENV is not set: set it to local, testing, staging or production")
	}
	return fmt.Errorf("APP_ENV must be local, testing, staging or production, not %q", v)
}

type Config struct {
	Env     string // APP_ENV
	URL     string // APP_URL: the API's own public address
	Version string // APP_VERSION, reported by /api/v1/health

	FrontendURL string // FRONTEND_URL
	// Deadlines of the scheduler's tasks, in seconds (SCHEDULER_<TASK>_TIMEOUT_SECONDS).
	Scheduler SchedulerTimeouts
	Origins   []string // CORS_ALLOWED_ORIGINS (default: FRONTEND_URL), also the trusted origins for CSRF

	HTTPAddr string // HTTP_ADDR

	// TrustedProxies are the CIDRs (or addresses) of the load balancer: X-Forwarded-For is read
	// only from a peer inside them (TRUSTED_PROXIES). Empty trusts no header.
	TrustedProxies []netip.Prefix

	UploadsDisk       string // UPLOADS_DISK: "public" (a local directory) or "s3" (from F8 Phase 2b)
	UploadsRoot       string // UPLOADS_ROOT: the local directory of the public disk
	ContentScripted3D bool   // CONTENT_SCRIPTED_3D: false refuses new script-3d blocks

	// Content package transfers (ARCHITECTURE §6.10): "local" (a directory the api, worker and
	// scheduler share, development) or "s3" (the private transfers bucket, production).
	TransfersDisk   string // TRANSFERS_DISK
	TransfersRoot   string // TRANSFERS_ROOT: the directory of the local transfers disk
	TransfersBucket string // AWS_TRANSFERS_BUCKET: the transfers bucket when TRANSFERS_DISK=s3

	Mail Mail
	S3   S3

	InternalAPIToken string // INTERNAL_API_TOKEN: lets the Next.js server's public reads skip the per-address limit
	Session          Session

	// Demonstration accounts of db:seed; an empty password skips the account. Never committed.
	DemoUserPassword  string // DEMO_USER_PASSWORD
	DemoAdminPassword string // DEMO_ADMIN_PASSWORD

	DB DB

	LogLevel  slog.Level // LOG_LEVEL: debug, info, warn, error
	LogFormat string     // LOG_FORMAT: json or text
}

// Mail chooses how email leaves the server (F8 Phase 2b). Mail is always sent from a queued job.
type Mail struct {
	Mailer      string // MAIL_MAILER: smtp (Mailpit locally, a provider on 587 in production) or log
	Host        string // MAIL_HOST
	Port        int    // MAIL_PORT
	Username    string // MAIL_USERNAME
	Password    string // MAIL_PASSWORD
	FromAddress string // MAIL_FROM_ADDRESS
	FromName    string // MAIL_FROM_NAME
}

// S3 locates the uploads bucket when UPLOADS_DISK=s3, on an S3-compatible store (Cloud Storage's XML API in
// production, D104). The AWS_* names are the S3 SDK's: AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY hold the
// store's key (an HMAC key on Cloud Storage), read by the SDK's default credential chain.
type S3 struct {
	Bucket   string // AWS_BUCKET
	Region   string // AWS_DEFAULT_REGION
	Endpoint string // AWS_ENDPOINT: the store's S3 endpoint (https://storage.googleapis.com); required for an s3 disk
	// PublicEndpoint (AWS_PUBLIC_ENDPOINT) is the S3 address browsers can reach, when it differs from
	// Endpoint (a local S3 reached as http://s3:8333 inside Docker but http://localhost:9000 outside).
	// Presigned transfer URLs are built on it. Empty when browsers reach Endpoint itself.
	PublicEndpoint string
	PathStyle      bool   // AWS_USE_PATH_STYLE_ENDPOINT
	PublicURL      string // AWS_URL: where browsers load files from (the CDN); empty derives it from the bucket
}

// Session is the opaque session cookie (D.1).
type Session struct {
	Cookie       string        // the cookie name, cc_session
	Domain       string        // SESSION_DOMAIN: empty for a host-only cookie
	Secure       bool          // SESSION_SECURE_COOKIE: defaults to true in production
	Lifetime     time.Duration // SESSION_LIFETIME (minutes): inactivity before a session ends
	RememberDays int           // SESSION_REMEMBER_DAYS: the lifetime of a "remember me" session
}

type DB struct {
	Host     string
	Port     int
	Name     string
	User     string
	Password string
}

// Load reads the configuration through getenv (os.Getenv in production, a map in tests).
func Load(getenv func(string) string) (Config, error) {
	r := reader{getenv: getenv}
	c := Config{
		Env:         getenv("APP_ENV"),
		URL:         strings.TrimRight(r.str("APP_URL", "http://localhost:8000"), "/"),
		Version:     r.str("APP_VERSION", "dev"),
		FrontendURL: strings.TrimRight(r.str("FRONTEND_URL", "http://localhost:3000"), "/"),
		Scheduler: SchedulerTimeouts{
			Reminders: time.Duration(r.int("SCHEDULER_REMINDERS_TIMEOUT_SECONDS", 600)) * time.Second,
			Prune:     time.Duration(r.int("SCHEDULER_PRUNE_TIMEOUT_SECONDS", 300)) * time.Second,
			Metrics:   time.Duration(r.int("SCHEDULER_METRICS_TIMEOUT_SECONDS", 20)) * time.Second,
		},
		HTTPAddr:          r.str("HTTP_ADDR", ":8080"),
		UploadsDisk:       r.str("UPLOADS_DISK", "public"),
		UploadsRoot:       r.str("UPLOADS_ROOT", "storage/public"),
		ContentScripted3D: r.bool("CONTENT_SCRIPTED_3D", true),
		TransfersDisk:     r.str("TRANSFERS_DISK", "local"),
		TransfersRoot:     r.str("TRANSFERS_ROOT", "storage/transfers"),
		TransfersBucket:   r.str("AWS_TRANSFERS_BUCKET", ""),
		Mail: Mail{
			Mailer:      r.str("MAIL_MAILER", "smtp"),
			Host:        r.nullable("MAIL_HOST", "127.0.0.1"),
			Port:        r.int("MAIL_PORT", 1025),
			Username:    r.nullable("MAIL_USERNAME", ""),
			Password:    r.nullable("MAIL_PASSWORD", ""),
			FromAddress: r.nullable("MAIL_FROM_ADDRESS", "no-reply@cybercompass.test"),
			FromName:    r.nullable("MAIL_FROM_NAME", "CyberCompass"),
		},
		S3: S3{
			Bucket:         r.str("AWS_BUCKET", ""),
			Region:         r.str("AWS_DEFAULT_REGION", "ap-southeast-1"),
			Endpoint:       strings.TrimRight(r.str("AWS_ENDPOINT", ""), "/"),
			PublicEndpoint: strings.TrimRight(r.str("AWS_PUBLIC_ENDPOINT", ""), "/"),
			PathStyle:      r.bool("AWS_USE_PATH_STYLE_ENDPOINT", false),
			PublicURL:      strings.TrimRight(r.str("AWS_URL", ""), "/"),
		},
		InternalAPIToken:  r.str("INTERNAL_API_TOKEN", ""),
		DemoUserPassword:  r.str("DEMO_USER_PASSWORD", ""),
		DemoAdminPassword: r.str("DEMO_ADMIN_PASSWORD", ""),
		Session: Session{
			Cookie:       "cc_session",
			Domain:       r.str("SESSION_DOMAIN", ""),
			Lifetime:     time.Duration(r.int("SESSION_LIFETIME", 120)) * time.Minute,
			RememberDays: r.int("SESSION_REMEMBER_DAYS", 30),
		},
		DB: DB{
			Host:     r.str("DB_HOST", "127.0.0.1"),
			Port:     r.int("DB_PORT", 3306),
			Name:     r.str("DB_DATABASE", "cybercompass"),
			User:     r.str("DB_USERNAME", "cybercompass"),
			Password: r.str("DB_PASSWORD", ""),
		},
		LogLevel:  r.level("LOG_LEVEL", slog.LevelInfo),
		LogFormat: r.str("LOG_FORMAT", "json"),
	}
	c.Session.Secure = r.bool("SESSION_SECURE_COOKIE", c.IsProduction())
	c.TrustedProxies = r.prefixes("TRUSTED_PROXIES")
	c.Origins = r.list("CORS_ALLOWED_ORIGINS", []string{c.FrontendURL})

	if err := errors.Join(r.errs...); err != nil {
		return Config{}, err
	}
	return c, c.validate()
}

func (c Config) IsProduction() bool { return c.Env == EnvProduction || c.Env == EnvStaging }

func (c Config) validate() error {
	var errs []error
	if t := c.Scheduler; t.Reminders <= 0 || t.Prune <= 0 || t.Metrics <= 0 {
		errs = append(errs, errors.New("the SCHEDULER_*_TIMEOUT_SECONDS settings must be positive"))
	}
	if err := CheckEnv(c.Env); err != nil {
		errs = append(errs, err)
	}
	if c.LogFormat != "json" && c.LogFormat != "text" {
		errs = append(errs, fmt.Errorf("LOG_FORMAT must be json or text, not %q", c.LogFormat))
	}
	switch c.UploadsDisk {
	case "public":
	case "s3":
		if c.S3.Bucket == "" {
			errs = append(errs, errors.New("UPLOADS_DISK=s3 needs AWS_BUCKET"))
		}
		if c.S3.Endpoint == "" {
			errs = append(errs, errors.New("UPLOADS_DISK=s3 needs AWS_ENDPOINT (https://storage.googleapis.com on GCP)"))
		}
	default:
		errs = append(errs, fmt.Errorf("UPLOADS_DISK must be public or s3, not %q", c.UploadsDisk))
	}
	switch c.TransfersDisk {
	case "local":
	case "s3":
		if c.TransfersBucket == "" {
			errs = append(errs, errors.New("TRANSFERS_DISK=s3 needs AWS_TRANSFERS_BUCKET"))
		}
		if c.S3.Endpoint == "" {
			errs = append(errs, errors.New("TRANSFERS_DISK=s3 needs AWS_ENDPOINT (https://storage.googleapis.com on GCP)"))
		}
	default:
		errs = append(errs, fmt.Errorf("TRANSFERS_DISK must be local or s3, not %q", c.TransfersDisk))
	}
	switch c.Mail.Mailer {
	case "smtp", "log":
	default:
		errs = append(errs, fmt.Errorf("MAIL_MAILER must be smtp or log, not %q", c.Mail.Mailer))
	}
	if c.Session.Lifetime < time.Minute || c.Session.RememberDays < 1 {
		errs = append(errs, errors.New("SESSION_LIFETIME (minutes) and SESSION_REMEMBER_DAYS must be positive"))
	}
	if len(c.Origins) == 0 {
		errs = append(errs, errors.New("CORS_ALLOWED_ORIGINS (or FRONTEND_URL) must name the frontend origin"))
	}
	for _, o := range c.Origins {
		if u, err := url.Parse(o); err != nil || u.Scheme == "" || u.Host == "" || (u.Path != "" && u.Path != "/") {
			errs = append(errs, fmt.Errorf("CORS_ALLOWED_ORIGINS: %q is not an origin (scheme://host[:port])", o))
		}
	}
	if c.DB.Host == "" || c.DB.Name == "" || c.DB.User == "" {
		errs = append(errs, errors.New("DB_HOST, DB_DATABASE and DB_USERNAME are required"))
	}
	return errors.Join(errs...)
}

type reader struct {
	getenv func(string) string
	errs   []error
}

// SchedulerTimeouts are the deadlines of one run of each scheduled task.
type SchedulerTimeouts struct{ Reminders, Prune, Metrics time.Duration }

func (r *reader) str(key, def string) string {
	if v := strings.TrimSpace(r.getenv(key)); v != "" {
		return v
	}
	return def
}

func (r *reader) int(key string, def int) int {
	v := r.str(key, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		r.errs = append(r.errs, fmt.Errorf("%s must be a whole number, not %q", key, v))
	}
	return n
}

func (r *reader) bool(key string, def bool) bool {
	v := r.str(key, "")
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		r.errs = append(r.errs, fmt.Errorf("%s must be true or false, not %q", key, v))
	}
	return b
}

func (r *reader) level(key string, def slog.Level) slog.Level {
	v := r.str(key, "")
	if v == "" {
		return def
	}
	var l slog.Level
	if err := l.UnmarshalText([]byte(v)); err != nil {
		r.errs = append(r.errs, fmt.Errorf("%s must be debug, info, warn or error, not %q", key, v))
	}
	return l
}

// list reads a comma-separated value; trailing slashes are trimmed so origins compare exactly.
func (r *reader) list(key string, def []string) []string {
	v := r.str(key, "")
	if v == "" {
		return def
	}
	var out []string
	for _, item := range strings.Split(v, ",") {
		if item = strings.TrimRight(strings.TrimSpace(item), "/"); item != "" {
			out = append(out, item)
		}
	}
	return out
}

// prefixes reads a comma-separated list of CIDRs; a bare address means that one host.
func (r *reader) prefixes(key string) []netip.Prefix {
	var out []netip.Prefix
	for _, item := range strings.Split(r.str(key, ""), ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if p, err := netip.ParsePrefix(item); err == nil {
			out = append(out, p.Masked())
		} else if a, err := netip.ParseAddr(item); err == nil {
			out = append(out, netip.PrefixFrom(a, a.BitLen()))
		} else {
			r.errs = append(r.errs, fmt.Errorf("%s: %q is not a CIDR or an address", key, item))
		}
	}
	return out
}

// nullable is str, where the literal "null" (a habit in .env files) counts as unset.
func (r *reader) nullable(key, def string) string {
	if v := r.str(key, ""); v != "" && !strings.EqualFold(v, "null") {
		return v
	}
	return def
}
