package user

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/envelope"
	rmodels "github.com/abhinavxd/libredesk/internal/role/models"
	"github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/volatiletech/null/v9"
)

// CreateSSOAccessRequest records an unknown SSO identity once per email address.
func (u *Manager) CreateSSOAccessRequest(email, firstName, lastName, source string, providerID int, providerName string, emailVerified bool) (models.SSOAccessRequest, bool, error) {
	email = normalizeSSOAccessEmail(email)
	if email == "" || len(email) > 320 {
		return models.SSOAccessRequest{}, false, envelope.NewError(envelope.InputError, u.i18n.T("validation.invalidEmail"), nil)
	}
	firstName = truncateSSOAccessName(strings.TrimSpace(firstName))
	lastName = truncateSSOAccessName(strings.TrimSpace(lastName))
	if firstName == "" {
		firstName = ssoAccessEmailLocalPart(email)
	}

	var created models.SSOAccessRequest
	if err := u.q.CreateSSOAccessRequest.Get(&created, email, firstName, lastName, source, null.NewInt(providerID, providerID > 0), providerName, emailVerified); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			u.lo.Error("error creating SSO access request", "email", email, "error", err)
			return models.SSOAccessRequest{}, false, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
		}

		existing, err := u.getSSOAccessRequestByEmail(email)
		if err != nil {
			return models.SSOAccessRequest{}, false, err
		}
		return existing, false, nil
	}
	return created, true, nil
}

