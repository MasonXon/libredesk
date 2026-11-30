# OpenCSG Support Workflow Development Plan

This document records the current production findings and the development plan for the OpenCSG support workflow. It is based on the forked repository (`origin` = `MasonXon/libredesk.git`, `fork` = upstream `abhinavxd/libredesk.git`) and the standalone `bridge.py` adapter currently deployed beside LibreDesk/libredesk.

The goal is to gradually move the workflow from a separately maintained adapter into the forked LibreDesk code while keeping the deployment easy to maintain through the web UI.

---

## 1. Current State

### 1.1 Deployed components

Production host: `root@charts.opencsg.com`, directory `/root/libredesk`.

Containers:

- `libredesk_app` — patched image `libredesk/libredesk:v2.9.2-imapfix`
- `libredesk_adapter` — Python `bridge.py`
- `libredesk_redis`

The patched image contains the Aliyun IMAP fix: native IMAP fetch uses `BODY.PEEK[HEADER]` instead of `BODY.PEEK[HEADER.FIELDS (...)]`, because go-imap v2 quotes the field list and Aliyun enterprise IMAP rejects that with `BAD invalid command or parameters`.

### 1.2 Configured production behavior

- Email intake works through native LibreDesk IMAP.
- Messages without a `Message-ID` are still dropped. This is intentional; malformed test messages are not synthesized into tickets.
- Automation rules classify new conversations into SRE / 研发 / 运营.
- Teams have SLA policies:
  - SRE → P1-高
  - 研发 → P1-高
  - 售后 → P2-中
  - 运营 → P3-低
- New-conversation rules now have:
  - `set_priority`: SRE/研发 High, 运营 Low
  - `execution_mode = first_match`
  - weights: SRE 10, 研发 20, 运营 30
- Notification email uses the same Aliyun enterprise mailbox as IMAP.
- SLA warning and breach notifications are configured for the relevant SLA policies.
- GitLab SSO is explicitly out of scope.
- End-to-end validation is to be done by the user after configuration work.

### 1.3 Existing adapter responsibilities

`bridge.py` currently handles:

1. GitLab sync
   - Creates a GitLab issue when a conversation has the trigger tag `转研发`.
   - Writes the issue URL back to the `gitlab_issue` custom attribute.
   - Syncs GitLab issue notes back into LibreDesk as private notes.
2. GitHub sync
   - Watches `OpenCSGs/csghub-charts`, `OpenCSGs/csghub`, `OpenCSGs/csghub-server`.
   - Creates LibreDesk tickets from new GitHub issues.
   - Writes LibreDesk replies back to GitHub issues.
   - Syncs GitHub comments back to LibreDesk private notes.
3. SLA penetration
   - Pushes SLA warning/breach information into GitLab issues.
4. Redaction
   - Rule-based redaction for IPs, emails, phones, secrets, internal domains, configured sensitive terms.
   - Optional AI redaction via `AI_REDACT_URL` / `AI_REDACT_KEY`, currently not configured.
5. State
   - Uses `/data/state.json` to remember processed conversations, issues, comments, and SLA notifications.

Current adapter API usage is limited to a small set of endpoints:

- `/api/v1/conversations/all?...`
- `/api/v1/conversations/{uuid}`
- `/api/v1/conversations/{uuid}/messages`
- `/api/v1/conversations/{uuid}/tags`
- `/api/v1/conversations/{uuid}/custom-attributes`
- `/api/v1/conversations/{uuid}/status`
- `/api/v1/tags`

The adapter is independent but operationally inconvenient: configuration lives in `sync.env`, changes require container restarts, and state lives in a JSON file.

---

## 2. Problems Found

### 2.1 IMAP header-field bug

Aliyun enterprise IMAP rejected go-imap's quoted `HEADER.FIELDS` fetch. Fixed in `internal/inbox/channel/email/imap.go` by fetching the full header block with `BODY.PEEK[HEADER]`.

Status: fixed in the fork and deployed in the patched image.

### 2.2 Messages without Message-ID

The app logs:

```text
dropping message: no valid Message-ID found in IMAP parsing or raw headers
```

