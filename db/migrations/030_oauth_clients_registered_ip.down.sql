DROP INDEX IF EXISTS idx_oauth_clients_registered_ip;

ALTER TABLE oauth_clients DROP COLUMN IF EXISTS registered_ip;
