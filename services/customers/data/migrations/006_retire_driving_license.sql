-- Preserve the historical column and all existing values.
-- No active model, DTO, query or business rule consumes this field.
ALTER TABLE customers ALTER COLUMN license_valid_until DROP NOT NULL;
COMMENT ON COLUMN customers.license_valid_until IS
    'Historical data only. Driving-license management retired on 2026-12-06; not used by the application.';
