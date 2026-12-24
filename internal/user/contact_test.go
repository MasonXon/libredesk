package user

import (
	"encoding/json/v2"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/jmoiron/sqlx"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/logf"
)

type userRow struct {
	FirstName              string
	LastName               string
	Email                  string
	ExtID                  string
	Type                   string
	PhoneNumber            string
	PhoneNumberCountryCode string
}

const testEncryptionKey = "0123456789abcdef0123456789abcdef"

func newTestManager(t *testing.T) (*Manager, *sqlx.DB) {
	t.Helper()
	db := testutil.NewDB(t, "user_contact")
	lo := logf.New(logf.Opts{})
	mgr, err := New(testutil.NewI18n(t), Opts{DB: db, Lo: &lo, EncryptionKey: testEncryptionKey})
	if err != nil {
		t.Fatalf("creating user manager: %v", err)
	}
	return mgr, db
}

func newContact(email, extID, firstName, lastName string) *models.User {
	return &models.User{
		Email:          null.NewString(email, email != ""),
		ExternalUserID: null.NewString(extID, extID != ""),
		FirstName:      firstName,
		LastName:       lastName,
	}
}

func withPhone(contact *models.User, phone, countryCode string) *models.User {
	contact.PhoneNumber = null.NewString(phone, phone != "")
	contact.PhoneNumberCountryCode = null.NewString(countryCode, countryCode != "")
	return contact
}

func requireSameEmailError(t *testing.T, u *Manager, err error) {
	t.Helper()
	envErr, ok := err.(envelope.Error)
	if !ok || envErr.ErrorType != envelope.InputError || envErr.Message != u.i18n.T("user.sameEmailAlreadyExists") {
		t.Fatalf("error = %#v, want InputError with sameEmailAlreadyExists", err)
	}
}

func resolve(t *testing.T, u *Manager, c *models.User, policy models.ContactPolicy) {
	t.Helper()
	if err := u.ResolveContact(c, policy); err != nil {
		t.Fatalf("ResolveContact: %v", err)
	}
	if c.ID <= 0 {
		t.Fatalf("ResolveContact returned no ID")
	}
}

func fetchRow(t *testing.T, db *sqlx.DB, id int) userRow {
	t.Helper()
	var r userRow
	err := db.QueryRow(`SELECT first_name, COALESCE(last_name, ''), COALESCE(email, ''), COALESCE(external_user_id, ''), type, COALESCE(phone_number, ''), COALESCE(phone_number_country_code, '') FROM users WHERE id = $1`,
		id).Scan(&r.FirstName, &r.LastName, &r.Email, &r.ExtID, &r.Type, &r.PhoneNumber, &r.PhoneNumberCountryCode)
	if err != nil {
		t.Fatalf("fetching user %d: %v", id, err)
	}
	return r
}

