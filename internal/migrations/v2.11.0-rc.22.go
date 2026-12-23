package migrations

import (
	"database/sql"
	"encoding/json"
	"errors"
	"sort"

	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

func V2_11_0_RC22(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	var targetKey string
	err := db.Get(&targetKey, `
		SELECT key
		FROM custom_attribute_definitions
		WHERE applies_to = 'conversation'
		  AND (key = $1 OR lower(btrim(name)) = lower($2))
		  AND key NOT IN (
			'source',
			'gitlab_issue', 'gitlab_issues', 'gitlab_project', 'gitlab_issue_iid',
			'github_issue', 'github_issues', 'github_issue_number', 'github_issue_numbers',
			'github_issue_pending', 'github_repo', 'github_rule_issues',
			'scion_issue', 'scion_repo', 'scion_issue_number'
		  )
		ORDER BY (key = $1) DESC, updated_at DESC
		LIMIT 1
	`, "linked_issue", "关联议题")
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}

	var mappings []struct {
		ConversationUUID string `db:"conversation_uuid"`
		IssueURL         string `db:"issue_url"`
	}
	if err := db.Select(&mappings, `
		SELECT DISTINCT ON (conversation_uuid) conversation_uuid, issue_url
		FROM (
			SELECT conversation_uuid, issue_url, updated_at, id
			FROM integration_gitlab_issues
			WHERE issue_iid > 0 AND issue_url <> ''
			UNION ALL
			SELECT conversation_uuid, issue_url, updated_at, id
			FROM integration_github_issues
			WHERE issue_number > 0 AND conversation_uuid IS NOT NULL AND issue_url <> ''
			UNION ALL
			SELECT conversation_uuid, issue_url, updated_at, id
			FROM integration_scion_issues
			WHERE issue_number > 0 AND issue_url <> ''
		) mapped
		WHERE conversation_uuid IS NOT NULL
		ORDER BY conversation_uuid, updated_at DESC, id DESC
	`); err != nil {
		return err
	}
	mappedURLs := make(map[string]string, len(mappings))
	for _, mapping := range mappings {
		mappedURLs[mapping.ConversationUUID] = mapping.IssueURL
	}

	var conversations []struct {
		UUID             string `db:"uuid"`
		CustomAttributes []byte `db:"custom_attributes"`
	}
	if err := db.Select(&conversations, `
		SELECT uuid, custom_attributes
		FROM conversations
		WHERE COALESCE((
			CASE WHEN jsonb_typeof(custom_attributes) = 'object'
				THEN custom_attributes->>$1
			END
		), '') = ''
	`, targetKey); err != nil {
		return err
	}

	for _, conversation := range conversations {
		issueURL := mappedURLs[conversation.UUID]
		if issueURL == "" {
			attrs := map[string]any{}
			if err := json.Unmarshal(conversation.CustomAttributes, &attrs); err != nil {
				attrs = map[string]any{}
			}
			issueURL = rc22PrimaryIssueURL(attrs)
		}
		if issueURL == "" {
			continue
		}
		if _, err := db.Exec(`
			UPDATE conversations
			SET custom_attributes = (
				CASE WHEN jsonb_typeof(custom_attributes) = 'object'
					THEN custom_attributes
					ELSE '{}'::jsonb
				END
			) || jsonb_build_object($2::text, $3::text)
			WHERE uuid = $1
			  AND COALESCE((
				CASE WHEN jsonb_typeof(custom_attributes) = 'object'
					THEN custom_attributes->>$2
				END
			  ), '') = ''
		`, conversation.UUID, targetKey, issueURL); err != nil {
			return err
		}
	}
	return nil
}

func rc22PrimaryIssueURL(attrs map[string]any) string {
	for _, key := range []string{"gitlab_issue", "github_issue", "scion_issue"} {
		if url, _ := attrs[key].(string); url != "" {
			return url
		}
	}
	for _, key := range []string{"gitlab_issues", "github_issues", "github_rule_issues"} {
		issues := rc22IssueMap(attrs[key])
		mapKeys := make([]string, 0, len(issues))
		for mapKey := range issues {
			mapKeys = append(mapKeys, mapKey)
		}
		sort.Strings(mapKeys)
		for _, mapKey := range mapKeys {
			if issues[mapKey] != "" {
				return issues[mapKey]
			}
		}
	}
	return ""
}

func rc22IssueMap(value any) map[string]string {
	issues := map[string]string{}
	var raw map[string]any
	switch typed := value.(type) {
	case map[string]any:
		raw = typed
	case string:
		if err := json.Unmarshal([]byte(typed), &raw); err != nil {
			return issues
		}
	default:
		return issues
	}
	for key, value := range raw {
		if url, ok := value.(string); ok && url != "" {
			issues[key] = url
		}
	}
	return issues
}