These are malformed test messages without a valid `Message-ID`. A synthesized Message-ID fallback was tested but deliberately removed: the user decided that such mail should be considered invalid.

Status: won't fix.

### 2.3 Automation did not apply to an old ticket

Ticket #112 was created before the classification rules existed. `new_conversation` rules only run at creation time and do not backfill historical conversations.

The existing priority, team, SLA, and tags on that ticket were manual changes, visible in its activity log.

Status: explained; the ticket was later corrected manually through the API/macro path.

### 2.4 Priority was missing from classification rules

The original rules applied tags, team, SLA, and a private note, but did not set priority.

Status: fixed by adding `set_priority` actions.

### 2.5 Multiple rules matched one conversation

A new ticket contained both SRE keywords (`pod`, `CPU`, `网关`) and 研发 keywords (`API`, `502`, `接口`). With `execution_mode = all`, both rules ran and the later 研发 rule overwrote team/priority/SLA.

Status: fixed by switching to `first_match` and setting weights SRE 10, 研发 20, 运营 30.

### 2.6 Keyword classification is still imprecise

Even with `first_match`, keyword rules cannot reliably distinguish cross-domain tickets. Semantic classification is desired.

Status: planned, see Phase 2.

### 2.7 Automation private notes and SLA first response

Concern: automation replies might count as first response.

Verified on ticket #113:

```text
first_reply_at = null
first_response_met_at = null
waiting_since is still counting
```

Automation `send_private_note` messages are sent by the system user and do not update `first_reply_at`. This behavior should be preserved. Do not convert classification notes to public `send_reply`.

Status: verified; no change needed.

### 2.8 AI Assistant question

LibreDesk's built-in AI Assistant is an autonomous customer-reply agent. It is assigned as a virtual agent and replies to customers. It is not a classifier.

It is not needed for this workflow and should remain disabled. AI classification should be implemented as a separate internal feature, not by assigning conversations to an AI Assistant.

Status: decision recorded.

---

## 3. Development Direction

The user prefers patching required functionality into the forked LibreDesk code rather than maintaining `bridge.py` long-term. Rationale:

- The repository is already forked.
- The IMAP fix is already maintained in the fork.
- Editing `sync.env` and restarting a separate adapter container is more cumbersome than using the web UI.
- Configuration should be manageable from LibreDesk's UI.

This does not mean all adapter code should be copied into Go immediately. The work is split into phases by risk and user-visible benefit.

---

## 4. Development Roadmap

### Phase 0 — Stabilize current production baseline

Goal: keep the current deployment predictable before introducing larger changes.

Tasks:

- Keep patched IMAP image as the production baseline.
- Keep `bridge.py` running until replacement features are ready.
- Record current SLA, team, tag, rule, notification, and adapter settings before migration.
- Keep GitLab SSO disabled.

Acceptance criteria:

- New emails with valid `Message-ID` create tickets.
- Rules run once per new conversation.
- GitLab/GitHub sync continues through the adapter.
- No public automated reply is sent for classification.

### Phase 1 — Configuration UI integration

Goal: remove the need to edit `sync.env` by moving integration configuration into LibreDesk settings/UI.

Scope:

- Add settings entries for:
  - GitLab base URL, token, project, default labels
  - Trigger tag
  - GitHub token, repository list
  - GitHub TLS mode/CA bundle
  - Redaction sensitive terms
  - Optional AI redaction endpoint/key/model
  - Sync intervals and feature toggles
- Add API endpoints for reading/updating these settings.
- Add a simple settings page in the web UI.
- Make `bridge.py` optionally read settings from LibreDesk API instead of `sync.env`.

Recommended sequencing:

1. Add backend settings model, queries, API routes, and permission checks.
2. Add frontend settings form.
3. Add adapter-side fallback logic:
   - Prefer DB/API settings.
   - Fall back to env vars for compatibility.
4. Validate in production with the adapter still separate.

Acceptance criteria:

- GitLab/GitHub configuration can be edited from the UI.
- No container restart is needed for normal configuration changes.
- Existing env-based deployment keeps working.

### Phase 2 — Native AI classification

Goal: replace fragile keyword classification with semantic classification while avoiding the built-in AI Assistant.

