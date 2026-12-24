-- name: get-linked-issue-attribute-key
SELECT key
FROM custom_attribute_definitions
WHERE applies_to = 'conversation'
  AND (key = $1 OR lower(btrim(name)) = lower($2))
ORDER BY (key = $1) DESC, updated_at DESC
LIMIT 1;

-- name: get-gitlab-issue-by-conversation
SELECT id, created_at, updated_at, integration_id, rule_id, conversation_uuid, project, issue_iid, issue_url, issue_state, mapped_status, last_note_id,
       COALESCE(claim_token, '') AS claim_token, claimed_at
FROM integration_gitlab_issues
WHERE conversation_uuid = $1
  AND integration_id = $2
  AND rule_id = $3;

-- name: list-gitlab-issues-by-conversation
SELECT id, created_at, updated_at, integration_id, rule_id, conversation_uuid, project, issue_iid, issue_url, issue_state, mapped_status, last_note_id,
       COALESCE(claim_token, '') AS claim_token, claimed_at
FROM integration_gitlab_issues
WHERE conversation_uuid = $1
ORDER BY id;

-- name: list-gitlab-issues
SELECT id, created_at, updated_at, integration_id, rule_id, conversation_uuid, project, issue_iid, issue_url, issue_state, mapped_status, last_note_id,
       COALESCE(claim_token, '') AS claim_token, claimed_at
FROM integration_gitlab_issues
ORDER BY id;

-- name: get-gitlab-issue-by-project-iid
SELECT id, created_at, updated_at, integration_id, rule_id, conversation_uuid, project, issue_iid, issue_url, issue_state, mapped_status, last_note_id,
       COALESCE(claim_token, '') AS claim_token, claimed_at
FROM integration_gitlab_issues
WHERE project = $1 AND issue_iid = $2;

