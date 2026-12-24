-- name: get-default-feishu-app
SELECT
    id,
    created_at,
    updated_at,
    name,
    app_id,
    app_secret,
    base_url,
    enabled,
    is_default
FROM feishu_apps
WHERE is_default = true
ORDER BY id
LIMIT 1;

-- name: get-feishu-app
SELECT
    id,
    created_at,
    updated_at,
    name,
    app_id,
    app_secret,
    base_url,
    enabled,
    is_default
FROM feishu_apps
WHERE id = $1;

-- name: insert-feishu-app
INSERT INTO feishu_apps (name, app_id, app_secret, base_url, enabled, is_default)
VALUES ($1, $2, $3, $4, $5, true)
RETURNING id, created_at, updated_at, name, app_id, app_secret, base_url, enabled, is_default;

-- name: update-feishu-app
UPDATE feishu_apps
SET
    name = $2,
    app_id = $3,
    app_secret = $4,
    base_url = $5,
    enabled = $6,
    updated_at = NOW()
WHERE id = $1
RETURNING id, created_at, updated_at, name, app_id, app_secret, base_url, enabled, is_default;

-- name: get-feishu-binding
SELECT
    id,
    created_at,
    updated_at,
    user_id,
    app_id,
    open_id,
    union_id,
    feishu_user_id,
    tenant_key,
    display_name,
    avatar_url
FROM feishu_user_bindings
WHERE user_id = $1 AND app_id = $2;

-- name: get-feishu-binding-by-user
SELECT
    b.id,
    b.created_at,
    b.updated_at,
    b.user_id,
    b.app_id,
    b.open_id,
    b.union_id,
    b.feishu_user_id,
    b.tenant_key,
    b.display_name,
    b.avatar_url
FROM feishu_user_bindings b
JOIN feishu_apps a ON a.id = b.app_id
WHERE b.user_id = $1 AND a.is_default = true
ORDER BY a.id
LIMIT 1;

-- name: upsert-feishu-binding
INSERT INTO feishu_user_bindings (
    user_id,
    app_id,
    open_id,
    union_id,
    feishu_user_id,
    tenant_key,
    display_name,
    avatar_url
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (user_id, app_id) DO UPDATE SET
    open_id = EXCLUDED.open_id,
    union_id = EXCLUDED.union_id,
    feishu_user_id = EXCLUDED.feishu_user_id,
    tenant_key = EXCLUDED.tenant_key,
    display_name = EXCLUDED.display_name,
    avatar_url = EXCLUDED.avatar_url,
    updated_at = NOW()
RETURNING
    id,
    created_at,
    updated_at,
    user_id,
    app_id,
    open_id,
    union_id,
    feishu_user_id,
    tenant_key,
    display_name,
    avatar_url;

-- name: delete-feishu-binding
DELETE FROM feishu_user_bindings
WHERE user_id = $1 AND app_id = $2;

-- name: delete-feishu-notification-queue-for-binding
DELETE FROM feishu_notification_queue
WHERE user_id = $1 AND app_id = $2;

-- name: enqueue-feishu-notification
INSERT INTO feishu_notification_queue (
    user_id,
    app_id,
    notification_type,
    title,
    body,
    link_url
)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id;

-- name: claim-due-feishu-notifications
WITH due AS (
    SELECT id
    FROM feishu_notification_queue
    WHERE send_at <= NOW() AND attempts < $2
    ORDER BY send_at, id
    LIMIT $1
    FOR UPDATE SKIP LOCKED
)
UPDATE feishu_notification_queue AS q
SET send_at = $3, updated_at = NOW()
FROM due
WHERE q.id = due.id
RETURNING
    q.id,
    q.created_at,
    q.updated_at AS claimed_at,
    q.user_id,
    q.app_id,
    q.notification_type,
    q.title,
    q.body,
    q.link_url,
    q.attempts,
    q.send_at,
    q.last_error;

-- name: delete-claimed-feishu-notification
DELETE FROM feishu_notification_queue
WHERE id = $1 AND updated_at = $2;

-- name: retry-claimed-feishu-notification
UPDATE feishu_notification_queue
SET
    attempts = attempts + 1,
    send_at = $2,
    last_error = $3,
    updated_at = NOW()
WHERE id = $1 AND updated_at = $4;

-- name: fail-claimed-feishu-notification
UPDATE feishu_notification_queue
SET
    attempts = $2,
    last_error = $3,
    updated_at = NOW()
WHERE id = $1 AND updated_at = $4;

-- name: delete-old-feishu-notifications
DELETE FROM feishu_notification_queue
WHERE created_at < NOW() - INTERVAL '30 days';
