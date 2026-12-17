package user

import (
	"io"
	"sort"
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/jmoiron/sqlx"
	"github.com/zerodha/logf"
)

func TestForce2FAScopeCovers(t *testing.T) {
	for _, tc := range []struct {
		name    string
		scope   models.Force2FAScope
		typ     string
		isAdmin bool
		want    bool
	}{
		{name: "empty", scope: models.Force2FAScope{}, typ: models.UserTypeAgent},
		{name: "all agent", scope: models.Force2FAScope{All: true}, typ: models.UserTypeAgent, want: true},
		{name: "all contact", scope: models.Force2FAScope{All: true}, typ: models.UserTypeContact, want: true},
		{name: "all visitor", scope: models.Force2FAScope{All: true}, typ: models.UserTypeVisitor},
		{name: "all AI assistant", scope: models.Force2FAScope{All: true}, typ: models.UserTypeAIAssistant},
		{name: "agents agent", scope: models.Force2FAScope{Agents: true}, typ: models.UserTypeAgent, want: true},
		{name: "agents admin", scope: models.Force2FAScope{Agents: true}, typ: models.UserTypeAgent, isAdmin: true, want: true},
		{name: "agents contact", scope: models.Force2FAScope{Agents: true}, typ: models.UserTypeContact},
		{name: "admins admin", scope: models.Force2FAScope{Admins: true}, typ: models.UserTypeAgent, isAdmin: true, want: true},
		{name: "admins agent", scope: models.Force2FAScope{Admins: true}, typ: models.UserTypeAgent},
		{name: "admins contact", scope: models.Force2FAScope{Admins: true}, typ: models.UserTypeContact, isAdmin: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.scope.Covers(tc.typ, tc.isAdmin); got != tc.want {
				t.Fatalf("Covers(%q, %v) = %v, want %v", tc.typ, tc.isAdmin, got, tc.want)
			}
		})
	}
}

func TestForce2FAScopeAny(t *testing.T) {
	if (models.Force2FAScope{}).Any() {
		t.Fatal("empty scope reports any")
	}
	for _, scope := range []models.Force2FAScope{
		{All: true},
		{Agents: true},
		{Admins: true},
	} {
		if !scope.Any() {
			t.Fatalf("scope %+v does not report any", scope)
		}
	}
}

func TestGetForce2FARecipients(t *testing.T) {
	db := testutil.NewDB(t, "force_2fa_recipients")
	lo := logf.New(logf.Opts{Writer: io.Discard})
	manager, err := New(testutil.NewI18n(t), Opts{DB: db, Lo: &lo, EncryptionKey: testEncryptionKey})
	if err != nil {
		t.Fatal(err)
	}

	insertForce2FAUser(t, db, models.UserTypeAgent, "admin@example.com", true, false, false, "Admin", "Agent")
	insertForce2FAUser(t, db, models.UserTypeAgent, "agent@example.com", true, false, false, "Agent")
	insertForce2FAUser(t, db, models.UserTypeAgent, "multi@example.com", true, false, false, "Admin", "Agent")
	insertForce2FAUser(t, db, models.UserTypeAgent, "", true, false, false, "Agent")
	insertForce2FAUser(t, db, models.UserTypeAgent, "totp@example.com", true, true, false, "Agent")
	insertForce2FAUser(t, db, models.UserTypeAgent, "disabled@example.com", false, false, false, "Agent")
	insertForce2FAUser(t, db, models.UserTypeAgent, models.SystemUserEmail, true, false, false, "Agent")
	insertForce2FAUser(t, db, models.UserTypeVisitor, "visitor@example.com", true, false, false)
	insertForce2FAUser(t, db, models.UserTypeAIAssistant, "ai@example.com", true, false, false)
	insertForce2FAUser(t, db, models.UserTypeContact, "contact@example.com", true, false, false)
	insertForce2FAUser(t, db, models.UserTypeContact, "", true, false, false)
	insertForce2FAUser(t, db, models.UserTypeAgent, "deleted@example.com", true, false, true, "Agent")
	insertForce2FAUser(t, db, models.UserTypeContact, "deleted-contact@example.com", true, false, true)

	allAgents := []string{"admin@example.com", "agent@example.com", "multi@example.com"}
	allUsers := append(append([]string{}, allAgents...), "contact@example.com")

	for _, tc := range []struct {
		name          string
		old           models.Force2FAScope
		new           models.Force2FAScope
		portalEnabled bool
		want          []string
	}{
		{name: "off to admins", new: models.Force2FAScope{Admins: true}, portalEnabled: true, want: []string{"admin@example.com", "multi@example.com"}},
		{name: "off to agents", new: models.Force2FAScope{Agents: true}, portalEnabled: true, want: allAgents},
		{name: "off to all", new: models.Force2FAScope{All: true}, portalEnabled: true, want: allUsers},
		{name: "admins to agents", old: models.Force2FAScope{Admins: true}, new: models.Force2FAScope{Agents: true}, portalEnabled: true, want: []string{"agent@example.com"}},
		{name: "admins to all", old: models.Force2FAScope{Admins: true}, new: models.Force2FAScope{All: true}, portalEnabled: true, want: []string{"agent@example.com", "contact@example.com"}},
		{name: "agents to all", old: models.Force2FAScope{Agents: true}, new: models.Force2FAScope{All: true}, portalEnabled: true, want: []string{"contact@example.com"}},
		{name: "all to agents", old: models.Force2FAScope{All: true}, new: models.Force2FAScope{Agents: true}, portalEnabled: true},
		{name: "all to all", old: models.Force2FAScope{All: true}, new: models.Force2FAScope{All: true}, portalEnabled: true},
		{name: "admins and agents together", new: models.Force2FAScope{Admins: true, Agents: true}, portalEnabled: true, want: allAgents},
		{name: "portal disabled excludes contacts", new: models.Force2FAScope{All: true}, want: allAgents},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recipients, err := manager.GetForce2FARecipients(tc.old, tc.new, tc.portalEnabled)
			if err != nil {
				t.Fatal(err)
			}
			got := make([]string, 0, len(recipients))
			for _, recipient := range recipients {
				got = append(got, recipient.Email)
			}
			sort.Strings(got)
			want := append([]string{}, tc.want...)
			sort.Strings(want)
			if len(got) != len(want) {
				t.Fatalf("recipient emails = %v, want %v", got, want)
			}
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("recipient emails = %v, want %v", got, want)
				}
			}
		})
	}
}

func insertForce2FAUser(t *testing.T, db *sqlx.DB, userType, email string, enabled, totpEnabled, deleted bool, roles ...string) int {
	t.Helper()
	var id int
	if err := db.Get(&id, `
		INSERT INTO users (type, email, first_name, last_name, enabled, totp_enabled, deleted_at)
		VALUES ($1, NULLIF($2, ''), 'Test', '', $3, $4, CASE WHEN $5 THEN now() ELSE NULL END)
		RETURNING id`,
		userType, email, enabled, totpEnabled, deleted); err != nil {
		t.Fatal(err)
	}
	for _, role := range roles {
		if _, err := db.Exec(`
			INSERT INTO user_roles (user_id, role_id)
			SELECT $1, id FROM roles WHERE name = $2
			ON CONFLICT DO NOTHING`, id, role); err != nil {
			t.Fatal(err)
		}
	}
	return id
}
