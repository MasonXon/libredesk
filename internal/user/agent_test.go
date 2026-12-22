package user

import (
	"fmt"
	"io"
	"testing"

	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/zerodha/logf"
)

func TestGetAgentsCompactPagination(t *testing.T) {
	mgr, db := newTestManager(t)
	for i := 1; i <= 5; i++ {
		db.MustExec(`INSERT INTO users (type, email, first_name, last_name) VALUES ('agent', $1, $2, '')`,
			fmt.Sprintf("agent%d@example.com", i), fmt.Sprintf("Agent%d", i))
	}

	all, err := mgr.GetAgentsCompact("", "", false, 0, 0)
	if err != nil {
		t.Fatalf("GetAgentsCompact without paging: %v", err)
	}
	if len(all) != 5 {
		t.Fatalf("got %d agents, want all 5", len(all))
	}

	var seen []string
	for page := 1; ; page++ {
		batch, err := mgr.GetAgentsCompact("", "", false, page, 2)
		if err != nil {
			t.Fatalf("GetAgentsCompact page %d: %v", page, err)
		}
		for _, a := range batch {
			seen = append(seen, a.Email.String)
		}
		if len(batch) < 2 {
			break
		}
	}
	if len(seen) != 5 {
		t.Fatalf("paging collected %d agents, want 5: %v", len(seen), seen)
	}
	for i, email := range seen {
		if want := fmt.Sprintf("agent%d@example.com", i+1); email != want {
			t.Fatalf("paging order broken at %d: got %q, want %q", i, email, want)
		}
	}
}

func TestGetAgentsCompactSearch(t *testing.T) {
	mgr, db := newTestManager(t)
	db.MustExec(`INSERT INTO users (type, email, first_name, last_name) VALUES
		('agent', 'ada@example.com', 'Ada', 'Lovelace'),
		('agent', 'grace@example.com', 'Grace', 'Hopper'),
		('agent', 'alan@example.com', 'Alan', 'Turing')`)

	byLastName, err := mgr.GetAgentsCompact("hopper", "", false, 1, 30)
	if err != nil {
		t.Fatalf("GetAgentsCompact with query: %v", err)
	}
	if len(byLastName) != 1 || byLastName[0].Email.String != "grace@example.com" {
		t.Fatalf("query \"hopper\" = %+v, want grace", byLastName)
	}

	byEmail, err := mgr.GetAgentsCompact("alan@", "", false, 1, 30)
	if err != nil {
		t.Fatalf("GetAgentsCompact by email: %v", err)
	}
	if len(byEmail) != 1 || byEmail[0].Email.String != "alan@example.com" {
		t.Fatalf("query \"alan@\" = %+v, want alan", byEmail)
	}

	byFullName, err := mgr.GetAgentsCompact("ada lov", "", false, 1, 30)
	if err != nil {
		t.Fatalf("GetAgentsCompact by full name: %v", err)
	}
	if len(byFullName) != 1 || byFullName[0].Email.String != "ada@example.com" {
		t.Fatalf("query \"ada lov\" = %+v, want ada", byFullName)
	}
}

func TestGetAgentsCompactByIDs(t *testing.T) {
	mgr, db := newTestManager(t)
	db.MustExec(`INSERT INTO users (type, email, first_name, last_name) VALUES
		('agent', 'ada@example.com', 'Ada', 'Lovelace'),
		('agent', 'grace@example.com', 'Grace', 'Hopper'),
		('contact', 'customer@example.com', 'Customer', 'A')`)

	var adaID, contactID int
	if err := db.Get(&adaID, `SELECT id FROM users WHERE email = 'ada@example.com'`); err != nil {
		t.Fatalf("loading Ada ID: %v", err)
	}
	if err := db.Get(&contactID, `SELECT id FROM users WHERE email = 'customer@example.com'`); err != nil {
		t.Fatalf("loading contact ID: %v", err)
	}

	got, err := mgr.GetAgentsCompactByIDs([]int{adaID, contactID})
	if err != nil {
		t.Fatalf("GetAgentsCompactByIDs: %v", err)
	}
	if len(got) != 1 || got[0].Email.String != "ada@example.com" {
		t.Fatalf("GetAgentsCompactByIDs = %+v, want only ada", got)
	}
}