func countByEmail(t *testing.T, db *sqlx.DB, email string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE email = $1 AND deleted_at IS NULL`, email).Scan(&n); err != nil {
		t.Fatalf("counting users with email %s: %v", email, err)
	}
	return n
}

func insertAgent(t *testing.T, db *sqlx.DB, email, extID string) int {
	t.Helper()
	var id int
	err := db.QueryRow(`INSERT INTO users (type, email, first_name, "password", external_user_id) VALUES ('agent', $1, 'Agent', 'x', $2) RETURNING id`,
		email, null.NewString(extID, extID != "")).Scan(&id)
	if err != nil {
		t.Fatalf("inserting agent: %v", err)
	}
	return id
}

func insertVisitor(t *testing.T, db *sqlx.DB, email string) int {
	t.Helper()
	var id int
	err := db.QueryRow(`INSERT INTO users (type, email, first_name) VALUES ('visitor', $1, 'Visitor') RETURNING id`, email).Scan(&id)
	if err != nil {
		t.Fatalf("inserting visitor: %v", err)
	}
	return id
}

func TestResolveContactReuse(t *testing.T) {
	u, db := newTestManager(t)

	// Creates a contact when none exists.
	alice := newContact("alice@example.com", "", "Alice", "Original")
	resolve(t, u, alice, models.ContactReuse)
	if r := fetchRow(t, db, alice.ID); r.Type != "contact" || r.FirstName != "Alice" {
		t.Fatalf("unexpected created row: %+v", r)
	}

	// A later reuse with a different name resolves to the same contact untouched.
	again := newContact("alice@example.com", "", "Changed", "Name")
	resolve(t, u, again, models.ContactReuse)
	if again.ID != alice.ID {
		t.Fatalf("expected reuse of contact %d, got %d", alice.ID, again.ID)
	}
	if r := fetchRow(t, db, alice.ID); r.FirstName != "Alice" || r.LastName != "Original" {
		t.Fatalf("reuse policy modified the contact: %+v", r)
	}

	// Email matching is case-insensitive.
	upper := newContact("ALICE@Example.COM", "", "X", "Y")
	resolve(t, u, upper, models.ContactReuse)
	if upper.ID != alice.ID {
		t.Fatalf("expected case-insensitive match of contact %d, got %d", alice.ID, upper.ID)
	}

	// Creates a contact with external ID when none matches.
	bob := newContact("bob@example.com", "ext-bob", "Bob", "")
	resolve(t, u, bob, models.ContactReuse)
	if r := fetchRow(t, db, bob.ID); r.ExtID != "ext-bob" {
		t.Fatalf("expected ext_id ext-bob, got %+v", r)
	}

	// External ID match wins over the passed email, and the stored email is returned for use as recipient.
	byExt := newContact("different@example.com", "ext-bob", "B", "")
	resolve(t, u, byExt, models.ContactReuse)
	if byExt.ID != bob.ID {
		t.Fatalf("expected ext_id match of contact %d, got %d", bob.ID, byExt.ID)
	}
	if byExt.Email.String != "bob@example.com" {
		t.Fatalf("expected stored email bob@example.com back, got %q", byExt.Email.String)
	}
	if r := fetchRow(t, db, bob.ID); r.Email != "bob@example.com" {
		t.Fatalf("reuse policy modified stored email: %+v", r)
	}

	// An unknown ext_id with an existing contact's email falls back to the email match instead of inserting a duplicate.
	staleExt := newContact("alice@example.com", "ext-unknown", "A", "")
	resolve(t, u, staleExt, models.ContactReuse)
	if staleExt.ID != alice.ID {
		t.Fatalf("expected email fallback to contact %d, got %d", alice.ID, staleExt.ID)
	}
	if n := countByEmail(t, db, "alice@example.com"); n != 1 {
		t.Fatalf("unknown ext_id created a duplicate contact, got %d rows", n)
	}

	// Plain email reuse also matches a contact that has an ext_id.
	byEmail := newContact("bob@example.com", "", "B", "")
	resolve(t, u, byEmail, models.ContactReuse)
	if byEmail.ID != bob.ID {
		t.Fatalf("expected email match of contact %d, got %d", bob.ID, byEmail.ID)
	}

	// An agent carrying the same external ID must never be resolved as the contact.
	agentID := insertAgent(t, db, "agent@example.com", "ext-agent")
	carol := newContact("carol@example.com", "ext-agent", "Carol", "")
	resolve(t, u, carol, models.ContactReuse)
	if carol.ID == agentID {
		t.Fatalf("resolved an agent (%d) as a contact", agentID)
	}
	if r := fetchRow(t, db, carol.ID); r.Type != "contact" {
		t.Fatalf("expected new contact, got %+v", r)
	}

	// An agent's email is rejected instead of creating a contact.
	agentEmail := newContact("agent@example.com", "", "NotAgent", "")
	err := u.ResolveContact(agentEmail, models.ContactReuse)
	requireSameEmailError(t, u, err)
	if agentEmail.ID != 0 {
		t.Fatalf("rejected resolve returned contact ID %d", agentEmail.ID)
	}
	if n := countByEmail(t, db, "agent@example.com"); n != 1 {
		t.Fatalf("expected only the agent with email agent@example.com, got %d rows", n)
	}

	// Soft-deleted contacts are not matched; a fresh contact is created.
	dave := newContact("dave@example.com", "", "Dave", "")
	resolve(t, u, dave, models.ContactReuse)
	db.MustExec(`UPDATE users SET deleted_at = now() WHERE id = $1`, dave.ID)
	dave2 := newContact("dave@example.com", "", "Dave", "")
	resolve(t, u, dave2, models.ContactReuse)
	if dave2.ID == dave.ID {
		t.Fatalf("resolved a soft-deleted contact %d", dave.ID)
	}

	stale2 := newContact("bob@example.com", "ext-unknown-2", "B", "")
	resolve(t, u, stale2, models.ContactReuse)
	if stale2.ID != bob.ID {
		t.Fatalf("expected email fallback to contact %d, got %d", bob.ID, stale2.ID)
	}
	if r := fetchRow(t, db, bob.ID); r.ExtID != "ext-bob" {
		t.Fatalf("email fallback modified the contact's ext_id: %+v", r)
	}
	if r := fetchRow(t, db, alice.ID); r.ExtID != "" {
		t.Fatalf("earlier fallback wrote the unknown ext_id onto the contact: %+v", r)
	}

	shared := newContact("shared@example.com", "", "Plain", "")
	resolve(t, u, shared, models.ContactSync)
	sharedExt := newContact("shared2@example.com", "ext-shared", "Ext", "")
	resolve(t, u, sharedExt, models.ContactSync)
	moved := newContact("shared@example.com", "ext-shared", "Ext", "")
	resolve(t, u, moved, models.ContactSync)
	if moved.ID != sharedExt.ID || moved.ID == shared.ID {
		t.Fatalf("setup: expected the ext contact to take the shared email, got %d", moved.ID)
	}
	for range 3 {
		pick := newContact("shared@example.com", "", "P", "")
		resolve(t, u, pick, models.ContactReuse)
		if pick.ID != sharedExt.ID {
			t.Fatalf("email match on a shared email is not deterministic: expected %d, got %d", sharedExt.ID, pick.ID)
		}
	}

	gone := newContact("gone@example.com", "ext-gone", "Gone", "")
	resolve(t, u, gone, models.ContactReuse)
	db.MustExec(`UPDATE users SET deleted_at = now() WHERE id = $1`, gone.ID)
	afterGone := newContact("alice@example.com", "ext-gone", "A", "")
	resolve(t, u, afterGone, models.ContactReuse)
	if afterGone.ID != alice.ID {
		t.Fatalf("expected email fallback past the deleted ext_id owner to %d, got %d", alice.ID, afterGone.ID)
	}

	// A deleted contact's ext_id is reusable without a unique violation.
	reborn := newContact("reborn@example.com", "ext-gone", "Reborn", "")
	resolve(t, u, reborn, models.ContactReuse)
	if reborn.ID == gone.ID {
		t.Fatalf("resurrected the soft-deleted contact %d", gone.ID)
	}
	if r := fetchRow(t, db, reborn.ID); r.ExtID != "ext-gone" {
		t.Fatalf("expected the freed ext_id on the new contact, got %+v", r)
	}

	anon := newContact("", "ext-anon", "Anon", "")
	resolve(t, u, anon, models.ContactReuse)
	anon2 := newContact("", "ext-anon", "Anon", "")
	resolve(t, u, anon2, models.ContactReuse)
	if anon2.ID != anon.ID {
		t.Fatalf("email-less ext_id resolve duplicated the contact: %d vs %d", anon.ID, anon2.ID)
	}

	visitorID := insertVisitor(t, db, "visitor@example.com")
	viaEmail := newContact("visitor@example.com", "", "V", "")
	resolve(t, u, viaEmail, models.ContactReuse)
	if viaEmail.ID == visitorID {
		t.Fatalf("resolved a visitor (%d) as a contact", visitorID)
	}
	if r := fetchRow(t, db, viaEmail.ID); r.Type != "contact" {
		t.Fatalf("expected a contact row, got %+v", r)
	}
}

func TestResolveContactSync(t *testing.T) {
	u, db := newTestManager(t)

	// Creates a contact, normalizing the email to lowercase.
	eve := newContact("EVE@Example.com", "", "Eve", "One")
	resolve(t, u, eve, models.ContactSync)
	if r := fetchRow(t, db, eve.ID); r.Email != "eve@example.com" {
		t.Fatalf("expected normalized email, got %+v", r)
	}

	// Sync by email updates the name on the matched contact.
	renamed := newContact("eve@example.com", "", "Eva", "Two")
	resolve(t, u, renamed, models.ContactSync)
	if renamed.ID != eve.ID {
		t.Fatalf("expected match of contact %d, got %d", eve.ID, renamed.ID)
	}
	if r := fetchRow(t, db, eve.ID); r.FirstName != "Eva" || r.LastName != "Two" {
		t.Fatalf("expected updated name, got %+v", r)
	}

	// Blank names do not clobber stored ones.
	blank := newContact("eve@example.com", "", "", "")
	resolve(t, u, blank, models.ContactSync)
	if r := fetchRow(t, db, eve.ID); r.FirstName != "Eva" || r.LastName != "Two" {
		t.Fatalf("blank names clobbered stored ones: %+v", r)
	}

	// Sync with an ext_id enriches the matched no-ext contact.
	enrich := newContact("eve@example.com", "ext-eve", "Eva", "")
	resolve(t, u, enrich, models.ContactSync)
	if enrich.ID != eve.ID {
		t.Fatalf("expected enrichment of contact %d, got %d", eve.ID, enrich.ID)
	}
	if r := fetchRow(t, db, eve.ID); r.ExtID != "ext-eve" {
		t.Fatalf("expected enriched ext_id, got %+v", r)
	}

	// Sync by ext_id updates email and name.
	updated := newContact("eve2@example.com", "ext-eve", "Evelyn", "Three")
	resolve(t, u, updated, models.ContactSync)
	if updated.ID != eve.ID {
		t.Fatalf("expected ext_id match of contact %d, got %d", eve.ID, updated.ID)
	}
	if r := fetchRow(t, db, eve.ID); r.Email != "eve2@example.com" || r.FirstName != "Evelyn" {
		t.Fatalf("expected updated email/name, got %+v", r)
	}

	// An empty email on an ext_id sync keeps the stored email.
	noEmail := newContact("", "ext-eve", "Evelyn", "")
	resolve(t, u, noEmail, models.ContactSync)
	if r := fetchRow(t, db, eve.ID); r.Email != "eve2@example.com" {
		t.Fatalf("empty email clobbered stored one: %+v", r)
	}

	// Sync without ext_id on an email owned by an ext_id contact reuses it without updating the name.
	plain := newContact("eve2@example.com", "", "Someone", "Else")
	resolve(t, u, plain, models.ContactSync)
	if plain.ID != eve.ID {
		t.Fatalf("expected reuse of ext_id contact %d, got %d", eve.ID, plain.ID)
	}
	if r := fetchRow(t, db, eve.ID); r.FirstName != "Evelyn" {
		t.Fatalf("no-ext sync modified an ext_id contact: %+v", r)
	}

	// The same email with a different ext_id creates a second contact - one email can map to multiple external IDs.
	other := newContact("eve2@example.com", "ext-other", "Other", "")
	resolve(t, u, other, models.ContactSync)
	if other.ID == eve.ID {
		t.Fatalf("expected a second contact for a different ext_id, got the same one")
	}
	if n := countByEmail(t, db, "eve2@example.com"); n != 2 {
		t.Fatalf("expected 2 contacts with the shared email, got %d", n)
	}

	// An ext_id already owned by another contact wins over an email-matched contact.
	frank := newContact("frank@example.com", "", "Frank", "")
	resolve(t, u, frank, models.ContactSync)
	taken := newContact("frank@example.com", "ext-eve", "Franklin", "")
	resolve(t, u, taken, models.ContactSync)
	if taken.ID != eve.ID {
		t.Fatalf("expected ext_id owner %d to win, got %d", eve.ID, taken.ID)
	}
	if r := fetchRow(t, db, frank.ID); r.ExtID != "" || r.FirstName != "Frank" {
		t.Fatalf("email-matched contact was modified: %+v", r)
	}

	// An agent's email is rejected instead of creating a contact.
	agentID := insertAgent(t, db, "agent2@example.com", "")
	notAgent := newContact("agent2@example.com", "", "NotAgent", "")
	err := u.ResolveContact(notAgent, models.ContactSync)
	requireSameEmailError(t, u, err)
	if notAgent.ID != 0 {
		t.Fatalf("rejected sync returned contact ID %d", notAgent.ID)
	}
	if n := countByEmail(t, db, "agent2@example.com"); n != 1 {
		t.Fatalf("expected only the agent with email agent2@example.com, got %d rows", n)
	}
	if r := fetchRow(t, db, agentID); r.FirstName != "Agent" {
		t.Fatalf("sync modified an agent row: %+v", r)
	}

	dead := newContact("dead@example.com", "", "Dead", "")
	resolve(t, u, dead, models.ContactSync)
	db.MustExec(`UPDATE users SET deleted_at = now() WHERE id = $1`, dead.ID)
	fresh := newContact("dead@example.com", "", "Fresh", "")
	resolve(t, u, fresh, models.ContactSync)
	if fresh.ID == dead.ID {
		t.Fatalf("sync resurrected the soft-deleted contact %d", dead.ID)
	}

	deadExt := newContact("deadext@example.com", "ext-dead", "Dead", "")
	resolve(t, u, deadExt, models.ContactSync)
	db.MustExec(`UPDATE users SET deleted_at = now() WHERE id = $1`, deadExt.ID)
	freshExt := newContact("deadext2@example.com", "ext-dead", "Fresh", "")
	resolve(t, u, freshExt, models.ContactSync)
	if freshExt.ID == deadExt.ID {
		t.Fatalf("sync resurrected the soft-deleted contact %d", deadExt.ID)
	}
	if r := fetchRow(t, db, freshExt.ID); r.ExtID != "ext-dead" || r.Email != "deadext2@example.com" {
		t.Fatalf("expected the freed ext_id on a fresh contact, got %+v", r)
	}

	visitorID := insertVisitor(t, db, "visitor2@example.com")
	viaEmail := newContact("visitor2@example.com", "ext-visitor", "V", "")
	resolve(t, u, viaEmail, models.ContactSync)
	if viaEmail.ID == visitorID {
		t.Fatalf("resolved a visitor (%d) as a contact", visitorID)
	}
	if r := fetchRow(t, db, visitorID); r.ExtID != "" {
		t.Fatalf("sync enriched a visitor row: %+v", r)
	}
}

func TestResolveContactReuseStoresPhoneOnCreate(t *testing.T) {
	u, db := newTestManager(t)
	contact := withPhone(newContact("reuse-phone-create@example.com", "", "Phone", "Create"), "9876543210", "IN")

	resolve(t, u, contact, models.ContactReuse)

	r := fetchRow(t, db, contact.ID)
	if r.PhoneNumber != "9876543210" || r.PhoneNumberCountryCode != "IN" {
		t.Fatalf("phone = (%q, %q), want (9876543210, IN)", r.PhoneNumber, r.PhoneNumberCountryCode)
	}
}

func TestResolveContactReuseDoesNotUpdateExistingPhone(t *testing.T) {
	u, db := newTestManager(t)

	t.Run("existing phone is preserved", func(t *testing.T) {
		existing := withPhone(newContact("reuse-phone-existing@example.com", "", "Existing", ""), "4155552671", "US")
		resolve(t, u, existing, models.ContactReuse)

		incoming := withPhone(newContact("reuse-phone-existing@example.com", "", "Incoming", ""), "9876543210", "IN")
		resolve(t, u, incoming, models.ContactReuse)

		if incoming.ID != existing.ID {
			t.Fatalf("expected reuse of contact %d, got %d", existing.ID, incoming.ID)
		}
		r := fetchRow(t, db, existing.ID)
		if r.PhoneNumber != "4155552671" || r.PhoneNumberCountryCode != "US" {
			t.Fatalf("reuse modified phone to (%q, %q)", r.PhoneNumber, r.PhoneNumberCountryCode)
		}
	})

	t.Run("empty phone stays empty", func(t *testing.T) {
		existing := newContact("reuse-phone-empty@example.com", "", "Existing", "")
		resolve(t, u, existing, models.ContactReuse)

		incoming := withPhone(newContact("reuse-phone-empty@example.com", "", "Incoming", ""), "9876543210", "IN")
		resolve(t, u, incoming, models.ContactReuse)

		if incoming.ID != existing.ID {
			t.Fatalf("expected reuse of contact %d, got %d", existing.ID, incoming.ID)
		}
		r := fetchRow(t, db, existing.ID)
		if r.PhoneNumber != "" || r.PhoneNumberCountryCode != "" {
			t.Fatalf("reuse filled phone with (%q, %q)", r.PhoneNumber, r.PhoneNumberCountryCode)
		}
	})
}

func TestResolveContactSyncStoresPhoneOnCreate(t *testing.T) {
	u, db := newTestManager(t)
	tests := []struct {
		name        string
		email       string
		extID       string
		phone       string
		countryCode string
	}{
		{
			name:        "without external ID",
			email:       "sync-phone-no-ext@example.com",
			phone:       "9876543210",
			countryCode: "IN",
		},
		{
			name:        "with external ID",
			email:       "sync-phone-ext@example.com",
			extID:       "ext-sync-phone",
			phone:       "4155552671",
			countryCode: "US",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			contact := withPhone(newContact(tc.email, tc.extID, "Phone", "Create"), tc.phone, tc.countryCode)
			resolve(t, u, contact, models.ContactSync)

			r := fetchRow(t, db, contact.ID)
			if r.PhoneNumber != tc.phone || r.PhoneNumberCountryCode != tc.countryCode {
				t.Fatalf("phone = (%q, %q), want (%q, %q)", r.PhoneNumber, r.PhoneNumberCountryCode, tc.phone, tc.countryCode)
			}
		})
	}
}

func TestResolveContactSyncOnlyFillsMissingPhone(t *testing.T) {
	u, db := newTestManager(t)

	t.Run("existing phone is not overwritten", func(t *testing.T) {
		existing := withPhone(newContact("sync-phone-keep@example.com", "ext-sync-keep", "Existing", ""), "4155552671", "US")
		resolve(t, u, existing, models.ContactSync)

		incoming := withPhone(newContact("sync-phone-keep-new@example.com", "ext-sync-keep", "Incoming", ""), "9876543210", "IN")
		resolve(t, u, incoming, models.ContactSync)
		if err := u.SetContactPhoneIfMissing(incoming.ID, incoming.PhoneNumber.String, incoming.PhoneNumberCountryCode.String); err != nil {
			t.Fatalf("SetContactPhoneIfMissing: %v", err)
		}

		r := fetchRow(t, db, existing.ID)
		if r.PhoneNumber != "4155552671" || r.PhoneNumberCountryCode != "US" {
			t.Fatalf("sync overwrote phone with (%q, %q)", r.PhoneNumber, r.PhoneNumberCountryCode)
		}
	})

	t.Run("external ID conflict fills empty phone", func(t *testing.T) {
		existing := withPhone(newContact("sync-phone-ext-fill@example.com", "ext-sync-fill", "Existing", ""), "", "")
		resolve(t, u, existing, models.ContactSync)

		incoming := withPhone(newContact("sync-phone-ext-fill-new@example.com", "ext-sync-fill", "Incoming", ""), "9876543210", "IN")
		resolve(t, u, incoming, models.ContactSync)

		r := fetchRow(t, db, existing.ID)
		if r.PhoneNumber != "9876543210" || r.PhoneNumberCountryCode != "IN" {
			t.Fatalf("phone = (%q, %q), want (9876543210, IN)", r.PhoneNumber, r.PhoneNumberCountryCode)
		}
	})

	t.Run("existing phone without country code stays unchanged", func(t *testing.T) {
		existing := withPhone(newContact("sync-phone-half-number@example.com", "ext-sync-half-number", "Existing", ""), "4155552671", "")
		resolve(t, u, existing, models.ContactSync)

		incoming := withPhone(newContact("sync-phone-half-number-new@example.com", "ext-sync-half-number", "Incoming", ""), "9876543210", "IN")
		resolve(t, u, incoming, models.ContactSync)

		r := fetchRow(t, db, existing.ID)
		if r.PhoneNumber != "4155552671" || r.PhoneNumberCountryCode != "" {
			t.Fatalf("phone = (%q, %q), want (4155552671, empty)", r.PhoneNumber, r.PhoneNumberCountryCode)
		}
	})

	t.Run("existing country code without phone is replaced as a pair", func(t *testing.T) {
		existing := withPhone(newContact("sync-phone-half-country@example.com", "ext-sync-half-country", "Existing", ""), "", "US")
		resolve(t, u, existing, models.ContactSync)

		incoming := withPhone(newContact("sync-phone-half-country-new@example.com", "ext-sync-half-country", "Incoming", ""), "9876543210", "IN")
		resolve(t, u, incoming, models.ContactSync)

		r := fetchRow(t, db, existing.ID)
		if r.PhoneNumber != "9876543210" || r.PhoneNumberCountryCode != "IN" {
			t.Fatalf("phone = (%q, %q), want (9876543210, IN)", r.PhoneNumber, r.PhoneNumberCountryCode)
		}
	})

	t.Run("external ID enrichment fills empty phone", func(t *testing.T) {
		existing := newContact("sync-phone-enrich@example.com", "", "Existing", "")
		resolve(t, u, existing, models.ContactReuse)

		incoming := withPhone(newContact("sync-phone-enrich@example.com", "ext-sync-enrich", "Incoming", ""), "9876543210", "IN")
		resolve(t, u, incoming, models.ContactSync)
		if r := fetchRow(t, db, existing.ID); r.PhoneNumber != "" {
			t.Fatalf("early-return path unexpectedly stored phone %q", r.PhoneNumber)
		}
		if err := u.SetContactPhoneIfMissing(incoming.ID, incoming.PhoneNumber.String, incoming.PhoneNumberCountryCode.String); err != nil {
			t.Fatalf("SetContactPhoneIfMissing: %v", err)
		}

		r := fetchRow(t, db, existing.ID)
		if r.PhoneNumber != "9876543210" || r.PhoneNumberCountryCode != "IN" {
			t.Fatalf("phone = (%q, %q), want (9876543210, IN)", r.PhoneNumber, r.PhoneNumberCountryCode)
		}
	})

	t.Run("same email resolves to external ID contact", func(t *testing.T) {
		existing := newContact("sync-phone-email@example.com", "ext-sync-email", "Existing", "")
		resolve(t, u, existing, models.ContactSync)

		incoming := withPhone(newContact("sync-phone-email@example.com", "", "Incoming", ""), "9876543210", "IN")
		resolve(t, u, incoming, models.ContactSync)
		if incoming.ID != existing.ID {
			t.Fatalf("expected reuse of contact %d, got %d", existing.ID, incoming.ID)
		}
		if r := fetchRow(t, db, existing.ID); r.PhoneNumber != "" {
			t.Fatalf("early-return path unexpectedly stored phone %q", r.PhoneNumber)
		}
		if err := u.SetContactPhoneIfMissing(incoming.ID, incoming.PhoneNumber.String, incoming.PhoneNumberCountryCode.String); err != nil {
			t.Fatalf("SetContactPhoneIfMissing: %v", err)
		}

		r := fetchRow(t, db, existing.ID)
		if r.PhoneNumber != "9876543210" || r.PhoneNumberCountryCode != "IN" {
			t.Fatalf("phone = (%q, %q), want (9876543210, IN)", r.PhoneNumber, r.PhoneNumberCountryCode)
		}
	})
}

func TestResolveContactConcurrent(t *testing.T) {
	u, db := newTestManager(t)

	race := func(policy models.ContactPolicy, email, extID string) {
		t.Helper()
		var (
			wg  sync.WaitGroup
			mu  sync.Mutex
			ids = map[int]struct{}{}
		)
		for range 10 {
			wg.Go(func() {
				c := newContact(email, extID, "Race", "")
				if err := u.ResolveContact(c, policy); err != nil {
					t.Errorf("ResolveContact: %v", err)
					return
				}
				mu.Lock()
				ids[c.ID] = struct{}{}
				mu.Unlock()
			})
		}
		wg.Wait()
		if len(ids) != 1 {
			t.Fatalf("concurrent resolves produced %d distinct contacts: %v", len(ids), ids)
		}
		if n := countByEmail(t, db, email); n != 1 {
			t.Fatalf("expected 1 contact with email %s, got %d", email, n)
		}
	}

	race(models.ContactReuse, "race-reuse@example.com", "")
	race(models.ContactReuse, "race-reuse-ext@example.com", "ext-race-reuse")
	race(models.ContactSync, "race-sync@example.com", "")
	race(models.ContactSync, "race-sync-ext@example.com", "ext-race-sync")
}

func TestUpdateContactPreservesConcurrentAvatarChanges(t *testing.T) {
	u, _ := newTestManager(t)
	contact := newContact("alice@example.com", "", "Alice", "Original")
	resolve(t, u, contact, models.ContactReuse)
	if err := u.UpdateAvatar(contact.ID, "/uploads/first"); err != nil {
		t.Fatal(err)
	}
	edit, err := u.GetContactOrVisitor(contact.ID, "" /** email **/)
	if err != nil {
		t.Fatal(err)
	}
	edit.LastName = "Updated"

	for _, tc := range []struct {
		name         string
		current      string
		removeAvatar bool
		want         null.String
	}{
		{"keep replacement", "/uploads/second", false, null.StringFrom("/uploads/second")},
		{"explicit removal", "/uploads/first", true, null.String{}},
		{"keep removed", "", false, null.String{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := u.UpdateAvatar(contact.ID, tc.current); err != nil {
				t.Fatal(err)
			}
			if err := u.UpdateContact(contact.ID, edit, tc.removeAvatar); err != nil {
				t.Fatal(err)
			}
			got, err := u.GetContactOrVisitor(contact.ID, "" /** email **/)
			if err != nil {
				t.Fatal(err)
			}
			if got.LastName != edit.LastName || got.AvatarURL != tc.want {
				t.Fatalf("last name = %q, avatar = %v, want %q and %v", got.LastName, got.AvatarURL, edit.LastName, tc.want)
			}
		})
	}
}

func TestContactListSearch(t *testing.T) {
	u, db := newTestManager(t)
	if _, err := db.Exec(`
		INSERT INTO users (type, email, first_name, last_name, phone_number, deleted_at) VALUES
		('contact', 'person-one@example.test', 'Jane', 'Doe', NULL, NULL),
		('contact', 'person-two@example.test', 'Jane', 'Doe', NULL, NULL),
		('contact', 'null-last@example.test', 'Quintessa', NULL, NULL, NULL),
		('contact', 'emailneedle681@example.test', 'Different', 'Alias', NULL, NULL),
		('contact', 'phone-only@example.test', 'Different', 'Phone', '+449876543210', NULL),
		('contact', NULL, 'Noemail', 'Customer', '+12025550181', NULL),
		('contact', NULL, 'Single', NULL, NULL, NULL),
		('visitor', NULL, 'Noemail', 'Customer', '+12025550181', NULL),
		('agent', NULL, 'Noemail', 'Customer', '+12025550181', NULL),
		('ai_assistant', NULL, 'Noemail', 'Customer', NULL, NULL),
		('contact', NULL, 'Noemail', 'Customer', '+12025550181', now()),
		('contact', 'System', 'Noemail', 'Customer', '+12025550181', NULL),
		('contact', 'percent@example.test', 'Rate%value', '', NULL, NULL),
		('contact', 'underscore@example.test', 'Under_score', '', NULL, NULL),
		('contact', 'slash@example.test', 'Back\slash', '', NULL, NULL),
		('visitor', 'visitor@example.test', 'Visitorfixture', '', NULL, NULL),
		('agent', 'agent@example.test', 'Jane', 'Doe', NULL, NULL),
		('contact', 'deleted@example.test', 'Jane', 'Doe', NULL, now())
	`); err != nil {
		t.Fatal(err)
	}

	filtersFor := func(term string) string {
		t.Helper()
		filter := dbutil.FilterNode{Logic: "OR"}
		for _, field := range []string{"email", "phone_number", "full_name"} {
			filter.Rules = append(filter.Rules, dbutil.FilterNode{Model: "users", Field: field, Operator: "ilike", Value: term})
		}
		data, err := json.Marshal(filter)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	for _, tc := range []struct {
		term string
		want []string
	}{
		{"jAnE", []string{"person-one@example.test", "person-two@example.test"}},
		{"Doe", []string{"person-one@example.test", "person-two@example.test"}},
		{"Jane Doe", []string{"person-one@example.test", "person-two@example.test"}},
		{"ane Do", []string{"person-one@example.test", "person-two@example.test"}},
		{"Quintessa", []string{"null-last@example.test"}},
		{"emailneedle681", []string{"emailneedle681@example.test"}},
		{"9876543210", []string{"phone-only@example.test"}},
		{"Noemail Customer", []string{""}},
		{"Single", []string{""}},
		{"2025550181", []string{""}},
		{"Visitorfixture", []string{"visitor@example.test"}},
		{"Rate%value", []string{"percent@example.test"}},
		{"Under_score", []string{"underscore@example.test"}},
		{`Back\slash`, []string{"slash@example.test"}},
		{"no-matching-contact", nil},
	} {
		t.Run(tc.term, func(t *testing.T) {
			page, pageSize := 1, 15
			results, err := u.GetContacts(page, pageSize, "asc", "users.email", filtersFor(tc.term), "UTC")
			if err != nil {
				t.Fatal(err)
			}
			var emails []string
			for _, contact := range results {
				emails = append(emails, contact.Email.String)
				if contact.Total != len(tc.want) {
					t.Fatalf("total = %d, want %d", contact.Total, len(tc.want))
				}
			}
			if !slices.Equal(emails, tc.want) {
				t.Fatalf("emails = %v, want %v", emails, tc.want)
			}
		})
	}

	pageSize := 1
	for index, email := range []string{"person-one@example.test", "person-two@example.test"} {
		results, err := u.GetContacts(index+1, pageSize, "asc", "users.email", filtersFor("Jane Doe"), "UTC")
		if err != nil {
			t.Fatal(err)
		}
		if len(results) != 1 || results[0].Email.String != email || results[0].Total != 2 {
			t.Fatalf("page %d = %+v, want %s with total 2", index+1, results, email)
		}
	}

	page, assistantPageSize := 1, 15
	assistants, err := u.GetAllUsers(page, assistantPageSize, []string{models.UserTypeAIAssistant}, "asc", "users.email", filtersFor("Noemail Customer"), "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if len(assistants) != 1 || assistants[0].Email.Valid {
		t.Fatalf("assistants without email = %+v, want one assistant", assistants)
	}
	for _, name := range []string{"Quintessa", "Single"} {
		var id int
		if err := db.Get(&id, `SELECT id FROM users WHERE first_name = $1`, name); err != nil {
			t.Fatal(err)
		}
		contact, err := u.GetContactOrVisitor(id, "" /** email **/)
		if err != nil {
			t.Fatal(err)
		}
		if contact.ID != id || contact.LastName != "" {
			t.Fatalf("contact = %+v, want %d with empty last name", contact, id)
		}
	}
}

func TestContactCompanyRoundTrip(t *testing.T) {
	mgr, _ := newTestManager(t)

	c := newContact("company@example.com", "", "Contact", "")
	c.Company = null.NewString("OpenCSG", true)
	if err := mgr.CreateContact(c); err != nil {
		t.Fatalf("creating contact: %v", err)
	}

	got, err := mgr.GetContactOrVisitor(c.ID, "")
	if err != nil {
		t.Fatalf("fetching contact: %v", err)
	}
	if !got.Company.Valid || got.Company.String != "OpenCSG" {
		t.Fatalf("company = %+v, want OpenCSG", got.Company)
	}

	c.Company = null.NewString("", false)
	if err := mgr.UpdateContact(c.ID, *c, false); err != nil {
		t.Fatalf("updating contact: %v", err)
	}

	got, err = mgr.GetContactOrVisitor(c.ID, "")
	if err != nil {
		t.Fatalf("fetching contact: %v", err)
	}
	if got.Company.Valid {
		t.Fatalf("company = %+v, want cleared", got.Company)
	}
}

func TestContactPasswordResetToken(t *testing.T) {
	mgr, db := newTestManager(t)
	var id int
	if err := db.Get(&id, `INSERT INTO users (type, email, first_name, last_name) VALUES ('contact', 'reset-contact@example.com', 'Contact', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	token, err := mgr.SetResetPasswordToken(id)
	if err != nil {
		t.Fatal(err)
	}
	resetID, err := mgr.ResetPassword(token, "Test-Password-456!")
	if err != nil || resetID != id {
		t.Fatalf("reset id = %d, err = %v", resetID, err)
	}
	user, err := mgr.VerifyPassword("reset-contact@example.com", []byte("Test-Password-456!"))
	if err != nil || user.ID != id {
		t.Fatalf("VerifyPassword: user=%d, err=%v", user.ID, err)
	}
}

func TestCreateContactInitialPassword(t *testing.T) {
	mgr, db := newTestManager(t)

	t.Run("strong password", func(t *testing.T) {
		const password = "Test-Password-123!"
		c := newContact("contact@example.com", "", "Contact", "One")
		c.NewPassword = password
		if err := mgr.CreateContact(c); err != nil {
			t.Fatalf("CreateContact: %v", err)
		}
		if c.NewPassword != "" {
			t.Fatal("plaintext password retained on contact")
		}
		if _, err := mgr.VerifyPassword("contact@example.com", []byte(password)); err != nil {
			t.Fatalf("VerifyPassword: %v", err)
		}
		var passwordSet bool
		if err := db.Get(&passwordSet, `SELECT "password_set" FROM users WHERE id = $1`, c.ID); err != nil {
			t.Fatal(err)
		}
		if !passwordSet {
			t.Fatal("password_set = false, want true")
		}
		var hash string
		if err := db.Get(&hash, `SELECT "password" FROM users WHERE id = $1`, c.ID); err != nil {
			t.Fatal(err)
		}
		if hash == password {
			t.Fatal("stored password is plaintext")
		}
	})

	t.Run("weak password", func(t *testing.T) {
		c := newContact("weak-contact@example.com", "", "Weak", "Contact")
		c.NewPassword = "weak"
		err := mgr.CreateContact(c)
		envErr, ok := err.(envelope.Error)
		if !ok || envErr.ErrorType != envelope.InputError || envErr.Message != PasswordHint {
			t.Fatalf("CreateContact error = %#v, want InputError with PasswordHint", err)
		}
		var count int
		if err := db.Get(&count, `SELECT COUNT(*) FROM users WHERE email = $1`, "weak-contact@example.com"); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("created %d contacts for weak password", count)
		}
	})

	t.Run("empty password uses random password", func(t *testing.T) {
		c := newContact("random-contact@example.com", "", "Random", "Contact")
		if err := mgr.CreateContact(c); err != nil {
			t.Fatalf("CreateContact: %v", err)
		}
		var passwordSet bool
		if err := db.Get(&passwordSet, `SELECT "password_set" FROM users WHERE id = $1`, c.ID); err != nil {
			t.Fatal(err)
		}
		if passwordSet {
			t.Fatal("password_set = true, want false")
		}
		if _, err := mgr.VerifyPassword("random-contact@example.com", []byte("")); err == nil {
			t.Fatal("empty password authenticated against random hash")
		}
	})
}

