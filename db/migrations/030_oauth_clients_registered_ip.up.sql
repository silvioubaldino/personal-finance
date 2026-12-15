ALTER TABLE oauth_clients ADD COLUMN registered_ip TEXT;

CREATE INDEX idx_oauth_clients_registered_ip ON oauth_clients(registered_ip, created_at) WHERE registered_ip IS NOT NULL;
