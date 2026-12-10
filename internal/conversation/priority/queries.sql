-- name: get-all
SELECT p.created_at, p.id, p.name, p.sla_policy_id, s.name AS sla_policy_name
FROM conversation_priorities p
LEFT JOIN sla_policies s ON s.id = p.sla_policy_id
ORDER BY p.id;

-- name: get
SELECT p.created_at, p.id, p.name, p.sla_policy_id, s.name AS sla_policy_name
FROM conversation_priorities p
LEFT JOIN sla_policies s ON s.id = p.sla_policy_id
WHERE p.id = $1;

-- name: get-by-name
SELECT p.created_at, p.id, p.name, p.sla_policy_id, s.name AS sla_policy_name
FROM conversation_priorities p
LEFT JOIN sla_policies s ON s.id = p.sla_policy_id
WHERE lower(p.name) = lower($1);

-- name: update-sla-policy
UPDATE conversation_priorities
SET sla_policy_id = $2, updated_at = NOW()
WHERE id = $1;