func TestCreateContactRejectsEmailUsedByAgent(t *testing.T) {
	mgr, db := newTestManager(t)
	const email = "shared-create-contact@example.com"
	insertAgent(t, db, email, "")

	c := newContact("  SHARED-CREATE-CONTACT@Example.COM  ", "", "Contact", "")
	err := mgr.CreateContact(c)
	requireSameEmailError(t, mgr, err)
	if c.ID != 0 {
		t.Fatalf("rejected CreateContact returned ID %d", c.ID)
	}

	var count int
	if err := db.Get(&count, `SELECT COUNT(*) FROM users WHERE type = 'contact' AND email = $1`, email); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("created %d contacts with email used by an agent", count)
	}
}

func TestResolveContactReuseRejectsEmailUsedByAgent(t *testing.T) {
	mgr, db := newTestManager(t)
	const email = "shared-reuse-contact@example.com"
	insertAgent(t, db, email, "")

	c := newContact("  SHARED-REUSE-CONTACT@Example.COM  ", "", "Contact", "")
	err := mgr.ResolveContact(c, models.ContactReuse)
	requireSameEmailError(t, mgr, err)
	if c.ID != 0 {
		t.Fatalf("rejected reuse returned ID %d", c.ID)
	}

	var count int
	if err := db.Get(&count, `SELECT COUNT(*) FROM users WHERE type = 'contact' AND email = $1`, email); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("created %d contacts with email used by an agent", count)
	}
}

