package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/jmoiron/sqlx"
)

func seedLinkedIssueConversation(t *testing.T, db *sqlx.DB, attrs string) string {
	t.Helper()
	var userID int
	if err := db.Get(&userID, `INSERT INTO users (type, email, first_name, last_name)
		VALUES ('contact', 'contact-' || gen_random_uuid() || '@example.com', 'Contact', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var inboxID int
	if err := db.Get(&inboxID, `INSERT INTO inboxes (name, channel) VALUES ('Test', 'email') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var conversationUUID string
	if err := db.Get(&conversationUUID, `INSERT INTO conversations (contact_id, inbox_id, status_id, custom_attributes)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses LIMIT 1), $3::jsonb) RETURNING uuid`, userID, inboxID, attrs); err != nil {
		t.Fatal(err)
	}
	return conversationUUID
}

func linkedIssueValue(t *testing.T, db *sqlx.DB, conversationUUID, key string) string {
	t.Helper()
	var value string
	if err := db.Get(&value, `SELECT COALESCE(custom_attributes->>$2, '') FROM conversations WHERE uuid = $1`, conversationUUID, key); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestV2_11_0_RC21NoDefinitionIsNoop(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc21_no_definition")
	const legacyURL = "https://gitlab.example.com/team/project/-/issues/1"
	conversationUUID := seedLinkedIssueConversation(t, db, `{"gitlab_issue":"`+legacyURL+`"}`)

	if err := V2_11_0_RC21(db, nil, nil); err != nil {
		t.Fatal(err)
	}

	if got := linkedIssueValue(t, db, conversationUUID, "linked_issue"); got != "" {
		t.Fatalf("linked issue = %q, want no backfill without a definition", got)
	}
	if got := linkedIssueValue(t, db, conversationUUID, "gitlab_issue"); got != legacyURL {
		t.Fatalf("legacy issue = %q, want %s", got, legacyURL)
	}
}

func TestV2_11_0_RC21IgnoresInternalTargetKey(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc21_internal_target")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'github_issue', 'text')`)
	const issueURL = "https://github.com/acme/project/issues/1"
	conversationUUID := seedLinkedIssueConversation(t, db, `{"github_issue_numbers":{"acme/project":1}}`)
	db.MustExec(`INSERT INTO integration_github_issues
		(repo, issue_number, conversation_uuid, issue_url)
		VALUES ('acme/project', 1, $1, $2)`, conversationUUID, issueURL)

	if err := V2_11_0_RC21(db, nil, nil); err != nil {
		t.Fatal(err)
	}

	if got := linkedIssueValue(t, db, conversationUUID, "github_issue"); got != "" {
		t.Fatalf("internal github_issue was written as a mirror: %q", got)
	}
}

func TestV2_11_0_RC21PrefersNewestMappingAndIsIdempotent(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc21_mapping")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'custom_link', 'text')`)
	const (
		legacyURL = "https://legacy.example.com/issues/1"
		olderURL  = "https://gitlab.example.com/team/project/-/issues/2"
		newestURL = "https://github.com/acme/project/issues/3"
	)
	conversationUUID := seedLinkedIssueConversation(t, db, `{"gitlab_issue":"`+legacyURL+`"}`)
	db.MustExec(`INSERT INTO integration_gitlab_issues
		(conversation_uuid, project, issue_iid, issue_url, updated_at)
		VALUES ($1, 'team/project', 2, $2, '2025-01-01T00:00:00Z')`, conversationUUID, olderURL)
	db.MustExec(`INSERT INTO integration_github_issues
		(repo, issue_number, conversation_uuid, issue_url, updated_at)
		VALUES ('acme/project', 3, $1, $2, '2025-01-02T00:00:00Z')`, conversationUUID, newestURL)

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC21(db, nil, nil); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		if got := linkedIssueValue(t, db, conversationUUID, "custom_link"); got != newestURL {
			t.Fatalf("run %d linked issue = %q, want %s", run, got, newestURL)
		}
	}
}

func TestV2_11_0_RC21FallsBackToLegacyAttributes(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc21_legacy")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	const (
		scalarURL          = "https://github.com/acme/project/issues/4"
		mapFirstURL        = "https://gitlab.example.com/a/project/-/issues/5"
		ruleURL            = "https://github.com/acme/rules/issues/8"
		stringMapURL       = "https://gitlab.example.com/string/project/-/issues/10"
		githubStringMapURL = "https://github.com/string/project/issues/11"
		ruleStringMapURL   = "https://github.com/string/rules/issues/12"
	)
	scalarUUID := seedLinkedIssueConversation(t, db,
		`{"gitlab_issues":{"team/project":"https://gitlab.example.com/team/project/-/issues/9"},"github_issue":"`+scalarURL+`"}`)
	mapUUID := seedLinkedIssueConversation(t, db,
		`{"gitlab_issues":{"z/project":"https://gitlab.example.com/z/project/-/issues/6","a/project":"`+mapFirstURL+`"}}`)
	ruleUUID := seedLinkedIssueConversation(t, db,
		`{"github_rule_issues":{"rule-a":"`+ruleURL+`"}}`)
	stringMapUUID := seedLinkedIssueConversation(t, db,
		`{"gitlab_issues":"{\"a/project\":\"`+stringMapURL+`\"}"}`)
	githubStringMapUUID := seedLinkedIssueConversation(t, db,
		`{"github_issues":"{\"string/project\":\"`+githubStringMapURL+`\"}"}`)
	ruleStringMapUUID := seedLinkedIssueConversation(t, db,
		`{"github_rule_issues":"{\"rule-string\":\"`+ruleStringMapURL+`\"}"}`)

	if err := V2_11_0_RC21(db, nil, nil); err != nil {
		t.Fatal(err)
	}

	if got := linkedIssueValue(t, db, scalarUUID, "linked_issue"); got != scalarURL {
		t.Fatalf("scalar linked issue = %q, want %s", got, scalarURL)
	}
	if got := linkedIssueValue(t, db, mapUUID, "linked_issue"); got != mapFirstURL {
		t.Fatalf("map linked issue = %q, want first sorted issue %s", got, mapFirstURL)
	}
	if got := linkedIssueValue(t, db, ruleUUID, "linked_issue"); got != ruleURL {
		t.Fatalf("rule linked issue = %q, want %s", got, ruleURL)
	}
	if got := linkedIssueValue(t, db, stringMapUUID, "linked_issue"); got != stringMapURL {
		t.Fatalf("string map linked issue = %q, want %s", got, stringMapURL)
	}
	if got := linkedIssueValue(t, db, githubStringMapUUID, "linked_issue"); got != githubStringMapURL {
		t.Fatalf("GitHub string map linked issue = %q, want %s", got, githubStringMapURL)
	}
	if got := linkedIssueValue(t, db, ruleStringMapUUID, "linked_issue"); got != ruleStringMapURL {
		t.Fatalf("GitHub rule string map linked issue = %q, want %s", got, ruleStringMapURL)
	}
}

