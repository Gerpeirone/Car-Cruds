ALTER TABLE customer_accounts ADD COLUMN IF NOT EXISTS dni text CHECK (dni ~ '^[0-9]{7,8}$');
ALTER TABLE customer_accounts ADD COLUMN IF NOT EXISTS phone text CHECK (phone ~ '^[+]?[0-9]{8,15}$');
CREATE UNIQUE INDEX IF NOT EXISTS customer_accounts_dni_key ON customer_accounts (dni);
ALTER TABLE customer_accounts DROP CONSTRAINT IF EXISTS customer_accounts_role_check;
ALTER TABLE customer_accounts ADD CONSTRAINT customer_accounts_role_check CHECK (role IN ('client', 'employee', 'admin'));
