package main

import (
	"errors"

	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/integration"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

// handleGitLabIntegrationWebhook handles inbound GitLab webhooks for issue
// notes and issue state changes on tracked projects.
func handleGitLabIntegrationWebhook(r *fastglue.Request) error {
	app := r.Context.(*App)

	body := append([]byte(nil), r.RequestCtx.PostBody()...)

	cfg, err := app.integration.CurrentConfig()
	if err != nil {
		app.lo.Error("error loading integration settings for GitLab webhook", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.GeneralError)
	}
	if cfg.GitLabWebhookSecret == "" {
		app.lo.Warn("GitLab webhook rejected: no secret configured")
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, "webhook secret not configured", nil, envelope.PermissionError)
	}
	token := string(r.RequestCtx.Request.Header.Peek("X-Gitlab-Token"))
	if !integration.VerifyGitLabToken(token, cfg.GitLabWebhookSecret) {
		app.lo.Warn("GitLab webhook rejected: token mismatch")
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, "invalid webhook token", nil, envelope.PermissionError)
	}

	if err := app.integration.HandleGitLabWebhook(r.RequestCtx, body); err != nil {
		if errors.Is(err, integration.ErrWebhookNotConfigured) {
			return r.SendErrorEnvelope(fasthttp.StatusForbidden, "GitLab sync is disabled", nil, envelope.PermissionError)
		}
		app.lo.Error("error handling GitLab webhook", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "could not process GitLab webhook", nil, envelope.InputError)
	}

	return r.SendEnvelope(true)
}

// handleGitHubIntegrationWebhook handles inbound GitHub webhooks for new
// issues and issue comments.
func handleGitHubIntegrationWebhook(r *fastglue.Request) error {
	app := r.Context.(*App)

	body := append([]byte(nil), r.RequestCtx.PostBody()...)

	cfg, err := app.integration.CurrentConfig()
	if err != nil {
		app.lo.Error("error loading integration settings for GitHub webhook", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.GeneralError)
	}
	if cfg.GitHubWebhookSecret == "" {
		app.lo.Warn("GitHub webhook rejected: no secret configured")
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, "webhook secret not configured", nil, envelope.PermissionError)
	}
	signature := string(r.RequestCtx.Request.Header.Peek("X-Hub-Signature-256"))
	if !integration.VerifyGitHubSignature(body, signature, cfg.GitHubWebhookSecret) {
		app.lo.Warn("GitHub webhook rejected: signature mismatch")
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, "invalid webhook signature", nil, envelope.PermissionError)
	}
	event := string(r.RequestCtx.Request.Header.Peek("X-GitHub-Event"))

	if err := app.integration.HandleGitHubWebhook(r.RequestCtx, event, body); err != nil {
		if errors.Is(err, integration.ErrWebhookNotConfigured) {
			return r.SendErrorEnvelope(fasthttp.StatusForbidden, "GitHub sync is disabled", nil, envelope.PermissionError)
		}
		app.lo.Error("error handling GitHub webhook", "event", event, "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "could not process GitHub webhook", nil, envelope.InputError)
	}

	return r.SendEnvelope(true)
}