-- name: insert-gitlab-issue
-- Links an issue to its conversation. The cursor only ever moves forward, so an
-- adopted issue keeps the baseline computed from its existing notes instead of
-- replaying them. The claim token fences the write: only the attempt that owns
-- the pending claim ($9) may turn it into a mapping, and an attempt that lost
-- the claim gets no row back.
INSERT INTO integration_gitlab_issues
    (integration_id, rule_id, conversation_uuid, project, issue_iid, issue_url, issue_state, last_note_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (integration_id, conversation_uuid, rule_id) DO UPDATE SET
    project = EXCLUDED.project,
    issue_iid = EXCLUDED.issue_iid,
    issue_url = EXCLUDED.issue_url,
    issue_state = EXCLUDED.issue_state,
    last_note_id = GREATEST(integration_gitlab_issues.last_note_id, EXCLUDED.last_note_id),
    claim_token = NULL,
    claimed_at = NULL,
    updated_at = NOW()
WHERE integration_gitlab_issues.issue_iid = 0
  AND integration_gitlab_issues.claim_token IS NOT DISTINCT FROM NULLIF($9, '')
RETURNING id, created_at, updated_at, integration_id, rule_id, conversation_uuid, project, issue_iid, issue_url, issue_state, mapped_status, last_note_id,
          COALESCE(claim_token, '') AS claim_token, claimed_at;

-- name: claim-gitlab-issue
-- Reserves a conversation for issue creation before the external call, so a
-- crash leaves a recoverable row instead of a duplicate issue.
INSERT INTO integration_gitlab_issues
    (integration_id, rule_id, conversation_uuid, project, issue_iid, issue_url, issue_state, last_note_id, claim_token, claimed_at)
VALUES ($1, $2, $3, $4, 0, '', 'opened', 0, $5, NOW())
ON CONFLICT (integration_id, conversation_uuid, rule_id) DO NOTHING
RETURNING id, created_at, updated_at, integration_id, rule_id, conversation_uuid, project, issue_iid, issue_url, issue_state, mapped_status, last_note_id,
          COALESCE(claim_token, '') AS claim_token, claimed_at;

-- name: take-gitlab-claim
-- Takes over a stale claim (crashed import). The token comparison makes the
-- takeover atomic when several workers see the same stale row. The project is
-- rewritten too: the admin may have replaced it since the claim was made, and
-- a pending claim must never pin the conversation to a project that is gone.
UPDATE integration_gitlab_issues
SET claim_token = $4, claimed_at = NOW(), updated_at = NOW(), project = $6
WHERE integration_id = $1 AND conversation_uuid = $2 AND rule_id = $3 AND issue_iid = 0 AND claim_token = $5
RETURNING id, created_at, updated_at, integration_id, rule_id, conversation_uuid, project, issue_iid, issue_url, issue_state, mapped_status, last_note_id,
          COALESCE(claim_token, '') AS claim_token, claimed_at;

-- name: delete-gitlab-claim
DELETE FROM integration_gitlab_issues
WHERE integration_id = $1 AND conversation_uuid = $2 AND rule_id = $3 AND issue_iid = 0 AND claim_token = $4;

-- name: delete-gitlab-issue
DELETE FROM integration_gitlab_issues
WHERE id = $1;

-- name: update-gitlab-issue-cursor
UPDATE integration_gitlab_issues
SET last_note_id = GREATEST(last_note_id, $2), issue_state = $3, updated_at = NOW()
WHERE id = $1;

-- name: update-gitlab-mapped-status
UPDATE integration_gitlab_issues
SET mapped_status = $2, updated_at = NOW()
WHERE id = $1;

-- name: get-github-issue
SELECT id, created_at, updated_at, repo, rule_id, issue_number,
       COALESCE(conversation_uuid::text, '') AS conversation_uuid,
       issue_url, issue_state, mapped_status, last_comment_id, last_outgoing_message_id,
       COALESCE(claim_token, '') AS claim_token, claimed_at
FROM integration_github_issues
WHERE repo = $1 AND issue_number = $2;

-- name: list-github-issues
SELECT id, created_at, updated_at, repo, rule_id, issue_number,
       COALESCE(conversation_uuid::text, '') AS conversation_uuid,
       issue_url, issue_state, mapped_status, last_comment_id, last_outgoing_message_id,
       COALESCE(claim_token, '') AS claim_token, claimed_at
FROM integration_github_issues
ORDER BY id;

-- name: list-github-issues-by-conversation
SELECT id, created_at, updated_at, repo, rule_id, issue_number,
       COALESCE(conversation_uuid::text, '') AS conversation_uuid,
       issue_url, issue_state, mapped_status, last_comment_id, last_outgoing_message_id,
       COALESCE(claim_token, '') AS claim_token, claimed_at
FROM integration_github_issues
WHERE conversation_uuid = $1;

-- name: insert-github-issue
INSERT INTO integration_github_issues
    (repo, rule_id, issue_number, conversation_uuid, issue_url, issue_state, last_comment_id, last_outgoing_message_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (repo, rule_id, issue_number) DO NOTHING;

-- name: claim-github-issue
-- Reserves an issue for import. Returns a row only when this statement inserted
-- it; a re-delivered webhook or a concurrent reconcile then sees no row and
-- leaves the existing mapping and conversation untouched.
INSERT INTO integration_github_issues
    (repo, rule_id, issue_number, conversation_uuid, issue_url, issue_state, last_comment_id, last_outgoing_message_id, claim_token, claimed_at)
VALUES ($1, $2, $3, NULL, $4, $5, 0, 0, $6, NOW())
ON CONFLICT (repo, rule_id, issue_number) DO NOTHING
RETURNING id, created_at, updated_at, repo, rule_id, issue_number,
          COALESCE(conversation_uuid::text, '') AS conversation_uuid,
          issue_url, issue_state, mapped_status, last_comment_id, last_outgoing_message_id,
          COALESCE(claim_token, '') AS claim_token, claimed_at;

-- name: take-github-claim
-- Takes over a stale claim (crashed import). The token comparison makes the
-- takeover atomic when several workers see the same stale row. A baselined row
-- has no claim token and is never taken over.
UPDATE integration_github_issues
SET claim_token = $6, claimed_at = NOW(), issue_url = $4, issue_state = $5, updated_at = NOW()
WHERE repo = $1 AND rule_id = $2 AND issue_number = $3 AND conversation_uuid IS NULL AND claim_token = $7
RETURNING id, created_at, updated_at, repo, rule_id, issue_number,
          COALESCE(conversation_uuid::text, '') AS conversation_uuid,
          issue_url, issue_state, mapped_status, last_comment_id, last_outgoing_message_id,
          COALESCE(claim_token, '') AS claim_token, claimed_at;

-- name: update-github-issue-state
UPDATE integration_github_issues
SET issue_state = $4, issue_url = $5, updated_at = NOW()
WHERE repo = $1 AND rule_id = $2 AND issue_number = $3;

-- name: update-github-mapped-status
UPDATE integration_github_issues
SET mapped_status = $4, updated_at = NOW()
WHERE repo = $1 AND rule_id = $2 AND issue_number = $3;

-- name: update-github-issue-cursors
UPDATE integration_github_issues
SET last_comment_id = GREATEST(last_comment_id, $4),
    last_outgoing_message_id = GREATEST(last_outgoing_message_id, $5),
    issue_state = $6,
    updated_at = NOW()
WHERE repo = $1 AND rule_id = $2 AND issue_number = $3;

-- name: update-github-issue-conversation
-- Links a conversation to an issue. The token fences the write: only the
-- attempt that holds the claim ($5) may link it, so a stale attempt cannot
-- overwrite a mapping another worker completed. An empty token matches rows
-- without a claim, which is how legacy mappings are adopted.
UPDATE integration_github_issues
SET conversation_uuid = $4, claim_token = NULL, claimed_at = NULL, updated_at = NOW()
WHERE repo = $1 AND rule_id = $2 AND issue_number = $3
  AND claim_token IS NOT DISTINCT FROM NULLIF($5, '');

-- name: refresh-github-claim
-- Renews a live claim and reports whether it is still ours. It is the fence a
-- rollback uses before deleting anything, so a stale attempt never removes a
-- conversation another worker has already taken over.
UPDATE integration_github_issues
SET claimed_at = NOW(), updated_at = NOW()
WHERE repo = $1 AND rule_id = $2 AND issue_number = $3 AND conversation_uuid IS NULL AND claim_token = $4
RETURNING id;

-- name: delete-github-issue
-- Drops a claim. The token comparison keeps a stale attempt from deleting a
-- mapping another worker owns.
DELETE FROM integration_github_issues
WHERE repo = $1 AND rule_id = $2 AND issue_number = $3 AND claim_token = $4;

-- name: get-conversation-by-github-issue
SELECT uuid FROM conversations WHERE custom_attributes->>'github_issue' = $1
   OR custom_attributes->'github_issues' @> jsonb_build_object($1, '{}'::jsonb)
LIMIT 1;

-- name: get-github-repo
SELECT repo, baselined, created_at, updated_at FROM integration_github_repos WHERE repo = $1;

-- name: upsert-github-repo-baselined
INSERT INTO integration_github_repos (repo, baselined) VALUES ($1, TRUE)
ON CONFLICT (repo) DO UPDATE SET baselined = TRUE, updated_at = NOW();

-- name: insert-trigger-log
INSERT INTO integration_trigger_logs
    (integration_id, source, event, event_id, status, http_status, http_status_scope, repo, issue_number, conversation_uuid, rule_id, message, duration_ms)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, '')::uuid, $11, $12, $13)
