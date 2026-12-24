package user

import (
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/logf"
)

func TestCreateSSOAccessRequestIsIdempotent(t *testing.T) {
	db := testutil.NewDB(t, "sso_access_create")
	lo := logf.New(logf.Opts{})
	manager, err := New(testutil.NewI18n(t), Opts{DB: db, Lo: &lo, EncryptionKey: testEncryptionKey})
	if err != nil {
		t.Fatal(err)
	}
	var providerID int
	if err := db.Get(&providerID, `
		INSERT INTO oidc (name, provider_url, client_id, client_secret)
		VALUES ('Provider', 'https://id.example.com', 'client', 'secret')
		RETURNING id
	`); err != nil {
		t.Fatal(err)
	}

	request, created, err := manager.CreateSSOAccessRequest(
		" Person@Example.com ", " Person ", " One ", models.SSOAccessSourceAgent, providerID, "Provider", true,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("first request was not reported as created")
	}
	if request.Email != "person@example.com" || request.FirstName != "Person" || request.LastName != "One" {
		t.Fatalf("request was not normalized: %+v", request)
	}
	if request.Status != models.SSOAccessStatusPending || request.ProviderID.Int != providerID || !request.ProviderID.Valid || !request.EmailVerified {
		t.Fatalf("unexpected request: %+v", request)
	}

	again, created, err := manager.CreateSSOAccessRequest(
		"person@example.com", "Other", "Name", models.SSOAccessSourcePortal, 0, "", false,
	)
	if err != nil {
		t.Fatal(err)
	}
	if created {
		t.Fatal("duplicate request was reported as created")
	}
	if again.ID != request.ID || again.Source != models.SSOAccessSourceAgent {
		t.Fatalf("duplicate did not return the original request: %+v", again)
	}
	var count int
	if err := db.Get(&count, `SELECT COUNT(*) FROM sso_access_requests WHERE email = 'person@example.com'`); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("stored %d requests for one email, want 1", count)
	}

	var actorID int
	if err := db.Get(&actorID, `INSERT INTO users (type, email, first_name) VALUES ('agent', 'admin@example.com', 'Admin') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	rejectedResult, err := manager.RejectSSOAccessRequest(request.ID, actorID)
	if err != nil {
		t.Fatal(err)
	}
	if rejectedResult.Status != models.SSOAccessStatusRejected {
		t.Fatalf("rejected request = %+v", rejectedResult)
	}
	rejected, created, err := manager.CreateSSOAccessRequest(
		"person@example.com", "Person", "One", models.SSOAccessSourceAgent, providerID, "Provider", true,
	)
	if err != nil {
		t.Fatal(err)
	}
	if created || rejected.Status != models.SSOAccessStatusRejected {
		t.Fatalf("rejected request was recreated: created=%v request=%+v", created, rejected)
	}
}

func TestListPendingSSOAccessRequestsOrdersOldestFirst(t *testing.T) {
	db := testutil.NewDB(t, "sso_access_list")
	lo := logf.New(logf.Opts{})
	manager, err := New(testutil.NewI18n(t), Opts{DB: db, Lo: &lo, EncryptionKey: testEncryptionKey})
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, row := range []struct {
		email   string
		status  string
		created time.Time
	}{
		{"new@example.com", models.SSOAccessStatusPending, base.Add(2 * time.Hour)},
		{"old@example.com", models.SSOAccessStatusPending, base},
		{"done@example.com", models.SSOAccessStatusApproved, base.Add(time.Hour)},
	} {
		if _, err := db.Exec(`
			INSERT INTO sso_access_requests (email, source, status, created_at)
			VALUES ($1, 'agent', $2, $3)
		`, row.email, row.status, row.created); err != nil {
			t.Fatal(err)
		}
	}

	requests, err := manager.ListPendingSSOAccessRequests()
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 || requests[0].Email != "old@example.com" || requests[1].Email != "new@example.com" {
		t.Fatalf("pending requests = %+v", requests)
	}
}

func TestGetSSOAccessRecipientsFiltersAndDeduplicates(t *testing.T) {
	db := testutil.NewDB(t, "sso_access_recipients")
	lo := logf.New(logf.Opts{})
	manager, err := New(testutil.NewI18n(t), Opts{DB: db, Lo: &lo, EncryptionKey: testEncryptionKey})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO roles (name, permissions) VALUES ('SSO Manager', ARRAY['users:manage'])`); err != nil {
		t.Fatal(err)
	}

	insertForce2FAUser(t, db, models.UserTypeAgent, "admin@example.com", true, false, false, "Admin")
	insertForce2FAUser(t, db, models.UserTypeAgent, "manager@example.com", true, false, false, "SSO Manager")
	insertForce2FAUser(t, db, models.UserTypeAgent, "multi@example.com", true, false, false, "Agent", "Admin")
	insertForce2FAUser(t, db, models.UserTypeAgent, "disabled@example.com", false, false, false, "Admin")
	insertForce2FAUser(t, db, models.UserTypeAgent, "no-permission@example.com", true, false, false, "Agent")
	insertForce2FAUser(t, db, models.UserTypeAgent, models.SystemUserEmail, true, false, false, "Admin")
	insertForce2FAUser(t, db, models.UserTypeAgent, "", true, false, false, "Admin")
	insertForce2FAUser(t, db, models.UserTypeAgent, "deleted@example.com", true, false, true, "Admin")
	insertForce2FAUser(t, db, models.UserTypeContact, "contact@example.com", true, false, false, "Admin")

	recipients, err := manager.GetSSOAccessRecipients("users:manage")
	if err != nil {
		t.Fatal(err)
	}
	got := make(map[string]bool, len(recipients))
	for _, recipient := range recipients {
		got[recipient.Email] = true
	}
	for _, want := range []string{"admin@example.com", "manager@example.com", "multi@example.com"} {
		if !got[want] {
			t.Fatalf("missing recipient %s in %+v", want, recipients)
		}
	}
	if len(recipients) != 3 {
		t.Fatalf("recipients = %+v, want 3", recipients)
	}
}