func TestResolveContactSyncRejectsEmailUsedByAgent(t *testing.T) {
	mgr, db := newTestManager(t)

	for _, tc := range []struct {
		name  string
		email string
		extID string
	}{
		{name: "without external ID", email: "shared-sync-contact@example.com"},
		{name: "with external ID", email: "shared-sync-ext-contact@example.com", extID: "ext-shared-sync"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			insertAgent(t, db, tc.email, "")
			c := newContact("  "+strings.ToUpper(tc.email)+"  ", tc.extID, "Contact", "")
			err := mgr.ResolveContact(c, models.ContactSync)
			requireSameEmailError(t, mgr, err)
			if c.ID != 0 {
				t.Fatalf("rejected sync returned ID %d", c.ID)
			}

			var count int
			if err := db.Get(&count, `SELECT COUNT(*) FROM users WHERE type = 'contact' AND email = $1`, tc.email); err != nil {
				t.Fatal(err)
			}
			if count != 0 {
				t.Fatalf("created %d contacts with email used by an agent", count)
			}
		})
	}
}

func TestResolveContactSyncReusesExistingContactWithAgentEmail(t *testing.T) {
	mgr, db := newTestManager(t)
	const email = "legacy-shared-contact@example.com"
	insertAgent(t, db, email, "")

	var contactID int
	if err := db.Get(&contactID, `INSERT INTO users (type, email, first_name, last_name)
		VALUES ('contact', $1, 'Legacy', 'Contact') RETURNING id`, email); err != nil {
		t.Fatal(err)
	}

	c := newContact("  LEGACY-SHARED-CONTACT@Example.COM  ", "", "Updated", "Name")
	if err := mgr.ResolveContact(c, models.ContactSync); err != nil {
		t.Fatalf("ResolveContact: %v", err)
	}
	if c.ID != contactID {
		t.Fatalf("resolved contact %d, want existing %d", c.ID, contactID)
	}
	if r := fetchRow(t, db, c.ID); r.FirstName != "Updated" || r.LastName != "Name" {
		t.Fatalf("existing contact was not updated: %+v", r)
	}
	if n := countByEmail(t, db, email); n != 2 {
		t.Fatalf("users with email = %d, want 2 (agent and contact)", n)
	}
}

