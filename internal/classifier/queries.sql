-- name: ensure-tag
INSERT INTO tags (name) VALUES ($1) ON CONFLICT (name) DO NOTHING;
