-- name: ensure-tag
INSERT INTO tags (name) VALUES ($1) ON CONFLICT (name) DO NOTHING;

-- name: team-names
SELECT id, name FROM teams WHERE id = ANY($1);

-- name: sla-policy-names
SELECT id, name FROM sla_policies WHERE id = ANY($1);

-- name: priority-names
SELECT id, name FROM conversation_priorities WHERE id = ANY($1);

-- name: tag-names
SELECT name FROM tags ORDER BY name LIMIT $1;