func TestResolveInboundContactSkipsEmailUsedByAgent(t *testing.T) {
	mgr, db := newTestManager(t)
	const email = "agent-sender@example.com"
	insertAgent(t, db, email, "")

	c := newContact("  AGENT-SENDER@Example.COM  ", "", "Agent", "Sender")
	c.Type = models.UserTypeContact
	skipped, err := mgr.ResolveInboundContact(c)
	if err != nil {
		t.Fatalf("ResolveInboundContact: %v", err)
	}
	if !skipped {
		t.Fatal("ResolveInboundContact did not skip agent email")
	}
	if c.ID != 0 {
		t.Fatalf("skipped inbound resolved to user %d", c.ID)
	}
	var contacts int
	if err := db.Get(&contacts, `SELECT COUNT(*) FROM users WHERE type = 'contact' AND email = $1`, email); err != nil {
		t.Fatal(err)
	}
	if contacts != 0 {
		t.Fatalf("created %d contacts with email used by an agent", contacts)
	}
}

func TestResolveInboundContactPrefersExistingContactWithAgentEmail(t *testing.T) {
	mgr, db := newTestManager(t)
	const email = "shared-sender@example.com"
	insertAgent(t, db, email, "")

	var contactID int
	if err := db.Get(&contactID, `INSERT INTO users (type, email, first_name, last_name)
		VALUES ('contact', $1, 'Existing', 'Contact') RETURNING id`, email); err != nil {
		t.Fatal(err)
	}

	c := newContact(email, "", "Updated", "Name")
	c.Type = models.UserTypeContact
	skipped, err := mgr.ResolveInboundContact(c)
	if err != nil {
		t.Fatalf("ResolveInboundContact: %v", err)
	}
	if skipped {
		t.Fatal("ResolveInboundContact skipped existing legacy contact")
	}
	if c.ID != contactID {
		t.Fatalf("resolved sender %d, want contact %d", c.ID, contactID)
	}
	if c.Type != models.UserTypeContact {
		t.Fatalf("resolved sender type %q, want %q", c.Type, models.UserTypeContact)
	}
	if r := fetchRow(t, db, c.ID); r.FirstName != "Updated" || r.LastName != "Name" {
		t.Fatalf("existing contact was not updated: %+v", r)
	}
	if n := countByEmail(t, db, email); n != 2 {
		t.Fatalf("users with email = %d, want 2 (agent and contact)", n)
	}
}

