CREATE TABLE mcp_agent_clients (
    id uuid PRIMARY KEY,
    label text NOT NULL,
    token_hash text UNIQUE NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    revoked_at timestamptz
);

CREATE TABLE mcp_agent_workspaces (
    id uuid PRIMARY KEY REFERENCES chat_sessions(id) ON DELETE CASCADE,
    client_id uuid NOT NULL REFERENCES mcp_agent_clients(id),
    request_id uuid UNIQUE NOT NULL REFERENCES chat_requests(id) ON DELETE CASCADE
);
CREATE INDEX mcp_agent_workspaces_client ON mcp_agent_workspaces(client_id);

CREATE TABLE mcp_agent_calls (
    id uuid PRIMARY KEY REFERENCES wf_runs(id) ON DELETE CASCADE,
    workspace_id uuid NOT NULL REFERENCES mcp_agent_workspaces(id) ON DELETE CASCADE,
    call_key text NOT NULL,
    tool_id text NOT NULL,
    fingerprint text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(workspace_id, call_key)
);
