-- +goose Up
CREATE TABLE audit_events (
  id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  occurred_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
  actor_admin_id BIGINT NOT NULL REFERENCES admins(id) ON DELETE RESTRICT,
  action TEXT NOT NULL CHECK (action IN ('create', 'update', 'delete')),
  target_type TEXT NOT NULL CHECK (target_type IN ('admin', 'product', 'sku')),
  target_id BIGINT NOT NULL CHECK (target_id > 0),
  previous_role TEXT CHECK (previous_role IN ('operator', 'super_admin')),
  new_role TEXT CHECK (new_role IN ('operator', 'super_admin')),
  CHECK (
    (previous_role IS NULL AND new_role IS NULL)
    OR (target_type = 'admin' AND action = 'update' AND previous_role IS NOT NULL
        AND new_role IS NOT NULL AND previous_role <> new_role)
  )
);
CREATE INDEX audit_events_actor_idx ON audit_events(actor_admin_id);
CREATE INDEX audit_events_time_idx ON audit_events(occurred_at, id);

-- +goose Down
DROP TABLE audit_events;
