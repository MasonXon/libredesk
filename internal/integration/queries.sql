-- name: get-gitlab-issue-by-conversation
SELECT * FROM integration_gitlab_issues WHERE conversation_uuid = $1;

-- name: list-gitlab-issues
SELECT * FROM integration_gitlab_issues ORDER BY id;

-- name: get-gitlab-issue-by-project-iid
SELECT * FROM integration_gitlab_issues WHERE project = $1 AND issue_iid = $2;

-- name: insert-gitlab-issue
INSERT INTO integration_gitlab_issues
    (conversation_uuid, project, issue_iid, issue_url, issue_state, last_note_id)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (conversation_uuid) DO UPDATE SET
    project = EXCLUDED.project,
    issue_iid = EXCLUDED.issue_iid,
    issue_url = EXCLUDED.issue_url,
    issue_state = EXCLUDED.issue_state,
    updated_at = NOW()
RETURNING *;

-- name: update-gitlab-issue-cursor
UPDATE integration_gitlab_issues
SET last_note_id = GREATEST(last_note_id, $2), issue_state = $3, updated_at = NOW()
WHERE id = $1;

-- name: get-github-issue
SELECT id, created_at, updated_at, repo, issue_number,
       COALESCE(conversation_uuid::text, '') AS conversation_uuid,
       issue_url, issue_state, last_comment_id, last_outgoing_message_id
FROM integration_github_issues
WHERE repo = $1 AND issue_number = $2;

-- name: list-github-issues
SELECT id, created_at, updated_at, repo, issue_number,
       COALESCE(conversation_uuid::text, '') AS conversation_uuid,
       issue_url, issue_state, last_comment_id, last_outgoing_message_id
FROM integration_github_issues
ORDER BY id;

-- name: list-github-issues-by-conversation
SELECT id, created_at, updated_at, repo, issue_number,
       COALESCE(conversation_uuid::text, '') AS conversation_uuid,
       issue_url, issue_state, last_comment_id, last_outgoing_message_id
FROM integration_github_issues
WHERE conversation_uuid = $1;

-- name: insert-github-issue
INSERT INTO integration_github_issues
    (repo, issue_number, conversation_uuid, issue_url, issue_state, last_comment_id, last_outgoing_message_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (repo, issue_number) DO NOTHING;

-- name: claim-github-issue
-- Reserves an issue for import. Returns a row only when this statement inserted
-- it; a re-delivered webhook or a concurrent reconcile then sees no row and
-- leaves the existing mapping and conversation untouched.
INSERT INTO integration_github_issues
    (repo, issue_number, conversation_uuid, issue_url, issue_state, last_comment_id, last_outgoing_message_id)
VALUES ($1, $2, NULL, $3, $4, 0, 0)
ON CONFLICT (repo, issue_number) DO NOTHING
RETURNING id, created_at, updated_at, repo, issue_number,
          COALESCE(conversation_uuid::text, '') AS conversation_uuid,
          issue_url, issue_state, last_comment_id, last_outgoing_message_id;

-- name: update-github-issue-state
UPDATE integration_github_issues
SET issue_state = $3, issue_url = $4, updated_at = NOW()
WHERE repo = $1 AND issue_number = $2;

-- name: update-github-issue-cursors
UPDATE integration_github_issues
SET last_comment_id = GREATEST(last_comment_id, $3),
    last_outgoing_message_id = GREATEST(last_outgoing_message_id, $4),
    issue_state = $5,
    updated_at = NOW()
WHERE repo = $1 AND issue_number = $2;

-- name: update-github-issue-conversation
UPDATE integration_github_issues
SET conversation_uuid = $3, updated_at = NOW()
WHERE repo = $1 AND issue_number = $2;

-- name: delete-github-issue
DELETE FROM integration_github_issues WHERE repo = $1 AND issue_number = $2;

-- name: get-github-repo
SELECT repo, baselined, created_at, updated_at FROM integration_github_repos WHERE repo = $1;

-- name: upsert-github-repo-baselined
INSERT INTO integration_github_repos (repo, baselined) VALUES ($1, TRUE)
ON CONFLICT (repo) DO UPDATE SET baselined = TRUE, updated_at = NOW();

-- name: insert-sla-notice
INSERT INTO integration_sla_notices
    (conversation_uuid, metric, deadline_at, notice_type)
VALUES ($1, $2, $3, $4)
ON CONFLICT (conversation_uuid, metric, deadline_at, notice_type) DO NOTHING;

-- name: delete-sla-notice
DELETE FROM integration_sla_notices
WHERE conversation_uuid = $1 AND metric = $2 AND deadline_at = $3 AND notice_type = $4;

-- name: ensure-tag
INSERT INTO tags (name) VALUES ($1) ON CONFLICT (name) DO NOTHING;

-- name: list-conversations-by-tag
SELECT c.uuid
FROM conversations c
JOIN conversation_tags ct ON ct.conversation_id = c.id
JOIN tags t ON t.id = ct.tag_id
WHERE t.name = $1
ORDER BY c.updated_at DESC, c.id DESC
LIMIT $2 OFFSET $3;

-- name: list-conversations-with-custom-attribute
SELECT uuid, custom_attributes
FROM conversations
WHERE jsonb_exists(custom_attributes, $1)
ORDER BY updated_at DESC
LIMIT $2 OFFSET $3;

-- name: get-max-outgoing-message-id
SELECT COALESCE(MAX(m.id), 0)
FROM conversation_messages m
JOIN conversations c ON c.id = m.conversation_id
WHERE c.uuid = $1 AND m.type = 'outgoing' AND m.private = FALSE;
