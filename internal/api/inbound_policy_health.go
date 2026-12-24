package api

import (
 "context"
 "encoding/json"
 "fmt"
)

func (s *Server) queueInboundPolicyHealthChecks(ctx context.Context) error {
 _,err:=s.db.ExecContext(ctx,`UPDATE saanei_inbound_policies p SET health_state='agent_offline',primary_recovery_count=0,last_error='Iran Agent heartbeat is stale; route state cannot currently be verified',next_health_check_at=now(),updated_at=now() FROM nodes n WHERE n.id=p.node_id AND p.state='active' AND p.mode='gre' AND (n.status<>'online' OR n.last_seen_at<=now()-interval '90 seconds') AND p.health_state IS DISTINCT FROM 'agent_offline'`)
 if err!=nil{return err}
 rows,err:=s.db.QueryContext(ctx,`SELECT p.id::text,p.node_id,p.primary_tunnel_id::text,p.backup_tunnel_ids,p.fwmark,COALESCE(p.last_active_tunnel_id::text,p.primary_tunnel_id::text),p.primary_recovery_count,COALESCE(n.agent_version,'')
 FROM saanei_inbound_policies p JOIN nodes n ON n.id=p.node_id
 WHERE p.state='active' AND p.mode='gre' AND p.next_health_check_at<=now()
 AND n.status='online' AND n.last_seen_at>now()-interval '90 seconds'
 AND NOT EXISTS(SELECT 1 FROM node_commands c WHERE c.command_type='inbound_policy_route_failover_check' AND c.payload->>'policy_id'=p.id::text AND c.status IN ('queued','leased'))
 ORDER BY p.next_health_check_at LIMIT 25`)
 if err!=nil{return err}
 type candidate struct{id,node,primary,lastActive,version string;backups []byte;mark int64;recoveryCount int}
 candidates:=make([]candidate,0)
 for rows.Next(){var v candidate;if err=rows.Scan(&v.id,&v.node,&v.primary,&v.backups,&v.mark,&v.lastActive,&v.recoveryCount,&v.version);err!=nil{rows.Close();return err};candidates=append(candidates,v)}
 if err=rows.Err();err!=nil{rows.Close();return err};rows.Close()
 for _,v:=range candidates {
  if !agentVersionAtLeast(v.version,"0.14.0"){_,_=s.db.ExecContext(ctx,"UPDATE saanei_inbound_policies SET health_state='agent_upgrade_required',last_error='Agent 0.14.0 or newer is required for per-inbound failover',next_health_check_at=now()+interval '30 seconds',updated_at=now() WHERE id=$1::uuid AND state='active'",v.id);continue}
  primary,err:=s.resolvePolicyTunnelForHealth(ctx,v.primary,v.node)
  if err!=nil { _,_=s.db.ExecContext(ctx,`UPDATE saanei_inbound_policies SET health_state='path_config_invalid',last_error=$2,next_health_check_at=now()+interval '30 seconds',updated_at=now() WHERE id=$1::uuid AND state='active'`,v.id,err.Error());continue }
  var backupIDs []string
  if json.Unmarshal(v.backups,&backupIDs)!=nil { _,_=s.db.ExecContext(ctx,`UPDATE saanei_inbound_policies SET health_state='path_config_invalid',last_error='Backup tunnel list is invalid',next_health_check_at=now()+interval '30 seconds',updated_at=now() WHERE id=$1::uuid`,v.id);continue }
  backupPaths:=make([]map[string]any,0,len(backupIDs))
  for _,backupID:=range backupIDs { path,e:=s.resolvePolicyTunnelForHealth(ctx,backupID,v.node);if e!=nil{continue};backupPaths=append(backupPaths,map[string]any{"tunnel_id":path.ID,"interface":path.Interface,"peer_ip":path.PeerIP}) }
  payload,_:=json.Marshal(map[string]any{"policy_id":v.id,"fwmark":v.mark,"primary_tunnel_id":primary.ID,"primary_interface":primary.Interface,"primary_peer_ip":primary.PeerIP,"backup_paths":backupPaths,"last_active_tunnel_id":v.lastActive,"primary_recovery_count":v.recoveryCount})
  tx,e:=s.db.BeginTx(ctx,nil);if e!=nil{return e}
  var state string
  e=tx.QueryRowContext(ctx,`SELECT state FROM saanei_inbound_policies WHERE id=$1::uuid FOR UPDATE`,v.id).Scan(&state)
  if e==nil&&state=="active" {
   var pending bool
   e=tx.QueryRowContext(ctx,`SELECT EXISTS(SELECT 1 FROM node_commands WHERE command_type='inbound_policy_route_failover_check' AND payload->>'policy_id'=$1 AND status IN ('queued','leased'))`,v.id).Scan(&pending)
   if e==nil&&!pending {
    _,e=tx.ExecContext(ctx,`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'inbound_policy_route_failover_check',$2::jsonb,'queued',now()+interval '2 minutes')`,v.node,string(payload))
    if e==nil { _,e=tx.ExecContext(ctx,`UPDATE saanei_inbound_policies SET next_health_check_at=now()+interval '30 seconds',last_error='',updated_at=now() WHERE id=$1::uuid`,v.id) }
   }
  }
  if e!=nil{tx.Rollback();return fmt.Errorf("queue inbound policy health check: %w",e)}
  if e=tx.Commit();e!=nil{return e}
 }
 return nil
}

func (s *Server) markInboundPolicyHealthCheckFailed(ctx context.Context,policyID string,cause string) {
 _,_=s.db.ExecContext(ctx,`UPDATE saanei_inbound_policies SET health_state='check_failed',primary_recovery_count=0,last_error=$2,next_health_check_at=now()+interval '30 seconds',updated_at=now() WHERE id=$1::uuid AND state='active'`,policyID,cause)
}