func (u *Manager) getSSOAccessRequestByEmail(email string) (models.SSOAccessRequest, error) {
	var request models.SSOAccessRequest
	if err := u.q.GetSSOAccessRequestByEmail.Get(&request, email); err != nil {
		u.lo.Error("error fetching SSO access request", "email", email, "error", err)
		return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return request, nil
}

// ListPendingSSOAccessRequests returns pending requests oldest first.
func (u *Manager) ListPendingSSOAccessRequests() ([]models.SSOAccessRequest, error) {
	requests := make([]models.SSOAccessRequest, 0)
	if err := u.q.ListPendingSSOAccessRequests.Select(&requests); err != nil {
		u.lo.Error("error listing SSO access requests", "error", err)
		return nil, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return requests, nil
}

// ListApprovedSSOAccessRequests returns approved requests newest decision first.
func (u *Manager) ListApprovedSSOAccessRequests() ([]models.SSOAccessRequest, error) {
	requests := make([]models.SSOAccessRequest, 0)
	if err := u.q.ListApprovedSSOAccessRequests.Select(&requests); err != nil {
		u.lo.Error("error listing approved SSO access requests", "error", err)
		return nil, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return requests, nil
}

// ListSSOAllowedDomains returns allowlisted email domains ordered by domain.
func (u *Manager) ListSSOAllowedDomains() ([]models.SSOAccessAllowedDomain, error) {
	domains := make([]models.SSOAccessAllowedDomain, 0)
	if err := u.q.ListSSOAllowedDomains.Select(&domains); err != nil {
		u.lo.Error("error listing SSO allowed domains", "error", err)
		return nil, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return domains, nil
}

// CreateSSOAllowedDomain adds a normalized domain to the allowlist.
func (u *Manager) CreateSSOAllowedDomain(domain string, requireEmailVerified bool, roleID null.Int, actorID int) (models.SSOAccessAllowedDomain, error) {
	domain, ok := NormalizeSSOAllowedDomain(domain)
	if !ok {
		return models.SSOAccessAllowedDomain{}, envelope.NewError(envelope.InputError, u.i18n.T("ssoAccess.invalidDomain"), nil)
	}
	var created models.SSOAccessAllowedDomain
	if err := u.q.CreateSSOAllowedDomain.Get(&created, domain, requireEmailVerified, roleID, actorID); err != nil {
		if dbutil.IsUniqueViolationError(err) {
			return models.SSOAccessAllowedDomain{}, envelope.NewError(envelope.ConflictError, u.i18n.T("ssoAccess.domainExists"), nil)
		}
		if dbutil.IsForeignKeyError(err) {
			return models.SSOAccessAllowedDomain{}, envelope.NewError(envelope.InputError, u.i18n.T("ssoAccess.invalidRole"), nil)
		}
		u.lo.Error("error creating SSO allowed domain", "domain", domain, "error", err)
		return models.SSOAccessAllowedDomain{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return created, nil
}

// UpdateSSOAllowedDomain changes whether the domain requires a verified email and optionally its role.
func (u *Manager) UpdateSSOAllowedDomain(id int, requireEmailVerified bool, roleID *null.Int) (models.SSOAccessAllowedDomain, error) {
	setRole := roleID != nil
	roleValue := null.Int{}
	if setRole {
		roleValue = *roleID
	}
	var updated models.SSOAccessAllowedDomain
	if err := u.q.UpdateSSOAllowedDomain.Get(&updated, id, requireEmailVerified, setRole, roleValue); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.SSOAccessAllowedDomain{}, envelope.NewError(envelope.NotFoundError, u.i18n.T("ssoAccess.domainNotFound"), nil)
		}
		if dbutil.IsForeignKeyError(err) {
			return models.SSOAccessAllowedDomain{}, envelope.NewError(envelope.InputError, u.i18n.T("ssoAccess.invalidRole"), nil)
		}
		u.lo.Error("error updating SSO allowed domain", "domain_id", id, "error", err)
		return models.SSOAccessAllowedDomain{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return updated, nil
}

// GetSSOAllowedDomainByID returns the allowlist entry for an id.
func (u *Manager) GetSSOAllowedDomainByID(id int) (models.SSOAccessAllowedDomain, error) {
	var entry models.SSOAccessAllowedDomain
	if err := u.q.GetSSOAllowedDomainByID.Get(&entry, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.SSOAccessAllowedDomain{}, envelope.NewError(envelope.NotFoundError, u.i18n.T("ssoAccess.domainNotFound"), nil)
		}
		u.lo.Error("error fetching SSO allowed domain", "domain_id", id, "error", err)
		return models.SSOAccessAllowedDomain{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return entry, nil
}

// DeleteSSOAllowedDomain removes a domain from the allowlist.
func (u *Manager) DeleteSSOAllowedDomain(id int) error {
	var deletedID int
	if err := u.q.DeleteSSOAllowedDomain.Get(&deletedID, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return envelope.NewError(envelope.NotFoundError, u.i18n.T("ssoAccess.domainNotFound"), nil)
		}
		u.lo.Error("error deleting SSO allowed domain", "domain_id", id, "error", err)
		return envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return nil
}

// LookupSSOAllowedDomain returns the allowlist entry for a normalized email domain.
func (u *Manager) LookupSSOAllowedDomain(domain string) (models.SSOAccessAllowedDomain, bool, error) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	var entry models.SSOAccessAllowedDomain
	if err := u.q.GetSSOAllowedDomain.Get(&entry, domain); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.SSOAccessAllowedDomain{}, false, nil
		}
		u.lo.Error("error looking up SSO allowed domain", "domain", domain, "error", err)
		return models.SSOAccessAllowedDomain{}, false, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return entry, true, nil
}

// GetSSOAccessRecipients returns enabled agents holding the given permission.
func (u *Manager) GetSSOAccessRecipients(permission string) ([]models.SSOAccessRecipient, error) {
	var recipients []models.SSOAccessRecipient
	if err := u.q.GetSSOAccessRecipients.Select(&recipients, permission); err != nil {
		u.lo.Error("error fetching SSO access recipients", "permission", permission, "error", err)
		return nil, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return recipients, nil
}

// ApproveSSOAccessRequestAgent creates an agent with the fixed Agent role.
func (u *Manager) ApproveSSOAccessRequestAgent(id, actorID int, firstName, lastName string) (models.SSOAccessRequest, error) {
	return u.approveSSOAccessRequest(id, actorID, models.SSOAccessDecisionAgent, firstName, lastName)
}

// ApproveSSOAccessRequestContact creates a customer contact.
func (u *Manager) ApproveSSOAccessRequestContact(id, actorID int, firstName, lastName string) (models.SSOAccessRequest, error) {
	return u.approveSSOAccessRequest(id, actorID, models.SSOAccessDecisionContact, firstName, lastName)
}

func (u *Manager) approveSSOAccessRequest(id, actorID int, decision, firstName, lastName string) (models.SSOAccessRequest, error) {
	tx, err := u.db.Beginx()
	if err != nil {
		u.lo.Error("error starting SSO access approval", "request_id", id, "error", err)
		return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	defer tx.Rollback()

	request, err := u.lockPendingSSOAccessRequest(tx, id)
	if err != nil {
		return models.SSOAccessRequest{}, err
	}
	var emailInUse bool
	if err := tx.Stmtx(u.q.SSOAccessEmailInUse).Get(&emailInUse, request.Email); err != nil {
		u.lo.Error("error checking SSO access email", "request_id", id, "error", err)
		return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if emailInUse {
		return models.SSOAccessRequest{}, envelope.NewError(envelope.ConflictError, u.i18n.T("ssoAccess.emailInUse"), nil)
	}

	firstName, lastName, err = u.ssoAccessApprovalNames(request, firstName, lastName)
	if err != nil {
		return models.SSOAccessRequest{}, err
	}
	password, err := u.generatePassword()
	if err != nil {
		return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}

	var userID int
	switch decision {
	case models.SSOAccessDecisionAgent:
		err = tx.Stmtx(u.q.InsertAgent).QueryRow(
			request.Email, firstName, lastName, password, null.String{}, pq.Array([]string{rmodels.RoleAgent}), false,
		).Scan(&userID)
	case models.SSOAccessDecisionContact:
		err = tx.Stmtx(u.q.InsertContact).QueryRow(
			request.Email, firstName, lastName, password, null.String{}, null.String{}, null.String{}, null.String{}, false,
		).Scan(&userID)
	default:
		return models.SSOAccessRequest{}, envelope.NewError(envelope.InputError, u.i18n.T("validation.invalidRole"), nil)
	}
	if err != nil {
		if dbutil.IsUniqueViolationError(err) {
			return models.SSOAccessRequest{}, envelope.NewError(envelope.ConflictError, u.i18n.T("ssoAccess.emailInUse"), nil)
		}
		if errors.Is(err, sql.ErrNoRows) {
			return models.SSOAccessRequest{}, envelope.NewError(envelope.InputError, u.i18n.T("validation.invalidRole"), nil)
		}
		u.lo.Error("error creating SSO access account", "request_id", id, "decision", decision, "error", err)
		return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}

	var updated models.SSOAccessRequest
	if err := tx.Stmtx(u.q.ApproveSSOAccessRequest).Get(&updated, id, decision, actorID, userID, firstName, lastName); err != nil {
		u.lo.Error("error approving SSO access request", "request_id", id, "error", err)
		return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if err := tx.Commit(); err != nil {
		u.lo.Error("error committing SSO access approval", "request_id", id, "error", err)
		return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return updated, nil
}

// ProvisionSSOAccountFromAllowlist creates the source-specific account and records an automatic approval.
func (u *Manager) ProvisionSSOAccountFromAllowlist(email, firstName, lastName, source string, providerID int, providerName string, emailVerified bool, roleID null.Int) (models.SSOAccessRequest, error) {
	email = normalizeSSOAccessEmail(email)
	if email == "" || len(email) > 320 {
		return models.SSOAccessRequest{}, envelope.NewError(envelope.InputError, u.i18n.T("validation.invalidEmail"), nil)
	}
	tx, err := u.db.Beginx()
	if err != nil {
		u.lo.Error("error starting SSO allowlist provisioning", "email", email, "error", err)
		return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	defer tx.Rollback()

	// Serialize same-email provisioning before checking or creating an account;
	// then lock any existing request row in the same order as manual approval.
	if _, err := tx.Stmtx(u.q.LockSSOAccessEmail).Exec(email); err != nil {
		u.lo.Error("error locking SSO access email for provisioning", "email", email, "error", err)
		return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	var lockedRequestID int
	if err := tx.Stmtx(u.q.LockSSOAccessRequestByEmail).Get(&lockedRequestID, email); err != nil && !errors.Is(err, sql.ErrNoRows) {
		u.lo.Error("error locking SSO access request for provisioning", "email", email, "error", err)
		return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}

	var emailInUse bool
	if err := tx.Stmtx(u.q.SSOAccessEmailInUse).Get(&emailInUse, email); err != nil {
		u.lo.Error("error checking SSO access email", "email", email, "error", err)
		return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if emailInUse {
		return models.SSOAccessRequest{}, envelope.NewError(envelope.ConflictError, u.i18n.T("ssoAccess.emailInUse"), nil)
	}

	firstName = truncateSSOAccessName(strings.TrimSpace(firstName))
	lastName = truncateSSOAccessName(strings.TrimSpace(lastName))
	if firstName == "" {
		firstName = ssoAccessEmailLocalPart(email)
	}
	hashedPassword, err := u.generatePassword()
	if err != nil {
		return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}

	var decision string
	switch source {
	case models.SSOAccessSourceAgent:
		decision = models.SSOAccessDecisionAgent
	case models.SSOAccessSourcePortal:
		decision = models.SSOAccessDecisionContact
	default:
		return models.SSOAccessRequest{}, envelope.NewError(envelope.InputError, u.i18n.T("validation.invalidRole"), nil)
	}

	var userID int
	switch decision {
	case models.SSOAccessDecisionAgent:
		roleName := rmodels.RoleAgent
		if roleID.Valid {
			var name string
			lookupErr := tx.Stmtx(u.q.LockRoleNameByID).Get(&name, roleID.Int)
			switch {
			case lookupErr == nil && name != "":
				if name == rmodels.RoleAdmin {
					u.lo.Error("allowlisted SSO role cannot be Admin during provisioning, using Agent", "role_id", roleID.Int)
				} else {
					roleName = name
				}
			case lookupErr == nil || errors.Is(lookupErr, sql.ErrNoRows):
				u.lo.Warn("allowlisted SSO role unavailable during provisioning, using Agent", "role_id", roleID.Int, "error", lookupErr)
			default:
				u.lo.Error("error loading allowlisted SSO role during provisioning", "role_id", roleID.Int, "error", lookupErr)
				return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
			}
		}
		err = tx.Stmtx(u.q.InsertAgent).QueryRow(
			email, firstName, lastName, hashedPassword, null.String{}, pq.Array([]string{roleName}), false,
		).Scan(&userID)
	case models.SSOAccessDecisionContact:
		err = tx.Stmtx(u.q.InsertContact).QueryRow(
			email, firstName, lastName, hashedPassword, null.String{}, null.String{}, null.String{}, null.String{}, false,
		).Scan(&userID)
	}
	if err != nil {
		if dbutil.IsUniqueViolationError(err) {
			return models.SSOAccessRequest{}, envelope.NewError(envelope.ConflictError, u.i18n.T("ssoAccess.emailInUse"), nil)
		}
		u.lo.Error("error creating SSO allowlist account", "email", email, "source", source, "error", err)
		return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}

	var request models.SSOAccessRequest
	if err := tx.Stmtx(u.q.UpsertProvisionedSSOAccessRequest).Get(
		&request, email, firstName, lastName, source, null.NewInt(providerID, providerID > 0), providerName, emailVerified, decision, userID,
	); err != nil {
		if dbutil.IsUniqueViolationError(err) {
			return models.SSOAccessRequest{}, envelope.NewError(envelope.ConflictError, u.i18n.T("ssoAccess.emailInUse"), nil)
		}
		u.lo.Error("error recording SSO allowlist provisioning", "email", email, "source", source, "error", err)
		return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if err := tx.Commit(); err != nil {
		u.lo.Error("error committing SSO allowlist provisioning", "email", email, "error", err)
		return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return request, nil
}

// RejectSSOAccessRequest marks a pending request as rejected.
func (u *Manager) RejectSSOAccessRequest(id, actorID int) (models.SSOAccessRequest, error) {
	tx, err := u.db.Beginx()
	if err != nil {
		u.lo.Error("error starting SSO access rejection", "request_id", id, "error", err)
		return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	defer tx.Rollback()

	if _, err := u.lockPendingSSOAccessRequest(tx, id); err != nil {
		return models.SSOAccessRequest{}, err
	}
	var updated models.SSOAccessRequest
	if err := tx.Stmtx(u.q.RejectSSOAccessRequest).Get(&updated, id, actorID); err != nil {
		u.lo.Error("error rejecting SSO access request", "request_id", id, "error", err)
		return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if err := tx.Commit(); err != nil {
		u.lo.Error("error committing SSO access rejection", "request_id", id, "error", err)
		return models.SSOAccessRequest{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return updated, nil
}

func (u *Manager) lockPendingSSOAccessRequest(tx *sqlx.Tx, id int) (models.SSOAccessRequest, error) {
	var request models.SSOAccessRequest
	if err := tx.Stmtx(u.q.GetSSOAccessRequestForUpdate).Get(&request, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return request, envelope.NewError(envelope.NotFoundError, u.i18n.T("validation.notFoundUser"), nil)
		}
		u.lo.Error("error locking SSO access request", "request_id", id, "error", err)
		return request, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if request.Status != models.SSOAccessStatusPending {
		return request, envelope.NewError(envelope.ConflictError, u.i18n.T("ssoAccess.requestAlreadyHandled"), nil)
	}
	return request, nil
}

func (u *Manager) ssoAccessApprovalNames(request models.SSOAccessRequest, firstName, lastName string) (string, string, error) {
	firstName = strings.TrimSpace(firstName)
	lastName = strings.TrimSpace(lastName)
	if firstName == "" {
		firstName = request.FirstName
	}
	if lastName == "" {
		lastName = request.LastName
	}
	if firstName == "" {
		firstName = ssoAccessEmailLocalPart(request.Email)
	}
	if len([]rune(firstName)) > 140 || len([]rune(lastName)) > 140 {
		return "", "", envelope.NewError(envelope.InputError, u.i18n.Ts("globals.messages.maxLength", "max", "140"), nil)
	}
	return firstName, lastName, nil
}

func normalizeSSOAccessEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// NormalizeSSOAllowedDomain validates and canonicalizes an administrator-supplied email domain.
func NormalizeSSOAllowedDomain(input string) (string, bool) {
	domain := strings.TrimSpace(input)
	if strings.HasPrefix(domain, "@") {
		domain = domain[1:]
	}
	for i := 0; i < len(domain); i++ {
		if domain[i] > 127 {
			return "", false
		}
	}
	domain = strings.ToLower(domain)
	if domain == "" || len(domain) > 253 || strings.Contains(domain, "@") {
		return "", false
	}
	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return "", false
	}
	for _, label := range labels {
		if len(label) < 1 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				return "", false
			}
		}
	}
	return domain, true
}

func ssoAccessEmailLocalPart(email string) string {
	local, _, _ := strings.Cut(email, "@")
	return truncateSSOAccessName(local)
}

func truncateSSOAccessName(name string) string {
	runes := []rune(name)
	if len(runes) <= 140 {
		return name
	}
	return string(runes[:140])
}