Scope:

- Add a new automation action or internal classifier hook, e.g. `ai_classify`.
- Reuse or extend LibreDesk AI provider configuration.
- Input: subject + first customer message.
- Output fixed JSON:

```json
{
  "category": "SRE|研发|运营|售后",
  "priority": "High|Medium|Low",
  "sla": "P1-高|P2-中|P3-低",
  "tags": ["自动化分类", "..."],
  "confidence": 0.92,
  "reason": "..."
}
```

- Write back order:
  1. assign team
  2. apply SLA if needed
  3. set priority
  4. add tags
  5. write private note with reason
  6. store custom attributes such as `ai_category`, `ai_confidence`, `ai_reason`

Important constraints:

- Classification note must be private/system-generated.
- Must not update `first_reply_at`.
- Must be idempotent: do not reclassify conversations that already have an AI classification marker.
- Low-confidence results should either go to 售后/default or remain unclassified depending on configuration.
- Existing keyword rules remain available as fallback but should be disabled when AI classification is active.

Acceptance criteria:

- A ticket whose text contains both SRE and 研发 keywords gets one stable category.
- AI classification runs once per new conversation.
- `first_reply_at` remains null after classification.
- Classification reason is visible as a private note.

#### Implementation status (Phase 2)

Implemented in `internal/classifier`, `internal/aiagent` and `internal/automation`:

