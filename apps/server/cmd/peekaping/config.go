package main

import (
	"fmt"
	"time"

	"peekaping/internal/config"
	"peekaping/internal/httpx"
	"peekaping/internal/modules/healthcheck/executor"
	"peekaping/internal/web"

	"github.com/go-playground/validator/v10"
)

// Config defines the configuration schema of peekaping, single mode's one process (ADR 0002,
// section 5). Its variables keep the names, defaults and meaning they have for the API service,
// and CHECK_CONCURRENCY sizes the scheduler's check pool. It needs no Redis.
type Config struct {
	// Which variables the environment set: an install setting whose variable is set is locked to it
	config.Environment

	// Server configuration
	Port      string `env:"SERVER_PORT" validate:"required,port" default:"8034"`
	ClientURL string `env:"CLIENT_URL" validate:"url" default:"http://localhost:3000"`

	// Database configuration. Single mode stores its data in SQLite or PostgreSQL.
	DBHost string `env:"DB_HOST"`                           // validated in Validate()
	DBPort string `env:"DB_PORT"`                           // validated in Validate()
	DBName string `env:"DB_NAME" validate:"required,min=1"` // validated in Validate()
	DBUser string `env:"DB_USER"`                           // validated in Validate()
	DBPass string `env:"DB_PASS"`                           // validated in Validate()
	DBType string `env:"DB_TYPE" validate:"required,db_type"`
	DBUri  string `env:"DB_URI"`

	// The sslmode of the PostgreSQL connection; MySQL and SQLite don't read it
	DBSSLMode string `env:"DB_SSLMODE" validate:"oneof=disable allow prefer require verify-ca verify-full" default:"disable"`

	// Which check the process runs when it opens SQLite: quick (PRAGMA quick_check), full
	// (PRAGMA integrity_check, which reads the whole file) or off. A finding stops startup.
	SQLiteStartupCheck string `env:"SQLITE_STARTUP_CHECK" validate:"oneof=quick full off" default:"quick"`

	// Common settings
	Mode     string `env:"MODE" validate:"required,oneof=dev prod test" default:"dev"`
	LogLevel string `env:"LOG_LEVEL" validate:"omitempty,log_level" default:"info"`
	Timezone string `env:"TZ" validate:"required" default:"UTC"`

	// Cluster mode's Redis configuration. Single mode uses no Redis: these are read only so
	// that peekaping can say it ignores them.
	RedisHost     string `env:"REDIS_HOST"`
	RedisPort     string `env:"REDIS_PORT"`
	RedisUsername string `env:"REDIS_USERNAME"`
	RedisPassword string `env:"REDIS_PASSWORD"`
	RedisDB       string `env:"REDIS_DB"`

	// The scheduler runs this many checks at the same time. A check that is due while the
	// pool is full waits for a free slot.
	CheckConcurrency int `env:"CHECK_CONCURRENCY" validate:"min=1" default:"128"`

	// Bruteforce protection settings
	BruteforceMaxAttempts int           `env:"BRUTEFORCE_MAX_ATTEMPTS" default:"20"`
	BruteforceWindow      time.Duration `env:"BRUTEFORCE_WINDOW" default:"1m"`
	BruteforceLockout     time.Duration `env:"BRUTEFORCE_LOCKOUT" default:"1m"`

	// A second login lockout counter per account, whatever the client's address
	BruteforceAccountMaxAttempts int           `env:"BRUTEFORCE_ACCOUNT_MAX_ATTEMPTS" default:"100"`
	BruteforceAccountWindow      time.Duration `env:"BRUTEFORCE_ACCOUNT_WINDOW" default:"10m"`
	BruteforceAccountLockout     time.Duration `env:"BRUTEFORCE_ACCOUNT_LOCKOUT" default:"1m"`

	// Proxies whose X-Forwarded-For and X-Real-IP headers count: IP addresses and CIDR
	// ranges, comma-separated. Empty trusts nobody. Validated in Validate().
	TrustedProxies string `env:"TRUSTED_PROXIES"`

	// Origins whose pages may read the API's responses: comma-separated, "*" alone for any.
	// Empty allows the origin of CLIENT_URL. Validated in Validate().
	CORSOrigins string `env:"CORS_ORIGINS"`

	// The largest Uptime Kuma database an owner may upload to import, in MiB. The upload is kept in
	// the temporary directory (TMPDIR) until it is read, so that needs as much free space.
	KumaImportMaxMB int `env:"KUMA_IMPORT_MAX_MB" validate:"min=1,max=102400" default:"1024"`

	ServiceName string `env:"SERVICE_NAME" validate:"required,min=1" default:"peekaping"`

	// Prometheus metrics
	// Set to true to expose an unauthenticated /metrics endpoint for Prometheus
	// to scrape. Off by default since it exposes monitor names and status.
	MetricsEnabled bool `env:"METRICS_ENABLED" default:"false"`

	// A port that serves /metrics alone, on all interfaces, instead of the API port. Unset (the
	// default), /metrics is on the API port. Needs METRICS_ENABLED=true and must differ from
	// SERVER_PORT, which config.ValidateMetricsPort checks.
	MetricsPort string `env:"METRICS_PORT"`

	// How many days the hourly cleanup keeps notification history. Certificate expiry
	// records stop a notification from being sent twice, so they are kept until the
	// certificate changes or the monitor is deleted; the setting applies to other record types.
	// The minimum is 30. 0 counts as unset and gives the default, as for every int setting.
	NotificationHistoryRetentionDays int `env:"NOTIFICATION_HISTORY_RETENTION_DAYS" validate:"min=30" default:"90"`

	// How many days the hourly cleanup keeps the TLS info that monitors record. 0 counts as
	// unset and gives the default.
	TLSInfoRetentionDays int `env:"TLS_INFO_RETENTION_DAYS" validate:"min=1" default:"30"`

	// Usage ping (ADR 0003): on until an admin opts out. TELEMETRY=off forces
	// it off, and TELEMETRY_URL moves where it is sent.
	Telemetry    string `env:"TELEMETRY"`
	TelemetryURL string `env:"TELEMETRY_URL" default:"https://telemetry.peekaping.com/v1/ping"`

	// Error reports (ADR 0003): on until an admin opts out. ERROR_REPORTING=off
	// forces them off, and ERROR_REPORTING_DSN replaces the Sentry DSN built into the binary.
	ErrorReporting    string `env:"ERROR_REPORTING"`
	ErrorReportingDSN string `env:"ERROR_REPORTING_DSN"`

	// The local probe's token in cluster mode. Single mode doesn't use it: its process checks the
	// local probe's monitors, and refuses a probe instance that uses the local probe's token. It
	// is read only so that peekaping can say it ignores it, whatever its length.
	ProbeBootstrapToken string `env:"PROBE_BOOTSTRAP_TOKEN"`

	// How long an online probe's instances may all go unseen before the probe counts as offline.
	// A Go duration, from config.MinProbeOfflineAfter to config.MaxProbeOfflineAfter. Validated in
	// Validate().
	ProbeOfflineAfter time.Duration `env:"PROBE_OFFLINE_AFTER" default:"3m"`

	// The web app (ADR 0002, section 7). With WEB_DIR set to the web build, peekaping serves it
	// on SERVER_PORT beside the API. Unset, it serves the API alone.
	WebDir string `env:"WEB_DIR"` // validated in Validate()
	// Where the web app reaches the API, written to the /env.js peekaping generates. Empty means
	// the origin the web app is served from.
	APIURL string `env:"API_URL"`

	// Account emails: password reset, email verification and invites are sent by one sender for
	// the whole install. With ACCOUNT_SMTP_HOST unset (the default) they are off. Validated in
	// Validate(): ACCOUNT_SMTP_FROM is required when the host is set.
	AccountSMTPHost     string `env:"ACCOUNT_SMTP_HOST"`
	AccountSMTPPort     int    `env:"ACCOUNT_SMTP_PORT" validate:"min=1,max=65535" default:"587"`
	AccountSMTPUser     string `env:"ACCOUNT_SMTP_USER"`
	AccountSMTPPassword string `env:"ACCOUNT_SMTP_PASSWORD"`
	AccountSMTPFrom     string `env:"ACCOUNT_SMTP_FROM"`
	AccountSMTPTLS      string `env:"ACCOUNT_SMTP_TLS" validate:"oneof=starttls tls none" default:"starttls"`

	// Who may create an account: invite (the default) or open. Open signup needs a sender for
	// account emails; Turnstile (both keys or neither) guards open signups against bots. Validated
	// in Validate() by config.ValidateSignup.
	SignupMode             string `env:"SIGNUP_MODE" default:"invite"`
	SignupTurnstileSiteKey string `env:"SIGNUP_TURNSTILE_SITE_KEY"`
	SignupTurnstileSecret  string `env:"SIGNUP_TURNSTILE_SECRET"`

	// Monitor types this install refuses and does not run, comma-separated and empty by default.
	// Validated in Validate() against the types the server has an executor for.
	DisabledMonitorTypes string `env:"DISABLED_MONITOR_TYPES"`

	// BlockPrivateTargets keeps monitors from reaching loopback, private and link-local addresses
	// and cloud metadata. Off by default: a self-hosted install monitors its own network.
	BlockPrivateTargets bool `env:"BLOCK_PRIVATE_TARGETS" default:"false"`

	// BrowserURL is the Chromium that the browser checks run in: the address of its debugging port,
	// such as http://chromium:9222, or the ws:// address of a service that speaks the same protocol.
	// Empty, the default, is none. BrowserConcurrency is how many pages are open in it at the same
	// time. Checked by executor.ValidateBrowserSettings.
	BrowserURL         string `env:"BROWSER_URL"`
	BrowserConcurrency int    `env:"BROWSER_CONCURRENCY" default:"4"`

	// RDAPBootstrapURL is IANA's list of the servers that say when a domain expires, for the domain
	// expiry notifications. An install that can't reach it can name a copy.
	RDAPBootstrapURL string `env:"RDAP_BOOTSTRAP_URL" default:"https://data.iana.org/rdap/dns.json" validate:"required,url"`

	// VerifyCustomDomains makes a custom domain serve only once its owner has proved, by a TXT
	// record or a CNAME, that it points at this install. Off by default.
	VerifyCustomDomains bool `env:"VERIFY_CUSTOM_DOMAINS" default:"false"`
	// CustomDomainCNAMETarget is the host a custom domain may be a CNAME to. Empty means the host of
	// the public URL.
	CustomDomainCNAMETarget string `env:"CUSTOM_DOMAIN_CNAME_TARGET"`

	// Requests per minute a workspace, and one of its API keys, may make. 0, the default, is off.
	APIRateLimitPerWorkspace int `env:"API_RATE_LIMIT_PER_WORKSPACE" validate:"min=0" default:"0"`
	APIRateLimitPerAPIKey    int `env:"API_RATE_LIMIT_PER_API_KEY" validate:"min=0" default:"0"`

	// Checks per minute to one target host that one checking process runs, all workspaces together.
	// 0, the default, is off.
	ChecksPerHostPerMinute int `env:"CHECKS_PER_HOST_PER_MINUTE" validate:"min=0" default:"0"`

	// The smallest check interval and retry interval, in seconds, that a monitor can be saved with.
	// Never below 20: the timeout minimum (16) and the 0.8 rule rely on it.
	MinCheckInterval int `env:"MIN_CHECK_INTERVAL" validate:"min=20" default:"20"`

	// The install's default limits of a workspace that has none of its own (PP-160). Unset or 0,
	// the default, is no limit.
	WorkspaceLimitMonitors         int `env:"WORKSPACE_LIMIT_MONITORS" validate:"min=0" default:"0"`
	WorkspaceLimitMinCheckInterval int `env:"WORKSPACE_LIMIT_MIN_CHECK_INTERVAL" validate:"min=0" default:"0"`
	WorkspaceLimitStatusPages      int `env:"WORKSPACE_LIMIT_STATUS_PAGES" validate:"min=0" default:"0"`
	WorkspaceLimitCustomDomains    int `env:"WORKSPACE_LIMIT_CUSTOM_DOMAINS" validate:"min=0" default:"0"`
	WorkspaceLimitMembers          int `env:"WORKSPACE_LIMIT_MEMBERS" validate:"min=0" default:"0"`
	WorkspaceLimitOwnedWorkspaces  int `env:"WORKSPACE_LIMIT_OWNED_WORKSPACES" validate:"min=0" default:"0"`
	WorkspaceLimitProbesPerMonitor int `env:"WORKSPACE_LIMIT_PROBES_PER_MONITOR" validate:"min=0" default:"0"`
	WorkspaceLimitRetentionDays    int `env:"WORKSPACE_LIMIT_RETENTION_DAYS" validate:"min=0" default:"0"`

	// The install's name for its default limits, such as "Free tier", shown on a workspace's Usage
	// page. Unset by default.
	WorkspaceLimitsName string `env:"WORKSPACE_LIMITS_NAME"`

	// How a member of a suspended workspace gets in touch with whoever runs the install: free text,
	// an email address or a URL. Unset by default.
	SupportContact string `env:"SUPPORT_CONTACT"`

	// SSO sign-in with an OpenID Connect provider (PP-38). The issuer, the client ID and the client
	// secret turn it on, all three or none. Checked by config.ValidateOIDC.
	OIDCIssuerURL    string `env:"OIDC_ISSUER_URL"`
	OIDCClientID     string `env:"OIDC_CLIENT_ID"`
	OIDCClientSecret string `env:"OIDC_CLIENT_SECRET"`
	// OIDCProviderName is how the sign-in button names the provider: "SSO" when unset
	OIDCProviderName string `env:"OIDC_PROVIDER_NAME"`
	// OIDCScopes are the scopes a sign-in asks for, separated by spaces: "openid email profile" when unset
	OIDCScopes string `env:"OIDC_SCOPES"`
	// OIDCAutoCreateUsers makes an account for anyone the provider signs in, as a member of the
	// install's first workspace. Off by default: only people with an account or an invite get in.
	OIDCAutoCreateUsers bool `env:"OIDC_AUTO_CREATE_USERS" default:"false"`
	// OIDCTrustEmail takes the provider's email addresses as verified though it does not say so. Off
	// by default, since an unverified address could be someone else's and open their account.
	OIDCTrustEmail bool `env:"OIDC_TRUST_EMAIL" default:"false"`
	// DisablePasswordLogin refuses sign-in and signup with a password, so that SSO is the only way
	// in. It needs SSO to be set up.
	DisablePasswordLogin bool `env:"DISABLE_PASSWORD_LOGIN" default:"false"`

	// DisableAuth turns login off (PP-412): whoever can reach the address controls Peekaping. For an
	// install one person uses at home. Checked by config.ValidateDisableAuth.
	DisableAuth bool `env:"DISABLE_AUTH" default:"false"`
}

