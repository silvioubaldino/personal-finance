CREATE TABLE mcp_writes (
  id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id       VARCHAR NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  connection_id UUID NOT NULL REFERENCES oauth_connections(id) ON DELETE CASCADE,
  tool          TEXT NOT NULL,
  args          JSONB NOT NULL,
  summary       TEXT NOT NULL,
  changes       JSONB NOT NULL DEFAULT '[]'::jsonb,
  effects       JSONB NOT NULL DEFAULT '[]'::jsonb,
  warnings      JSONB NOT NULL DEFAULT '[]'::jsonb,
  before        JSONB,
  after         JSONB,
  entity_ids    UUID[] NOT NULL DEFAULT '{}',
  app_url       TEXT NOT NULL DEFAULT '',
  status        TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'committed', 'expired')),
  expires_at    TIMESTAMPTZ NOT NULL,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  committed_at  TIMESTAMPTZ
);
CREATE INDEX idx_mcp_writes_connection ON mcp_writes(connection_id, committed_at DESC);
CREATE INDEX idx_mcp_writes_user_status ON mcp_writes(user_id, status, committed_at);
CREATE INDEX idx_mcp_writes_expires ON mcp_writes(expires_at) WHERE status = 'pending';