func TestApproveSSOAccessRequestAgent(t *testing.T) {
	db := testutil.NewDB(t, "sso_access_approve_agent")
	lo := logf.New(logf.Opts{})
	manager, err := New(testutil.NewI18n(t), Opts{DB: db, Lo: &lo, EncryptionKey: testEncryptionKey})
	if err != nil {
		t.Fatal(err)
	}
	actorID := insertForce2FAUser(t, db, models.UserTypeAgent, "admin@example.com", true, false, false, "Admin")
	request, created, err := manager.CreateSSOAccessRequest(
		"sso@example.com", "Original", "Name", models.SSOAccessSourceAgent, 0, "Provider", true,
	)
	if err != nil || !created {
		t.Fatalf("creating request: %+v, %v", request, err)
	}

	approved, err := manager.ApproveSSOAccessRequestAgent(request.ID, actorID, "Edited", "Person")
	if err != nil {
		t.Fatal(err)
	}
	if approved.Status != models.SSOAccessStatusApproved || approved.Decision.String != models.SSOAccessDecisionAgent ||
		approved.FirstName != "Edited" || approved.LastName != "Person" || !approved.CreatedUserID.Valid {
		t.Fatalf("approved request = %+v", approved)
	}
	agent, err := manager.Get(approved.CreatedUserID.Int, "", []string{models.UserTypeAgent})
	if err != nil {
		t.Fatal(err)
	}
	if agent.Type != models.UserTypeAgent || agent.Email.String != "sso@example.com" || agent.FirstName != "Edited" || agent.LastName != "Person" {
		t.Fatalf("approved agent = %+v", agent)
	}
	if len(agent.Roles) != 1 || agent.Roles[0] != "Agent" || !agent.Enabled {
		t.Fatalf("agent roles/enabled = %v/%v, want Agent/true", agent.Roles, agent.Enabled)
	}
	var stored struct {
		Status        string `db:"status"`
		Decision      string `db:"decision"`
		DecidedBy     int    `db:"decided_by"`
		CreatedUserID int    `db:"created_user_id"`
		FirstName     string `db:"first_name"`
		LastName      string `db:"last_name"`
	}
	if err := db.Get(&stored, `
		SELECT status, decision, decided_by, created_user_id, first_name, last_name
		FROM sso_access_requests WHERE id = $1
	`, request.ID); err != nil {
		t.Fatal(err)
	}
	if stored.Status != models.SSOAccessStatusApproved || stored.Decision != models.SSOAccessDecisionAgent ||
		stored.DecidedBy != actorID || stored.CreatedUserID != agent.ID || stored.FirstName != "Edited" || stored.LastName != "Person" {
		t.Fatalf("stored request = %+v", stored)
	}
	var passwordSet bool
	if err := db.Get(&passwordSet, `SELECT password_set FROM users WHERE id = $1`, agent.ID); err != nil {
		t.Fatal(err)
	}
	if passwordSet {
		t.Fatal("approved agent should require a password reset")
	}

	repeat, err := manager.ApproveSSOAccessRequestAgent(request.ID, actorID, "", "")
	var envErr envelope.Error
	if !errors.As(err, &envErr) || envErr.ErrorType != envelope.ConflictError {
		t.Fatalf("repeat approve error = %v, want conflict", err)
	}
	if repeat.ID != 0 {
		t.Fatalf("repeat approve returned request %+v", repeat)
	}
	if err := db.Get(&stored.Status, `SELECT status FROM sso_access_requests WHERE id = $1`, request.ID); err != nil {
		t.Fatal(err)
	}
	if stored.Status != models.SSOAccessStatusApproved {
		t.Fatalf("repeat approve changed status to %q", stored.Status)
	}
}