func TestV2_11_0_RC21PreservesExistingValue(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc21_existing")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	const (
		manualURL  = "https://issues.example.com/manual"
		mappingURL = "https://github.com/acme/project/issues/7"
	)
	conversationUUID := seedLinkedIssueConversation(t, db, `{"linked_issue":"`+manualURL+`"}`)
	db.MustExec(`INSERT INTO integration_github_issues
		(repo, issue_number, conversation_uuid, issue_url)
		VALUES ('acme/project', 7, $1, $2)`, conversationUUID, mappingURL)

	if err := V2_11_0_RC21(db, nil, nil); err != nil {
		t.Fatal(err)
	}

	if got := linkedIssueValue(t, db, conversationUUID, "linked_issue"); got != manualURL {
		t.Fatalf("linked issue = %q, want existing value %s", got, manualURL)
	}
}

func TestV2_11_0_RC21IgnoresInvalidAndNonStringLegacyMaps(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc21_invalid_legacy_maps")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	emptyStringUUID := seedLinkedIssueConversation(t, db, `{"gitlab_issues":""}`)
	invalidJSONUUID := seedLinkedIssueConversation(t, db, `{"github_issues":"{not json"}`)
	nonStringUUID := seedLinkedIssueConversation(t, db,
		`{"gitlab_issues":{"a":123},"github_issues":{"b":null},"github_rule_issues":{"c":true}}`)

	if err := V2_11_0_RC21(db, nil, nil); err != nil {
		t.Fatal(err)
	}

	for _, conversationUUID := range []string{emptyStringUUID, invalidJSONUUID, nonStringUUID} {
		if got := linkedIssueValue(t, db, conversationUUID, "linked_issue"); got != "" {
			t.Fatalf("linked issue = %q, want no backfill from an invalid legacy map", got)
		}
	}
}

func TestV2_11_0_RC21BackfillsScionMapping(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc21_scion_mapping")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	const issueURL = "https://scion.example.com/team/project/issues/12"
	conversationUUID := seedLinkedIssueConversation(t, db, `{}`)
	db.MustExec(`INSERT INTO integration_scion_issues
		(conversation_uuid, repo, issue_number, issue_url)
		VALUES ($1, 'team/project', 12, $2)`, conversationUUID, issueURL)

	if err := V2_11_0_RC21(db, nil, nil); err != nil {
		t.Fatal(err)
	}

	if got := linkedIssueValue(t, db, conversationUUID, "linked_issue"); got != issueURL {
		t.Fatalf("linked issue = %q, want %s", got, issueURL)
	}
}

func TestV2_11_0_RC21IgnoresUnlinkedGitHubBaseline(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc21_github_baseline")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	conversationUUID := seedLinkedIssueConversation(t, db, `{}`)
	db.MustExec(`INSERT INTO integration_github_issues
		(repo, issue_number, conversation_uuid, issue_url)
		VALUES ('acme/project', 13, NULL, 'https://github.com/acme/project/issues/13')`)

	if err := V2_11_0_RC21(db, nil, nil); err != nil {
		t.Fatal(err)
	}

	if got := linkedIssueValue(t, db, conversationUUID, "linked_issue"); got != "" {
		t.Fatalf("linked issue = %q, want no backfill from an unlinked baseline", got)
	}
}

func TestV2_11_0_RC21NormalizesNullCustomAttributes(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc21_null_attributes")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	const issueURL = "https://github.com/acme/project/issues/14"
	conversationUUID := seedLinkedIssueConversation(t, db, `null`)
	db.MustExec(`INSERT INTO integration_github_issues
		(repo, issue_number, conversation_uuid, issue_url)
		VALUES ('acme/project', 14, $1, $2)`, conversationUUID, issueURL)

	if err := V2_11_0_RC21(db, nil, nil); err != nil {
		t.Fatal(err)
	}

	if got := linkedIssueValue(t, db, conversationUUID, "linked_issue"); got != issueURL {
		t.Fatalf("linked issue = %q, want %s", got, issueURL)
	}
	var valueType string
	if err := db.Get(&valueType, `SELECT jsonb_typeof(custom_attributes) FROM conversations WHERE uuid = $1`, conversationUUID); err != nil {
		t.Fatal(err)
	}
	if valueType != "object" {
		t.Fatalf("custom_attributes type = %q, want object", valueType)
	}
}