- Assistants carry a `type` (`support` | `classification`) and, for classification assistants, a `classification_categories` JSON list. Each category has a key, a description, and the routing it applies: team, SLA policy, priority and tags. New columns are added by migration `v2.10.0-rc.6` and in `schema.sql`; the assistant form has a type selector and a category editor.
- Classification is an automation action, not a standalone feature: `ai_classify` with `Value = [assistantID]` (an optional second value `force` skips the guards below). Automation supplies the trigger (`new_conversation`, `conversation_update`, `time_trigger`), the filters (`previous_*`, tags, subject, custom attributes), `all` / `first_match` execution and the execution log, so reopened conversations and rule-specific timing need no extra code. A conversation already routed by an earlier rule is left alone unless the action forces it.
- `conversation.ApplyAction` validates the action and calls `classifier.Enqueue`, which only queues the job; the model call runs on the classifier's own worker pool so automation workers are never blocked.
- The queue is deduped per conversation and bounded (1024 jobs); when it is full a new job is dropped with a warning rather than blocking the automation worker. A `force` request for a conversation that is already queued or running is remembered and runs after the current job. A conversation with no readable content yet, or a failed/malformed model answer, is retried twice (3s, 10s) before being logged and abandoned. The classifier re-reads the conversation after a 2s settle delay, which covers slow message commits.
- The assistant runs the classification with `ai.CompletionRaw` (fixed JSON output: `category`, `confidence`, `reason`).
- Apply order matches 5.2: team (which also applies the team SLA) → optional SLA override → priority → tags (category tags plus the assistant's marker tag) → private note with the reason → custom attributes `ai_category`, `ai_confidence`, `ai_reason`, `ai_classified_at`, `ai_assistant_id`, `ai_classification_attempted_at`, `ai_attempted_message_id`.
- A matched category always overrides the SLA policy and priority and appends its tags; the rule author opted into that. The non-force guard skips conversations that are already classified (`ai_classified_at`) or already have a team, including the low-confidence fallback team.
- Idempotency: `ai_classified_at` (and the routing changes) is written only after every change succeeded, so a partial failure is retried instead of being recorded as classified. A conversation with `ai_classified_at` set is never classified again unless the action forces it.
- Low confidence: below the assistant's `min_confidence`, either nothing happens (`skip`) or the conversation goes to the assistant's `fallback_team_id` (`fallback`). This is recorded as an attempt (`ai_classification_attempted_at`, `ai_attempted_message_id`), not a classification: the model is not called again for the same conversation content, but new customer content triggers a fresh attempt.
- After tagging, the classifier pushes the conversation tags to the linked GitLab/GitHub issue as **additional** labels (existing issue labels are kept). Assignee write-back is not implemented: mapping LibreDesk agents to GitLab/GitHub accounts needs an explicit account mapping that does not exist yet.
- Permission boundary: category tags, the marker tag, the SLA policy and the fallback team are all configured on the assistant (guarded by `ai:manage`) and wired by an automation rule (guarded by `automations:manage`). The classifier only ever applies those configured values, never arbitrary input. Tagging therefore runs under `conversations:update_tags`, and the manual classify endpoint requires `conversations:update_tags`, `conversations:update_priority` and `conversations:update_team_assignee`; creating the preconfigured tag names does not bypass the separate `tags:manage` permission.
- The private note is written with `SendPrivateNote`, so `first_reply_at` is untouched.
- Manual reclassification: `POST /api/v1/conversations/{uuid}/classify` (optional `{"assistant_id": N}`) and **Classify with AI** in the conversation's more-actions menu. Without an explicit assistant it reuses the one recorded in `ai_assistant_id`, then the only enabled classification assistant. The endpoint requires the conversation to be accessible and the actor to hold `conversations:update_team_assignee`, `conversations:update_priority` and `conversations:update_tags`, because classification changes all three as the system user.
- The assistant test tab classifies a sample message without side effects (`POST /api/v1/ai/assistants/{id}/classify-preview`) and shows the category, confidence, reason and whether the routing would be applied.
- Classifier settings live on the assistant: `min_confidence`, `low_confidence_action`, `fallback_team_id`, `classification_tag`. The old `ai.classification.*` settings and the standalone **Admin → AI → Classification** page are gone.

### Phase 3 — Native GitLab/GitHub integration

Goal: move adapter integration logic into the forked Go code.

Scope:

- Implement GitLab client:
  - create issue
  - list notes
  - create comment
  - close issue if configured
- Implement GitHub client:
  - list repository issues
  - create LibreDesk tickets from GitHub issues
  - write LibreDesk replies back
  - sync GitHub comments into LibreDesk private notes
- Redaction service:
  - port regex rules
  - support optional AI redaction
  - keep redaction audit notes
- Replace `state.json` with database tables, for example:
  - `integration_gitlab_issue_map`
  - `integration_github_issue_map`
  - `integration_sla_notifications`
  - `integration_processed_events`

Recommended approach:

- First move the easy clients and redaction into Go.
- Keep the Python adapter deployable during a transition period.
- Do not copy the adapter's self-polling of LibreDesk API into the main process; use internal functions/models instead.

Acceptance criteria:

- GitLab/GitHub sync works without a separate adapter container.
- State survives restarts and is stored in PostgreSQL.
- Redaction behavior is equivalent to the current `bridge.py`.
- Migration from existing `state.json` is supported.

### Phase 4 — Event-driven integration

Goal: reduce polling and latency.

Scope:

- Trigger integration work on native events:
  - conversation created
  - tags changed
  - status changed
  - message created
  - SLA warning/breach
- Use an internal event bus or extend the existing webhook/automation event mechanism.
- Keep periodic reconciliation only for GitHub/GitLab baseline imports and missed events.

Acceptance criteria:

- A newly tagged `转研发` ticket creates a GitLab issue without waiting for the next 60-second poll.
- SLA warnings/breaches penetrate to GitLab issues reliably.
- Missed events are reconciled by periodic scans.

### Implementation status (Phases 3 and 4)

Implemented in `internal/integration`:

- `gitlab.go` / `github.go`: API clients for issue creation, note and comment listing, comment creation, issue state reads, and label updates.
- `redact.go`: the `bridge.py` rules (IPv4/IPv6, emails, phone numbers, ID numbers, internal hosts, credentials, URL credentials, configured terms) plus the optional OpenAI-compatible AI pass and its re-check. Redaction can be disabled in the UI; it is enabled by default.
- `sync.go` / `github_sync.go`: GitLab ticket creation from the trigger tag, note import, close mirroring and SLA reminders; GitHub issue import, reply push-back and comment import.
- `store.go` + `queries.sql`: PostgreSQL state replacing `state.json` — `integration_gitlab_issues`, `integration_github_issues`, `integration_github_repos`, `integration_sla_notices`.
- Event-driven triggering: `webhook.Manager.Subscribe` notifies the integration worker on `conversation.created`, `conversation.tags_changed`, `conversation.status_changed` and `message.created`, so tagging a conversation creates the GitLab issue immediately. The periodic pass remains as reconciliation.
- Inbound webhooks: `POST /webhooks/integrations/gitlab` (verified with the `X-Gitlab-Token` header) imports issue notes and mirrors issue closes; `POST /webhooks/integrations/github` (verified with the HMAC-SHA256 `X-Hub-Signature-256` header) imports new issues and issue comments. Both secrets are configured in **Admin → Integrations**. Without webhooks the periodic pass still picks up inbound changes.
- Migration: conversations carrying the adapter's `gitlab_issue` / `github_issue` + `github_repo` + `github_issue_number` custom attributes are adopted automatically. Cursors start at the current head (latest note/comment/outgoing message), so history is not replayed.
- Label write-back: `integration.Manager.PushConversationLabels` merges conversation tags into the linked issue's labels (GitLab `add_labels`, GitHub fetch-then-PATCH). AI classification calls it after tagging, so the issue reflects the category without a separate adapter step.
- Idempotent imports: GitHub issue import claims the mapping row atomically (`INSERT ... ON CONFLICT DO NOTHING`) before creating the conversation; GitLab issue creation writes a local pending row (`issue_iid = 0`) before calling the API. Both claims carry a token and a 15-minute lease. A claim left by a crashed process is taken over by the next pass: GitHub retries the import, GitLab looks the issue up by its `[LibreDesk #ref]` title and adopts it instead of creating a duplicate. Baselines (rows without a claim token) are never taken over.
- Sync work is serialised per issue (and per conversation) instead of with one global lock, so a slow reconciliation pass never blocks inbound webhooks for unrelated issues. GitLab note cursors only advance past a note that was imported or explicitly ignored; a failed import stops the pass and is retried next cycle.

All configuration lives under `integration.*` settings and is editable in **Admin → Integrations**.

### Phase 5 — Remove adapter dependency

Goal: retire `bridge.py`.

Tasks:

- Verify all production workflows have native equivalents.
- Add migration tooling for `state.json`.
- Keep adapter image available as rollback for one release cycle.
- Remove adapter service from production compose after validation.

Acceptance criteria:

- Production no longer depends on `libredesk_adapter`.
- All configuration is available in the web UI.
- Rollback procedure is documented.

---

## 5. Implementation Notes

### 5.1 Do not use built-in AI Assistant for classification

Built-in AI Assistant behavior in the source:

- It only runs when `assigned_user_id` points to an AI assistant user.
- It replies to customers using tools and the knowledge base.
- It hands off to a fallback team when it cannot help.

This is not suitable for silent classification. Implement classification as a separate action/service.

### 5.2 Team assignment applies team SLA

`UpdateConversationTeamAssignee()` calls `applyTeamSLA()` when the team changes. Therefore AI classification should assign the team first, then apply a different SLA only if the classifier's SLA differs from the team default.

### 5.3 Avoid duplicate classification

Use both a tag marker and a custom-attribute marker:

- tag: `自动化分类`
- custom attribute: `ai_category`

Skip classification if either marker indicates the conversation was already processed.

### 5.4 GitHub TLS

Current production uses `GITHUB_TLS_INSECURE=1` because `api.github.com` is intercepted by an internal TLS device with a self-signed certificate.

Preferred long-term fix:

- obtain the internal CA
- configure a CA bundle in UI settings
- remove insecure mode

### 5.5 Dockerfile split

Current fork layout:

- `Dockerfile` — original upstream-style Dockerfile, expects a prebuilt binary.
- `Dockerfile.release` — standalone multi-stage build with frontend assets and stuffbin embedding.
- `.dockerignore` — excludes build junk but keeps the prebuilt `libredesk` binary for the original Dockerfile.

Keep this split.

---

## 6. Recommended Immediate Next Step

Start with Phase 1: configuration UI integration. It solves the stated maintenance pain directly and creates a clean place to configure Phase 2's AI classifier.

Do not start by translating all of `bridge.py` to Go. That would preserve the worst part of the adapter design — polling and `state.json` — inside the main application.