func TestCrossTypeEmailUpdatesRejected(t *testing.T) {
	mgr, db := newTestManager(t)
	agentID := insertAgent(t, db, "agent@example.com", "")
	var contactID int
	if err := db.Get(&contactID, `INSERT INTO users (type, email, first_name) VALUES ('contact', 'contact@example.com', 'Customer') RETURNING id`); err != nil {
		t.Fatal(err)
	}

	emailOf := func(id int) string {
		t.Helper()
		var email string
		if err := db.Get(&email, `SELECT COALESCE(email, '') FROM users WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
		return email
	}
	requireSameEmailError(t, mgr, mgr.UpdateAgent(agentID, "Agent", "", "contact@example.com", nil, true, "", ""))
	if got := emailOf(agentID); got != "agent@example.com" {
		t.Fatalf("UpdateAgent changed email to %q", got)
	}
	requireSameEmailError(t, mgr, mgr.SetAgentEmail(agentID, "contact@example.com"))
	if got := emailOf(agentID); got != "agent@example.com" {
		t.Fatalf("SetAgentEmail changed email to %q", got)
	}
	requireSameEmailError(t, mgr, mgr.UpdateContactBasicInfo(contactID, "Customer", "", "agent@example.com", "", ""))
	if got := emailOf(contactID); got != "contact@example.com" {
		t.Fatalf("UpdateContactBasicInfo changed email to %q", got)
	}
	requireSameEmailError(t, mgr, mgr.UpdateContact(contactID, models.User{
		FirstName: "Customer",
		Email:     null.NewString("agent@example.com", true),
	}, false))
	if got := emailOf(contactID); got != "contact@example.com" {
		t.Fatalf("UpdateContact changed email to %q", got)
	}
	requireSameEmailError(t, mgr, mgr.SetContactEmail(contactID, "agent@example.com"))
	if got := emailOf(contactID); got != "contact@example.com" {
		t.Fatalf("SetContactEmail changed email to %q", got)
	}

	if err := mgr.UpdateAgent(agentID, "Agent", "", "agent@example.com", nil, true, "", ""); err != nil {
		t.Fatalf("UpdateAgent with own email: %v", err)
	}
	if err := mgr.SetAgentEmail(agentID, "agent@example.com"); err != nil {
		t.Fatalf("SetAgentEmail with own email: %v", err)
	}
	if err := mgr.UpdateContactBasicInfo(contactID, "Customer", "", "contact@example.com", "", ""); err != nil {
		t.Fatalf("UpdateContactBasicInfo with own email: %v", err)
	}
	if err := mgr.UpdateContact(contactID, models.User{
		FirstName: "Customer",
		Email:     null.NewString("contact@example.com", true),
	}, false); err != nil {
		t.Fatalf("UpdateContact with own email: %v", err)
	}
	if err := mgr.SetContactEmail(contactID, "contact@example.com"); err != nil {
		t.Fatalf("SetContactEmail with own email: %v", err)
	}
}
