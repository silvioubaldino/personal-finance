DROP TABLE IF EXISTS oauth_tokens;
DROP TABLE IF EXISTS oauth_authorization_requests;
DROP TABLE IF EXISTS oauth_connections;
DROP TABLE IF EXISTS oauth_clients;
ALTER TABLE users DROP COLUMN IF EXISTS mcp_enabled;
