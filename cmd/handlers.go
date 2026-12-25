package main

import (
	"context"
	"encoding/json"
	"mime"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/ws"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

const (
	maxPageSize = 500
	maxPage     = 100000
	maxIDsParam = 200
)

// initHandlers initializes the HTTP routes and handlers for the application.
func initHandlers(g *fastglue.Fastglue, hub *ws.Hub) {
	// Authentication.
	g.POST("/api/v1/auth/login", rateLimit(checkCSRF(sessionLogin(handleLogin)), "auth"))
	g.POST("/api/v1/auth/login/2fa", rateLimit(checkCSRF(sessionLogin(handleLogin2FA)), "auth"))
	g.POST("/api/v1/auth/logout", sharedSessionAuth(handleLogout))
	g.GET("/api/v1/auth/csrf", rateLimit(handleCSRFCookie, "auth"))
	g.GET("/api/v1/oidc/{id}/login", rateLimit(handleOIDCLogin, "auth"))
	g.GET("/api/v1/oidc/{id}/finish", rateLimit(sessionLogin(handleOIDCCallback), "auth"))

	// Customer portal sign-in and session. These share the agent session cookie and CSRF cookie.
	g.GET("/api/v1/portal/session", rateLimit(portalEnabled(handlePortalSession), "portal"))
	g.POST("/api/v1/portal/login/code", rateLimit(portalEnabled(checkCSRF(handlePortalLoginCode)), "portal_auth"))
	g.POST("/api/v1/portal/login/verify", rateLimit(portalEnabled(checkCSRF(handlePortalLoginVerify)), "portal_auth"))
	g.POST("/api/v1/portal/login/2fa", rateLimit(portalEnabled(checkCSRF(handlePortalLogin2FA)), "portal_auth"))

	// Customer portal data. Every route here is contact-only and scoped to the signed-in contact.
	g.GET("/api/v1/portal/config", rateLimit(portalEnabled(handlePortalDataConfig), "portal"))
	g.GET("/api/v1/portal/forms/{id}", rateLimit(portalEnabled(portalContactAuth(handlePortalDataForm)), "portal"))
	g.GET("/api/v1/portal/tickets", rateLimit(portalEnabled(portalContactAuth(handlePortalDataTickets)), "portal"))
	g.GET("/api/v1/portal/link-previews", rateLimit(portalEnabled(portalContactAuth(handlePortalGetLinkPreviews)), "portal_link_preview"))
	g.GET("/api/v1/portal/link-previews/image", rateLimit(portalEnabled(portalContactAuth(handlePortalProxyPreviewImage)), "portal_link_preview_image"))
	g.GET("/api/v1/portal/search", rateLimit(portalEnabled(portalContactAuth(handlePortalDataSearch)), "portal"))
	g.GET("/api/v1/portal/me", rateLimit(portalEnabled(portalContactAuth(handlePortalDataAccount)), "portal"))
	g.PUT("/api/v1/portal/me", rateLimit(portalEnabled(portalCSRF(portalContactAuth(handlePortalDataUpdateAccount))), "portal"))
	g.POST("/api/v1/portal/account/email/code", rateLimit(portalEnabled(portalCSRF(portalContactAuth(handlePortalAccountEmailCode))), "portal_auth"))
	g.POST("/api/v1/portal/account/email", rateLimit(portalEnabled(portalCSRF(portalContactAuth(handlePortalAccountEmail))), "portal_auth"))
	g.POST("/api/v1/portal/account/password", rateLimit(portalEnabled(portalCSRF(portalContactAuth(handlePortalAccountPassword))), "portal_auth"))
	g.POST("/api/v1/portal/account/2fa/setup", rateLimit(portalEnabled(portalCSRF(portalContactAuth(handlePortalTOTPSetup))), "portal_auth"))
	g.POST("/api/v1/portal/account/2fa/enable", rateLimit(portalEnabled(portalCSRF(portalContactAuth(handlePortalTOTPEnable))), "portal_auth"))
	g.POST("/api/v1/portal/account/2fa/disable", rateLimit(portalEnabled(portalCSRF(portalContactAuth(handlePortalTOTPDisable))), "portal_auth"))
	g.POST("/api/v1/portal/tickets", rateLimit(portalEnabled(portalCSRF(portalContactAuth(handlePortalDataCreateTicket))), "portal"))
	g.GET("/api/v1/portal/tickets/{number}", rateLimit(portalEnabled(portalContactAuth(handlePortalDataTicket)), "portal"))
	g.POST("/api/v1/portal/tickets/{number}/reply", rateLimit(portalEnabled(portalCSRF(portalContactAuth(handlePortalDataReply))), "portal"))
	g.POST("/api/v1/portal/tickets/{number}/read", rateLimit(portalEnabled(portalCSRF(portalContactAuth(handlePortalDataRead))), "portal"))

	// i18n.
	g.GET("/api/v1/lang", handleGetAvailableLanguages)
	g.GET("/api/v1/lang/{lang}", handleGetI18nLang)

	// Public config for app initialization.
	g.GET("/api/v1/config", handleGetConfig)

	// Media - supports both authenticated access and signed URLs.
	g.GET("/uploads/{uuid}", authOrSignedURL(handleServeMedia))
	g.POST("/api/v1/media", auth(handleMediaUpload))

	// Settings.
	g.GET("/api/v1/settings/general", auth(handleGetGeneralSettings))
	g.PUT("/api/v1/settings/general", perm(handleUpdateGeneralSettings, "general_settings:manage"))
	g.GET("/api/v1/settings/notifications/email", perm(handleGetEmailNotificationSettings, "notification_settings:manage"))
	g.PUT("/api/v1/settings/notifications/email", perm(handleUpdateEmailNotificationSettings, "notification_settings:manage"))
	g.GET("/api/v1/feishu/app", perm(handleGetFeishuApp, "notification_settings:manage"))
	g.PUT("/api/v1/feishu/app", perm(handleSaveFeishuApp, "notification_settings:manage"))
	g.POST("/api/v1/feishu/app/test", perm(handleTestFeishuApp, "notification_settings:manage"))
	g.GET("/api/v1/help-center-form-options", perm(handleGetHelpCenterFormOptions, "help_center:manage"))
	g.GET("/api/v1/portal-forms", perm(handleGetPortalForms, "general_settings:manage"))
	g.GET("/api/v1/portal-forms/{id}", perm(handleGetPortalForm, "general_settings:manage"))
	g.POST("/api/v1/portal-forms", perm(handleCreatePortalForm, "general_settings:manage"))
	g.PUT("/api/v1/portal-forms/{id}", perm(handleUpdatePortalForm, "general_settings:manage"))
	g.DELETE("/api/v1/portal-forms/{id}", perm(handleDeletePortalForm, "general_settings:manage"))
	g.GET("/api/v1/settings/portal", perm(handleGetPortalSettings, "general_settings:manage"))
	g.GET("/api/v1/settings/portal/help-centers", perm(handleGetPortalHelpCenters, "general_settings:manage"))
	g.PUT("/api/v1/settings/portal", perm(handleUpdatePortalSettings, "general_settings:manage"))

	// Integration instances.
	g.GET("/api/v1/integrations", perm(handleGetIntegrations, "integrations:manage"))
	g.GET("/api/v1/integrations/redaction-rules/defaults", perm(handleGetDefaultRedactionRules, "integrations:manage"))
	g.GET("/api/v1/integrations/{id}", perm(handleGetIntegration, "integrations:manage"))
	g.GET("/api/v1/integrations/{id}/history", perm(handleGetIntegrationHistory, "integrations:manage"))
	g.POST("/api/v1/integrations", perm(handleCreateIntegration, "integrations:manage"))
	g.PUT("/api/v1/integrations/{id}", perm(handleUpdateIntegration, "integrations:manage"))
	g.PUT("/api/v1/integrations/{id}/toggle", perm(handleToggleIntegration, "integrations:manage"))
	g.DELETE("/api/v1/integrations/{id}", perm(handleDeleteIntegration, "integrations:manage"))

	// OpenID connect single sign-on.
	g.GET("/api/v1/oidc", perm(handleGetAllOIDC, "oidc:manage"))
	g.POST("/api/v1/oidc", perm(handleCreateOIDC, "oidc:manage"))
	g.GET("/api/v1/oidc/{id}", perm(handleGetOIDC, "oidc:manage"))
	g.PUT("/api/v1/oidc/{id}", perm(handleUpdateOIDC, "oidc:manage"))
	g.DELETE("/api/v1/oidc/{id}", perm(handleDeleteOIDC, "oidc:manage"))

	// Conversations.
	g.GET("/api/v1/conversations/all", perm(handleGetAllConversations, "conversations:read_all"))
	g.GET("/api/v1/conversations/unassigned", perm(handleGetUnassignedConversations, "conversations:read_unassigned"))
	g.GET("/api/v1/conversations/assigned", perm(handleGetAssignedConversations, "conversations:read_assigned"))
	g.GET("/api/v1/conversations/mentioned", perm(handleGetMentionedConversations, "conversations:read"))
	g.GET("/api/v1/conversations/sidebar-counts", perm(handleGetSidebarCounts, "conversations:read"))
	g.GET("/api/v1/teams/{id}/conversations/unassigned", perm(handleGetTeamUnassignedConversations, "conversations:read_team_inbox"))
	g.GET("/api/v1/views/{id}/conversations", perm(handleGetViewConversations, "conversations:read"))
	g.GET("/api/v1/views/{id}/count", perm(handleGetViewCount, "conversations:read"))
	g.GET("/api/v1/conversations/{uuid}", perm(handleGetConversation, "conversations:read"))
	g.GET("/api/v1/conversations/{uuid}/participants", perm(handleGetConversationParticipants, "conversations:read"))
	g.PUT("/api/v1/conversations/{uuid}/assignee/user", perm(handleUpdateUserAssignee, "conversations:update_user_assignee"))
	g.PUT("/api/v1/conversations/{uuid}/assignee/team", perm(handleUpdateTeamAssignee, "conversations:update_team_assignee"))
	g.PUT("/api/v1/conversations/{uuid}/assignee/user/remove", perm(handleRemoveUserAssignee, "conversations:update_user_assignee"))
	g.PUT("/api/v1/conversations/{uuid}/assignee/team/remove", perm(handleRemoveTeamAssignee, "conversations:update_team_assignee"))
	g.PUT("/api/v1/conversations/{uuid}/priority", perm(handleUpdateConversationPriority, "conversations:update_priority"))
	g.POST("/api/v1/conversations/{uuid}/priority/promote", perm(handlePromoteConversationPriority, "conversations:update_priority"))
	g.PUT("/api/v1/conversations/{uuid}/status", perm(handleUpdateConversationStatus, "conversations:update_status"))
	g.PUT("/api/v1/conversations/{uuid}/last-seen", perm(handleUpdateConversationAssigneeLastSeen, "conversations:read"))
	g.PUT("/api/v1/conversations/{uuid}/mark-unread", perm(handleMarkConversationAsUnread, "conversations:read"))
	g.POST("/api/v1/conversations/{uuid}/tags", perm(handleUpdateConversationtags, "conversations:update_tags"))
	g.POST("/api/v1/conversations/{uuid}/classify", perm(handleClassifyConversation, "conversations:update_team_assignee"))
	g.GET("/api/v1/conversations/{uuid}/page-visits", perm(handleGetContactPageVisits, "conversations:read"))
	g.GET("/api/v1/conversations/{cuuid}/messages/{uuid}", perm(handleGetMessage, "messages:read"))
	g.GET("/api/v1/conversations/{uuid}/messages", perm(handleGetMessages, "messages:read"))
	g.GET("/api/v1/link-previews", rateLimit(perm(handleGetLinkPreviews, "messages:read"), "link_preview"))
	g.GET("/api/v1/link-previews/image", rateLimit(perm(handleProxyPreviewImage, "messages:read"), "link_preview_image"))
	g.GET("/api/v1/conversations/{uuid}/transcript", perm(handleDownloadConversationTranscript, "messages:read"))
	g.POST("/api/v1/conversations/{cuuid}/messages", auth(handleSendMessage))
	g.PUT("/api/v1/conversations/{cuuid}/messages/{uuid}/retry", perm(handleRetryMessage, "messages:write"))
	g.DELETE("/api/v1/conversations/{cuuid}/messages/{uuid}", perm(handleDeleteMessage, "messages:write_private"))
	g.POST("/api/v1/conversations", perm(handleCreateConversation, "conversations:write"))
	g.PUT("/api/v1/conversations/{uuid}/custom-attributes", perm(handleUpdateConversationCustomAttributes, "conversations:write"))
	g.PUT("/api/v1/conversations/{uuid}/contacts/custom-attributes", perm(handleUpdateContactCustomAttributes, "contacts:write"))
	// Draft endpoints
	g.GET("/api/v1/drafts", auth(handleGetAllDrafts))
	g.POST("/api/v1/conversations/{uuid}/draft", auth(handleUpsertConversationDraft))
	g.DELETE("/api/v1/conversations/{uuid}/draft", auth(handleDeleteConversationDraft))

	// Search.
	g.GET("/api/v1/conversations/search", perm(handleSearchConversations, "conversations:read"))
	g.GET("/api/v1/messages/search", perm(handleSearchMessages, "messages:read"))
	// Searching enumerates the contact directory, so it needs the same permission as listing.
	g.GET("/api/v1/contacts/search", perm(handleSearchContacts, "contacts:read_all"))

	// New paginated search bar routes with better filter support and pagination.
	g.GET("/api/v1/search/conversations", perm(handlePaginatedSearchConversations, "conversations:read"))
	g.GET("/api/v1/search/messages", perm(handlePaginatedSearchMessages, "messages:read"))

	// Views.
	g.GET("/api/v1/views/me", perm(handleGetUserViews, "view:manage"))
	g.POST("/api/v1/views/me", perm(handleCreateUserView, "view:manage"))
	g.PUT("/api/v1/views/me/{id}", perm(handleUpdateUserView, "view:manage"))
	g.DELETE("/api/v1/views/me/{id}", perm(handleDeleteUserView, "view:manage"))

	g.GET("/api/v1/views/shared", auth(handleGetSharedViews))

	g.GET("/api/v1/shared-views", perm(handleGetAllSharedViews, "shared_views:manage"))
	g.GET("/api/v1/shared-views/{id}", perm(handleGetSharedView, "shared_views:manage"))
	g.POST("/api/v1/shared-views", perm(handleCreateSharedView, "shared_views:manage"))
	g.PUT("/api/v1/shared-views/{id}", perm(handleUpdateSharedView, "shared_views:manage"))
	g.DELETE("/api/v1/shared-views/{id}", perm(handleDeleteSharedView, "shared_views:manage"))

	// Status and priority.
	g.GET("/api/v1/statuses", auth(handleGetStatuses))
	g.POST("/api/v1/statuses", perm(handleCreateStatus, "status:manage"))
	g.PUT("/api/v1/statuses/{id}", perm(handleUpdateStatus, "status:manage"))
	g.DELETE("/api/v1/statuses/{id}", perm(handleDeleteStatus, "status:manage"))
	g.GET("/api/v1/priorities", auth(handleGetPriorities))
	g.PUT("/api/v1/priorities/{id}", perm(handleUpdatePriority, "sla:manage"))

	// Tags.
	g.GET("/api/v1/tags", auth(handleGetTags))
	g.POST("/api/v1/tags", perm(handleCreateTag, "tags:manage"))
	g.PUT("/api/v1/tags/{id}", perm(handleUpdateTag, "tags:manage"))
	g.DELETE("/api/v1/tags/{id}", perm(handleDeleteTag, "tags:manage"))
	g.POST("/api/v1/tags/import", perm(handleImportTags, "tags:manage"))
	g.GET("/api/v1/tags/import/status", perm(handleGetTagImportStatus, "tags:manage"))

	// Macros.
	g.GET("/api/v1/macros", auth(handleGetMacros))
	g.GET("/api/v1/macros/compact", perm(handleGetMacrosCompact, "macros:manage"))
	g.GET("/api/v1/macros/search", auth(handleSearchMacros))
	g.GET("/api/v1/macros/{id}", auth(handleGetMacro))
	g.POST("/api/v1/macros", perm(handleCreateMacro, "macros:manage"))
	g.PUT("/api/v1/macros/{id}", perm(handleUpdateMacro, "macros:manage"))
	g.DELETE("/api/v1/macros/{id}", perm(handleDeleteMacro, "macros:manage"))
	g.POST("/api/v1/conversations/{uuid}/macros/{id}/apply", auth(handleApplyMacro))

	// Agents.
	g.GET("/api/v1/agents/me", auth(handleGetCurrentAgent))
	g.PUT("/api/v1/agents/me", auth(handleUpdateCurrentAgent))
	g.GET("/api/v1/agents/me/teams", auth(handleGetCurrentAgentTeams))
	g.PUT("/api/v1/agents/me/availability", auth(handleUpdateAgentAvailability))
	g.DELETE("/api/v1/agents/me/avatar", auth(handleDeleteCurrentAgentAvatar))
	g.POST("/api/v1/agents/me/email/code", rateLimit(auth(handleAgentAccountEmailCode), "auth"))
	g.POST("/api/v1/agents/me/email", rateLimit(auth(handleAgentAccountEmail), "auth"))
	g.POST("/api/v1/agents/me/password", rateLimit(auth(handleAgentAccountPassword), "auth"))
	g.POST("/api/v1/agents/me/2fa/setup", rateLimit(auth(handleAgentTOTPSetup), "auth"))
	g.POST("/api/v1/agents/me/2fa/enable", rateLimit(auth(handleAgentTOTPEnable), "auth"))
	g.POST("/api/v1/agents/me/2fa/disable", rateLimit(auth(handleAgentTOTPDisable), "auth"))

	g.GET("/api/v1/agents/compact", auth(handleGetAgentsCompact))
	g.GET("/api/v1/agents", perm(handleGetAgents, "users:manage"))
	g.GET("/api/v1/agents/{id}", perm(handleGetAgent, "users:manage"))
	g.POST("/api/v1/agents", perm(handleCreateAgent, "users:manage"))
	g.PUT("/api/v1/agents/{id}", perm(sessionChange(handleUpdateAgent), "users:manage"))
	g.DELETE("/api/v1/agents/{id}", perm(sessionChange(handleDeleteAgent), "users:manage"))
	g.POST("/api/v1/agents/import", perm(handleImportAgents, "users:manage"))
	g.GET("/api/v1/agents/import/status", perm(handleGetAgentImportStatus, "users:manage"))
	g.POST("/api/v1/agents/{id}/api-key", perm(handleGenerateAPIKey, "users:manage"))
	g.DELETE("/api/v1/agents/{id}/api-key", perm(handleRevokeAPIKey, "users:manage"))
	g.POST("/api/v1/agents/reset-password", rateLimit(tryAuth(handleResetPassword), "auth"))
	g.POST("/api/v1/agents/set-password", rateLimit(tryAuth(sessionChange(handleSetPassword)), "auth"))

	// SSO access requests.
	g.GET("/api/v1/sso-access-requests", perm(handleGetSSOAccessRequests, "users:manage"))
	g.GET("/api/v1/sso-access-allowed-domains", perm(handleListSSOAccessAllowedDomains, "users:manage"))
	g.POST("/api/v1/sso-access-allowed-domains", perm(handleCreateSSOAccessAllowedDomain, "users:manage"))
	g.PUT("/api/v1/sso-access-allowed-domains/{id}", perm(handleUpdateSSOAccessAllowedDomain, "users:manage"))
	g.DELETE("/api/v1/sso-access-allowed-domains/{id}", perm(handleDeleteSSOAccessAllowedDomain, "users:manage"))
	g.POST("/api/v1/sso-access-requests/{id}/approve-agent", perm(handleApproveSSOAccessAgent, "users:manage"))
	g.POST("/api/v1/sso-access-requests/{id}/approve-contact", perm(handleApproveSSOAccessContact, "users:manage"))
	g.POST("/api/v1/sso-access-requests/{id}/reject", perm(handleRejectSSOAccessRequest, "users:manage"))

	// Contacts.
	g.GET("/api/v1/contacts", perm(handleGetContacts, "contacts:read_all"))
	g.POST("/api/v1/contacts", perm(handleCreateContact, "contacts:write"))
	g.GET("/api/v1/contacts/{id}", perm(handleGetContact, "contacts:read"))
	g.PUT("/api/v1/contacts/{id}", perm(handleUpdateContact, "contacts:write"))
	g.PUT("/api/v1/contacts/{id}/block", perm(handleBlockContact, "contacts:block"))
	g.DELETE("/api/v1/contacts/{id}", perm(handleDeleteContact, "contacts:delete"))
	g.GET("/api/v1/contacts/{id}/export", perm(handleExportContact, "contacts:export"))

	// Contact notes.
	g.GET("/api/v1/contacts/{id}/notes", perm(handleGetContactNotes, "contact_notes:read"))
	g.POST("/api/v1/contacts/{id}/notes", perm(handleCreateContactNote, "contact_notes:write"))
	g.DELETE("/api/v1/contacts/{id}/notes/{note_id}", perm(handleDeleteContactNote, "contact_notes:delete"))

	// Teams.
	g.GET("/api/v1/teams/compact", auth(handleGetTeamsCompact))
	g.GET("/api/v1/teams/stats", perm(handleGetTeamStats, "users:manage"))
	g.GET("/api/v1/teams", perm(handleGetTeams, "teams:manage"))
	g.GET("/api/v1/teams/{id}", perm(handleGetTeam, "teams:manage"))
	g.POST("/api/v1/teams", perm(handleCreateTeam, "teams:manage"))
	g.PUT("/api/v1/teams/{id}", perm(handleUpdateTeam, "teams:manage"))
	g.DELETE("/api/v1/teams/{id}", perm(handleDeleteTeam, "teams:manage"))

	// Automations.
	g.GET("/api/v1/automations/rules", perm(handleGetAutomationRules, "automations:manage"))
	g.GET("/api/v1/automations/rules/{id}", perm(handleGetAutomationRule, "automations:manage"))
	g.POST("/api/v1/automations/rules", perm(handleCreateAutomationRule, "automations:manage"))
	g.PUT("/api/v1/automations/rules/{id}/toggle", perm(handleToggleAutomationRule, "automations:manage"))
	g.PUT("/api/v1/automations/rules/{id}", perm(handleUpdateAutomationRule, "automations:manage"))
	g.PUT("/api/v1/automations/rules/weights", perm(handleUpdateAutomationRuleWeights, "automations:manage"))
	g.PUT("/api/v1/automations/rules/execution-mode", perm(handleUpdateAutomationRuleExecutionMode, "automations:manage"))
	g.DELETE("/api/v1/automations/rules/{id}", perm(handleDeleteAutomationRule, "automations:manage"))

	// Inboxes.
	g.GET("/api/v1/inboxes", auth(handleGetInboxes))
	g.GET("/api/v1/inboxes/{id}/campaign-stats", perm(handleCampaignStats, "inboxes:manage"))
	g.GET("/api/v1/inboxes/{id}", perm(handleGetInbox, "inboxes:manage"))
	g.POST("/api/v1/inboxes", perm(handleCreateInbox, "inboxes:manage"))
	g.PUT("/api/v1/inboxes/{id}/toggle", perm(handleToggleInbox, "inboxes:manage"))
	g.PUT("/api/v1/inboxes/{id}", perm(handleUpdateInbox, "inboxes:manage"))
	g.DELETE("/api/v1/inboxes/{id}", perm(handleDeleteInbox, "inboxes:manage"))
	g.POST("/api/v1/inboxes/{id}/aliases/verify", perm(handleVerifySendForInboxAlias, "inboxes:manage"))

	// OAuth endpoints for email inboxes.
	g.POST("/api/v1/inboxes/oauth/{provider}/authorize", perm(handleOAuthAuthorize, "inboxes:manage"))
	g.GET("/api/v1/inboxes/oauth/{provider}/callback", perm(handleOAuthCallback, "inboxes:manage"))

	// Roles.
	g.GET("/api/v1/roles", auth(handleGetRoles))
	g.GET("/api/v1/roles/{id}", perm(handleGetRole, "roles:manage"))
	g.POST("/api/v1/roles", perm(handleCreateRole, "roles:manage"))
	g.PUT("/api/v1/roles/{id}", perm(handleUpdateRole, "roles:manage"))
	g.DELETE("/api/v1/roles/{id}", perm(handleDeleteRole, "roles:manage"))

	// Webhooks.
	g.GET("/api/v1/webhooks/compact", auth(handleGetWebhooksCompact))
	g.GET("/api/v1/webhooks", perm(handleGetWebhooks, "webhooks:manage"))
	g.GET("/api/v1/webhooks/{id}", perm(handleGetWebhook, "webhooks:manage"))
	g.POST("/api/v1/webhooks", perm(handleCreateWebhook, "webhooks:manage"))
	g.PUT("/api/v1/webhooks/{id}", perm(handleUpdateWebhook, "webhooks:manage"))
	g.DELETE("/api/v1/webhooks/{id}", perm(handleDeleteWebhook, "webhooks:manage"))
	g.PUT("/api/v1/webhooks/{id}/toggle", perm(handleToggleWebhook, "webhooks:manage"))
	g.POST("/api/v1/webhooks/{id}/test", perm(handleTestWebhook, "webhooks:manage"))

	// Context Links.
	g.GET("/api/v1/context-links", perm(handleGetContextLinks, "context_links:manage"))
	g.GET("/api/v1/context-links/active", auth(handleGetActiveContextLinks))
	g.GET("/api/v1/context-links/{id}", perm(handleGetContextLink, "context_links:manage"))
	g.POST("/api/v1/context-links", perm(handleCreateContextLink, "context_links:manage"))
	g.PUT("/api/v1/context-links/{id}", perm(handleUpdateContextLink, "context_links:manage"))
	g.DELETE("/api/v1/context-links/{id}", perm(handleDeleteContextLink, "context_links:manage"))
	g.PUT("/api/v1/context-links/{id}/toggle", perm(handleToggleContextLink, "context_links:manage"))
	g.GET("/api/v1/context-links/{id}/url", auth(handleGetContextLinkURL))

	// Reports.
	g.GET("/api/v1/reports/overview/sla", perm(handleOverviewSLA, "reports:manage"))
	g.GET("/api/v1/reports/overview/counts", perm(handleOverviewCounts, "reports:manage"))
	g.GET("/api/v1/reports/overview/charts", perm(handleOverviewCharts, "reports:manage"))
	g.GET("/api/v1/reports/overview/csat", perm(handleOverviewCSAT, "reports:manage"))
	g.GET("/api/v1/reports/overview/messages", perm(handleOverviewMessageVolume, "reports:manage"))
	g.GET("/api/v1/reports/overview/tags", perm(handleOverviewTagDistribution, "reports:manage"))

	// Templates.
	g.GET("/api/v1/templates", perm(handleGetTemplates, "templates:manage"))
	g.GET("/api/v1/templates/{id}", perm(handleGetTemplate, "templates:manage"))
	g.POST("/api/v1/templates", perm(handleCreateTemplate, "templates:manage"))
	g.PUT("/api/v1/templates/{id}", perm(handleUpdateTemplate, "templates:manage"))
	g.DELETE("/api/v1/templates/{id}", perm(handleDeleteTemplate, "templates:manage"))

	// Business hours.
	g.GET("/api/v1/business-hours", perm(handleGetBusinessHours, "business_hours:manage"))
	g.GET("/api/v1/business-hours/{id}", perm(handleGetBusinessHour, "business_hours:manage"))
	g.POST("/api/v1/business-hours", perm(handleCreateBusinessHours, "business_hours:manage"))
	g.PUT("/api/v1/business-hours/{id}", perm(handleUpdateBusinessHours, "business_hours:manage"))
	g.DELETE("/api/v1/business-hours/{id}", perm(handleDeleteBusinessHour, "business_hours:manage"))

	// SLAs.
	g.GET("/api/v1/sla", auth(handleGetSLAs))
	g.GET("/api/v1/sla/{id}", perm(handleGetSLA, "sla:manage"))
	g.POST("/api/v1/sla", perm(handleCreateSLA, "sla:manage"))
	g.PUT("/api/v1/sla/{id}", perm(handleUpdateSLA, "sla:manage"))
	g.DELETE("/api/v1/sla/{id}", perm(handleDeleteSLA, "sla:manage"))

	// AI completions.
	g.GET("/api/v1/ai/prompts", auth(handleGetAIPrompts))
	g.GET("/api/v1/ai/prompts/{id}", perm(handleGetAIPrompt, "ai:manage"))
	g.POST("/api/v1/ai/prompts", perm(handleCreateAIPrompt, "ai:manage"))
	g.PUT("/api/v1/ai/prompts/{id}", perm(handleUpdateAIPrompt, "ai:manage"))
	g.DELETE("/api/v1/ai/prompts/{id}", perm(handleDeleteAIPrompt, "ai:manage"))
	g.POST("/api/v1/ai/completion", auth(handleAICompletion))

	// AI provider config (completion / embedding).
	g.GET("/api/v1/ai/config/{type}", perm(handleGetAIConfig, "ai:manage"))
	g.PUT("/api/v1/ai/config/{type}", perm(handleUpdateAIConfig, "ai:manage"))
	g.POST("/api/v1/ai/config/{type}/test", perm(handleTestAIConfig, "ai:manage"))

	// AI providers.
	g.GET("/api/v1/ai/providers", perm(handleGetAIProviders, "ai:manage"))
	g.POST("/api/v1/ai/providers", perm(handleCreateAIProvider, "ai:manage"))
	g.GET("/api/v1/ai/providers/{id}", perm(handleGetAIProvider, "ai:manage"))
	g.PUT("/api/v1/ai/providers/{id}", perm(handleUpdateAIProvider, "ai:manage"))
	g.PUT("/api/v1/ai/providers/{id}/default", perm(handleSetDefaultAIProvider, "ai:manage"))
	g.DELETE("/api/v1/ai/providers/{id}", perm(handleDeleteAIProvider, "ai:manage"))
	g.POST("/api/v1/ai/providers/{id}/test", perm(handleTestAIProvider, "ai:manage"))
	g.POST("/api/v1/ai/models", perm(handleListAIModels, "ai:manage"))

	// AI custom tools.
	g.GET("/api/v1/ai/tools", perm(handleGetAITools, "ai:manage"))
	g.GET("/api/v1/ai/tools/{id}", perm(handleGetAITool, "ai:manage"))
	g.POST("/api/v1/ai/tools", perm(handleCreateAITool, "ai:manage"))
	g.PUT("/api/v1/ai/tools/{id}", perm(handleUpdateAITool, "ai:manage"))
	g.DELETE("/api/v1/ai/tools/{id}", perm(handleDeleteAITool, "ai:manage"))

	// AI knowledge base snippets.
	g.GET("/api/v1/ai/snippets", perm(handleGetAISnippets, "ai:manage"))
	g.POST("/api/v1/ai/snippets", perm(handleCreateAISnippet, "ai:manage"))
	g.POST("/api/v1/ai/snippets/import-url", perm(handleImportAISnippetFromURL, "ai:manage"))
	g.PUT("/api/v1/ai/snippets/{id}", perm(handleUpdateAISnippet, "ai:manage"))
	g.DELETE("/api/v1/ai/snippets/{id}", perm(handleDeleteAISnippet, "ai:manage"))

	// AI assistant: reply drafting + copilot chat.
	g.POST("/api/v1/ai/generate-reply", auth(handleAIGenerateReply))
	g.POST("/api/v1/ai/summarize", perm(handleAISummarizeConversation, "messages:write_private"))
	g.POST("/api/v1/ai/rewrite-subject", perm(handleAIRewriteConversationSubject, "messages:write_private"))
	g.POST("/api/v1/ai/suggest-tags", auth(handleAISuggestTags))
	g.POST("/api/v1/ai/copilot", auth(handleAICopilot))
	g.POST("/api/v1/ai/tool-runs/{id}/approve", auth(handleApproveAIToolRun))
	g.POST("/api/v1/ai/tool-runs/{id}/decline", auth(handleDeclineAIToolRun))
	g.GET("/api/v1/ai/copilot/messages", auth(handleGetCopilotMessages))
	g.DELETE("/api/v1/ai/copilot/messages", auth(handleClearCopilotMessages))

	// Autonomous AI agents (assistants).
	g.GET("/api/v1/ai/assistants/compact", auth(handleGetAIAssistantsCompact))
	g.GET("/api/v1/ai/assistants", perm(handleGetAIAssistants, "ai:manage"))
	g.GET("/api/v1/ai/assistants/{id}", perm(handleGetAIAssistant, "ai:manage"))
	g.POST("/api/v1/ai/assistants", perm(handleCreateAIAssistant, "ai:manage"))
	g.PUT("/api/v1/ai/assistants/{id}", perm(handleUpdateAIAssistant, "ai:manage"))
	g.DELETE("/api/v1/ai/assistants/{id}", perm(handleDeleteAIAssistant, "ai:manage"))
	g.POST("/api/v1/ai/assistants/{id}/preview", perm(handleAIAssistantPreview, "ai:manage"))
	g.POST("/api/v1/ai/assistants/{id}/classify-preview", perm(handleAIAssistantClassifyPreview, "ai:manage"))
	g.GET("/api/v1/ai/assistants/{id}/stats", perm(handleGetAIAssistantStats, "ai:manage"))

	// AI FAQ learning: review queue for suggestions mined from resolved conversations + on/off setting.
	g.GET("/api/v1/ai/faq-suggestions", perm(handleGetAIFaqSuggestions, "ai:manage"))
	g.POST("/api/v1/ai/faq-suggestions/{id}/approve", perm(handleApproveAIFaqSuggestion, "ai:manage"))
	g.POST("/api/v1/ai/faq-suggestions/{id}/reject", perm(handleRejectAIFaqSuggestion, "ai:manage"))
	g.GET("/api/v1/ai/faq-learning", perm(handleGetAIFaqLearning, "ai:manage"))
	g.PUT("/api/v1/ai/faq-learning", perm(handleUpdateAIFaqLearning, "ai:manage"))

	// Help centers.
	g.GET("/api/v1/help-centers", perm(handleGetHelpCenters, "help_center:manage"))
	g.GET("/api/v1/help-centers/locales", perm(handleGetHelpCenterLocales, "help_center:manage"))
	g.GET("/api/v1/help-centers/{id}", perm(handleGetHelpCenter, "help_center:manage"))
	g.GET("/api/v1/help-centers/{id}/tree", perm(handleGetHelpCenterTree, "help_center:manage"))
	g.POST("/api/v1/help-centers", perm(handleCreateHelpCenter, "help_center:manage"))
	g.PUT("/api/v1/help-centers/{id}", perm(handleUpdateHelpCenter, "help_center:manage"))
	g.POST("/api/v1/help-centers/{id}/preview", perm(handleHelpCenterPreview, "help_center:manage"))
	g.PUT("/api/v1/help-centers/{id}/toggle", perm(handleToggleHelpCenterActive, "help_center:manage"))
	g.DELETE("/api/v1/help-centers/{id}", perm(handleDeleteHelpCenter, "help_center:manage"))
	g.GET("/api/v1/help-centers/{hc_id}/collections", perm(handleGetCollections, "help_center:manage"))
	g.POST("/api/v1/help-centers/{hc_id}/collections", perm(handleCreateCollection, "help_center:manage"))
	g.PUT("/api/v1/help-centers/{hc_id}/collections/{id}", perm(handleUpdateCollection, "help_center:manage"))
	g.DELETE("/api/v1/help-centers/{hc_id}/collections/{id}", perm(handleDeleteCollection, "help_center:manage"))
	g.PUT("/api/v1/help-centers/{hc_id}/collection-sort-order", perm(handleUpdateCollectionSortOrders, "help_center:manage"))
	g.PUT("/api/v1/collections/{id}/toggle", perm(handleToggleCollection, "help_center:manage"))
	g.PUT("/api/v1/collections/{col_id}/article-sort-order", perm(handleUpdateArticleSortOrders, "help_center:manage"))
	g.GET("/api/v1/collections/{col_id}/articles/{id}", perm(handleGetArticle, "help_center:manage"))
	g.POST("/api/v1/collections/{col_id}/articles", perm(handleCreateArticle, "help_center:manage"))
	g.DELETE("/api/v1/collections/{col_id}/articles/{id}", perm(handleDeleteArticle, "help_center:manage"))
	g.PUT("/api/v1/articles/{id}", perm(handleUpdateArticle, "help_center:manage"))
	g.PUT("/api/v1/articles/{id}/collection", perm(handleMoveArticle, "help_center:manage"))
	g.PUT("/api/v1/articles/{id}/status", perm(handleUpdateArticleStatus, "help_center:manage"))
	g.GET("/api/v1/help-centers/{id}/linkable-articles", perm(handleGetLinkableArticles, "help_center:manage"))
	g.PUT("/api/v1/articles/{id}/link-translation", perm(handleLinkArticleTranslation, "help_center:manage"))
	g.PUT("/api/v1/articles/{id}/unlink-translation", perm(handleUnlinkArticleTranslation, "help_center:manage"))
	g.GET("/api/v1/help-centers/{id}/insights", perm(handleGetHelpCenterInsights, "help_center:manage"))

	// Public help center JSON API.
	g.GET("/api/v1/public/help-centers/{slug}/tree", rateLimit(handleGetPublicHelpCenterTree, "public"))
	g.GET("/api/v1/public/help-centers/{slug}/articles/{article_slug}", rateLimit(handleGetPublicHelpCenterArticle, "public"))
	g.GET("/api/v1/public/help-centers/{slug}/search", rateLimit(handlePublicHelpCenterSearch, "public"))
	g.POST("/api/v1/public/help-centers/{slug}/articles/{article_slug}/feedback", rateLimit(handleHelpCenterArticleFeedback, "public"))

	// Custom attributes.
	g.GET("/api/v1/custom-attributes", auth(handleGetCustomAttributes))
	g.POST("/api/v1/custom-attributes", perm(handleCreateCustomAttribute, "custom_attributes:manage"))
	g.GET("/api/v1/custom-attributes/{id}", perm(handleGetCustomAttribute, "custom_attributes:manage"))
	g.PUT("/api/v1/custom-attributes/{id}", perm(handleUpdateCustomAttribute, "custom_attributes:manage"))
	g.DELETE("/api/v1/custom-attributes/{id}", perm(handleDeleteCustomAttribute, "custom_attributes:manage"))

	// Actvity logs.
	g.GET("/api/v1/activity-logs", perm(handleGetActivityLogs, "activity_logs:manage"))

	// CSAT.
	g.POST("/api/v1/csat/{uuid}/response", rateLimit(handleSubmitCSATResponse, "public"))

	// User notifications.
	g.GET("/api/v1/notifications", auth(handleGetUserNotifications))
	g.GET("/api/v1/notifications/stats", auth(handleGetUserNotificationStats))
	g.PUT("/api/v1/notifications/{id}/read", auth(handleMarkNotificationAsRead))
	g.PUT("/api/v1/notifications/read-all", auth(handleMarkAllNotificationsAsRead))
	g.DELETE("/api/v1/notifications/{id}", auth(handleDeleteNotification))
	g.DELETE("/api/v1/notifications", auth(handleDeleteAllNotifications))
	g.GET("/api/v1/notifications/preferences", auth(handleGetNotificationPreferences))
	g.PUT("/api/v1/notifications/preferences", auth(handleUpdateNotificationPreferences))
	g.POST("/api/v1/notifications/push-subscriptions", auth(handleCreatePushSubscription))
	g.DELETE("/api/v1/notifications/push-subscriptions", auth(handleDeletePushSubscription))
	g.GET("/api/v1/feishu/binding", auth(handleGetFeishuBinding))
	g.DELETE("/api/v1/feishu/binding", auth(handleUnbindFeishu))
	g.GET("/api/v1/feishu/oauth/start", rateLimit(auth(handleFeishuOAuthStart), "auth"))
	g.GET("/api/v1/feishu/oauth/callback", rateLimit(auth(handleFeishuOAuthCallback), "auth"))

	// WebSocket.
	g.GET("/ws", auth(func(r *fastglue.Request) error {
		return handleWS(r, hub)
	}))

	// Customer portal websocket.
	g.GET("/portal/ws", rateLimit(portalEnabled(portalContactAuth(handlePortalWS)), "portal"))

	// Live chat widget websocket.
	g.GET("/widget/ws", rateLimit(handleWidgetWS, "widget"))

	// Widget APIs.
	g.GET("/api/v1/widget/chat/settings/launcher", rateLimit(validateWidgetInbox(handleGetChatLauncherSettings), "widget"))
	g.GET("/api/v1/widget/chat/settings", rateLimit(validateWidgetInbox(handleGetChatSettings), "widget"))
	g.POST("/api/v1/widget/chat/campaigns/next", rateLimit(optionalWidgetAuth(handleWidgetCampaign), "widget"))
	g.POST("/api/v1/widget/chat/campaigns/event", rateLimit(optionalWidgetAuth(handleWidgetCampaignEvent), "widget"))
	g.GET("/api/v1/widget/chat/help", rateLimit(optionalWidgetAuth(handleWidgetHelp), "widget"))
	g.GET("/api/v1/widget/chat/help/search", rateLimit(optionalWidgetAuth(handleWidgetHelpSearch), "widget"))
	g.GET("/api/v1/widget/chat/help/articles/{article_slug}", rateLimit(optionalWidgetAuth(handleWidgetHelpArticle), "widget"))
	g.POST("/api/v1/widget/chat/auth/exchange", rateLimit(validateWidgetInbox(handleAuthExchange), "widget"))
	g.GET("/api/v1/widget/chat/auth/me", rateLimit(widgetAuth(handleWidgetAuthMe), "widget"))
	g.POST("/api/v1/widget/chat/conversations/init", rateLimit(widgetAuth(handleChatInit), "widget"))
	g.GET("/api/v1/widget/chat/conversations", rateLimit(widgetAuth(handleGetConversations), "widget"))
	g.POST("/api/v1/widget/chat/conversations/{uuid}/update-last-seen", rateLimit(widgetAuth(handleChatUpdateLastSeen), "widget"))
	g.GET("/api/v1/widget/chat/conversations/{uuid}", rateLimit(widgetAuth(handleChatGetConversation), "widget"))
	g.GET("/api/v1/widget/chat/conversations/{uuid}/transcript", rateLimit(widgetAuth(handleWidgetTranscript), "widget"))
	g.POST("/api/v1/widget/chat/conversations/{uuid}/message", rateLimit(widgetAuth(handleChatSendMessage), "widget"))
	g.POST("/api/v1/widget/chat/conversations/{uuid}/handoff-form", rateLimit(widgetAuth(handleChatSubmitHandoffForm), "widget"))
	g.POST("/api/v1/widget/media/upload", rateLimit(widgetAuth(handleWidgetMediaUpload), "widget"))

	// WhatsApp.
	g.GET("/webhooks/whatsapp/{inbox_id}", rateLimit(handleWhatsAppWebhookVerify, "public"))
	g.POST("/webhooks/whatsapp/{inbox_id}", handleWhatsAppWebhookEvent)

	// Inbound issue tracker webhooks (GitLab/GitHub), authenticated by a shared secret.
	g.POST("/webhooks/integrations/{provider}/{id}", rateLimit(handleIntegrationWebhook, "integration_webhook"))

	g.GET("/api/v1/whatsapp/contacts/{contact_id}/open-conversation", perm(handleGetWhatsAppOpenConversation, "conversations:read"))

	// WhatsApp templates.
	g.GET("/api/v1/whatsapp/templates", auth(handleListWhatsAppTemplates))
	g.GET("/api/v1/whatsapp/templates/{id}", perm(handleGetWhatsAppTemplate, "inboxes:manage"))
	g.POST("/api/v1/whatsapp/templates", perm(handleCreateWhatsAppTemplate, "inboxes:manage"))
	g.PUT("/api/v1/whatsapp/templates/{id}", perm(handleUpdateWhatsAppTemplate, "inboxes:manage"))
	g.DELETE("/api/v1/whatsapp/templates/{id}", perm(handleDeleteWhatsAppTemplate, "inboxes:manage"))
	g.POST("/api/v1/whatsapp/templates/sync", perm(handleSyncWhatsAppTemplates, "inboxes:manage"))

	// getAndHead registers both methods: uptime checkers and link validators probe with HEAD.
	getAndHead := func(path string, h fastglue.FastRequestHandler) {
		g.GET(path, h)
		g.HEAD(path, h)
	}

	// Frontend pages.
	getAndHead("/", helpCenterHostHome(notAuthPage(serveIndexPage)))
	g.GET("/widget", validateWidgetInbox(serveWidgetIndexPage))
	g.GET("/inboxes/{all:*}", authPage(serveIndexPage))
	g.GET("/teams/{all:*}", authPage(serveIndexPage))
	g.GET("/views/{all:*}", authPage(serveIndexPage))
	g.GET("/admin/{all:*}", authPage(serveIndexPage))
	g.GET("/contacts/{all:*}", authPage(serveIndexPage))
	g.GET("/reports/{all:*}", authPage(serveIndexPage))
	g.GET("/account/{all:*}", authPage(serveIndexPage))
	g.GET("/reset-password", notAuthPage(serveIndexPage))
	g.GET("/set-password", notAuthPage(serveIndexPage))

	// Assets and static files.
	// FIXME: Reduce the number of routes.
	g.GET("/widget.js", serveWidgetJS)
	g.GET("/assets/{all:*}", serveFrontendStaticFiles)
	g.GET("/widget/assets/{all:*}", serveWidgetStaticFiles)
	g.GET("/images/{all:*}", serveFrontendStaticFiles)
	g.GET("/manifest.webmanifest", serveManifest)
	g.GET("/sw.js", serveServiceWorker)
	g.GET("/static/public/{all:*}", serveStaticFiles)

	// Public pages.
	getAndHead("/robots.txt", rateLimit(handleRobotsTxt, "public"))
	getAndHead("/sitemap.xml", rateLimit(handleSitemapIndex, "public"))
	getAndHead("/hc/{slug}", rateLimit(handleRedirectHelpCenterHome, "public"))
	getAndHead("/hc/{slug}/{locale}", rateLimit(handleShowHelpCenterHome, "public"))
	getAndHead("/hc/{slug}/{locale}/sitemap.xml", rateLimit(handleHelpCenterSitemap, "public"))
	getAndHead("/hc/{slug}/{locale}/search", rateLimit(handleHelpCenterSearch, "public"))
	getAndHead("/hc/{slug}/{locale}/collections/{collection_slug}", rateLimit(handleShowHelpCenterCollection, "public"))
	getAndHead("/hc/{slug}/{locale}/articles/{article_slug}", rateLimit(handleShowHelpCenterArticle, "public"))

	// Customer portal. The pages are SPA deep links; data and mutations live under /api/v1/portal.
	getAndHead("/portal", rateLimit(portalEnabled(serveIndexPage), "portal"))
	getAndHead("/portal/login", rateLimit(portalEnabled(serveIndexPage), "portal"))
	getAndHead("/portal/verify", rateLimit(portalEnabled(serveIndexPage), "portal"))
	getAndHead("/portal/tickets", rateLimit(portalEnabled(serveIndexPage), "portal"))
	getAndHead("/portal/tickets/new", rateLimit(portalEnabled(serveIndexPage), "portal"))
	getAndHead("/portal/tickets/{number}", rateLimit(portalEnabled(serveIndexPage), "portal"))
	getAndHead("/portal/account/profile", rateLimit(portalEnabled(serveIndexPage), "portal"))
	g.POST("/portal/logout", rateLimit(portalLogoutAuth(handlePortalLogout), "portal"))
	g.GET("/portal/oidc/{id}/login", rateLimit(handlePortalOIDCLogin, "portal_auth"))
	g.GET("/portal/widget-session", rateLimit(handlePortalWidgetSession, "portal"))

	g.GET("/csat/{uuid}", rateLimit(handleShowCSAT, "public"))
	g.GET("/csat/{uuid}/widget", rateLimit(handleShowCSATWidget, "public"))
	g.POST("/csat/{uuid}", rateLimit(handleUpdateCSATResponse, "public"))

	// Health check.
	g.GET("/health", handleHealthCheck)
}

// serveIndexPage serves the main index page of the application.
func serveIndexPage(r *fastglue.Request) error {
	app := r.Context.(*App)

	// Prevent caching of the index page.
	r.RequestCtx.Response.Header.Add("Cache-Control", "no-store, no-cache, must-revalidate, post-check=0, pre-check=0")
	r.RequestCtx.Response.Header.Add("Pragma", "no-cache")
	r.RequestCtx.Response.Header.Add("Expires", "-1")

	r.RequestCtx.Response.Header.Set("Content-Security-Policy", "frame-ancestors 'self'")
	r.RequestCtx.Response.Header.Set("X-Frame-Options", "SAMEORIGIN")

	// Serve the index.html file from the embedded filesystem.
	file, err := app.fs.Get(path.Join(frontendDir, "index.html"))
	if err != nil {
		return r.SendErrorEnvelope(http.StatusNotFound, app.i18n.T("validation.notFoundFile"), nil, envelope.NotFoundError)
	}
	r.RequestCtx.Response.Header.Set("Content-Type", "text/html")
	r.RequestCtx.Response.SetBodyRaw(file.ReadBytes())

	// Set CSRF cookie if not already set.
	if err := app.auth.SetCSRFCookie(r); err != nil {
		app.lo.Error("error setting csrf cookie", "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	return nil
}

// serveWidgetIndexPage serves the widget index page of the application.
func serveWidgetIndexPage(r *fastglue.Request) error {
	app := r.Context.(*App)

	// Prevent caching of the index page.
	r.RequestCtx.Response.Header.Add("Cache-Control", "no-store, no-cache, must-revalidate, post-check=0, pre-check=0")
	r.RequestCtx.Response.Header.Add("Pragma", "no-cache")
	r.RequestCtx.Response.Header.Add("Expires", "-1")

	// CSP headers if trusted domains is set.
	if config, err := getWidgetConfig(r); err == nil && len(config.TrustedDomains) > 0 {
		csp := "frame-ancestors 'self' " + strings.Join(config.TrustedDomains, " ")
		r.RequestCtx.Response.Header.Set("Content-Security-Policy", csp)
	}

	// Serve the index.html file from the embedded filesystem.
	file, err := app.fs.Get(path.Join(widgetDir, "index.html"))
	if err != nil {
		return r.SendErrorEnvelope(http.StatusNotFound, app.i18n.T("validation.notFoundFile"), nil, envelope.NotFoundError)
	}
	r.RequestCtx.Response.Header.Set("Content-Type", "text/html")
	r.RequestCtx.Response.SetBodyRaw(file.ReadBytes())

	return nil
}

// serveStaticFiles serves static assets from the filesystem.
func serveStaticFiles(r *fastglue.Request) error {
	app := r.Context.(*App)

	requested, ok := r.RequestCtx.UserValue("all").(string)
	if !ok || requested == "" {
		return r.SendErrorEnvelope(http.StatusNotFound, app.i18n.T("validation.notFoundFile"), nil, envelope.NotFoundError)
	}
	decoded, err := url.PathUnescape(requested)
	if err != nil || strings.ContainsRune(decoded, '\x00') || strings.Contains(decoded, "\\") || strings.HasPrefix(decoded, "/") {
		return r.SendErrorEnvelope(http.StatusNotFound, app.i18n.T("validation.notFoundFile"), nil, envelope.NotFoundError)
	}
	for _, segment := range strings.Split(decoded, "/") {
		if segment == ".." {
			return r.SendErrorEnvelope(http.StatusNotFound, app.i18n.T("validation.notFoundFile"), nil, envelope.NotFoundError)
		}
	}
	clean := path.Clean(decoded)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || path.IsAbs(clean) {
		return r.SendErrorEnvelope(http.StatusNotFound, app.i18n.T("validation.notFoundFile"), nil, envelope.NotFoundError)
	}
	filePath := path.Join("/static/public", clean)

	file, err := app.fs.Get(filePath)
	if err != nil {
		return r.SendErrorEnvelope(http.StatusNotFound, app.i18n.T("validation.notFoundFile"), nil, envelope.NotFoundError)
	}

	body := file.ReadBytes()
	ext := filepath.Ext(filePath)
	contentType := mime.TypeByExtension(ext)
	if contentType == "" {
		contentType = http.DetectContentType(body)
	}
	r.RequestCtx.Response.Header.Set("Content-Type", contentType)
	r.RequestCtx.Response.Header.Set("Cache-Control", "public, max-age=86400")
	r.RequestCtx.Response.SetBodyRaw(body)
	return nil
}

// serveFrontendStaticFiles serves static assets from the embedded filesystem.
func serveFrontendStaticFiles(r *fastglue.Request) error {
	app := r.Context.(*App)

	// Get the requested file path.
	filePath := string(r.RequestCtx.Path())

	// Fetch and serve the file from the embedded filesystem.
	finalPath := filepath.Join(frontendDir, filePath)
	file, err := app.fs.Get(finalPath)
	if err != nil {
		return r.SendErrorEnvelope(http.StatusNotFound, app.i18n.T("validation.notFoundFile"), nil, envelope.NotFoundError)
	}

	body := file.ReadBytes()
	ext := filepath.Ext(filePath)
	contentType := mime.TypeByExtension(ext)
	if contentType == "" {
		contentType = http.DetectContentType(body)
	}
	r.RequestCtx.Response.Header.Set("Content-Type", contentType)
	r.RequestCtx.Response.SetBodyRaw(body)
	return nil
}

// serveManifest serves the PWA manifest with the deployment's display name,
// since the bundled file cannot know the configured brand.
func serveManifest(r *fastglue.Request) error {
	app := r.Context.(*App)
	file, err := app.fs.Get(filepath.Join(frontendDir, "manifest.webmanifest"))
	if err != nil {
		return r.SendErrorEnvelope(http.StatusNotFound, app.i18n.T("validation.notFoundFile"), nil, envelope.NotFoundError)
	}
	var manifest map[string]any
	if err := json.Unmarshal(file.ReadBytes(), &manifest); err != nil {
		return serveMainFrontendFile(r, "manifest.webmanifest", "application/manifest+json", "no-cache")
	}
	if consts, ok := app.consts.Load().(*constants); ok && consts != nil && consts.BrandName != "" {
		manifest["name"] = consts.BrandName
		manifest["short_name"] = consts.BrandName
	}
	body, err := json.Marshal(manifest)
	if err != nil {
		return serveMainFrontendFile(r, "manifest.webmanifest", "application/manifest+json", "no-cache")
	}
	r.RequestCtx.Response.Header.Set("Content-Type", "application/manifest+json")
	r.RequestCtx.Response.Header.Set("Cache-Control", "no-cache")
	r.RequestCtx.SetBody(body)
	return nil
}

func serveServiceWorker(r *fastglue.Request) error {
	r.RequestCtx.Response.Header.Set("Service-Worker-Allowed", "/")
	return serveMainFrontendFile(r, "sw.js", "application/javascript", "no-cache")
}

func serveMainFrontendFile(r *fastglue.Request, name, contentType, cacheControl string) error {
	app := r.Context.(*App)
	file, err := app.fs.Get(filepath.Join(frontendDir, name))
	if err != nil {
		return r.SendErrorEnvelope(http.StatusNotFound, app.i18n.T("validation.notFoundFile"), nil, envelope.NotFoundError)
	}
	r.RequestCtx.Response.Header.Set("Content-Type", contentType)
	r.RequestCtx.Response.Header.Set("Cache-Control", cacheControl)
	r.RequestCtx.SetBody(file.ReadBytes())
	return nil
}

// serveWidgetStaticFiles serves widget static assets from the embedded filesystem.
func serveWidgetStaticFiles(r *fastglue.Request) error {
	app := r.Context.(*App)

	filePath := string(r.RequestCtx.Path())
	finalPath := filepath.Join(widgetDir, strings.TrimPrefix(filePath, "/widget"))

	file, err := app.fs.Get(finalPath)
	if err != nil {
		return r.SendErrorEnvelope(http.StatusNotFound, app.i18n.T("validation.notFoundFile"), nil, envelope.NotFoundError)
	}

	body := file.ReadBytes()
	ext := filepath.Ext(filePath)
	contentType := mime.TypeByExtension(ext)
	if contentType == "" {
		contentType = http.DetectContentType(body)
	}
	r.RequestCtx.Response.Header.Set("Content-Type", contentType)
	r.RequestCtx.Response.SetBodyRaw(body)
	return nil
}

// serveWidgetJS serves the widget JavaScript file.
func serveWidgetJS(r *fastglue.Request) error {
	app := r.Context.(*App)

	r.RequestCtx.Response.Header.Set("Content-Type", "application/javascript")
	r.RequestCtx.Response.Header.Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	r.RequestCtx.Response.Header.Set("Pragma", "no-cache")
	r.RequestCtx.Response.Header.Set("Expires", "0")

	file, err := app.fs.Get("static/widget.js")
	if err != nil {
		return r.SendErrorEnvelope(http.StatusNotFound, app.i18n.T("validation.notFoundFile"), nil, envelope.NotFoundError)
	}

	r.RequestCtx.Response.SetBodyRaw(file.ReadBytes())
	return nil
}

// getIDsParam parses a comma separated list of positive IDs from a query param.
func getIDsParam(r *fastglue.Request, name string) []int {
	raw := strings.TrimSpace(string(r.RequestCtx.QueryArgs().Peek(name)))
	if raw == "" {
		return nil
	}
	var ids []int
	for part := range strings.SplitSeq(raw, ",") {
		id, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || id <= 0 {
			continue
		}
		ids = append(ids, id)
		if len(ids) == maxIDsParam {
			break
		}
	}
	return ids
}

// parsePageNumber clamps page input so pagination offsets never overflow.
func parsePageNumber(raw string) int {
	page, err := strconv.Atoi(raw)
	if err != nil || page < 1 {
		return 1
	}
	if page > maxPage {
		return maxPage
	}
	return page
}

// getPagination extracts page and page_size from query params with defaults.
func getPagination(r *fastglue.Request) (page, pageSize int) {
	page = parsePageNumber(string(r.RequestCtx.QueryArgs().Peek("page")))
	pageSize, _ = strconv.Atoi(string(r.RequestCtx.QueryArgs().Peek("page_size")))
	if pageSize < 1 {
		pageSize = 30
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	return page, pageSize
}

// getOptionalPagination reads page/page_size, returning pageSize 0 (fetch everything) when absent.
func getOptionalPagination(r *fastglue.Request) (page, pageSize int) {
	page = parsePageNumber(string(r.RequestCtx.QueryArgs().Peek("page")))
	pageSize, _ = strconv.Atoi(string(r.RequestCtx.QueryArgs().Peek("page_size")))
	if pageSize < 0 {
		pageSize = 0
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	return page, pageSize
}

// sendErrorEnvelope sends a standardized error response to the client.
func sendErrorEnvelope(r *fastglue.Request, err error) error {
	e, ok := err.(envelope.Error)
	if !ok {
		app := r.Context.(*App)
		if dbutil.IsInputError(err) {
			app.lo.Warn("invalid client input", "path", string(r.RequestCtx.Path()), "error", err)
			inputErr := envelope.NewError(envelope.InputError, app.i18n.T("globals.messages.badRequest"), nil).(envelope.Error)
			return r.SendErrorEnvelope(inputErr.Code, inputErr.Error(), inputErr.Data, fastglue.ErrorType(inputErr.ErrorType))
		}
		app.lo.Error("non-envelope error reached sendErrorEnvelope", "path", string(r.RequestCtx.Path()), "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError,
			app.i18n.T("globals.messages.somethingWentWrong"), nil, fastglue.ErrorType(envelope.GeneralError))
	}
	return r.SendErrorEnvelope(e.Code, e.Error(), e.Data, fastglue.ErrorType(e.ErrorType))
}

// healthCheckTimeout bounds the database ping, so a hung connection fails the check instead of stalling it.
const healthCheckTimeout = 3 * time.Second

// handleHealthCheck handles the health check endpoint. It reports healthy only while the database answers.
func handleHealthCheck(r *fastglue.Request) error {
	app := r.Context.(*App)

	ctx, cancel := context.WithTimeout(context.Background(), healthCheckTimeout)
	defer cancel()
	if err := app.db.PingContext(ctx); err != nil {
		app.lo.Error("health check: database unreachable", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusServiceUnavailable, "database unreachable", nil, envelope.GeneralError)
	}
	return r.SendEnvelope(true)
}