// LoadAndValidate loads and validates peekaping's configuration
func LoadAndValidate(path string) (*Config, error) {
	cfg, err := config.LoadConfig[Config](path)
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}

	if err := Validate(&cfg); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return &cfg, nil
}

// Validate validates peekaping's configuration
func Validate(cfg *Config) error {
	for _, check := range []func(*Config) error{validateStorage, validateBruteforce, validateAddresses, validateProbe, validateAccountsAndMonitors, validateWebDir} {
		if err := check(cfg); err != nil {
			return err
		}
	}

	return nil
}

// validateStorage checks the database settings
func validateStorage(cfg *Config) error {
	// MongoDB storage was removed, and the db_type validator below would only call the value invalid
	if err := config.RefuseMongoStorage(cfg.DBType); err != nil {
		return err
	}

	// Validate using struct tags
	v := validator.New()
	config.RegisterCustomValidators(v)

	if err := v.Struct(cfg); err != nil {
		return err
	}

	// Validate database-specific requirements
	dbConfig := &config.DBConfig{
		DBHost:    cfg.DBHost,
		DBPort:    cfg.DBPort,
		DBName:    cfg.DBName,
		DBUser:    cfg.DBUser,
		DBPass:    cfg.DBPass,
		DBType:    cfg.DBType,
		DBSSLMode: cfg.DBSSLMode,
		DBUri:     cfg.DBUri,
	}

	if err := config.ValidateDatabaseCustomRules(dbConfig); err != nil {
		return fmt.Errorf("database validation failed: %w", err)
	}

	return nil
}

