-- Per-inbound egress policy definitions. Draft records are never applied automatically.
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
