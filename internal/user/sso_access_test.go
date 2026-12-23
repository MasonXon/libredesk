package user

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/abhinavxd/libredesk/internal/user/models"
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