// validateBruteforce checks the login lockout settings
func validateBruteforce(cfg *Config) error {
	if cfg.BruteforceMaxAttempts <= 0 {
		return fmt.Errorf("BRUTEFORCE_MAX_ATTEMPTS must be greater than 0")
	}
	if cfg.BruteforceWindow <= 0 {
		return fmt.Errorf("BRUTEFORCE_WINDOW must be a positive duration")
	}
	if cfg.BruteforceLockout <= 0 {
		return fmt.Errorf("BRUTEFORCE_LOCKOUT must be a positive duration")
	}
	if cfg.BruteforceAccountMaxAttempts <= 0 {
		return fmt.Errorf("BRUTEFORCE_ACCOUNT_MAX_ATTEMPTS must be greater than 0")
	}
	if cfg.BruteforceAccountWindow <= 0 {
		return fmt.Errorf("BRUTEFORCE_ACCOUNT_WINDOW must be a positive duration")
	}
	if cfg.BruteforceAccountLockout <= 0 {
		return fmt.Errorf("BRUTEFORCE_ACCOUNT_LOCKOUT must be a positive duration")
	}

	return nil
}

// validateAddresses checks the settings that name a port, a proxy or an origin
func validateAddresses(cfg *Config) error {
	// A METRICS_PORT that isn't a port, equals SERVER_PORT or has no /metrics to serve stops startup
	if err := config.ValidateMetricsPort(cfg.MetricsEnabled, cfg.MetricsPort, cfg.Port); err != nil {
		return err
	}

	// A mistyped TRUSTED_PROXIES stops startup: ignoring it would hide a setup that doesn't
	// protect the login lockout the way its operator thinks it does.
	if _, err := httpx.ParseTrustedProxies(cfg.TrustedProxies); err != nil {
		return err
	}

	// So does a mistyped CORS_ORIGINS: ignoring it would leave the web app unable to read the
	// API's responses, with no sign of why.
	if _, err := httpx.ParseCORSOrigins(cfg.CORSOrigins, cfg.ClientURL); err != nil {
		return err
	}

	return nil
}

