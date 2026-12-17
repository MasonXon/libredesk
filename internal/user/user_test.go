package user

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/zerodha/logf"
	"golang.org/x/crypto/bcrypt"
)

func TestPasswordMismatchDoesNotLogApplicationError(t *testing.T) {
	var logs bytes.Buffer
	lo := logf.New(logf.Opts{Writer: &logs})
	manager := &Manager{lo: &lo}
	hash, err := bcrypt.GenerateFromPassword([]byte("correct"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.verifyPassword([]byte("wrong"), string(hash)); err == nil {
		t.Fatal("incorrect password accepted")
	}
	if logs.Len() != 0 {
		t.Fatalf("ordinary password mismatch logged: %s", logs.String())
	}
	if err := manager.verifyPassword([]byte("correct"), "invalid stored hash"); err == nil {
		t.Fatal("corrupt password hash accepted")
	}
	if !strings.Contains(logs.String(), "level=error") {
		t.Fatal("corrupt stored hash has no application error log")
	}
}

func TestSystemUserPasswordChangesMarkPasswordSet(t *testing.T) {
	db := testutil.NewDB(t, "user_system_password_set")
	password := "Aa1!" + "newpass99"
	if err := CreateSystemUser(context.Background(), password, db); err != nil {
		t.Fatal(err)
	}
	assertPasswordSet := func(want bool) {
		t.Helper()
		var got bool
		if err := db.Get(&got, `SELECT password_set FROM users WHERE email = $1`, models.SystemUserEmail); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("system user password_set = %v, want %v", got, want)
		}
	}
	assertPasswordSet(true)

	if _, err := db.Exec(`UPDATE users SET password_set = false WHERE email = $1`, models.SystemUserEmail); err != nil {
		t.Fatal(err)
	}
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := updateSystemUserPassword(db, hashedPassword); err != nil {
		t.Fatal(err)
	}
	assertPasswordSet(true)
}

func TestAgentListIncludesTeams(t *testing.T) {
	u, db := newTestManager(t)
	var agentID int
	if err := db.Get(&agentID, `INSERT INTO users (type, first_name, last_name, email) VALUES ('agent', 'Tess', '', 'tess@example.com') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var teamID int
	if err := db.Get(&teamID, `INSERT INTO teams (name, conversation_assignment_type) VALUES ('Support', 'Manual') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO team_members (team_id, user_id) VALUES ($1, $2)`, teamID, agentID); err != nil {
		t.Fatal(err)
	}

	agents, err := u.GetAgents()
	if err != nil {
		t.Fatal(err)
	}
	if len(agents) != 1 {
		t.Fatalf("GetAgents returned %d agents, want 1", len(agents))
	}
	if len(agents[0].Teams) != 1 || agents[0].Teams[0].Name != "Support" {
		t.Fatalf("agent teams = %+v, want Support", agents[0].Teams)
	}
}

func TestGetLoginUsersByEmail(t *testing.T) {
	u, db := newTestManager(t)
	const shared = "shared@example.com"
	var agentID, contactID int
	if err := db.Get(&agentID, `INSERT INTO users (type, email, first_name, totp_enabled)
		VALUES ('agent', $1, 'Agent', true) RETURNING id`, shared); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&contactID, `INSERT INTO users (type, email, first_name, totp_enabled)
		VALUES ('contact', $1, 'Contact', true) RETURNING id`, shared); err != nil {
		t.Fatal(err)
	}

	users, err := u.GetLoginUsersByEmail(shared)
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 || users[0].ID != agentID || users[0].Type != models.UserTypeAgent ||
		users[1].ID != contactID || users[1].Type != models.UserTypeContact {
		t.Fatalf("login users = %+v, want agent %d then contact %d", users, agentID, contactID)
	}
	if !users[0].Enabled || !users[0].TOTPEnabled || !users[1].TOTPEnabled {
		t.Fatalf("login users missing enabled/TOTP state: %+v", users)
	}

	const disabled = "disabled@example.com"
	if _, err := db.Exec(`INSERT INTO users (type, email, first_name, enabled, totp_enabled)
		VALUES ('contact', $1, 'Disabled', false, true)`, disabled); err != nil {
		t.Fatal(err)
	}
	if users, err := u.GetLoginUsersByEmail(disabled); err != nil || len(users) != 1 || users[0].Enabled {
		t.Fatalf("disabled login users = %+v, %v", users, err)
	}

	const deleted = "deleted@example.com"
	if _, err := db.Exec(`INSERT INTO users (type, email, first_name, deleted_at, totp_enabled)
		VALUES ('contact', $1, 'Deleted', now(), true)`, deleted); err != nil {
		t.Fatal(err)
	}
	if users, err := u.GetLoginUsersByEmail(deleted); err != nil || len(users) != 0 {
		t.Fatalf("deleted login users = %+v, %v", users, err)
	}

	const duplicateContact = "duplicate-contact@example.com"
	var firstContactID, externalContactID int
	if err := db.Get(&firstContactID, `INSERT INTO users (type, email, first_name)
		VALUES ('contact', $1, 'First') RETURNING id`, duplicateContact); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&externalContactID, `INSERT INTO users (type, email, first_name, external_user_id)
		VALUES ('contact', $1, 'External', 'ext-1') RETURNING id`, duplicateContact); err != nil {
		t.Fatal(err)
	}
	users, err = u.GetLoginUsersByEmail(duplicateContact)
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 || users[0].ID != externalContactID || users[1].ID != firstContactID {
		t.Fatalf("duplicate contact priority = %+v, want external %d then %d", users, externalContactID, firstContactID)
	}
}

func TestUserListCountMatchesFilteredPages(t *testing.T) {
	u, db := newTestManager(t)
	for n := 1; n <= 5; n++ {
		if _, err := db.Exec(`INSERT INTO users (type, first_name, last_name, email, created_at, deleted_at)
			VALUES ('contact', 'Contact', '', $1, '2026-01-01'::timestamptz + $2 * interval '1 minute',
			CASE WHEN $2 = 5 THEN NOW() END)`, fmt.Sprintf("contact%d@example.com", n), n); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO users (type, first_name, last_name, email, created_at) VALUES
		('contact', 'No email', NULL, NULL, '2025-12-31'),
		('contact', 'Excluded', '', 'System', '2025-12-31')`); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, order, orderBy, filters string
		page, total                   int
		want                          []string
	}{
		{"second page", "desc", "users.created_at", "[]", 2, 5, []string{"contact2@example.com", "contact1@example.com"}},
		{"ascending", "asc", "users.created_at", "[]", 1, 5, []string{"", "contact1@example.com"}},
		{"email sort", "desc", "users.email", "[]", 1, 5, []string{"contact4@example.com", "contact3@example.com"}},
		{"default direction", "", "users.created_at", "[]", 1, 5, []string{"", "contact1@example.com"}},
		{"full name second page", "desc", "users.created_at", `[{"model":"users","field":"full_name","operator":"contains","value":"Contact"}]`, 2, 4, []string{"contact2@example.com", "contact1@example.com"}},
		{"contact without email", "desc", "users.created_at", "[]", 3, 5, []string{""}},
		{"exact email", "desc", "users.created_at", `[{"model":"users","field":"email","operator":"equals","value":"contact3@example.com"}]`, 1, 1, []string{"contact3@example.com"}},
		{"date filter", "desc", "users.created_at", `[{"model":"users","field":"created_at","operator":"equals","value":"2026-01-01"}]`, 1, 4, []string{"contact4@example.com", "contact3@example.com"}},
		{"no matches", "desc", "users.created_at", `[{"model":"users","field":"email","operator":"equals","value":"missing@example.com"}]`, 1, 0, nil},
		{"empty page", "desc", "users.created_at", "[]", 4, 0, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := u.GetAllUsers(tt.page, 2 /** pageSize **/, []string{"contact"}, tt.order, tt.orderBy, tt.filters, "UTC")
			if err != nil {
				t.Fatal(err)
			}
			var emails []string
			for _, row := range rows {
				emails = append(emails, row.Email.String)
				if row.Total != tt.total {
					t.Fatalf("total = %d, want %d", row.Total, tt.total)
				}
			}
			if !slices.Equal(emails, tt.want) {
				t.Fatalf("emails = %v, want %v", emails, tt.want)
			}
		})
	}
	for _, order := range []string{"", "desc", "ASC; SELECT 1"} {
		t.Run("no sort/"+order, func(t *testing.T) {
			rows, err := u.GetAllUsers(1 /** page **/, 2 /** pageSize **/, []string{"contact"}, order, "" /** orderBy **/, "[]", "UTC")
			if err != nil || len(rows) != 2 {
				t.Fatalf("unsorted page: rows=%d, err=%v", len(rows), err)
			}
			for _, row := range rows {
				if row.Total != 5 || !slices.Contains([]string{"", "contact1@example.com", "contact2@example.com", "contact3@example.com", "contact4@example.com"}, row.Email.String) {
					t.Fatalf("unexpected unsorted result: %+v", row)
				}
			}
		})
	}
}

