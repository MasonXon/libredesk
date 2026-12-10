-- name: get-webhooks-compact
SELECT id, name FROM webhooks ORDER BY name;

-- name: get-all-webhooks
SELECT
    id,
    created_at,
    updated_at,
    name,
    url,
    events,
    secret,
    is_active
FROM
    webhooks
ORDER BY created_at DESC;

-- name: get-webhook
SELECT
    id,
    created_at,
    updated_at,
    name,
    url,
    events,
    secret,
    is_active
FROM
    webhooks
WHERE
    id = $1;

-- name: get-webhook-secret
SELECT
    secret
FROM
    webhooks
WHERE
    id = $1;

-- name: get-active-webhooks
SELECT
    id,
    created_at,
    updated_at,
    name,
    url,
    events,
    secret,
    is_active
FROM
    webhooks
WHERE
    is_active = true
ORDER BY created_at DESC;

-- name: get-webhooks-by-event
SELECT
    id,
    created_at,
    updated_at,
    name,
    url,
    events,
    secret,
    is_active
FROM
    webhooks
WHERE
    is_active = true AND
    $1 = ANY(events);

-- name: insert-webhook
INSERT INTO
    webhooks (name, url, events, secret, is_active)
VALUES
    ($1, $2, $3, $4, $5)
RETURNING *;

-- name: update-webhook
UPDATE
    webhooks
SET
    name = $2,
    url = $3,
    events = $4,
    secret = $5,
    is_active = $6,
    updated_at = NOW()
WHERE
    id = $1
RETURNING *;

-- name: delete-webhook
DELETE FROM
    webhooks
WHERE
    id = $1;

-- name: toggle-webhook
UPDATE
    webhooks
SET
    is_active = NOT is_active,
    updated_at = NOW()
WHERE
    id = $1
RETURNING *;

-- name: insert-webhook-delivery
INSERT INTO webhook_deliveries (delivery_id, webhook_id, event, body)
VALUES
    ($1, $2, $3, $4)
RETURNING id;

-- name: insert-event-webhook-deliveries
INSERT INTO webhook_deliveries (delivery_id, webhook_id, event, body)
SELECT
    gen_random_uuid(), webhooks.id, $1::webhook_event, $2
FROM
    webhooks
WHERE
    is_active = true AND
    $1::webhook_event = ANY(events)
RETURNING id, delivery_id, webhook_id;

-- name: claim-webhook-delivery
UPDATE
    webhook_deliveries
SET
    next_attempt_at = NOW() + INTERVAL '2 minutes',
    updated_at = NOW()
WHERE
    id = $1 AND
    delivered_at IS NULL AND
    failed_at IS NULL AND
    next_attempt_at <= NOW()
RETURNING attempt;

-- name: claim-due-webhook-deliveries
WITH due AS (
    SELECT id
    FROM webhook_deliveries
    WHERE
        delivered_at IS NULL AND
        failed_at IS NULL AND
        next_attempt_at <= NOW()
    ORDER BY next_attempt_at, id
    LIMIT $1
    FOR UPDATE SKIP LOCKED
)
UPDATE
    webhook_deliveries d
SET
    next_attempt_at = NOW() + INTERVAL '2 minutes',
    updated_at = NOW()
FROM due
WHERE d.id = due.id
RETURNING d.id, d.delivery_id, d.webhook_id, d.event, d.body, d.attempt;

-- name: mark-webhook-delivery-succeeded
UPDATE
    webhook_deliveries
SET
    delivered_at = NOW(),
    attempt = $2,
    updated_at = NOW()
WHERE
    id = $1;

-- name: reschedule-webhook-delivery
UPDATE
    webhook_deliveries
SET
    attempt = $2,
    next_attempt_at = NOW() + make_interval(secs => $3),
    updated_at = NOW()
WHERE
    id = $1;

-- name: fail-webhook-delivery
UPDATE
    webhook_deliveries
SET
    failed_at = NOW(),
    attempt = $2,
    updated_at = NOW()
WHERE
    id = $1;

-- name: delete-old-webhook-deliveries
DELETE FROM
    webhook_deliveries
WHERE
    created_at < NOW() - INTERVAL '30 days' AND
    (delivered_at IS NOT NULL OR failed_at IS NOT NULL);