// validateProbe checks the local probe's settings
func validateProbe(cfg *Config) error {
	// A shorter limit would announce a probe offline while it restarts gracefully (see
	// probe.RetiredAt)
	if cfg.ProbeOfflineAfter < config.MinProbeOfflineAfter {
		return fmt.Errorf("PROBE_OFFLINE_AFTER must be at least %s", config.MinProbeOfflineAfter)
	}
	// The sweep forgets an instance after that long, so a longer limit would set a probe online on
	// an instance about to be pruned, and offline again (see config.MaxProbeOfflineAfter)
	if cfg.ProbeOfflineAfter > config.MaxProbeOfflineAfter {
		return fmt.Errorf("PROBE_OFFLINE_AFTER must be at most %s", config.MaxProbeOfflineAfter)
	}

	return nil
}

// validateAccountsAndMonitors checks the account email, signup, disabled monitor type and custom
// domain settings
func validateAccountsAndMonitors(cfg *Config) error {
	// A sender host without a sender address stops startup, not the first password reset
	if err := config.ValidateAccountSMTP(cfg.AccountSMTPHost, cfg.AccountSMTPFrom, cfg.AccountSMTPTLS); err != nil {
		return err
	}

	// A mistyped mode, open signup without a sender and half a Turnstile setting stop startup
	if err := config.ValidateSignup(cfg.SignupMode, cfg.SignupTurnstileSiteKey, cfg.SignupTurnstileSecret, cfg.AccountSMTPHost); err != nil {
		return err
	}

	// Half an SSO setup, and turning passwords off without SSO, stop startup
	if err := config.ValidateOIDC(cfg.OIDCIssuerURL, cfg.OIDCClientID, cfg.OIDCClientSecret, cfg.OIDCScopes, cfg.DisablePasswordLogin); err != nil {
		return err
	}

	// Login off beside a setting that contradicts it stops startup
	if err := config.ValidateDisableAuth(cfg.DisableAuth, cfg.SignupMode, cfg.OIDCIssuerURL, cfg.CORSOrigins); err != nil {
		return err
	}

	// A mistyped monitor type stops startup, with the types that exist
	if err := executor.ValidateBrowserSettings(executor.BrowserSettings{URL: cfg.BrowserURL, Concurrency: cfg.BrowserConcurrency}); err != nil {
		return err
	}
	if err := config.ValidateDisabledMonitorTypes(cfg.DisabledMonitorTypes, executor.KnownTypes()); err != nil {
		return err
	}

	// A CNAME target that isn't a host name stops startup, not every domain check
	if err := config.ValidateCustomDomainCNAMETarget(cfg.CustomDomainCNAMETarget); err != nil {
		return err
	}

	return nil
}

