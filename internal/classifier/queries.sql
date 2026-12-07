-- name: ensure-tag
INSERT INTO tags (name) VALUES ($1) ON CONFLICT (name) DO NOTHING;

-- name: all-teams
SELECT id, name FROM teams ORDER BY name;

-- name: all-sla-policies
SELECT id, name FROM sla_policies ORDER BY name;

-- name: all-priorities
SELECT id, name FROM conversation_priorities ORDER BY name;

-- name: tag-names
SELECT name FROM tags ORDER BY name LIMIT $1;
