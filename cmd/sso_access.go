package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	authpkg "github.com/abhinavxd/libredesk/internal/auth"
	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	notifier "github.com/abhinavxd/libredesk/internal/notification"
	rmodels "github.com/abhinavxd/libredesk/internal/role/models"
	"github.com/abhinavxd/libredesk/internal/stringutil"
	tmpl "github.com/abhinavxd/libredesk/internal/template"
	"github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/valyala/fasthttp"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/fastglue"
)

const ssoAccessManagePermission = "users:manage"

type ssoAccessDecisionRequest struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

type ssoAccessAllowedDomainRequest struct {
	Domain               string          `json:"domain"`
	RequireEmailVerified *bool           `json:"require_email_verified"`
	RoleID               json.RawMessage `json:"role_id"`
}

func handleGetSSOAccessRequests(r *fastglue.Request) error {
	app := r.Context.(*App)
	var (
		status   = string(r.RequestCtx.QueryArgs().Peek("status"))
		requests []models.SSOAccessRequest
		err      error
	)
	switch status {
	case "", models.SSOAccessStatusPending:
		requests, err = app.user.ListPendingSSOAccessRequests()
	case models.SSOAccessStatusApproved:
		requests, err = app.user.ListApprovedSSOAccessRequests()
	default:
		return sendErrorEnvelope(r, envelope.NewError(envelope.InputError, app.i18n.T("ssoAccess.invalidStatus"), nil))
	}
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(requests)
}

func handleListSSOAccessAllowedDomains(r *fastglue.Request) error {
	app := r.Context.(*App)
	domains, err := app.user.ListSSOAllowedDomains()
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(domains)
}