// validateWebDir checks that the web build, when there is one, can be served
func validateWebDir(cfg *Config) error {
	// A WEB_DIR without a web build fails at startup, not on every page load
	if cfg.WebDir != "" {
		if err := web.CheckDir(cfg.WebDir); err != nil {
			return fmt.Errorf("WEB_DIR=%s can't be served: %w. Set it to the web app's build, or unset it to serve the API alone", cfg.WebDir, err)
		}
	}

	return nil
}

// RedisSettings returns the names of the REDIS_* variables that are set, which peekaping
// ignores. It never returns their values.
func (c *Config) RedisSettings() []string {
	var set []string
	for _, setting := range []struct{ name, value string }{
		{"REDIS_HOST", c.RedisHost},
		{"REDIS_PORT", c.RedisPort},
		{"REDIS_USERNAME", c.RedisUsername},
		{"REDIS_PASSWORD", c.RedisPassword},
		{"REDIS_DB", c.RedisDB},
	} {
		if setting.value != "" {
			set = append(set, setting.name)
		}
	}
	return set
}

// ToInternalConfig converts peekaping's config to the internal config the modules read. It has
// no Redis settings and no probe bootstrap token, which single mode doesn't use.
func (c *Config) ToInternalConfig() *config.Config {
	return &config.Config{
		Environment:                    c.Environment,
		Port:                           c.Port,
		ClientURL:                      c.ClientURL,
		DBHost:                         c.DBHost,
		DBPort:                         c.DBPort,
		DBName:                         c.DBName,
		DBUser:                         c.DBUser,
		DBPass:                         c.DBPass,
		DBType:                         c.DBType,
		DBSSLMode:                      c.DBSSLMode,
		DBUri:                          c.DBUri,
		SQLiteStartupCheck:             c.SQLiteStartupCheck,
		Mode:                           c.Mode,
		LogLevel:                       c.LogLevel,
		Timezone:                       c.Timezone,
		CheckConcurrency:               c.CheckConcurrency,
		BruteforceMaxAttempts:          c.BruteforceMaxAttempts,
		BruteforceWindow:               c.BruteforceWindow,
		BruteforceLockout:              c.BruteforceLockout,
		BruteforceAccountMaxAttempts:   c.BruteforceAccountMaxAttempts,
		BruteforceAccountWindow:        c.BruteforceAccountWindow,
		BruteforceAccountLockout:       c.BruteforceAccountLockout,
		TrustedProxies:                 c.TrustedProxies,
		CORSOrigins:                    c.CORSOrigins,
		KumaImportMaxMB:                c.KumaImportMaxMB,
		ServiceName:                    c.ServiceName,
		MetricsEnabled:                 c.MetricsEnabled,
		MetricsPort:                    c.MetricsPort,
		Telemetry:                      c.Telemetry,
		TelemetryURL:                   c.TelemetryURL,
		ErrorReporting:                 c.ErrorReporting,
		ErrorReportingDSN:              c.ErrorReportingDSN,
		ProbeOfflineAfter:              c.ProbeOfflineAfter,
		AccountSMTPHost:                c.AccountSMTPHost,
		AccountSMTPPort:                c.AccountSMTPPort,
		AccountSMTPUser:                c.AccountSMTPUser,
		AccountSMTPPassword:            c.AccountSMTPPassword,
		AccountSMTPFrom:                c.AccountSMTPFrom,
		AccountSMTPTLS:                 c.AccountSMTPTLS,
		SignupMode:                     c.SignupMode,
		SignupTurnstileSiteKey:         c.SignupTurnstileSiteKey,
		SignupTurnstileSecret:          c.SignupTurnstileSecret,
		DisabledMonitorTypes:           c.DisabledMonitorTypes,
		BlockPrivateTargets:            c.BlockPrivateTargets,
		BrowserURL:                     c.BrowserURL,
		BrowserConcurrency:             c.BrowserConcurrency,
		RDAPBootstrapURL:               c.RDAPBootstrapURL,
		VerifyCustomDomains:            c.VerifyCustomDomains,
		CustomDomainCNAMETarget:        c.CustomDomainCNAMETarget,
		APIRateLimitPerWorkspace:       c.APIRateLimitPerWorkspace,
		APIRateLimitPerAPIKey:          c.APIRateLimitPerAPIKey,
		ChecksPerHostPerMinute:         c.ChecksPerHostPerMinute,
		MinCheckInterval:               c.MinCheckInterval,
		SupportContact:                 c.SupportContact,
		OIDCIssuerURL:                  c.OIDCIssuerURL,
		OIDCClientID:                   c.OIDCClientID,
		OIDCClientSecret:               c.OIDCClientSecret,
		OIDCProviderName:               c.OIDCProviderName,
		OIDCScopes:                     c.OIDCScopes,
		OIDCAutoCreateUsers:            c.OIDCAutoCreateUsers,
		OIDCTrustEmail:                 c.OIDCTrustEmail,
		DisablePasswordLogin:           c.DisablePasswordLogin,
		DisableAuth:                    c.DisableAuth,
		WorkspaceLimitMonitors:         c.WorkspaceLimitMonitors,
		WorkspaceLimitMinCheckInterval: c.WorkspaceLimitMinCheckInterval,
		WorkspaceLimitStatusPages:      c.WorkspaceLimitStatusPages,
		WorkspaceLimitCustomDomains:    c.WorkspaceLimitCustomDomains,
		WorkspaceLimitMembers:          c.WorkspaceLimitMembers,
		WorkspaceLimitOwnedWorkspaces:  c.WorkspaceLimitOwnedWorkspaces,
		WorkspaceLimitProbesPerMonitor: c.WorkspaceLimitProbesPerMonitor,
		WorkspaceLimitRetentionDays:    c.WorkspaceLimitRetentionDays,
		WorkspaceLimitsName:            c.WorkspaceLimitsName,

		NotificationHistoryRetentionDays: c.NotificationHistoryRetentionDays,
		TLSInfoRetentionDays:             c.TLSInfoRetentionDays,
	}
}