RETURNING id, created_at, integration_id, source, event, event_id, status, http_status, http_status_scope, repo, issue_number,
          COALESCE(conversation_uuid::text, '') AS conversation_uuid, rule_id, message, duration_ms;

-- name: list-trigger-logs
SELECT id, created_at, integration_id, source, event, event_id, status, http_status, http_status_scope, repo, issue_number,
       COALESCE(conversation_uuid::text, '') AS conversation_uuid, rule_id, message, duration_ms
FROM integration_trigger_logs
WHERE integration_id = $1
ORDER BY created_at DESC, id DESC
LIMIT $2 OFFSET $3;

-- name: count-trigger-logs
SELECT COUNT(*)
FROM integration_trigger_logs
WHERE integration_id = $1;

-- name: insert-sla-notice
INSERT INTO integration_sla_notices
    (conversation_uuid, metric, deadline_at, notice_type, target)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (conversation_uuid, metric, deadline_at, notice_type, target) DO NOTHING;

-- name: delete-sla-notice
DELETE FROM integration_sla_notices
WHERE conversation_uuid = $1 AND metric = $2 AND deadline_at = $3 AND notice_type = $4 AND target = $5;

-- name: ensure-tag
INSERT INTO tags (name) VALUES ($1) ON CONFLICT (name) DO NOTHING;