func TestGetAgentsCompactFilters(t *testing.T) {
	mgr, db := newTestManager(t)
	db.MustExec(`INSERT INTO users (type, email, first_name, last_name, enabled) VALUES
		('agent', 'active@example.com', 'Active', 'Agent', true),
		('agent', 'gone@example.com', 'Aaron', 'Agent', false),
		('ai_assistant', 'bot@example.com', 'Bot', '', true)`)

	enabledAgents, err := mgr.GetAgentsCompact("", "agent", true, 1, 30)
	if err != nil {
		t.Fatalf("GetAgentsCompact with filters: %v", err)
	}
	if len(enabledAgents) != 1 || enabledAgents[0].Email.String != "active@example.com" {
		t.Fatalf("enabled agent filter = %+v, want only active@example.com", enabledAgents)
	}

	unfiltered, err := mgr.GetAgentsCompact("", "", false, 1, 30)
	if err != nil {
		t.Fatalf("GetAgentsCompact without filters: %v", err)
	}
	if len(unfiltered) != 3 {
		t.Fatalf("got %d users without filters, want 3", len(unfiltered))
	}
	if unfiltered[2].Email.String != "gone@example.com" {
		t.Fatalf("order = %+v, want the disabled agent after the enabled ones", unfiltered)
	}
}

func TestGetAgentsCompactExcludesClassificationAssistants(t *testing.T) {
	mgr, db := newTestManager(t)
	var supportID, classificationID int
	if err := db.Get(&supportID, `INSERT INTO users (type, email, first_name, last_name) VALUES ('ai_assistant', 'support@example.com', 'Support', '') RETURNING id`); err != nil {
		t.Fatalf("inserting support assistant: %v", err)
	}
	if err := db.Get(&classificationID, `INSERT INTO users (type, email, first_name, last_name) VALUES ('ai_assistant', 'classifier@example.com', 'Classifier', '') RETURNING id`); err != nil {
		t.Fatalf("inserting classification assistant: %v", err)
	}
	db.MustExec(`INSERT INTO ai_assistants (user_id, type) VALUES ($1, 'support'), ($2, 'classification')`, supportID, classificationID)

	agents, err := mgr.GetAgentsCompact("", "", false, 1, 30)
	if err != nil {
		t.Fatalf("GetAgentsCompact: %v", err)
	}
	if len(agents) != 1 || agents[0].ID != supportID {
		t.Fatalf("GetAgentsCompact = %+v, want only the support assistant", agents)
	}

	byIDs, err := mgr.GetAgentsCompactByIDs([]int{supportID, classificationID})
	if err != nil {
		t.Fatalf("GetAgentsCompactByIDs: %v", err)
	}
	if len(byIDs) != 1 || byIDs[0].ID != supportID {
		t.Fatalf("GetAgentsCompactByIDs = %+v, want only the support assistant", byIDs)
	}
}

func TestGetAgentsCompactNullableNames(t *testing.T) {
	mgr, db := newTestManager(t)
	db.MustExec(`INSERT INTO users (type, email, first_name) VALUES
		('agent', 'solo@example.com', 'Solo'),
		('ai_assistant', NULL, 'Helper')`)

	for _, term := range []string{"", "solo", "solo@", "helper"} {
		t.Run(term, func(t *testing.T) {
			results, err := mgr.GetAgentsCompact(term, "" /** userType **/, false /** enabledOnly **/, 1, 30)
			if err != nil {
				t.Fatal(err)
			}
			want := 1
			if term == "" {
				want = 2
			}
			if len(results) != want {
				t.Fatalf("search %q returned %+v, want %d results", term, results, want)
			}
			for _, result := range results {
				if result.LastName != "" {
					t.Fatalf("last name = %q, want empty string", result.LastName)
				}
				resolved, err := mgr.GetAgentsCompactByIDs([]int{result.ID})
				if err != nil {
					t.Fatal(err)
				}
				if len(resolved) != 1 || resolved[0].ID != result.ID || resolved[0].LastName != "" {
					t.Fatalf("resolved agent = %+v, want %d with empty last name", resolved, result.ID)
				}
			}
		})
	}
}