func handleCreateSSOAccessAllowedDomain(r *fastglue.Request) error {
	app := r.Context.(*App)
	actorID := r.RequestCtx.UserValue("user").(amodels.User).ID
	var req ssoAccessAllowedDomainRequest
	if err := r.Decode(&req, "json"); err != nil {
		return sendErrorEnvelope(r, envelope.NewError(envelope.InputError, app.i18n.T("errors.parsingRequest"), nil))
	}
	requestedRole, err := ssoAccessAllowedDomainRoleID(app, req.RoleID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	roleID := null.Int{}
	if requestedRole != nil {
		roleID = *requestedRole
	}
	roleName, err := resolveSSOAllowedDomainRole(app, roleID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if err := ensureRoleGrantAllowed(app, actorID, []string{roleName}); err != nil {
		return sendErrorEnvelope(r, err)
	}
	requireEmailVerified := true
	if req.RequireEmailVerified != nil {
		requireEmailVerified = *req.RequireEmailVerified
	}
	domain, err := app.user.CreateSSOAllowedDomain(req.Domain, requireEmailVerified, roleID, actorID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(domain)
}

func handleUpdateSSOAccessAllowedDomain(r *fastglue.Request) error {
	app := r.Context.(*App)
	id, err := ssoAccessRequestID(r)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	var req ssoAccessAllowedDomainRequest
	if err := r.Decode(&req, "json"); err != nil || req.RequireEmailVerified == nil {
		return sendErrorEnvelope(r, envelope.NewError(envelope.InputError, app.i18n.T("errors.parsingRequest"), nil))
	}
	requestedRole, err := ssoAccessAllowedDomainRoleID(app, req.RoleID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	roleName := rmodels.RoleAgent
	if requestedRole == nil {
		existing, err := app.user.GetSSOAllowedDomainByID(id)
		if err != nil {
			return sendErrorEnvelope(r, err)
		}
		if existing.RoleName.Valid && existing.RoleName.String != "" {
			roleName = existing.RoleName.String
		}
	} else {
		roleName, err = resolveSSOAllowedDomainRole(app, *requestedRole)
		if err != nil {
			return sendErrorEnvelope(r, err)
		}
	}
	actorID := r.RequestCtx.UserValue("user").(amodels.User).ID
	if err := ensureRoleGrantAllowed(app, actorID, []string{roleName}); err != nil {
		return sendErrorEnvelope(r, err)
	}
	domain, err := app.user.UpdateSSOAllowedDomain(id, *req.RequireEmailVerified, requestedRole)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(domain)
}

func ssoAccessAllowedDomainRoleID(app *App, raw json.RawMessage) (*null.Int, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return &null.Int{}, nil
	}
	var id int
	if err := json.Unmarshal(raw, &id); err != nil {
		return nil, envelope.NewError(envelope.InputError, app.i18n.T("errors.parsingRequest"), nil)
	}
	if id <= 0 {
		return nil, envelope.NewError(envelope.InputError, app.i18n.T("ssoAccess.invalidRole"), nil)
	}
	roleID := null.NewInt(id, true)
	return &roleID, nil
}

func resolveSSOAllowedDomainRole(app *App, roleID null.Int) (string, error) {
	if !roleID.Valid {
		return rmodels.RoleAgent, nil
	}
	role, err := app.role.Get(roleID.Int)
	if err != nil {
		var envErr envelope.Error
		if errors.As(err, &envErr) && envErr.ErrorType == envelope.NotFoundError {
			return "", envelope.NewError(envelope.InputError, app.i18n.T("ssoAccess.invalidRole"), nil)
		}
		return "", err
	}
	if role.Name == rmodels.RoleAdmin {
		return "", envelope.NewError(envelope.InputError, app.i18n.T("ssoAccess.adminRoleNotAllowed"), nil)
	}
	return role.Name, nil
}

func handleDeleteSSOAccessAllowedDomain(r *fastglue.Request) error {
	app := r.Context.(*App)
	id, err := ssoAccessRequestID(r)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if err := app.user.DeleteSSOAllowedDomain(id); err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(true)
}

func handleApproveSSOAccessAgent(r *fastglue.Request) error {
	app := r.Context.(*App)
	id, err := ssoAccessRequestID(r)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	req, err := decodeSSOAccessDecision(r)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	actorID := r.RequestCtx.UserValue("user").(amodels.User).ID
	if err := ensureRoleGrantAllowed(app, actorID, []string{rmodels.RoleAgent}); err != nil {
		return sendErrorEnvelope(r, err)
	}
	request, err := app.user.ApproveSSOAccessRequestAgent(id, actorID, req.FirstName, req.LastName)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	notifySSOAccessDecision(app, request)
	agent, err := app.user.Get(request.CreatedUserID.Int, "", []string{models.UserTypeAgent})
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(agent)
}

func handleApproveSSOAccessContact(r *fastglue.Request) error {
	app := r.Context.(*App)
	id, err := ssoAccessRequestID(r)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	req, err := decodeSSOAccessDecision(r)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	actorID := r.RequestCtx.UserValue("user").(amodels.User).ID
	actor, err := app.user.GetAgentCachedOrLoad(actorID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if !slices.Contains(actor.Permissions, "contacts:write") {
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, app.i18n.T("status.deniedPermission"), nil, envelope.PermissionError)
	}
	if !app.consts.Load().(*constants).PortalEnabled {
		return sendErrorEnvelope(r, envelope.NewError(envelope.ConflictError, app.i18n.T("ssoAccess.portalDisabled"), nil))
	}
	request, err := app.user.ApproveSSOAccessRequestContact(id, actorID, req.FirstName, req.LastName)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	notifySSOAccessDecision(app, request)
	contact, err := app.user.Get(request.CreatedUserID.Int, "", []string{models.UserTypeContact})
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(contact)
}

func handleRejectSSOAccessRequest(r *fastglue.Request) error {
	app := r.Context.(*App)
	id, err := ssoAccessRequestID(r)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	request, err := app.user.RejectSSOAccessRequest(id, r.RequestCtx.UserValue("user").(amodels.User).ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	notifySSOAccessDecision(app, request)
	return r.SendEnvelope(true)
}

func ssoAccessRequestID(r *fastglue.Request) (int, error) {
	app := r.Context.(*App)
	id, err := strconv.Atoi(r.RequestCtx.UserValue("id").(string))
	if err != nil || id <= 0 {
		return 0, envelope.NewError(envelope.InputError, app.i18n.Ts("globals.messages.empty", "name", "`id`"), nil)
	}
	return id, nil
}

func decodeSSOAccessDecision(r *fastglue.Request) (ssoAccessDecisionRequest, error) {
	app := r.Context.(*App)
	var req ssoAccessDecisionRequest
	if len(r.RequestCtx.PostBody()) > 0 {
		if err := r.Decode(&req, "json"); err != nil {
			return req, envelope.NewError(envelope.InputError, app.i18n.T("errors.parsingRequest"), nil)
		}
	}
	req.FirstName = strings.TrimSpace(req.FirstName)
	req.LastName = strings.TrimSpace(req.LastName)
	if len([]rune(req.FirstName)) > 140 || len([]rune(req.LastName)) > 140 {
		return req, envelope.NewError(envelope.InputError, app.i18n.Ts("globals.messages.maxLength", "max", "140"), nil)
	}
	return req, nil
}

func notifySSOAccessRequest(app *App, request models.SSOAccessRequest) {
	recipients, err := app.user.GetSSOAccessRecipients(ssoAccessManagePermission)
	if err != nil {
		app.lo.Error("error loading SSO access request recipients", "request_id", request.ID, "error", err)
		return
	}
	if len(recipients) == 0 {
		app.lo.Warn("no recipients for SSO access request notification", "request_id", request.ID)
		return
	}

	content, err := app.tmpl.RenderInMemoryTemplate(tmpl.TmplSSOAccessRequest, map[string]any{
		"Email":       request.Email,
		"Name":        tmpl.FormatPersonName(request.FirstName, request.LastName),
		"Source":      request.Source,
		"Provider":    request.ProviderName,
		"RequestedAt": request.CreatedAt,
	})
	if err != nil {
		app.lo.Error("error rendering SSO access request email", "request_id", request.ID, "error", err)
		return
	}
	subject := app.i18n.Ts("email.ssoAccess.subject", "brand", app.consts.Load().(*constants).BrandName)
	for _, recipient := range recipients {
		if !stringutil.ValidEmail(recipient.Email) {
			app.lo.Warn("skipping SSO access notification with invalid email", "user_id", recipient.ID)
			continue
		}
		if err := app.notifier.Send(notifier.Message{
			RecipientEmails: []string{recipient.Email},
			Subject:         subject,
			Content:         content,
			Provider:        notifier.ProviderEmail,
		}); err != nil {
			app.lo.Error("error queueing SSO access request email", "request_id", request.ID, "user_id", recipient.ID, "error", err)
		}
	}
}

func notifySSOAccessDecision(app *App, request models.SSOAccessRequest) {
	var tmplName, subjectKey string
	switch request.Status {
	case models.SSOAccessStatusApproved:
		tmplName = tmpl.TmplSSOAccessApproved
		if request.Decision.String == models.SSOAccessDecisionContact {
			subjectKey = "email.ssoAccess.approvedContact.subject"
		} else {
			subjectKey = "email.ssoAccess.approvedAgent.subject"
		}
	case models.SSOAccessStatusRejected:
		tmplName = tmpl.TmplSSOAccessRejected
		subjectKey = "email.ssoAccess.rejected.subject"
	default:
		return
	}
	if !stringutil.ValidEmail(request.Email) {
		app.lo.Warn("skipping SSO access decision email with invalid email", "request_id", request.ID, "status", request.Status)
		return
	}

	consts := app.consts.Load().(*constants)
	data := map[string]any{
		"Email": request.Email,
		"Name":  tmpl.FormatPersonName(request.FirstName, request.LastName),
	}
	if request.Status == models.SSOAccessStatusApproved {
		rootURL := strings.TrimRight(consts.AppBaseURL, "/")
		if request.Decision.String == models.SSOAccessDecisionContact {
			data["Role"] = "contact"
			if consts.PortalEnabled {
				data["LoginURL"] = rootURL + "/portal/login"
			} else {
				data["LoginURL"] = ""
			}
		} else {
			data["Role"] = "agent"
			data["LoginURL"] = rootURL + "/"
		}
	}

	content, err := app.tmpl.RenderInMemoryTemplate(tmplName, data)
	if err != nil {
		app.lo.Error("error rendering SSO access decision email", "request_id", request.ID, "status", request.Status, "decision", request.Decision.String, "error", err)
		return
	}
	subject := app.i18n.Ts(subjectKey, "brand", consts.BrandName)
	if err := app.notifier.Send(notifier.Message{
		RecipientEmails: []string{request.Email},
		Subject:         subject,
		Content:         content,
		Provider:        notifier.ProviderEmail,
	}); err != nil {
		app.lo.Error("error queueing SSO access decision email", "request_id", request.ID, "status", request.Status, "decision", request.Decision.String, "error", err)
	}
}

func ssoAccessNames(claims authpkg.OIDCclaim, email string) (string, string) {
	firstName := strings.TrimSpace(claims.GivenName)
	lastName := strings.TrimSpace(claims.FamilyName)
	nameParts := strings.Fields(claims.Name)
	if firstName == "" && len(nameParts) > 0 {
		firstName = nameParts[0]
	}
	if lastName == "" && len(nameParts) > 1 {
		lastName = strings.Join(nameParts[1:], " ")
	}
	if firstName == "" {
		firstName, _, _ = strings.Cut(email, "@")
	}
	return truncateSSOAccessName(firstName), truncateSSOAccessName(lastName)
}

func ssoAccessEmailDomain(email string) string {
	at := strings.LastIndexByte(email, '@')
	if at < 0 {
		return ""
	}
	return email[at+1:]
}

func isSSOAccessConflict(err error) bool {
	var e envelope.Error
	return errors.As(err, &e) && e.ErrorType == envelope.ConflictError
}

func ssoAccessProviderName(app *App, providerID int) string {
	provider, err := app.oidc.Get(providerID)
	if err != nil {
		app.lo.Warn("error loading SSO provider for access request", "provider_id", providerID, "error", err)
		return ""
	}
	return provider.Name
}

func truncateSSOAccessName(name string) string {
	runes := []rune(name)
	if len(runes) <= 140 {
		return name
	}
	return string(runes[:140])
}