-- name: list-conversations-for-outbound
SELECT c.uuid
FROM conversations c
JOIN conversation_statuses cs ON cs.id = c.status_id
LEFT JOIN conversation_priorities cp ON cp.id = c.priority_id
WHERE (cardinality($1::text[]) = 0 OR EXISTS (
        SELECT 1
        FROM conversation_tags ct
        JOIN tags t ON t.id = ct.tag_id
        WHERE ct.conversation_id = c.id AND lower(t.name) = ANY($1::text[])
      ))
  AND (cardinality($2::text[]) = 0 OR lower(cs.name) = ANY($2::text[]))
  AND (cardinality($3::text[]) = 0 OR lower(cp.name) = ANY($3::text[]))
ORDER BY c.updated_at DESC, c.id DESC
LIMIT $4 OFFSET $5;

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

-- name: get-max-incoming-message-id
SELECT COALESCE(MAX(m.id), 0)
FROM conversation_messages m
JOIN conversations c ON c.id = m.conversation_id
WHERE c.uuid = $1 AND m.type = 'incoming' AND m.private = FALSE;

-- name: list-integrations
SELECT
    id,
    created_at,
    updated_at,
    provider,
    name,
    enabled,
    sync_interval,
    inbox_id,
    mail_customer,
    close_on_close,
    closed_status,
    sla_warn_before,
    sla_warn_mode,
    redaction_enabled,
    redaction_terms,
    ai_redaction_enabled,
    ai_redaction_url,
    ai_redaction_key,
    ai_redaction_model,
    ai_redaction_provider_id,
    api_token,
    webhook_secret,
    config
FROM integrations
WHERE ($1::text = '' OR provider = $1::text)
ORDER BY id;

-- name: list-integrations-summary
-- Secret-free list for the admin UI. Has_token is computed from the encrypted
-- column without decrypting it, so a damaged secret cannot break the list.
SELECT
    id,
    created_at,
    updated_at,
    provider,
    name,
    enabled,
    sync_interval,
    redaction_enabled,
    ai_redaction_enabled,
    inbox_id,
    (api_token <> '') AS has_token
FROM integrations
WHERE ($1::text = '' OR provider = $1::text)
ORDER BY id;

-- name: get-integration-provider
SELECT provider FROM integrations WHERE id = $1;

-- name: get-integration
SELECT
    id,
    created_at,
    updated_at,
    provider,
    name,
    enabled,
    sync_interval,
    inbox_id,
    mail_customer,
    close_on_close,
    closed_status,
    sla_warn_before,
    sla_warn_mode,
    redaction_enabled,
    redaction_terms,
    ai_redaction_enabled,
    ai_redaction_url,
    ai_redaction_key,
    ai_redaction_model,
    ai_redaction_provider_id,
    api_token,
    webhook_secret,
    config
FROM integrations
WHERE id = $1;

-- name: get-conversation-redaction-integrations
-- Instances whose mapped project or repository matches this conversation.
-- A conversation without a matching mapping is left alone: the redaction
-- rules belong to the integration that carries it, not to every customer.
SELECT
    i.id,
    i.provider,
    i.redaction_enabled,
    i.redaction_terms,
    i.ai_redaction_enabled,
    i.ai_redaction_provider_id,
    i.config
FROM integrations i
WHERE i.enabled
  AND (i.redaction_enabled OR i.ai_redaction_enabled)
  AND (
    EXISTS (
        SELECT 1
        FROM integration_gitlab_issues g
        WHERE g.conversation_uuid = $1
          AND g.issue_iid > 0
          AND i.provider = 'gitlab'
          AND jsonb_exists(COALESCE(i.config->'projects', '[]'::jsonb), g.project)
    )
    OR EXISTS (
        SELECT 1
        FROM integration_github_issues gh
        WHERE gh.conversation_uuid = $1
          AND i.provider = 'github'
          AND jsonb_exists(COALESCE(i.config->'repositories', '[]'::jsonb), gh.repo)
    )
    OR EXISTS (
        SELECT 1
        FROM integration_scion_issues sc
        WHERE sc.conversation_uuid = $1
          AND sc.issue_number > 0
          AND i.provider = 'scion'
          AND jsonb_exists(COALESCE(i.config->'repositories', '[]'::jsonb), sc.repo)
    )
  )
ORDER BY i.id;

