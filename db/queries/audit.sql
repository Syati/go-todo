-- name: RecordAuditEvent :exec
INSERT INTO audit_events(actor_admin_id, action, target_type, target_id, previous_role, new_role)
VALUES ($1, $2, $3, $4, $5, $6);
