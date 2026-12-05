ALTER TABLE customers ALTER COLUMN license_valid_until DROP NOT NULL;
INSERT INTO customers (id,name,active,license_valid_until)
SELECT id::text,first_name || ' ' || last_name,true,NULL FROM customer_accounts
ON CONFLICT (id) DO NOTHING;
