-- AYD-008 F1: servidor de autorização OAuth 2.1 do MCP (portado do Rochatto, multiusuário).
-- Tokens e codes guardados só como hash SHA-256.

ALTER TABLE users ADD COLUMN IF NOT EXISTS mcp_enabled BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE oauth_clients (
  client_id     TEXT PRIMARY KEY,
  client_name   TEXT,
  redirect_uris TEXT[] NOT NULL,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  last_used_at  TIMESTAMPTZ
);

-- = McpConnection
CREATE TABLE oauth_connections (
  id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id      TEXT NOT NULL REFERENCES oauth_clients(client_id) ON DELETE CASCADE,
  user_id        VARCHAR NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  scopes         TEXT[] NOT NULL,
  resource       TEXT NOT NULL,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  last_used_at   TIMESTAMPTZ,
  revoked_at     TIMESTAMPTZ,
  revoked_reason TEXT CHECK (revoked_reason IN ('USER', 'TOKEN_REUSE', 'CODE_REUSE', 'CLIENT_REVOKE'))
);
CREATE INDEX idx_oauth_connections_client ON oauth_connections(client_id);
CREATE INDEX idx_oauth_connections_user ON oauth_connections(user_id);

CREATE TABLE oauth_authorization_requests (
  id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id        TEXT NOT NULL REFERENCES oauth_clients(client_id) ON DELETE CASCADE,
  redirect_uri     TEXT NOT NULL,
  state            TEXT NOT NULL,
  code_challenge   TEXT NOT NULL,
  scopes           TEXT[] NOT NULL,
  resource         TEXT NOT NULL,
  status           TEXT NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'APPROVED', 'DENIED')),
  code_hash        TEXT UNIQUE,
  code_expires_at  TIMESTAMPTZ,
  code_used_at     TIMESTAMPTZ,
  connection_id    UUID REFERENCES oauth_connections(id) ON DELETE CASCADE,
  expires_at       TIMESTAMPTZ NOT NULL,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_oauth_authreq_expires ON oauth_authorization_requests(expires_at);

CREATE TABLE oauth_tokens (
  id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  connection_id UUID NOT NULL REFERENCES oauth_connections(id) ON DELETE CASCADE,
  kind          TEXT NOT NULL CHECK (kind IN ('ACCESS', 'REFRESH')),
  token_hash    TEXT NOT NULL UNIQUE,
  -- NULL = scopes da conexão; preenchido quando o refresh reduz os scopes.
  scopes        TEXT[],
  expires_at    TIMESTAMPTZ NOT NULL,
  rotated_at    TIMESTAMPTZ,
  revoked_at    TIMESTAMPTZ,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_oauth_tokens_connection ON oauth_tokens(connection_id);
CREATE INDEX idx_oauth_tokens_expires ON oauth_tokens(expires_at);
