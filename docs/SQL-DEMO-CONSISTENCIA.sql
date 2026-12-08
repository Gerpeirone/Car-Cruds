-- Read-only inspection of the run printed by check-consistency.py.
-- psql requires: -v audit_prefix=proof-<run>-
\set ON_ERROR_STOP on
\pset pager off
BEGIN READ ONLY;

SELECT current_setting('transaction_isolation') AS isolation;

SELECT conname, pg_get_constraintdef(oid) AS definition
FROM pg_constraint
WHERE conrelid IN ('rental_agenda'::regclass, 'rental_idempotency'::regclass)
  AND contype IN ('x', 'p', 'f', 'u')
ORDER BY conname;

SELECT vehicle_id, count(*) AS historical_reservations,
       count(*) FILTER (WHERE status IN ('RESERVED','ACTIVE')) AS current_reservations
FROM rental_reservations
WHERE vehicle_id LIKE :'audit_prefix' || '%'
GROUP BY vehicle_id ORDER BY vehicle_id;

SELECT id, vehicle_id, customer_id, starts_on, ends_on, status
FROM rental_reservations
WHERE vehicle_id LIKE :'audit_prefix' || '%'
ORDER BY vehicle_id, starts_on;

SELECT vehicle_id, kind, reservation_id, period, occupied
FROM rental_agenda
WHERE vehicle_id LIKE :'audit_prefix' || '%'
ORDER BY vehicle_id, starts_on;

SELECT app, key, response_status, response_json->>'id' AS reservation_id,
       response_json->>'code' AS rejection
FROM rental_idempotency
WHERE key LIKE :'audit_prefix' || '%'
ORDER BY key, app;

SELECT count(*) AS overlaps_must_be_zero
FROM rental_agenda a JOIN rental_agenda b
  ON a.id < b.id AND a.vehicle_id = b.vehicle_id AND a.period && b.period
WHERE a.occupied AND b.occupied;

SELECT count(*) AS duplicate_keys_must_be_zero
FROM (
  SELECT app, operation, key FROM rental_idempotency
  GROUP BY app, operation, key HAVING count(*) > 1
) AS duplicated;

SELECT count(*) AS inconsistent_states_must_be_zero
FROM rental_reservations r JOIN rental_agenda a ON a.reservation_id = r.id
WHERE a.vehicle_id <> r.vehicle_id OR a.starts_on <> r.starts_on
   OR a.ends_on <> r.ends_on
   OR a.occupied <> (r.status IN ('RESERVED','ACTIVE'));

COMMIT;