func TestMergeVisitorPreservesReplyCommittedWhileMergeWaits(t *testing.T) {
	u, db := newTestManager(t)
	var visitor, contact, inbox, conversation int
	db.MustExec(`INSERT INTO users (type, first_name, last_name) VALUES ('visitor', 'Visitor', ''), ('contact', 'Contact', '')`)
	if err := db.Get(&visitor, `SELECT id FROM users WHERE type = 'visitor'`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&contact, `SELECT id FROM users WHERE type = 'contact'`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&inbox, `INSERT INTO inboxes (name, channel) VALUES ('Chat', 'livechat') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&conversation, `INSERT INTO conversations (contact_id, inbox_id, status_id) VALUES ($1,$2,(SELECT id FROM conversation_statuses WHERE name='Open')) RETURNING id`, visitor, inbox); err != nil {
		t.Fatal(err)
	}
	writer, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Rollback()
	var writerPID, messageID int
	if err := writer.Get(&writerPID, `SELECT pg_backend_pid()`); err != nil {
		t.Fatal(err)
	}
	if err := writer.Get(&messageID, `INSERT INTO conversation_messages (conversation_id, sender_id, sender_type, type, status, content_type, content) VALUES ($1,$2,'contact','incoming','received','text','In flight') RETURNING id`, conversation, visitor); err != nil {
		t.Fatal(err)
	}
	merged := make(chan error, 1)
	go func() { merged <- u.MergeVisitorToContact(visitor, contact) }()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	waiting := false
	for !waiting {
		if err := db.Get(&waiting, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid)))`, writerPID); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case err := <-merged:
			t.Fatalf("merge did not wait for the in-flight reply: %v", err)
		case <-deadline.C:
			t.Fatal("merge never reached the visitor lock")
		case <-tick.C:
		}
	}
	if err := writer.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-merged:
		if err != nil {
			t.Fatal(err)
		}
	case <-deadline.C:
		t.Fatal("merge did not finish")
	}
	var sender, owner int
	if err := db.Get(&sender, `SELECT sender_id FROM conversation_messages WHERE id = $1`, messageID); err != nil {
		t.Fatalf("committed reply was lost: %v", err)
	}
	if err := db.Get(&owner, `SELECT contact_id FROM conversations WHERE id = $1`, conversation); err != nil {
		t.Fatal(err)
	}
	if sender != contact || owner != contact {
		t.Fatalf("reply sender %d, conversation owner %d, want %d", sender, owner, contact)
	}
}
