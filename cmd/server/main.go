package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

 "golang.org/x/crypto/bcrypt"

	"github.com/Sajadmiri1387/darkoob-panel/internal/api"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	addr := env("HTTP_ADDR", ":8080")
	token := env("API_TOKEN", "")
	if token == "" || token == "replace-this-with-a-long-random-secret" {
		log.Fatal("API_TOKEN must be set to a strong random value")
	}
	dsn := env("DATABASE_URL", "")
	if dsn == "" { log.Fatal("DATABASE_URL must be set") }

	db, err := sql.Open("pgx", dsn)
	if err != nil { log.Fatalf("open database: %v", err) }
	defer db.Close()
	db.SetMaxOpenConns(15)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30*time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil { log.Fatalf("database unavailable: %v", err) }
	if err := migrate(ctx, db); err != nil { log.Fatalf("database migration failed: %v", err) }
	if err := ensureOwner(ctx, db, env("OWNER_EMAIL", ""), env("OWNER_PASSWORD", "")); err != nil { log.Fatalf("owner bootstrap failed: %v", err) }

	handler := api.New(db, token, env("CORS_ORIGIN", "http://localhost:5173"))
	srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5*time.Second, ReadTimeout: 10*time.Second, WriteTimeout: 15*time.Second, IdleTimeout: 60*time.Second}
	log.Printf("Darkoob Panel API listening on %s", addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) { log.Fatal(err) }
}

