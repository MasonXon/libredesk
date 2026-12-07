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

-- name: routing-agents
-- Enabled agents with the teams they belong to and their current open load.
SELECT u.id,
       TRIM(CONCAT(u.first_name, ' ', COALESCE(u.last_name, ''))) AS name,
       u.availability_status,
       COALESCE(t.team_ids, '{}'::bigint[]) AS team_ids,
       COALESCE(w.open_count, 0) AS open_count
FROM users u
LEFT JOIN LATERAL (
    SELECT array_agg(tm.team_id) AS team_ids FROM team_members tm WHERE tm.user_id = u.id
) t ON TRUE
LEFT JOIN LATERAL (
    SELECT COUNT(*) AS open_count
    FROM conversations c
    JOIN conversation_statuses cs ON cs.id = c.status_id
    WHERE c.assigned_user_id = u.id AND cs.category IN ('open', 'waiting')
) w ON TRUE
WHERE u.type = 'agent' AND u.enabled AND u.deleted_at IS NULL
ORDER BY u.first_name, u.last_name, u.id;
