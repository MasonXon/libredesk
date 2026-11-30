package models

type General struct {
	SiteName                    string   `json:"app.site_name"`
	BrandName                   string   `json:"app.brand_name"`
	EmailFooter                 string   `json:"app.email_footer"`
	Lang                        string   `json:"app.lang"`
	MaxFileUploadSize           int      `json:"app.max_file_upload_size"`
	FaviconURL                  string   `json:"app.favicon_url"`
	LogoURL                     string   `json:"app.logo_url"`
	RootURL                     string   `json:"app.root_url"`
	AllowedFileUploadExtensions []string `json:"app.allowed_file_upload_extensions"`
	Timezone                    string   `json:"app.timezone"`
	BusinessHoursID             string   `json:"app.business_hours_id"`
	ShowConversationSubject     bool     `json:"app.show_conversation_subject"`
	BlockAssignAwayReassigning  bool     `json:"app.block_assign_away_reassigning"`
	CheckUpdates                *bool    `json:"app.check_updates"`
}

type EmailNotification struct {
	Username      string `json:"notification.email.username" db:"notification.email.username"`
	Host          string `json:"notification.email.host" db:"notification.email.host"`
	Port          int    `json:"notification.email.port" db:"notification.email.port"`
	Password      string `json:"notification.email.password" db:"notification.email.password"`
	MaxConns      int    `json:"notification.email.max_conns" db:"notification.email.max_conns"`
	IdleTimeout   string `json:"notification.email.idle_timeout" db:"notification.email.idle_timeout"`
	WaitTimeout   string `json:"notification.email.wait_timeout" db:"notification.email.wait_timeout"`
	AuthProtocol  string `json:"notification.email.auth_protocol" db:"notification.email.auth_protocol"`
	EmailAddress  string `json:"notification.email.email_address" db:"notification.email.email_address"`
	MaxMsgRetries int    `json:"notification.email.max_msg_retries" db:"notification.email.max_msg_retries"`
	TLSType       string `json:"notification.email.tls_type" db:"notification.email.tls_type"`
	TLSSkipVerify bool   `json:"notification.email.tls_skip_verify" db:"notification.email.tls_skip_verify"`
	HelloHostname string `json:"notification.email.hello_hostname" db:"notification.email.hello_hostname"`
	Enabled       bool   `json:"notification.email.enabled" db:"notification.email.enabled"`
}

// Integrations holds the configuration for the external sync adapter, its
// redaction rules, and the shared sync interval.
type Integrations struct {
	SyncInterval string `json:"integration.sync_interval"`

	// Inbox used for tickets imported from GitHub, zero means none configured.
	InboxID       int    `json:"integration.inbox_id"`
	MailCustomer  bool   `json:"integration.mail_customer"`
	CloseOnClose  bool   `json:"integration.close_on_close"`
	ClosedStatus  string `json:"integration.closed_status"`
	SLAWarnBefore string `json:"integration.sla_warn_before"`

	GitLabEnabled       bool     `json:"integration.gitlab.enabled"`
	GitLabBaseURL       string   `json:"integration.gitlab.base_url"`
	GitLabToken         string   `json:"integration.gitlab.token"`
	GitLabProject       string   `json:"integration.gitlab.project"`
	GitLabLabels        []string `json:"integration.gitlab.labels"`
	GitLabTriggerTag    string   `json:"integration.gitlab.trigger_tag"`
	GitLabWebhookSecret string   `json:"integration.gitlab.webhook_secret"`

	GitHubEnabled            bool     `json:"integration.github.enabled"`
	GitHubToken              string   `json:"integration.github.token"`
	GitHubRepositories       []string `json:"integration.github.repositories"`
	GitHubTLSInsecure        bool     `json:"integration.github.tls_insecure"`
	GitHubCACert             string   `json:"integration.github.ca_cert"`
	GitHubBaselineOnFirstRun bool     `json:"integration.github.baseline_on_first_run"`
	GitHubSyncComments       bool     `json:"integration.github.sync_comments"`
	GitHubTags               []string `json:"integration.github.tags"`
	GitHubWebhookSecret      string   `json:"integration.github.webhook_secret"`

	RedactionEnabled bool     `json:"integration.redaction.enabled"`
	RedactionTerms   []string `json:"integration.redaction.terms"`

	AIRedactionEnabled bool   `json:"integration.ai_redaction.enabled"`
	AIRedactionURL     string `json:"integration.ai_redaction.url"`
	AIRedactionKey     string `json:"integration.ai_redaction.key"`
	AIRedactionModel   string `json:"integration.ai_redaction.model"`
}

type Settings struct {
	EmailNotification
	General
	Integrations
}
