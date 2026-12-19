package app

import (
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"net/url"
	"regexp"
	"strings"

	"cybercompass/internal/platform/config"
)

// releaseVersion is a SemVer 2.0.0 version (build metadata allowed); a "-dev" pre-release is a
// development build and never a release.
var releaseVersion = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)

// Finding is one unsafe setting the preflight found: the variable and what is wrong with it.
type Finding struct{ Setting, Problem string }

// Preflight checks a production configuration (SECURITY_REVIEW S2). It reads settings only (no
// database, no network), so the release task can stop before anything changes. Outside production
// it finds nothing: the development stack runs unsafe settings on purpose. A new production
// setting that is unsafe when wrong gets a check here and a row in SECURITY_REVIEW S2.
func Preflight(c config.Config) []Finding {
	if c.Env != config.EnvProduction {
		return nil
	}
	var out []Finding
	bad := func(setting, problem string) { out = append(out, Finding{setting, problem}) }
	https := func(setting, raw string) {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			bad(setting, "must be an https:// address (TLS ends at the load balancer; plain http leaks the session cookie)")
		}
	}

	https("APP_URL", c.URL)
	https("FRONTEND_URL", c.FrontendURL)
	if len(c.Origins) == 0 {
		bad("CORS_ALLOWED_ORIGINS", "must list the app's origin")
	}
	for _, o := range c.Origins {
		if o == "*" || !strings.HasPrefix(o, "https://") {
			bad("CORS_ALLOWED_ORIGINS", fmt.Sprintf("%q must be an https:// origin, never a wildcard", o))
		}
	}
	if !releaseVersion.MatchString(c.Version) || strings.Contains(c.Version, "-dev") {
		bad("VERSION", fmt.Sprintf("%q is not a release: build the image with APP_VERSION from the VERSION file (deploy.sh does)", c.Version))
	}

	if !c.Session.Secure {
		bad("SESSION_SECURE_COOKIE", "must be true: the session cookie must be Secure")
	}
	if d := strings.TrimPrefix(c.Session.Domain, "."); d == "" || strings.Contains(d, "/") || strings.Contains(d, ":") {
		bad("SESSION_DOMAIN", "must be the shared parent domain (example.com) so the app and the API see one session")
	}
	if c.Session.RememberDays > 90 {
		bad("SESSION_REMEMBER_DAYS", "must be at most 90")
	}
	if len(c.InternalAPIToken) < 32 {
		bad("INTERNAL_API_TOKEN", "must be a secret of at least 32 characters, the same on the api and the web service")
	}
	if len(c.TrustedProxies) == 0 {
		bad("TRUSTED_PROXIES", "must list the load balancer's addresses (the ranges in DEPLOYMENT_GCP), or every client shares one address and the per-address limits count them as one")
	}

	switch c.Mail.Mailer {
	case "smtp": // an external provider (D104), never a catcher such as Mailpit
		if h := strings.ToLower(c.Mail.Host); h == "" || !strings.Contains(h, ".") || isIP(h) || localName(h) {
			bad("MAIL_HOST", "must be the mail provider's host name (not localhost, an address or a local catcher such as mailpit)")
		}
		if c.Mail.Port != 587 {
			bad("MAIL_PORT", "must be 587, the submission port with STARTTLS (25 is blocked on cloud networks, and implicit TLS on 465 is not supported)")
		}
		if c.Mail.Username == "" || c.Mail.Password == "" {
			bad("MAIL_USERNAME", "MAIL_USERNAME and MAIL_PASSWORD must be set: the provider needs them, and the password is sent only over TLS, so a server without STARTTLS gets nothing")
		}
	default:
		bad("MAIL_MAILER", `must be "smtp" with a real provider (mail sent to a log never reaches a learner)`)
	}
	if c.Mail.FromAddress == "" {
		bad("MAIL_FROM_ADDRESS", "must be an address the mail service may send from")
	}

	if c.UploadsDisk != "s3" || c.S3.Bucket == "" {
		bad("UPLOADS_DISK", `must be "s3" with AWS_BUCKET set: a container disk is lost with the task`)
	}
	https("AWS_URL", c.S3.PublicURL)
	https("AWS_ENDPOINT", c.S3.Endpoint) // Cloud Storage's S3-compatible XML API (D104)
	if c.S3.PublicEndpoint != "" {
		https("AWS_PUBLIC_ENDPOINT", c.S3.PublicEndpoint)
	}
	if c.TransfersDisk != "s3" || c.TransfersBucket == "" {
		bad("TRANSFERS_DISK", `must be "s3" with AWS_TRANSFERS_BUCKET set: the api, worker and scheduler share no disk`)
	}
	if c.TransfersBucket != "" && c.TransfersBucket == c.S3.Bucket {
		bad("AWS_TRANSFERS_BUCKET", "must not be the uploads bucket: uploads are public, packages are not")
	}

	if c.DB.Host == "" || c.DB.Password == "" {
		bad("DB_HOST", "DB_HOST and DB_PASSWORD must be set (the password from the secret store)")
	}
	if c.DemoUserPassword != "" || c.DemoAdminPassword != "" {
		bad("DEMO_USER_PASSWORD", "the demo accounts must never be configured in production (also DEMO_ADMIN_PASSWORD)")
	}
	if c.LogFormat != "json" {
		bad("LOG_FORMAT", `must be "json" (Cloud Logging parses it)`)
	}
	if c.LogLevel < slog.LevelInfo {
		bad("LOG_LEVEL", "must be info or higher: debug logs hold request detail")
	}
	return out
}

// localName reports a host name that only resolves inside a private network or on this machine.
func localName(h string) bool {
	for _, suffix := range []string{".", ".local", ".internal", ".localhost", ".lan", ".home.arpa"} {
		if strings.HasSuffix(h, suffix) {
			return true
		}
	}
	return false
}

func isIP(host string) bool {
	_, err := netip.ParseAddr(strings.Trim(host, "[]"))
	return err == nil
}

// RunPreflight prints the findings and fails if there is one.
func RunPreflight(c config.Config, w io.Writer) error {
	if c.Env != config.EnvProduction {
		fmt.Fprintf(w, "APP_ENV is %q: the production preflight has nothing to check.\n", c.Env)
		return nil
	}
	findings := Preflight(c)
	for _, f := range findings {
		fmt.Fprintf(w, "  FAIL %-24s %s\n", f.Setting, f.Problem)
	}
	if len(findings) > 0 {
		return fmt.Errorf("the preflight found %d unsafe setting(s); nothing was changed", len(findings))
	}
	fmt.Fprintln(w, "Preflight passed.")
	return nil
}
