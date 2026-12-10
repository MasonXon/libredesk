package migrations

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC1SeedsDefaultOutgoingTemplate(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc19")
	db.MustExec(`DELETE FROM templates`)

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC1(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var count int
	if err := db.Get(&count, `SELECT count(*) FROM templates WHERE is_default IS TRUE AND type = 'email_outgoing'`); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("default outgoing templates = %d, want 1", count)
	}

	var body string
	if err := db.Get(&body, `SELECT body FROM templates WHERE is_default IS TRUE`); err != nil {
		t.Fatal(err)
	}
	if body != defaultOutgoingEmailTemplateBody {
		t.Fatal("seeded template body does not match the migration constant")
	}
}

func TestV2_11_0_RC1KeepsExistingDefaultTemplate(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc19_existing")
	db.MustExec(`DELETE FROM templates`)
	db.MustExec(`
		INSERT INTO templates (type, body, is_default, name, subject, is_builtin)
		VALUES ('email_outgoing', '<p>{{ template "content" . }}</p>', TRUE, 'Custom layout', NULL, FALSE)
	`)

	if err := V2_11_0_RC1(db, nil, nil); err != nil {
		t.Fatal(err)
	}

	var name, body string
	if err := db.Get(&name, `SELECT name FROM templates WHERE is_default IS TRUE`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&body, `SELECT body FROM templates WHERE is_default IS TRUE`); err != nil {
		t.Fatal(err)
	}
	if name != "Custom layout" || body != `<p>{{ template "content" . }}</p>` {
		t.Fatalf("existing default template was replaced: %q %q", name, body)
	}

	var count int
	if err := db.Get(&count, `SELECT count(*) FROM templates`); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("templates = %d, want 1", count)
	}
}

func TestV2_11_0_RC1SchemaSeedMatchesMigration(t *testing.T) {
	schema, err := os.ReadFile("../../schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`(?s)VALUES\s*\(\s*'email_outgoing'::template_type,\s*'((?:''|[^'])*)'\s*,\s*true`)
	match := pattern.FindStringSubmatch(string(schema))
	if match == nil {
		t.Fatal("schema.sql has no default outgoing email template seed")
	}
	if body := strings.ReplaceAll(match[1], "''", "'"); body != defaultOutgoingEmailTemplateBody {
		t.Fatal("schema.sql outgoing template seed differs from the migration body")
	}
}

func TestV2_11_0_RC1UpgradesLegacyStockLayout(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc19_legacy")
	db.MustExec(`DELETE FROM templates`)
	db.MustExec(`
		INSERT INTO templates (type, body, is_default, name, subject, is_builtin)
		VALUES ('email_outgoing', $1, TRUE, 'My reply layout', NULL, FALSE)
	`, legacyDefaultOutgoingEmailTemplateBody)

	if err := V2_11_0_RC1(db, nil, nil); err != nil {
		t.Fatal(err)
	}

	var body, name string
	if err := db.Get(&body, `SELECT body FROM templates WHERE is_default IS TRUE`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&name, `SELECT name FROM templates WHERE is_default IS TRUE`); err != nil {
		t.Fatal(err)
	}
	if body != defaultOutgoingEmailTemplateBody {
		t.Fatal("legacy stock layout was not upgraded")
	}
	if name != "My reply layout" {
		t.Fatalf("template name changed to %q", name)
	}
}

func TestV2_11_0_RC1UpgradesStockNotificationGreeting(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc19_greeting")
	db.MustExec(`DELETE FROM templates`)

	db.MustExec(`
		INSERT INTO templates (type, body, is_default, name, subject, is_builtin)
		VALUES
			('email_notification', $1, FALSE, 'Conversation assigned', '', TRUE),
			('email_notification', $1, FALSE, 'My custom notice', '', FALSE)
	`, "<p>Hi {{ .Recipient.FirstName }},</p><p>Body</p>")

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC1(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var builtinBody, customBody string
	if err := db.Get(&builtinBody, `SELECT body FROM templates WHERE name = 'Conversation assigned'`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&customBody, `SELECT body FROM templates WHERE name = 'My custom notice'`); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(builtinBody, notificationGreeting) {
		t.Fatalf("built-in greeting was not upgraded: %q", builtinBody)
	}
	if customBody != "<p>Hi {{ .Recipient.FirstName }},</p><p>Body</p>" {
		t.Fatalf("custom notification body changed: %q", customBody)
	}
}