-- name: insert-integration
INSERT INTO integrations (
    provider,
    name,
    enabled,
    sync_interval,
    inbox_id,
    mail_customer,
    close_on_close,
    closed_status,
    sla_warn_before,
    sla_warn_mode,
    redaction_enabled,
    redaction_terms,
    ai_redaction_enabled,
    ai_redaction_url,
    ai_redaction_key,
    ai_redaction_model,
    ai_redaction_provider_id,
    api_token,
    webhook_secret,
    config
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20::jsonb
)
RETURNING
    id,
    created_at,
    updated_at,
    provider,
    name,
    enabled,
    sync_interval,
    inbox_id,
    mail_customer,
    close_on_close,
    closed_status,
    sla_warn_before,
    sla_warn_mode,
    redaction_enabled,
    redaction_terms,
    ai_redaction_enabled,
    ai_redaction_url,
    ai_redaction_key,
    ai_redaction_model,
    ai_redaction_provider_id,
    api_token,
    webhook_secret,
    config;

-- name: update-integration
UPDATE integrations SET
    name = $2,
    enabled = $3,
    sync_interval = $4,
    inbox_id = $5,
    mail_customer = $6,
    close_on_close = $7,
    closed_status = $8,
    sla_warn_before = $9,
    sla_warn_mode = $10,
    redaction_enabled = $11,
    redaction_terms = $12,
    ai_redaction_enabled = $13,
    ai_redaction_url = $14,
    ai_redaction_key = $15,
    ai_redaction_model = $16,
    ai_redaction_provider_id = $17,
    api_token = $18,
    webhook_secret = $19,
    config = $20::jsonb,
    updated_at = NOW()
WHERE id = $1
RETURNING
    id,
    created_at,
    updated_at,
    provider,
    name,
    enabled,
    sync_interval,
    inbox_id,
    mail_customer,
    close_on_close,
    closed_status,
    sla_warn_before,
    sla_warn_mode,
    redaction_enabled,
    redaction_terms,
    ai_redaction_enabled,
    ai_redaction_url,
    ai_redaction_key,
    ai_redaction_model,
    ai_redaction_provider_id,
    api_token,
    webhook_secret,
    config;

-- name: delete-integration
DELETE FROM integrations WHERE id = $1;

-- name: delete-integration-mappings
-- GitHub mappings carry no integration id, so they are matched by the rule
-- ids that belonged to the integration.
WITH gitlab AS (
    DELETE FROM integration_gitlab_issues WHERE integration_id = $1
), github AS (
    DELETE FROM integration_github_issues WHERE rule_id = ANY($2::text[])
), scion AS (
    DELETE FROM integration_scion_issues WHERE integration_id = $1
)
SELECT 1;

-- name: toggle-integration
UPDATE integrations
SET enabled = NOT enabled, updated_at = NOW()
WHERE id = $1
RETURNING
    id,
    created_at,
    updated_at,
    provider,
    name,
    enabled,
    sync_interval,
    inbox_id,
    mail_customer,
    close_on_close,
    closed_status,
    sla_warn_before,
    sla_warn_mode,
    redaction_enabled,
    redaction_terms,
    ai_redaction_enabled,
    ai_redaction_url,
    ai_redaction_key,
    ai_redaction_model,
    ai_redaction_provider_id,
    api_token,
    webhook_secret,
    config;

-- name: get-scion-issue-by-conversation
SELECT id, created_at, updated_at, integration_id, rule_id, conversation_uuid, repo, issue_number, issue_url, issue_state, mapped_status, last_comment_id, last_outgoing_message_id, last_incoming_message_id,
       COALESCE(claim_token, '') AS claim_token, claimed_at
FROM integration_scion_issues
WHERE conversation_uuid = $1
  AND integration_id = $2
  AND rule_id = $3;

-- name: list-scion-issues-by-conversation
SELECT id, created_at, updated_at, integration_id, rule_id, conversation_uuid, repo, issue_number, issue_url, issue_state, mapped_status, last_comment_id, last_outgoing_message_id, last_incoming_message_id,
       COALESCE(claim_token, '') AS claim_token, claimed_at
FROM integration_scion_issues
WHERE conversation_uuid = $1
ORDER BY id;

-- name: list-scion-issues
SELECT id, created_at, updated_at, integration_id, rule_id, conversation_uuid, repo, issue_number, issue_url, issue_state, mapped_status, last_comment_id, last_outgoing_message_id, last_incoming_message_id,
       COALESCE(claim_token, '') AS claim_token, claimed_at