func migrate(ctx context.Context, db *sql.DB) error {
	const migration = `
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE TABLE IF NOT EXISTS users (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), email TEXT NOT NULL UNIQUE,
 password_hash TEXT NOT NULL, role TEXT NOT NULL CHECK (role IN ('owner','admin','operator','viewer')),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS nodes (
 id TEXT PRIMARY KEY, name TEXT NOT NULL, public_address INET, os TEXT, architecture TEXT,
 status TEXT NOT NULL DEFAULT 'pending', agent_version TEXT, last_seen_at TIMESTAMPTZ,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS node_credentials (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
 credential_fingerprint TEXT NOT NULL UNIQUE, encrypted_secret BYTEA, revoked_at TIMESTAMPTZ,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS tunnels (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), name TEXT NOT NULL, engine TEXT NOT NULL,
 status TEXT NOT NULL DEFAULT 'draft', config JSONB NOT NULL DEFAULT '{}'::jsonb,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS tunnel_endpoints (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), tunnel_id UUID NOT NULL REFERENCES tunnels(id) ON DELETE CASCADE,
 node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE RESTRICT,
 side TEXT NOT NULL CHECK (side IN ('local','remote')), address INET, port INTEGER CHECK (port BETWEEN 1 AND 65535)
);
CREATE TABLE IF NOT EXISTS events (
 id BIGSERIAL PRIMARY KEY, severity TEXT NOT NULL DEFAULT 'info', event_type TEXT NOT NULL,
 node_id TEXT REFERENCES nodes(id) ON DELETE SET NULL, payload JSONB NOT NULL DEFAULT '{}'::jsonb,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_nodes_last_seen ON nodes(last_seen_at DESC);
CREATE INDEX IF NOT EXISTS idx_events_created_at ON events(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_tunnels_status ON tunnels(status);CREATE TABLE IF NOT EXISTS tunnel_pairings (
 tunnel_id UUID PRIMARY KEY REFERENCES tunnels(id) ON DELETE CASCADE,
 code_hash TEXT NOT NULL UNIQUE,
 expires_at TIMESTAMPTZ NOT NULL,
 used_at TIMESTAMPTZ,
 paired_node_id TEXT REFERENCES nodes(id) ON DELETE SET NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_tunnel_pairings_expiry ON tunnel_pairings(expires_at);
CREATE TABLE IF NOT EXISTS enrollment_tokens (id BIGSERIAL PRIMARY KEY, token_hash TEXT NOT NULL UNIQUE, expires_at TIMESTAMPTZ NOT NULL, used_at TIMESTAMPTZ, created_at TIMESTAMPTZ NOT NULL DEFAULT now());
ALTER TABLE enrollment_tokens ADD COLUMN IF NOT EXISTS node_id TEXT REFERENCES nodes(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_enrollment_tokens_node ON enrollment_tokens(node_id);
CREATE INDEX IF NOT EXISTS idx_enrollment_tokens_expiry ON enrollment_tokens(expires_at);
CREATE TABLE IF NOT EXISTS agent_tokens (id BIGSERIAL PRIMARY KEY, node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE, token_hash TEXT NOT NULL UNIQUE, revoked_at TIMESTAMPTZ, created_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE INDEX IF NOT EXISTS idx_agent_tokens_node ON agent_tokens(node_id);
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


ALTER TABLE node_commands DROP CONSTRAINT IF EXISTS node_commands_command_type_check;
ALTER TABLE node_commands ADD CONSTRAINT node_commands_command_type_check CHECK (command_type IN ('health_probe','gre_apply','gre_verify','gre_rollback','gre_route_apply','gre_route_remove','gre_route_failover_check','inbound_policy_route_apply','inbound_policy_route_remove','inbound_policy_route_failover_check','wireguard_prepare','wireguard_apply','wireguard_verify','wireguard_rollback','tcp_forward_apply','tcp_forward_rollback'));
CREATE TABLE IF NOT EXISTS node_metrics (id BIGSERIAL PRIMARY KEY,node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,cpu_percent DOUBLE PRECISION NOT NULL DEFAULT 0,memory_total_bytes BIGINT NOT NULL DEFAULT 0,memory_used_bytes BIGINT NOT NULL DEFAULT 0,network_rx_bytes BIGINT NOT NULL DEFAULT 0,network_tx_bytes BIGINT NOT NULL DEFAULT 0,recorded_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE INDEX IF NOT EXISTS idx_node_metrics_latest ON node_metrics(node_id,recorded_at DESC);
CREATE TABLE IF NOT EXISTS admin_sessions (
 id BIGSERIAL PRIMARY KEY,
 user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 token_hash TEXT NOT NULL UNIQUE,
 expires_at TIMESTAMPTZ NOT NULL,
 revoked_at TIMESTAMPTZ,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_admin_sessions_user ON admin_sessions(user_id);
CREATE TABLE IF NOT EXISTS panel_license (
 singleton BOOLEAN PRIMARY KEY DEFAULT true CHECK (singleton=true),
 installation_id UUID NOT NULL DEFAULT gen_random_uuid(),
 license_id TEXT,
 license_payload BYTEA,
 license_signature BYTEA,
 expires_at TIMESTAMPTZ,
 activated_at TIMESTAMPTZ
);
INSERT INTO panel_license(singleton) VALUES(true) ON CONFLICT(singleton) DO NOTHING;
CREATE TABLE IF NOT EXISTS panel_settings (singleton BOOLEAN PRIMARY KEY DEFAULT true CHECK(singleton=true),product_name TEXT NOT NULL DEFAULT 'پنل دارکوب',updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE TABLE IF NOT EXISTS saanei_panels (id UUID PRIMARY KEY DEFAULT gen_random_uuid(),name TEXT NOT NULL,base_url TEXT NOT NULL,username TEXT NOT NULL,password_ciphertext BYTEA NOT NULL,last_status TEXT NOT NULL DEFAULT 'unknown' CHECK(last_status IN ('unknown','online','offline')),last_checked_at TIMESTAMPTZ,created_at TIMESTAMPTZ NOT NULL DEFAULT now(),updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE INDEX IF NOT EXISTS idx_saanei_panels_name ON saanei_panels(name);
ALTER TABLE saanei_panels ADD COLUMN IF NOT EXISTS auth_mode TEXT NOT NULL DEFAULT 'password';
ALTER TABLE saanei_panels ADD COLUMN IF NOT EXISTS node_id TEXT REFERENCES nodes(id) ON DELETE SET NULL;
ALTER TABLE saanei_panels DROP CONSTRAINT IF EXISTS saanei_panels_auth_mode_check;
ALTER TABLE saanei_panels ADD CONSTRAINT saanei_panels_auth_mode_check CHECK(auth_mode IN ('password','api_token'));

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
CREATE UNIQUE INDEX IF NOT EXISTS idx_partner_saanei_panel_exclusive ON partner_resource_access(resource_id) WHERE resource_type='saanei_panel';
ALTER TABLE tunnels ADD COLUMN IF NOT EXISTS owner_user_id UUID REFERENCES users(id) ON DELETE SET NULL;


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
ALTER TABLE partner_ledger DROP CONSTRAINT IF EXISTS partner_ledger_entry_type_check;
ALTER TABLE partner_ledger ADD CONSTRAINT partner_ledger_entry_type_check CHECK(entry_type IN ('sale','adjustment','payout'));


CREATE TABLE IF NOT EXISTS cloudflare_connections (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 name TEXT NOT NULL,
 zone_id TEXT NOT NULL,
 domain TEXT NOT NULL,
 record_type TEXT NOT NULL CHECK(record_type IN ('A','AAAA')),
 proxied BOOLEAN NOT NULL DEFAULT false,
 token_ciphertext BYTEA NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(zone_id,domain,record_type)
);
ALTER TABLE partner_profiles ADD COLUMN IF NOT EXISTS quota_gb NUMERIC(18,3) NOT NULL DEFAULT 0 CHECK(quota_gb>=0);
ALTER TABLE partner_profiles ADD COLUMN IF NOT EXISTS used_gb NUMERIC(18,3) NOT NULL DEFAULT 0 CHECK(used_gb>=0);
ALTER TABLE partner_profiles ADD COLUMN IF NOT EXISTS user_quota INTEGER NOT NULL DEFAULT 0 CHECK(user_quota>=0);
ALTER TABLE partner_profiles ADD COLUMN IF NOT EXISTS used_users INTEGER NOT NULL DEFAULT 0 CHECK(used_users>=0);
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
CREATE TABLE IF NOT EXISTS saanei_inbound_policies (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 panel_id UUID NOT NULL REFERENCES saanei_panels(id) ON DELETE CASCADE,
 inbound_id BIGINT NOT NULL CHECK(inbound_id>0),
 inbound_tag TEXT NOT NULL,
 node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE RESTRICT,
 mode TEXT NOT NULL CHECK(mode IN ('direct','gre')),
 primary_tunnel_id UUID REFERENCES tunnels(id) ON DELETE RESTRICT,
 backup_tunnel_ids JSONB NOT NULL DEFAULT '[]'::jsonb CHECK(jsonb_typeof(backup_tunnel_ids)='array'),
 fwmark INTEGER CHECK(fwmark BETWEEN 53248 AND 53503),
 state TEXT NOT NULL DEFAULT 'draft' CHECK(state IN ('draft','applying','active','degraded','removing','failed')),
 xray_status TEXT NOT NULL DEFAULT 'not_applied',
 xray_error TEXT NOT NULL DEFAULT '',
 last_xray_check_at TIMESTAMPTZ,
 next_xray_check_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 agent_status TEXT NOT NULL DEFAULT 'not_applied',
 last_error TEXT NOT NULL DEFAULT '',
 health_state TEXT NOT NULL DEFAULT 'unknown',
 primary_recovery_count INTEGER NOT NULL DEFAULT 0 CHECK(primary_recovery_count BETWEEN 0 AND 3),
 last_active_tunnel_id UUID REFERENCES tunnels(id) ON DELETE SET NULL,
 last_health_check_at TIMESTAMPTZ,
 next_health_check_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(panel_id,inbound_id),
 CHECK((mode='direct' AND primary_tunnel_id IS NULL AND fwmark IS NULL AND backup_tunnel_ids='[]'::jsonb) OR (mode='gre' AND primary_tunnel_id IS NOT NULL AND fwmark IS NOT NULL))
);
ALTER TABLE saanei_inbound_policies ADD COLUMN IF NOT EXISTS xray_error TEXT NOT NULL DEFAULT '';
ALTER TABLE saanei_inbound_policies ADD COLUMN IF NOT EXISTS last_xray_check_at TIMESTAMPTZ;
ALTER TABLE saanei_inbound_policies ADD COLUMN IF NOT EXISTS next_xray_check_at TIMESTAMPTZ NOT NULL DEFAULT now();
ALTER TABLE saanei_inbound_policies ADD COLUMN IF NOT EXISTS health_state TEXT NOT NULL DEFAULT 'unknown';
ALTER TABLE saanei_inbound_policies ADD COLUMN IF NOT EXISTS primary_recovery_count INTEGER NOT NULL DEFAULT 0 CHECK(primary_recovery_count BETWEEN 0 AND 3);
ALTER TABLE saanei_inbound_policies ADD COLUMN IF NOT EXISTS last_active_tunnel_id UUID REFERENCES tunnels(id) ON DELETE SET NULL;
ALTER TABLE saanei_inbound_policies ADD COLUMN IF NOT EXISTS last_health_check_at TIMESTAMPTZ;
ALTER TABLE saanei_inbound_policies ADD COLUMN IF NOT EXISTS next_health_check_at TIMESTAMPTZ NOT NULL DEFAULT now();
CREATE UNIQUE INDEX IF NOT EXISTS idx_saanei_inbound_policy_node_mark ON saanei_inbound_policies(node_id,fwmark) WHERE fwmark IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_saanei_inbound_policy_panel ON saanei_inbound_policies(panel_id,created_at DESC);
INSERT INTO panel_settings(singleton,product_name) VALUES(true,'پنل دارکوب') ON CONFLICT(singleton) DO NOTHING;
`
	for _, statement := range strings.Split(migration, ";") {
		statement = strings.TrimSpace(statement)
		if statement == "" { continue }
		if _, err := db.ExecContext(ctx, statement); err != nil { return err }
	}
	return nil
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" { return v }
	return fallback
}


func ensureOwner(ctx context.Context, db *sql.DB, email, password string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" && password == "" { return nil }
	if email == "" || len(password) < 14 {
		return errors.New("set both OWNER_EMAIL and OWNER_PASSWORD; password must be at least 14 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil { return err }
	_, err = db.ExecContext(ctx, `INSERT INTO users(email,password_hash,role) VALUES($1,$2,'owner') ON CONFLICT(email) DO NOTHING`, email, string(hash))
	return err
}