func TestPasswordChangesAndResetToken(t *testing.T) {
	m, db := newTestManager(t)
	var id int
	if err := db.Get(&id, `INSERT INTO users (type, email, first_name, last_name) VALUES ('agent', 'session@example.com', 'Agent', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	check := func(password string) {
		t.Helper()
		user, err := m.VerifyPassword("session@example.com", []byte(password))
		if err != nil || user.ID != id {
			t.Fatalf("password rejected: user=%d err=%v", user.ID, err)
		}
	}
	if err := m.UpdateAgent(id, "Agent", "", "session@example.com", nil /** roles **/, true /** enabled **/, "" /** availabilityStatus **/, "Test-Password-123!"); err != nil {
		t.Fatal(err)
	}
	check("Test-Password-123!")
	if err := m.UpdateAgent(id, "Agent", "", "session@example.com", nil /** roles **/, true /** enabled **/, "" /** availabilityStatus **/, "" /** newPassword **/); err != nil {
		t.Fatal(err)
	}
	check("Test-Password-123!")
	token, err := m.SetResetPasswordToken(id)
	if err != nil {
		t.Fatal(err)
	}
	resetID, err := m.ResetPassword(token, "Test-Password-456!")
	if err != nil || resetID != id {
		t.Fatalf("reset id = %d, err = %v", resetID, err)
	}
	check("Test-Password-456!")
	if _, err := m.ResetPassword(token, "Test-Password-789!"); err == nil {
		t.Fatal("used reset token accepted")
	}
	check("Test-Password-456!")
}

func TestMarkAgentOffline(t *testing.T) {
	m, db := newTestManager(t)
	cases := []struct {
		userType    string
		status      string
		wantChanged bool
		wantStatus  string
	}{
		{"agent", "online", true, "offline"},
		{"agent", "away", true, "offline"},
		{"agent", "away_manual", false, "away_manual"},
		{"agent", "away_and_reassigning", false, "away_and_reassigning"},
		{"agent", "offline", false, "offline"},
		{"contact", "online", false, "online"},
	}
	for i, tc := range cases {
		t.Run(tc.userType+"/"+tc.status, func(t *testing.T) {
			var id int
			if err := db.Get(&id, `INSERT INTO users (type, email, first_name, last_name, availability_status) VALUES ($1, $2, 'User', '', $3) RETURNING id`,
				tc.userType, fmt.Sprintf("offline%d@example.com", i), tc.status); err != nil {
				t.Fatal(err)
			}
			if got := m.MarkAgentOffline(id); got != tc.wantChanged {
				t.Fatalf("MarkAgentOffline = %v, want %v", got, tc.wantChanged)
			}
			var status string
			if err := db.Get(&status, `SELECT availability_status FROM users WHERE id = $1`, id); err != nil {
				t.Fatal(err)
			}
			if status != tc.wantStatus {
				t.Fatalf("status = %q, want %q", status, tc.wantStatus)
			}
		})
	}
}

func TestCreateAgentInitialPassword(t *testing.T) {
	mgr, db := newTestManager(t)

	t.Run("strong password", func(t *testing.T) {
		const password = "Test-Password-123!"
		agent, err := mgr.CreateAgent("Ada", "Lovelace", "ada@example.com", []string{"Agent"}, password)
		if err != nil {
			t.Fatalf("CreateAgent: %v", err)
		}
		if _, err := mgr.VerifyPassword("ada@example.com", []byte(password)); err != nil {
			t.Fatalf("VerifyPassword: %v", err)
		}
		var passwordSet bool
		if err := db.Get(&passwordSet, `SELECT "password_set" FROM users WHERE id = $1`, agent.ID); err != nil {
			t.Fatal(err)
		}
		if !passwordSet {
			t.Fatal("password_set = false, want true")
		}
		var hash string
		if err := db.Get(&hash, `SELECT "password" FROM users WHERE id = $1`, agent.ID); err != nil {
			t.Fatal(err)
		}
		if hash == password {
			t.Fatal("stored password is plaintext")
		}
	})

	t.Run("weak password", func(t *testing.T) {
		_, err := mgr.CreateAgent("Weak", "Agent", "weak@example.com", []string{"Agent"}, "weak")
		envErr, ok := err.(envelope.Error)
		if !ok || envErr.ErrorType != envelope.InputError || envErr.Message != PasswordHint {
			t.Fatalf("CreateAgent error = %#v, want InputError with PasswordHint", err)
		}
		var count int
		if err := db.Get(&count, `SELECT COUNT(*) FROM users WHERE email = $1`, "weak@example.com"); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("created %d users for weak password", count)
		}
	})

	t.Run("empty password uses random password", func(t *testing.T) {
		agent, err := mgr.CreateAgent("Random", "Agent", "random@example.com", []string{"Agent"}, "")
		if err != nil {
			t.Fatalf("CreateAgent: %v", err)
		}
		var passwordSet bool
		if err := db.Get(&passwordSet, `SELECT "password_set" FROM users WHERE id = $1`, agent.ID); err != nil {
			t.Fatal(err)
		}
		if passwordSet {
			t.Fatal("password_set = true, want false")
		}
		if _, err := mgr.VerifyPassword("random@example.com", []byte("")); err == nil {
			t.Fatal("empty password authenticated against random hash")
		}
	})
}

func TestCreateAgentRejectsEmailUsedByContact(t *testing.T) {
	mgr, db := newTestManager(t)
	const email = "shared-agent@example.com"
	db.MustExec(`INSERT INTO users (type, email, first_name, last_name) VALUES ('contact', $1, 'Contact', '')`, email)

	_, err := mgr.CreateAgent("Agent", "", "  SHARED-AGENT@Example.COM  ", []string{"Agent"}, "Test-Password-456!")
	requireSameEmailError(t, mgr, err)

	var count int
	if err := db.Get(&count, `SELECT COUNT(*) FROM users WHERE type = 'agent' AND email = $1`, email); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("created %d agents with email used by a contact", count)
	}
}

func TestGetAllUsersRejectsInvalidOrderBy(t *testing.T) {
	mgr, _ := newTestManager(t)

	_, err := mgr.GetAllUsers(1, 30, []string{"agent"}, "ASC", "users.not_a_column", "", "")
	envErr, ok := err.(envelope.Error)
	if !ok || envErr.ErrorType != envelope.InputError || envErr.Message != mgr.i18n.T("globals.messages.badRequest") {
		t.Fatalf("error = %#v, want InputError badRequest", err)
	}
}

func TestGetAllUsersRejectsInvalidFullNameFilter(t *testing.T) {
	lo := logf.New(logf.Opts{Writer: io.Discard})
	mgr := &Manager{
		lo:   &lo,
		i18n: testutil.NewI18n(t),
		q: queries{
			GetUsersCompact:  "SELECT * FROM users WHERE 1=1",
			GetUsersPageBase: "SELECT * FROM users WHERE 1=1 %s %s",
		},
	}

	filters := `[{"model":"users","field":"full_name","operator":"equals","value":"Ada"}]`
	_, err := mgr.GetAllUsers(1, 30, []string{"agent"}, "ASC", "users.email", filters, "")
	envErr, ok := err.(envelope.Error)
	if !ok || envErr.ErrorType != envelope.InputError || envErr.Message != mgr.i18n.T("globals.messages.badRequest") {
		t.Fatalf("error = %#v, want InputError badRequest", err)
	}
}