FROM integration_scion_issues
ORDER BY id;

-- name: get-scion-issue-by-repo-number
SELECT id, created_at, updated_at, integration_id, rule_id, conversation_uuid, repo, issue_number, issue_url, issue_state, mapped_status, last_comment_id, last_outgoing_message_id, last_incoming_message_id,
       COALESCE(claim_token, '') AS claim_token, claimed_at
FROM integration_scion_issues
WHERE repo = $1 AND issue_number = $2;

-- name: insert-scion-issue
-- Links an issue to its conversation. All cursors only move forward so an
-- adopted issue keeps the baseline computed from its existing history. The
-- claim token fences the write: only the attempt that owns the pending claim
-- ($11) may turn it into a mapping.
INSERT INTO integration_scion_issues
    (integration_id, rule_id, conversation_uuid, repo, issue_number, issue_url, issue_state, last_comment_id, last_outgoing_message_id, last_incoming_message_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (integration_id, conversation_uuid, rule_id) DO UPDATE SET
    repo = EXCLUDED.repo,
    issue_number = EXCLUDED.issue_number,
    issue_url = EXCLUDED.issue_url,
    issue_state = EXCLUDED.issue_state,
    last_comment_id = GREATEST(integration_scion_issues.last_comment_id, EXCLUDED.last_comment_id),
    last_outgoing_message_id = GREATEST(integration_scion_issues.last_outgoing_message_id, EXCLUDED.last_outgoing_message_id),
    last_incoming_message_id = GREATEST(integration_scion_issues.last_incoming_message_id, EXCLUDED.last_incoming_message_id),
    claim_token = NULL,
    claimed_at = NULL,
    updated_at = NOW()
WHERE integration_scion_issues.issue_number = 0
  AND integration_scion_issues.claim_token IS NOT DISTINCT FROM NULLIF($11, '')
RETURNING id, created_at, updated_at, integration_id, rule_id, conversation_uuid, repo, issue_number, issue_url, issue_state, mapped_status, last_comment_id, last_outgoing_message_id, last_incoming_message_id,
          COALESCE(claim_token, '') AS claim_token, claimed_at;

-- name: claim-scion-issue
INSERT INTO integration_scion_issues
    (integration_id, rule_id, conversation_uuid, repo, issue_number, issue_url, issue_state, last_comment_id, claim_token, claimed_at)
VALUES ($1, $2, $3, $4, 0, '', 'open', 0, $5, NOW())
ON CONFLICT (integration_id, conversation_uuid, rule_id) DO NOTHING
RETURNING id, created_at, updated_at, integration_id, rule_id, conversation_uuid, repo, issue_number, issue_url, issue_state, mapped_status, last_comment_id, last_outgoing_message_id, last_incoming_message_id,
          COALESCE(claim_token, '') AS claim_token, claimed_at;

-- name: take-scion-claim
UPDATE integration_scion_issues
SET claim_token = $4, claimed_at = NOW(), updated_at = NOW(), repo = $6
WHERE integration_id = $1 AND conversation_uuid = $2 AND rule_id = $3 AND issue_number = 0 AND claim_token = $5
RETURNING id, created_at, updated_at, integration_id, rule_id, conversation_uuid, repo, issue_number, issue_url, issue_state, mapped_status, last_comment_id, last_outgoing_message_id, last_incoming_message_id,
          COALESCE(claim_token, '') AS claim_token, claimed_at;

-- name: delete-scion-claim
DELETE FROM integration_scion_issues
WHERE integration_id = $1 AND conversation_uuid = $2 AND rule_id = $3 AND issue_number = 0 AND claim_token = $4;

-- name: delete-scion-issue
DELETE FROM integration_scion_issues
WHERE id = $1;

-- name: update-scion-issue-cursor
UPDATE integration_scion_issues
SET last_comment_id = GREATEST(last_comment_id, $2),
    last_outgoing_message_id = GREATEST(last_outgoing_message_id, $3),
    last_incoming_message_id = GREATEST(last_incoming_message_id, $4),
    issue_state = $5,
    updated_at = NOW()
WHERE id = $1;

-- name: update-scion-mapped-status
UPDATE integration_scion_issues
SET mapped_status = $2, updated_at = NOW()
WHERE id = $1;