func TestApproveSSOAccessRequestContactAndReject(t *testing.T) {
	db := testutil.NewDB(t, "sso_access_approve_contact")
	lo := logf.New(logf.Opts{})
	manager, err := New(testutil.NewI18n(t), Opts{DB: db, Lo: &lo, EncryptionKey: testEncryptionKey})
	if err != nil {
		t.Fatal(err)
	}
	actorID := insertForce2FAUser(t, db, models.UserTypeAgent, "admin@example.com", true, false, false, "Admin")

	contactRequest, _, err := manager.CreateSSOAccessRequest(
		"customer@example.com", "Customer", "One", models.SSOAccessSourcePortal, 0, "Provider", true,
	)
	if err != nil {
		t.Fatal(err)
	}
	approvedContact, err := manager.ApproveSSOAccessRequestContact(contactRequest.ID, actorID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if approvedContact.Status != models.SSOAccessStatusApproved || approvedContact.Decision.String != models.SSOAccessDecisionContact ||
		approvedContact.FirstName != "Customer" || approvedContact.LastName != "One" || !approvedContact.CreatedUserID.Valid {
		t.Fatalf("approved contact request = %+v", approvedContact)
	}
	contact, err := manager.Get(approvedContact.CreatedUserID.Int, "", []string{models.UserTypeContact})
	if err != nil {
		t.Fatal(err)
	}
	if contact.Type != models.UserTypeContact || contact.Email.String != "customer@example.com" ||
		contact.FirstName != "Customer" || contact.LastName != "One" || !contact.Enabled {
		t.Fatalf("approved contact = %+v", contact)
	}
	var externalUserID sql.NullString
	if err := db.Get(&externalUserID, `SELECT external_user_id FROM users WHERE id = $1`, contact.ID); err != nil {
		t.Fatal(err)
	}
	if externalUserID.Valid {
		t.Fatalf("approved contact external_user_id = %q, want NULL", externalUserID.String)
	}

	rejectRequest, _, err := manager.CreateSSOAccessRequest(
		"reject@example.com", "Reject", "Me", models.SSOAccessSourceAgent, 0, "", false,
	)
	if err != nil {
		t.Fatal(err)
	}
	rejected, err := manager.RejectSSOAccessRequest(rejectRequest.ID, actorID)
	if err != nil {
		t.Fatal(err)
	}
	if rejected.Status != models.SSOAccessStatusRejected || rejected.Decision.Valid ||
		rejected.FirstName != "Reject" || rejected.LastName != "Me" || rejected.CreatedUserID.Valid {
		t.Fatalf("rejected request = %+v", rejected)
	}
	var stored struct {
		Status    string         `db:"status"`
		Decision  sql.NullString `db:"decision"`
		DecidedBy int            `db:"decided_by"`
	}
	if err := db.Get(&stored, `SELECT status, decision, decided_by FROM sso_access_requests WHERE id = $1`, rejectRequest.ID); err != nil {
		t.Fatal(err)
	}
	if stored.Status != models.SSOAccessStatusRejected || stored.Decision.Valid || stored.DecidedBy != actorID {
		t.Fatalf("rejected request = %+v", stored)
	}
	repeatReject, err := manager.RejectSSOAccessRequest(rejectRequest.ID, actorID)
	var envErr envelope.Error
	if !errors.As(err, &envErr) || envErr.ErrorType != envelope.ConflictError {
		t.Fatalf("repeat reject error = %v, want conflict", err)
	}
	if repeatReject.ID != 0 {
		t.Fatalf("repeat reject returned request %+v", repeatReject)
	}
}

func TestApproveSSOAccessRequestLeavesEmailConflictPending(t *testing.T) {
	db := testutil.NewDB(t, "sso_access_email_conflict")
	lo := logf.New(logf.Opts{})
	manager, err := New(testutil.NewI18n(t), Opts{DB: db, Lo: &lo, EncryptionKey: testEncryptionKey})
	if err != nil {
		t.Fatal(err)
	}
	actorID := insertForce2FAUser(t, db, models.UserTypeAgent, "admin@example.com", true, false, false, "Admin")
	request, _, err := manager.CreateSSOAccessRequest(
		"occupied@example.com", "Person", "", models.SSOAccessSourceAgent, 0, "", false,
	)
	if err != nil {
		t.Fatal(err)
	}
	existingID := insertForce2FAUser(t, db, models.UserTypeContact, "occupied@example.com", true, false, false)

	conflict, err := manager.ApproveSSOAccessRequestAgent(request.ID, actorID, "", "")
	var envErr envelope.Error
	if !errors.As(err, &envErr) || envErr.ErrorType != envelope.ConflictError {
		t.Fatalf("approval error = %v, want conflict", err)
	}
	if conflict.ID != 0 {
		t.Fatalf("email conflict returned request %+v", conflict)
	}
	var status string
	if err := db.Get(&status, `SELECT status FROM sso_access_requests WHERE id = $1`, request.ID); err != nil {
		t.Fatal(err)
	}
	if status != models.SSOAccessStatusPending {
		t.Fatalf("request status = %s, want pending", status)
	}
	var userCount int
	if err := db.Get(&userCount, `SELECT COUNT(*) FROM users WHERE email = 'occupied@example.com'`); err != nil {
		t.Fatal(err)
	}
	if userCount != 1 {
		t.Fatalf("email conflict left %d users, want the original %d", userCount, existingID)
	}
}

func TestNormalizeSSOAllowedDomain(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
		ok    bool
	}{
		{"Example.com", "example.com", true},
		{"@Example.com", "example.com", true},
		{"  sub.example.com  ", "sub.example.com", true},
		{"xn--bcher-kva.example", "xn--bcher-kva.example", true},
		{"a-b.example.co.uk", "a-b.example.co.uk", true},
		{"", "", false},
		{"@", "", false},
		{"@@example.com", "", false},
		{"user@example.com", "", false},
		{"example", "", false},
		{".example.com", "", false},
		{"example.com.", "", false},
		{"example..com", "", false},
		{"exa mple.com", "", false},
		{"https://example.com", "", false},
		{"example.com/path", "", false},
		{"example.com:443", "", false},
		{"a.com,b.com", "", false},
		{"*.example.com", "", false},
		{"-example.com", "", false},
		{"example-.com", "", false},
		{"exämple.com", "", false},
		{"İ.example.com", "", false},
		{strings.Repeat("a", 64) + ".com", "", false},
		{strings.Repeat("a.", 127) + "com", "", false},
	} {
		got, ok := NormalizeSSOAllowedDomain(tc.input)
		if got != tc.want || ok != tc.ok {
			t.Errorf("NormalizeSSOAllowedDomain(%q) = %q, %v; want %q, %v", tc.input, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSSOAllowedDomainsCRUDAndLookup(t *testing.T) {
	db := testutil.NewDB(t, "sso_allowed_domains_crud")
	lo := logf.New(logf.Opts{})
	manager, err := New(testutil.NewI18n(t), Opts{DB: db, Lo: &lo, EncryptionKey: testEncryptionKey})
	if err != nil {
		t.Fatal(err)
	}
	actorID := insertForce2FAUser(t, db, models.UserTypeAgent, "admin@example.com", true, false, false, "Admin")

	first, err := manager.CreateSSOAllowedDomain(" @Example.com ", true, null.Int{}, actorID)
	if err != nil {
		t.Fatal(err)
	}
	if first.Domain != "example.com" || !first.RequireEmailVerified || first.CreatedBy.Int != actorID || !first.CreatedBy.Valid {
		t.Fatalf("created domain = %+v", first)
	}
	if _, err := manager.CreateSSOAllowedDomain("sub.example.com", false, null.Int{}, actorID); err != nil {
		t.Fatal(err)
	}
	domains, err := manager.ListSSOAllowedDomains()
	if err != nil {
		t.Fatal(err)
	}
	if len(domains) != 2 || domains[0].Domain != "example.com" || !domains[0].RequireEmailVerified ||
		domains[1].Domain != "sub.example.com" || domains[1].RequireEmailVerified {
		t.Fatalf("allowed domains = %+v", domains)
	}

	_, existsErr := manager.CreateSSOAllowedDomain("EXAMPLE.COM", true, null.Int{}, actorID)
	var envErr envelope.Error
	if !errors.As(existsErr, &envErr) || envErr.ErrorType != envelope.ConflictError {
		t.Fatalf("duplicate domain error = %v, want conflict", existsErr)
	}
	_, invalidErr := manager.CreateSSOAllowedDomain("user@example.com", true, null.Int{}, actorID)
	if !errors.As(invalidErr, &envErr) || envErr.ErrorType != envelope.InputError {
		t.Fatalf("invalid domain error = %v, want input", invalidErr)
	}

	for _, tc := range []struct {
		domain           string
		want             bool
		wantRequireEmail bool
	}{
		{"example.com", true, true},
		{"EXAMPLE.COM", true, true},
		{"sub.example.com", true, false},
		{"notexample.com", false, false},
		{"other.example.com", false, false},
	} {
		entry, allowed, err := manager.LookupSSOAllowedDomain(tc.domain)
		if err != nil {
			t.Fatal(err)
		}
		if allowed != tc.want || (allowed && entry.RequireEmailVerified != tc.wantRequireEmail) {
			t.Errorf("LookupSSOAllowedDomain(%q) = %+v, %v; want allowed %v, require verified %v", tc.domain, entry, allowed, tc.want, tc.wantRequireEmail)
		}
	}

	updated, err := manager.UpdateSSOAllowedDomain(first.ID, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != first.ID || updated.Domain != "example.com" || updated.RequireEmailVerified {
		t.Fatalf("updated domain = %+v", updated)
	}
	entry, allowed, err := manager.LookupSSOAllowedDomain("EXAMPLE.COM")
	if err != nil || !allowed || entry.RequireEmailVerified {
		t.Fatalf("lookup after update = %+v, %v, %v", entry, allowed, err)
	}
	updated, err = manager.UpdateSSOAllowedDomain(first.ID, true, nil)
	if err != nil || !updated.RequireEmailVerified {
		t.Fatalf("updating flag back to true = %+v, %v", updated, err)
	}
	if _, err := manager.UpdateSSOAllowedDomain(999999, false, nil); !errors.As(err, &envErr) || envErr.ErrorType != envelope.NotFoundError {
		t.Fatalf("updating missing domain error = %v, want not found", err)
	}

	if err := manager.DeleteSSOAllowedDomain(first.ID); err != nil {
		t.Fatal(err)
	}
	if err := manager.DeleteSSOAllowedDomain(first.ID); !errors.As(err, &envErr) || envErr.ErrorType != envelope.NotFoundError {
		t.Fatalf("deleting missing domain error = %v, want not found", err)
	}
	domains, err = manager.ListSSOAllowedDomains()
	if err != nil {
		t.Fatal(err)
	}
	if len(domains) != 1 || domains[0].Domain != "sub.example.com" {
		t.Fatalf("allowed domains after delete = %+v", domains)
	}
}

func TestSSOAllowedDomainsRoleAssignment(t *testing.T) {
	db := testutil.NewDB(t, "sso_allowed_domains_role")
	lo := logf.New(logf.Opts{})
	manager, err := New(testutil.NewI18n(t), Opts{DB: db, Lo: &lo, EncryptionKey: testEncryptionKey})
	if err != nil {
		t.Fatal(err)
	}
	actorID := insertForce2FAUser(t, db, models.UserTypeAgent, "admin@example.com", true, false, false, "Admin")
	var roleID int
	if err := db.Get(&roleID, `INSERT INTO roles (name, permissions) VALUES ('Support L2', ARRAY['conversations:read']) RETURNING id`); err != nil {
		t.Fatal(err)
	}

	created, err := manager.CreateSSOAllowedDomain("role.example.com", true, null.NewInt(roleID, true), actorID)
	if err != nil {
		t.Fatal(err)
	}
	if !created.RoleID.Valid || created.RoleID.Int != roleID || !created.RoleName.Valid || created.RoleName.String != "Support L2" {
		t.Fatalf("created domain role = %+v", created)
	}
	domains, err := manager.ListSSOAllowedDomains()
	if err != nil {
		t.Fatal(err)
	}
	if len(domains) != 1 || !domains[0].RoleID.Valid || domains[0].RoleID.Int != roleID || domains[0].RoleName.String != "Support L2" {
		t.Fatalf("listed domains = %+v", domains)
	}
	entry, allowed, err := manager.LookupSSOAllowedDomain("role.example.com")
	if err != nil || !allowed || !entry.RoleID.Valid || entry.RoleID.Int != roleID || entry.RoleName.String != "Support L2" {
		t.Fatalf("lookup = %+v, %v, %v", entry, allowed, err)
	}

	updated, err := manager.UpdateSSOAllowedDomain(created.ID, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.RoleID.Valid || updated.RoleID.Int != roleID || updated.RoleName.String != "Support L2" || updated.RequireEmailVerified {
		t.Fatalf("update without role = %+v", updated)
	}
	cleared, err := manager.UpdateSSOAllowedDomain(created.ID, false, &null.Int{})
	if err != nil {
		t.Fatal(err)
	}
	if cleared.RoleID.Valid || cleared.RoleName.Valid {
		t.Fatalf("cleared role = %+v", cleared)
	}
	reassigned, err := manager.UpdateSSOAllowedDomain(created.ID, true, &null.Int{Int: roleID, Valid: true})
	if err != nil {
		t.Fatal(err)
	}
	if !reassigned.RoleID.Valid || reassigned.RoleID.Int != roleID || reassigned.RoleName.String != "Support L2" || !reassigned.RequireEmailVerified {
		t.Fatalf("reassigned role = %+v", reassigned)
	}

	var envErr envelope.Error
	_, missingRoleErr := manager.CreateSSOAllowedDomain("missing.example.com", true, null.NewInt(999999, true), actorID)
	if !errors.As(missingRoleErr, &envErr) || envErr.ErrorType != envelope.InputError {
		t.Fatalf("creating domain with missing role error = %v, want input", missingRoleErr)
	}
	_, invalidRoleErr := manager.UpdateSSOAllowedDomain(created.ID, true, &null.Int{Int: 999999, Valid: true})
	if !errors.As(invalidRoleErr, &envErr) || envErr.ErrorType != envelope.InputError {
		t.Fatalf("updating domain with missing role error = %v, want input", invalidRoleErr)
	}
}

func TestProvisionSSOAccountFromAllowlistAgent(t *testing.T) {
	db := testutil.NewDB(t, "sso_allowlist_provision_agent")
	lo := logf.New(logf.Opts{})
	manager, err := New(testutil.NewI18n(t), Opts{DB: db, Lo: &lo, EncryptionKey: testEncryptionKey})
	if err != nil {
		t.Fatal(err)
	}
	actorID := insertForce2FAUser(t, db, models.UserTypeAgent, "admin@example.com", true, false, false, "Admin")
	pending, _, err := manager.CreateSSOAccessRequest(
		"agent-auto@example.com", "Old", "Name", models.SSOAccessSourceAgent, 0, "Provider", false,
	)
	if err != nil {
		t.Fatal(err)
	}

	provisioned, err := manager.ProvisionSSOAccountFromAllowlist(
		"agent-auto@example.com", "New", "Name", models.SSOAccessSourceAgent, 0, "OtherProvider", true, null.Int{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if provisioned.ID != pending.ID || provisioned.Status != models.SSOAccessStatusApproved ||
		provisioned.Decision.String != models.SSOAccessDecisionAgent || provisioned.DecidedBy.Valid ||
		!provisioned.EmailVerified || !provisioned.DecidedAt.Valid || !provisioned.CreatedUserID.Valid ||
		provisioned.FirstName != "New" || provisioned.LastName != "Name" ||
		provisioned.Source != models.SSOAccessSourceAgent || provisioned.ProviderName != "Provider" {
		t.Fatalf("provisioned request = %+v", provisioned)
	}
	agent, err := manager.Get(provisioned.CreatedUserID.Int, "", []string{models.UserTypeAgent})
	if err != nil {
		t.Fatal(err)
	}
	if agent.Type != models.UserTypeAgent || agent.Email.String != "agent-auto@example.com" ||
		agent.FirstName != "New" || agent.LastName != "Name" || !agent.Enabled {
		t.Fatalf("provisioned agent = %+v", agent)
	}
	if len(agent.Roles) != 1 || agent.Roles[0] != "Agent" {
		t.Fatalf("provisioned agent roles = %v", agent.Roles)
	}
	var passwordSet bool
	if err := db.Get(&passwordSet, `SELECT "password_set" FROM users WHERE id = $1`, agent.ID); err != nil {
		t.Fatal(err)
	}
	if passwordSet {
		t.Fatal("provisioned agent should require a password reset")
	}

	rejected, _, err := manager.CreateSSOAccessRequest(
		"rejected-auto@example.com", "Old", "", models.SSOAccessSourceAgent, 0, "", true,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.RejectSSOAccessRequest(rejected.ID, actorID); err != nil {
		t.Fatal(err)
	}
	overwritten, err := manager.ProvisionSSOAccountFromAllowlist(
		"rejected-auto@example.com", "Rejected", "", models.SSOAccessSourceAgent, 0, "", false, null.Int{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if overwritten.Status != models.SSOAccessStatusApproved || overwritten.DecidedBy.Valid || overwritten.EmailVerified {
		t.Fatalf("rejected request was not overwritten by allowlist provisioning: %+v", overwritten)
	}

	approved, _, err := manager.CreateSSOAccessRequest(
		"deleted-auto@example.com", "Deleted", "", models.SSOAccessSourceAgent, 0, "", true,
	)
	if err != nil {
		t.Fatal(err)
	}
	approved, err = manager.ApproveSSOAccessRequestAgent(approved.ID, actorID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE users SET deleted_at = now() WHERE id = $1`, approved.CreatedUserID.Int); err != nil {
		t.Fatal(err)
	}
	reprovisioned, err := manager.ProvisionSSOAccountFromAllowlist(
		"deleted-auto@example.com", "Deleted", "", models.SSOAccessSourceAgent, 0, "", true, null.Int{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if reprovisioned.CreatedUserID.Int == approved.CreatedUserID.Int {
		t.Fatalf("deleted account was reused: %+v", reprovisioned)
	}
}

func TestProvisionSSOAccountFromAllowlistAssignedRole(t *testing.T) {
	db := testutil.NewDB(t, "sso_allowlist_provision_role")
	lo := logf.New(logf.Opts{})
	manager, err := New(testutil.NewI18n(t), Opts{DB: db, Lo: &lo, EncryptionKey: testEncryptionKey})
	if err != nil {
		t.Fatal(err)
	}
	var roleID int
	if err := db.Get(&roleID, `INSERT INTO roles (name, permissions) VALUES ('Support L2', ARRAY['conversations:read']) RETURNING id`); err != nil {
		t.Fatal(err)
	}

	custom, err := manager.ProvisionSSOAccountFromAllowlist(
		"custom-role@example.com", "Custom", "Role", models.SSOAccessSourceAgent, 0, "Provider", true, null.NewInt(roleID, true),
	)
	if err != nil {
		t.Fatal(err)
	}
	agent, err := manager.Get(custom.CreatedUserID.Int, "", []string{models.UserTypeAgent})
	if err != nil {
		t.Fatal(err)
	}
	if len(agent.Roles) != 1 || agent.Roles[0] != "Support L2" {
		t.Fatalf("custom role agent roles = %v", agent.Roles)
	}

	defaultRole, err := manager.ProvisionSSOAccountFromAllowlist(
		"default-role@example.com", "Default", "Role", models.SSOAccessSourceAgent, 0, "Provider", true, null.Int{},
	)
	if err != nil {
		t.Fatal(err)
	}
	agent, err = manager.Get(defaultRole.CreatedUserID.Int, "", []string{models.UserTypeAgent})
	if err != nil {
		t.Fatal(err)
	}
	if len(agent.Roles) != 1 || agent.Roles[0] != "Agent" {
		t.Fatalf("default role agent roles = %v", agent.Roles)
	}

	var deletedRoleID int
	if err := db.Get(&deletedRoleID, `INSERT INTO roles (name, permissions) VALUES ('Temporary Role', ARRAY['conversations:read']) RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM roles WHERE id = $1`, deletedRoleID); err != nil {
		t.Fatal(err)
	}
	fallback, err := manager.ProvisionSSOAccountFromAllowlist(
		"deleted-role@example.com", "Deleted", "Role", models.SSOAccessSourceAgent, 0, "Provider", true, null.NewInt(deletedRoleID, true),
	)
	if err != nil {
		t.Fatal(err)
	}
	agent, err = manager.Get(fallback.CreatedUserID.Int, "", []string{models.UserTypeAgent})
	if err != nil {
		t.Fatal(err)
	}
	if len(agent.Roles) != 1 || agent.Roles[0] != "Agent" {
		t.Fatalf("deleted role agent roles = %v", agent.Roles)
	}

	contactProvisioned, err := manager.ProvisionSSOAccountFromAllowlist(
		"portal-role@example.com", "Portal", "Role", models.SSOAccessSourcePortal, 0, "Provider", true, null.NewInt(roleID, true),
	)
	if err != nil {
		t.Fatal(err)
	}
	contact, err := manager.Get(contactProvisioned.CreatedUserID.Int, "", []string{models.UserTypeContact})
	if err != nil {
		t.Fatal(err)
	}
	if contact.Type != models.UserTypeContact {
		t.Fatalf("portal account type = %q, want contact", contact.Type)
	}
	var roleCount int
	if err := db.Get(&roleCount, `SELECT COUNT(*) FROM user_roles WHERE user_id = $1`, contact.ID); err != nil {
		t.Fatal(err)
	}
	if roleCount != 0 {
		t.Fatalf("portal contact has %d roles, want 0", roleCount)
	}
}

func TestProvisionSSOAccountFromAllowlistFallsBackFromAdminRole(t *testing.T) {
	db := testutil.NewDB(t, "sso_allowlist_provision_admin_role")
	lo := logf.New(logf.Opts{})
	manager, err := New(testutil.NewI18n(t), Opts{DB: db, Lo: &lo, EncryptionKey: testEncryptionKey})
	if err != nil {
		t.Fatal(err)
	}
	var adminRoleID int
	if err := db.Get(&adminRoleID, `SELECT id FROM roles WHERE name = 'Admin'`); err != nil {
		t.Fatal(err)
	}

	provisioned, err := manager.ProvisionSSOAccountFromAllowlist(
		"admin-role@example.com", "Admin", "Role", models.SSOAccessSourceAgent, 0, "Provider", true, null.NewInt(adminRoleID, true),
	)
	if err != nil {
		t.Fatal(err)
	}
	agent, err := manager.Get(provisioned.CreatedUserID.Int, "", []string{models.UserTypeAgent})
	if err != nil {
		t.Fatal(err)
	}
	if len(agent.Roles) != 1 || agent.Roles[0] != "Agent" {
		t.Fatalf("admin role fallback agent roles = %v", agent.Roles)
	}
}

func TestProvisionSSOAccountFromAllowlistContactAndConflict(t *testing.T) {
	db := testutil.NewDB(t, "sso_allowlist_provision_contact")
	lo := logf.New(logf.Opts{})
	manager, err := New(testutil.NewI18n(t), Opts{DB: db, Lo: &lo, EncryptionKey: testEncryptionKey})
	if err != nil {
		t.Fatal(err)
	}
	provisioned, err := manager.ProvisionSSOAccountFromAllowlist(
		"contact-auto@example.com", "Contact", "Person", models.SSOAccessSourcePortal, 0, "Provider", false, null.Int{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if provisioned.Status != models.SSOAccessStatusApproved || provisioned.EmailVerified ||
		provisioned.Decision.String != models.SSOAccessDecisionContact || provisioned.DecidedBy.Valid {
		t.Fatalf("provisioned contact request = %+v", provisioned)
	}
	contact, err := manager.Get(provisioned.CreatedUserID.Int, "", []string{models.UserTypeContact})
	if err != nil {
		t.Fatal(err)
	}
	if contact.Type != models.UserTypeContact || contact.Email.String != "contact-auto@example.com" || !contact.Enabled {
		t.Fatalf("provisioned contact = %+v", contact)
	}
	var externalUserID sql.NullString
	if err := db.Get(&externalUserID, `SELECT external_user_id FROM users WHERE id = $1`, contact.ID); err != nil {
		t.Fatal(err)
	}
	if externalUserID.Valid {
		t.Fatalf("provisioned contact external_user_id = %q, want NULL", externalUserID.String)
	}

	existingID := insertForce2FAUser(t, db, models.UserTypeContact, "taken@example.com", true, false, false)
	_, err = manager.ProvisionSSOAccountFromAllowlist(
		" TAKEN@Example.com ", "Taken", "", models.SSOAccessSourceAgent, 0, "", true, null.Int{},
	)
	var envErr envelope.Error
	if !errors.As(err, &envErr) || envErr.ErrorType != envelope.ConflictError {
		t.Fatalf("provisioning occupied email error = %v, want conflict", err)
	}
	var userCount, requestCount int
	if err := db.Get(&userCount, `SELECT COUNT(*) FROM users WHERE email = 'taken@example.com'`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&requestCount, `SELECT COUNT(*) FROM sso_access_requests WHERE email = 'taken@example.com'`); err != nil {
		t.Fatal(err)
	}
	if userCount != 1 || requestCount != 0 {
		t.Fatalf("occupied email left %d users and %d requests (existing id %d)", userCount, requestCount, existingID)
	}
}

func TestProvisionSSOAccountFromAllowlistNormalizesEmail(t *testing.T) {
	db := testutil.NewDB(t, "sso_allowlist_provision_normalize")
	lo := logf.New(logf.Opts{})
	manager, err := New(testutil.NewI18n(t), Opts{DB: db, Lo: &lo, EncryptionKey: testEncryptionKey})
	if err != nil {
		t.Fatal(err)
	}
	provisioned, err := manager.ProvisionSSOAccountFromAllowlist(
		"  Mixed@Example.com ", "Mixed", "", models.SSOAccessSourceAgent, 0, "", true, null.Int{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if provisioned.Email != "mixed@example.com" {
		t.Fatalf("provisioned request email = %q", provisioned.Email)
	}
	agent, err := manager.Get(provisioned.CreatedUserID.Int, "", []string{models.UserTypeAgent})
	if err != nil {
		t.Fatal(err)
	}
	if agent.Email.String != "mixed@example.com" {
		t.Fatalf("provisioned agent email = %q", agent.Email.String)
	}

	_, err = manager.ProvisionSSOAccountFromAllowlist(" ", "Empty", "", models.SSOAccessSourceAgent, 0, "", true, null.Int{})
	var envErr envelope.Error
	if !errors.As(err, &envErr) || envErr.ErrorType != envelope.InputError {
		t.Fatalf("empty email error = %v, want input", err)
	}
}

func TestProvisionSSOAccountFromAllowlistSerializesConcurrentSources(t *testing.T) {
	db := testutil.NewDB(t, "sso_allowlist_provision_concurrent")
	lo := logf.New(logf.Opts{})
	manager, err := New(testutil.NewI18n(t), Opts{DB: db, Lo: &lo, EncryptionKey: testEncryptionKey})
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		source  string
		request models.SSOAccessRequest
		err     error
	}
	const email = "race@example.com"
	start := make(chan struct{})
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for _, source := range []string{models.SSOAccessSourceAgent, models.SSOAccessSourcePortal} {
		wg.Add(1)
		go func(source string) {
			defer wg.Done()
			<-start
			request, err := manager.ProvisionSSOAccountFromAllowlist(email, "Race", "User", source, 0, "Provider", true, null.Int{})
			results <- result{source: source, request: request, err: err}
		}(source)
	}
	close(start)
	wg.Wait()
	close(results)

	var (
		winner     result
		succeeded  int
		conflicted int
	)
	for result := range results {
		if result.err == nil {
			winner = result
			succeeded++
			continue
		}
		var envErr envelope.Error
		if !errors.As(result.err, &envErr) || envErr.ErrorType != envelope.ConflictError {
			t.Fatalf("losing provisioning error = %v, want conflict", result.err)
		}
		conflicted++
	}
	if succeeded != 1 || conflicted != 1 {
		t.Fatalf("concurrent provisioning succeeded=%d conflicted=%d, want 1/1", succeeded, conflicted)
	}

	var users []struct {
		ID   int    `db:"id"`
		Type string `db:"type"`
	}
	if err := db.Select(&users, `SELECT id, type FROM users WHERE email = $1`, email); err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 {
		t.Fatalf("concurrent provisioning created %d users: %+v", len(users), users)
	}
	wantType := models.UserTypeAgent
	wantDecision := models.SSOAccessDecisionAgent
	if winner.source == models.SSOAccessSourcePortal {
		wantType = models.UserTypeContact
		wantDecision = models.SSOAccessDecisionContact
	}
	if users[0].Type != wantType || winner.request.CreatedUserID.Int != users[0].ID {
		t.Fatalf("winner = %+v, users = %+v", winner, users)
	}
	var stored struct {
		Status        string `db:"status"`
		Decision      string `db:"decision"`
		CreatedUserID int    `db:"created_user_id"`
	}
	if err := db.Get(&stored, `
		SELECT status, decision, created_user_id FROM sso_access_requests WHERE email = $1
	`, email); err != nil {
		t.Fatal(err)
	}
	if stored.Status != models.SSOAccessStatusApproved || stored.Decision != wantDecision ||
		stored.CreatedUserID != users[0].ID {
		t.Fatalf("stored request = %+v, want decision %s and user %d", stored, wantDecision, users[0].ID)
	}
}

func TestListApprovedSSOAccessRequestsOrdersByDecisionTime(t *testing.T) {
	db := testutil.NewDB(t, "sso_access_list_approved")
	lo := logf.New(logf.Opts{})
	manager, err := New(testutil.NewI18n(t), Opts{DB: db, Lo: &lo, EncryptionKey: testEncryptionKey})
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, row := range []struct {
		email     string
		status    string
		decidedAt *time.Time
	}{
		{"old@example.com", models.SSOAccessStatusApproved, ptrTime(base)},
		{"new@example.com", models.SSOAccessStatusApproved, ptrTime(base.Add(time.Hour))},
		{"auto@example.com", models.SSOAccessStatusApproved, nil},
		{"pending@example.com", models.SSOAccessStatusPending, ptrTime(base.Add(2 * time.Hour))},
	} {
		if _, err := db.Exec(`
			INSERT INTO sso_access_requests (email, source, status, decided_at)
			VALUES ($1, 'agent', $2, $3)
		`, row.email, row.status, row.decidedAt); err != nil {
			t.Fatal(err)
		}
	}

	requests, err := manager.ListApprovedSSOAccessRequests()
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 3 ||
		requests[0].Email != "new@example.com" ||
		requests[1].Email != "old@example.com" ||
		requests[2].Email != "auto@example.com" {
		t.Fatalf("approved requests = %+v", requests)
	}
}

func ptrTime(t time.Time) *time.Time {
	return &t
}
