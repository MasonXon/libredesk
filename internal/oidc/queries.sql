-- name: get-all-oidc
SELECT id, created_at, updated_at, name, provider_url, client_id, client_secret, enabled, enabled_for_portal, provider, logo_url, verify_email, require_approval FROM oidc ORDER BY updated_at DESC;

-- name: get-oidc
SELECT id, created_at, updated_at, name, provider_url, client_id, client_secret, enabled, enabled_for_portal, provider, logo_url, verify_email, require_approval FROM oidc WHERE id = $1;

-- name: insert-oidc
INSERT INTO oidc (name, provider, provider_url, client_id, client_secret, logo_url, verify_email, enabled_for_portal, require_approval)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, created_at, updated_at, name, provider_url, client_id, client_secret, enabled, enabled_for_portal, provider, logo_url, verify_email, require_approval;

-- name: update-oidc
UPDATE oidc
SET name = $2, provider = $3, provider_url = $4, client_id = $5, client_secret = $6, enabled = $7, logo_url = $8, verify_email = $9, enabled_for_portal = $10, require_approval = $11, updated_at = now()
WHERE id = $1
RETURNING id, created_at, updated_at, name, provider_url, client_id, client_secret, enabled, enabled_for_portal, provider, logo_url, verify_email, require_approval;

-- name: delete-oidc
DELETE FROM oidc WHERE id = $1;
