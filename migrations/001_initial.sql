CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS users (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  email TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL,
  role TEXT NOT NULL CHECK (role IN ('owner','admin','operator','viewer')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS nodes (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  public_address INET,
  os TEXT,
  architecture TEXT,
  status TEXT NOT NULL DEFAULT 'pending',
  agent_version TEXT,
  last_seen_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS node_credentials (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
  credential_fingerprint TEXT NOT NULL UNIQUE,
  encrypted_secret BYTEA,
  revoked_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS tunnels (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name TEXT NOT NULL,
  engine TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'draft',
  config JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS tunnel_endpoints (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  tunnel_id UUID NOT NULL REFERENCES tunnels(id) ON DELETE CASCADE,
  node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE RESTRICT,
  side TEXT NOT NULL CHECK (side IN ('local','remote')),
  address INET,
  port INTEGER CHECK (port BETWEEN 1 AND 65535)
);

CREATE TABLE IF NOT EXISTS events (
  id BIGSERIAL PRIMARY KEY,
  severity TEXT NOT NULL DEFAULT 'info',
  event_type TEXT NOT NULL,
  node_id TEXT REFERENCES nodes(id) ON DELETE SET NULL,
  payload JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_nodes_last_seen ON nodes(last_seen_at DESC);
CREATE INDEX IF NOT EXISTS idx_events_created_at ON events(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_tunnels_status ON tunnels(status);

-- Per-node credentials and one-time enrollment tokens. Only token hashes are stored.

CREATE TABLE IF NOT EXISTS enrollment_tokens (
 id BIGSERIAL PRIMARY KEY,
 token_hash TEXT NOT NULL UNIQUE,
 expires_at TIMESTAMPTZ NOT NULL,
 used_at TIMESTAMPTZ,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_enrollment_tokens_expiry ON enrollment_tokens(expires_at);
CREATE TABLE IF NOT EXISTS agent_tokens (
 id BIGSERIAL PRIMARY KEY,
 node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
 token_hash TEXT NOT NULL UNIQUE,
 revoked_at TIMESTAMPTZ,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_agent_tokens_node ON agent_tokens(node_id);

 
-- Short-lived, single-use tunnel pairing codes. Only SHA-256 hashes are stored.
CREATE TABLE IF NOT EXISTS tunnel_pairings (
 tunnel_id UUID PRIMARY KEY REFERENCES tunnels(id) ON DELETE CASCADE,
 code_hash TEXT NOT NULL UNIQUE,
 expires_at TIMESTAMPTZ NOT NULL,
 used_at TIMESTAMPTZ,
 paired_node_id TEXT REFERENCES nodes(id) ON DELETE SET NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_tunnel_pairings_expiry ON tunnel_pairings(expires_at);


-- Authenticated, expiring, typed command queue for enrolled Agents.
CREATE TABLE IF NOT EXISTS node_commands (
 id BIGSERIAL PRIMARY KEY,
 node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
 command_type TEXT NOT NULL CHECK (command_type IN ('health_probe','gre_apply','gre_verify','gre_rollback','gre_route_apply','gre_route_remove','gre_route_failover_check','wireguard_prepare','wireguard_apply','wireguard_verify','wireguard_rollback','tcp_forward_apply','tcp_forward_rollback')),
 payload JSONB NOT NULL DEFAULT '{}'::jsonb,
 status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','leased','succeeded','failed','expired')),
 lease_token_hash TEXT,
 leased_at TIMESTAMPTZ,
 expires_at TIMESTAMPTZ NOT NULL,
 result JSONB NOT NULL DEFAULT '{}'::jsonb,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 completed_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_node_commands_poll ON node_commands(node_id,status,id);

-- Typed per-inbound policy route commands are accepted only by updated Agents.
ALTER TABLE node_commands DROP CONSTRAINT IF EXISTS node_commands_command_type_check;
ALTER TABLE node_commands ADD CONSTRAINT node_commands_command_type_check CHECK (command_type IN (
 'health_probe','gre_apply','gre_verify','gre_rollback','gre_route_apply','gre_route_remove',
 'gre_route_failover_check','inbound_policy_route_apply','inbound_policy_route_remove','inbound_policy_route_failover_check',
 'wireguard_prepare','wireguard_apply','wireguard_verify','wireguard_rollback',
 'tcp_forward_apply','tcp_forward_rollback'
));

CREATE INDEX IF NOT EXISTS idx_node_commands_expiry ON node_commands(expires_at);
CREATE TABLE IF NOT EXISTS tunnel_routes (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 tunnel_id UUID NOT NULL REFERENCES tunnels(id) ON DELETE CASCADE,
 node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
 destination_cidr CIDR NOT NULL,
 peer_ip INET NOT NULL,
 backup_tunnel_id UUID REFERENCES tunnels(id) ON DELETE SET NULL,
 backup_interface TEXT,
 backup_peer_ip INET,
 backup_paths JSONB NOT NULL DEFAULT '[]'::jsonb,
 active_tunnel_id UUID REFERENCES tunnels(id) ON DELETE SET NULL,
 failover_state TEXT NOT NULL DEFAULT 'primary' CHECK (failover_state IN ('primary','backup','both_down','degraded')),
 next_check_at TIMESTAMPTZ,
 last_check_at TIMESTAMPTZ,
 status TEXT NOT NULL DEFAULT 'applying' CHECK (status IN ('applying','active','removing','failed','degraded')),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(tunnel_id,node_id,destination_cidr)
);
CREATE INDEX IF NOT EXISTS idx_tunnel_routes_tunnel ON tunnel_routes(tunnel_id,created_at DESC);
DO $
BEGIN
 IF EXISTS (
  SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid=c.oid
  WHERE c.relname='idx_tunnel_routes_node_cidr' AND i.indisunique
 ) THEN
  EXECUTE 'DROP INDEX idx_tunnel_routes_node_cidr';
 END IF;
END $;
CREATE INDEX IF NOT EXISTS idx_tunnel_routes_node_cidr ON tunnel_routes(node_id,destination_cidr);
ALTER TABLE tunnel_routes ADD COLUMN IF NOT EXISTS backup_tunnel_id UUID REFERENCES tunnels(id) ON DELETE SET NULL;
ALTER TABLE tunnel_routes ADD COLUMN IF NOT EXISTS backup_paths JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE tunnel_routes ADD COLUMN IF NOT EXISTS backup_interface TEXT;
ALTER TABLE tunnel_routes ADD COLUMN IF NOT EXISTS backup_peer_ip INET;
UPDATE tunnel_routes SET backup_paths=jsonb_build_array(jsonb_build_object('tunnel_id',backup_tunnel_id::text,'interface',backup_interface,'peer_ip',host(backup_peer_ip))) WHERE backup_tunnel_id IS NOT NULL AND backup_paths='[]'::jsonb;
ALTER TABLE tunnel_routes ADD COLUMN IF NOT EXISTS active_tunnel_id UUID REFERENCES tunnels(id) ON DELETE SET NULL;
ALTER TABLE tunnel_routes ADD COLUMN IF NOT EXISTS failover_state TEXT NOT NULL DEFAULT 'primary';
ALTER TABLE tunnel_routes ADD COLUMN IF NOT EXISTS next_check_at TIMESTAMPTZ;
ALTER TABLE tunnel_routes ADD COLUMN IF NOT EXISTS last_check_at TIMESTAMPTZ;
ALTER TABLE tunnel_routes ADD COLUMN IF NOT EXISTS primary_reachable BOOLEAN;
ALTER TABLE tunnel_routes ADD COLUMN IF NOT EXISTS backup_reachable BOOLEAN;
ALTER TABLE tunnel_routes DROP CONSTRAINT IF EXISTS tunnel_routes_failover_state_check;
ALTER TABLE tunnel_routes ADD CONSTRAINT tunnel_routes_failover_state_check CHECK (failover_state IN ('primary','backup','both_down','degraded'));




-- Encrypted connections to one or more external 3X-UI / Saanei panels.
CREATE TABLE IF NOT EXISTS saanei_panels (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 name TEXT NOT NULL,
 base_url TEXT NOT NULL,
 username TEXT NOT NULL,
 password_ciphertext BYTEA NOT NULL,
 last_status TEXT NOT NULL DEFAULT 'unknown' CHECK(last_status IN ('unknown','online','offline')),
 last_checked_at TIMESTAMPTZ,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_saanei_panels_name ON saanei_panels(name);
ALTER TABLE saanei_panels ADD COLUMN IF NOT EXISTS auth_mode TEXT NOT NULL DEFAULT 'password';
ALTER TABLE saanei_panels ADD COLUMN IF NOT EXISTS node_id TEXT REFERENCES nodes(id) ON DELETE SET NULL;
ALTER TABLE saanei_panels DROP CONSTRAINT IF EXISTS saanei_panels_auth_mode_check;
ALTER TABLE saanei_panels ADD CONSTRAINT saanei_panels_auth_mode_check CHECK(auth_mode IN ('password','api_token'));


-- Partner accounts, quotas, and explicit resource grants.
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN ('owner','admin','operator','viewer','partner'));
CREATE TABLE IF NOT EXISTS partner_profiles (
 user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 display_name TEXT NOT NULL,
 enabled BOOLEAN NOT NULL DEFAULT true,
 max_nodes INTEGER NOT NULL DEFAULT 0 CHECK(max_nodes>=0),
 max_tunnels INTEGER NOT NULL DEFAULT 0 CHECK(max_tunnels>=0),
 credit_balance NUMERIC(18,2) NOT NULL DEFAULT 0 CHECK(credit_balance>=0),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS partner_resource_access (
 id BIGSERIAL PRIMARY KEY,
 partner_user_id UUID NOT NULL REFERENCES partner_profiles(user_id) ON DELETE CASCADE,
 resource_type TEXT NOT NULL CHECK(resource_type IN ('node','tunnel','saanei_panel')),
 resource_id TEXT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(partner_user_id,resource_type,resource_id)
);
CREATE INDEX IF NOT EXISTS idx_partner_resource_access_lookup ON partner_resource_access(partner_user_id,resource_type);
ALTER TABLE tunnels ADD COLUMN IF NOT EXISTS owner_user_id UUID REFERENCES users(id) ON DELETE SET NULL;

-- A Saanei panel is assigned to one partner at a time to prevent cross-partner client visibility.
CREATE UNIQUE INDEX IF NOT EXISTS idx_partner_saanei_panel_exclusive ON partner_resource_access(resource_id) WHERE resource_type='saanei_panel';

-- Partner billing, customer records, pricing and commission ledger.

ALTER TABLE partner_profiles ADD COLUMN IF NOT EXISTS commission_balance NUMERIC(18,2) NOT NULL DEFAULT 0 CHECK(commission_balance>=0);
CREATE TABLE IF NOT EXISTS partner_customers (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 partner_user_id UUID NOT NULL REFERENCES partner_profiles(user_id) ON DELETE CASCADE,
 name TEXT NOT NULL,
 phone TEXT NOT NULL DEFAULT '',
 email TEXT NOT NULL DEFAULT '',
 note TEXT NOT NULL DEFAULT '',
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_partner_customers_owner ON partner_customers(partner_user_id,created_at DESC);
CREATE TABLE IF NOT EXISTS partner_price_list (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 partner_user_id UUID NOT NULL REFERENCES partner_profiles(user_id) ON DELETE CASCADE,
 service_key TEXT NOT NULL,
 service_name TEXT NOT NULL,
 sale_price NUMERIC(18,2) NOT NULL CHECK(sale_price>=0),
 partner_cost NUMERIC(18,2) NOT NULL CHECK(partner_cost>=0 AND partner_cost<=sale_price),
 commission_rate NUMERIC(5,2) NOT NULL DEFAULT 100 CHECK(commission_rate>=0 AND commission_rate<=100),
 enabled BOOLEAN NOT NULL DEFAULT true,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(partner_user_id,service_key)
);
CREATE TABLE IF NOT EXISTS partner_sales (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 partner_user_id UUID NOT NULL REFERENCES partner_profiles(user_id) ON DELETE CASCADE,
 customer_id UUID NOT NULL REFERENCES partner_customers(id) ON DELETE RESTRICT,
 service_key TEXT NOT NULL,
 service_name TEXT NOT NULL,
 quantity INTEGER NOT NULL CHECK(quantity BETWEEN 1 AND 10000),
 sale_price NUMERIC(18,2) NOT NULL,
 partner_cost NUMERIC(18,2) NOT NULL,
 total_amount NUMERIC(18,2) NOT NULL,
 cost_amount NUMERIC(18,2) NOT NULL,
 commission_rate NUMERIC(5,2) NOT NULL,
 commission_amount NUMERIC(18,2) NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_partner_sales_owner_date ON partner_sales(partner_user_id,created_at DESC);
CREATE INDEX IF NOT EXISTS idx_partner_sales_customer ON partner_sales(customer_id,created_at DESC);
CREATE TABLE IF NOT EXISTS partner_ledger (
 id BIGSERIAL PRIMARY KEY,
 partner_user_id UUID NOT NULL REFERENCES partner_profiles(user_id) ON DELETE CASCADE,
 entry_type TEXT NOT NULL CHECK(entry_type IN ('sale','adjustment','payout')),
 wallet_delta NUMERIC(18,2) NOT NULL DEFAULT 0,
 commission_delta NUMERIC(18,2) NOT NULL DEFAULT 0,
 wallet_balance_after NUMERIC(18,2) NOT NULL,
 commission_balance_after NUMERIC(18,2) NOT NULL,
 description TEXT NOT NULL,
 reference_id UUID,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_partner_ledger_owner_date ON partner_ledger(partner_user_id,created_at DESC,id DESC);

-- Allow recording commission payouts in the audit ledger.
ALTER TABLE partner_ledger DROP CONSTRAINT IF EXISTS partner_ledger_entry_type_check;
ALTER TABLE partner_ledger ADD CONSTRAINT partner_ledger_entry_type_check CHECK(entry_type IN ('sale','adjustment','payout'));

-- Cloudflare DNS connections. API tokens are encrypted with the installation key.
CREATE TABLE IF NOT EXISTS cloudflare_connections (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 name TEXT NOT NULL,
 zone_id TEXT NOT NULL,
 domain TEXT NOT NULL,
 record_type TEXT NOT NULL CHECK(record_type IN ('A','AAAA')),
 proxied BOOLEAN NOT NULL DEFAULT false,
 token_ciphertext BYTEA NOT NULL,
 node_id TEXT REFERENCES nodes(id) ON DELETE SET NULL,
 last_ip TEXT NOT NULL DEFAULT '',
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(zone_id,domain,record_type)
);

-- Partner product allowances: 0 means unlimited; used_gb is provisioned quota, not live traffic.
ALTER TABLE partner_profiles ADD COLUMN IF NOT EXISTS quota_gb NUMERIC(18,3) NOT NULL DEFAULT 0 CHECK(quota_gb>=0);
ALTER TABLE partner_profiles ADD COLUMN IF NOT EXISTS used_gb NUMERIC(18,3) NOT NULL DEFAULT 0 CHECK(used_gb>=0);
ALTER TABLE partner_profiles ADD COLUMN IF NOT EXISTS user_quota INTEGER NOT NULL DEFAULT 0 CHECK(user_quota>=0);
ALTER TABLE partner_profiles ADD COLUMN IF NOT EXISTS used_users INTEGER NOT NULL DEFAULT 0 CHECK(used_users>=0);

-- One-time customer-facing tunnel sale activation codes.
CREATE TABLE IF NOT EXISTS tunnel_sale_codes (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 code_hash TEXT NOT NULL UNIQUE,
 panel_id UUID NOT NULL REFERENCES saanei_panels(id) ON DELETE RESTRICT,
 inbound_id BIGINT NOT NULL,
 total_gb NUMERIC(18,3) NOT NULL CHECK(total_gb>0),
 days INTEGER NOT NULL CHECK(days BETWEEN 1 AND 3650),
 limit_ip INTEGER NOT NULL DEFAULT 1 CHECK(limit_ip BETWEEN 0 AND 10000),
 flow TEXT NOT NULL DEFAULT '',
 status TEXT NOT NULL DEFAULT 'issued' CHECK(status IN ('issued','redeeming','redeemed','failed')),
 customer_name TEXT,
 client_email TEXT,
 expires_at TIMESTAMPTZ NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 redeemed_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_tunnel_sale_codes_status ON tunnel_sale_codes(status,expires_at,created_at DESC);

ALTER TABLE cloudflare_connections ADD COLUMN IF NOT EXISTS node_id TEXT REFERENCES nodes(id) ON DELETE SET NULL;
ALTER TABLE cloudflare_connections ADD COLUMN IF NOT EXISTS last_ip TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS partner_client_allocations (
 partner_user_id UUID NOT NULL REFERENCES partner_profiles(user_id) ON DELETE CASCADE,
 panel_id UUID NOT NULL REFERENCES saanei_panels(id) ON DELETE CASCADE,
 client_email TEXT NOT NULL,
 inbound_id BIGINT NOT NULL,
 allocated_gb NUMERIC(18,3) NOT NULL CHECK(allocated_gb>0),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY(panel_id,client_email),
 UNIQUE(partner_user_id,panel_id,client_email)
);
CREATE INDEX IF NOT EXISTS idx_partner_client_allocations_owner ON partner_client_allocations(partner_user_id,created_at DESC);

ALTER TABLE partner_client_allocations ADD COLUMN IF NOT EXISTS customer_name TEXT NOT NULL DEFAULT '';
