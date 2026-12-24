package api

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "net/http"
 "os"
 "strings"
 "time"
)

func inboundPolicyExecutionEnabled() bool {
 return strings.EqualFold(strings.TrimSpace(os.Getenv("DARKOOB_INBOUND_POLICY_EXECUTION_ENABLED")),"true")
}

func (s *Server) applyInboundPolicy(w http.ResponseWriter,r *http.Request) {
 if !inboundPolicyExecutionEnabled() { writeJSON(w,http.StatusServiceUnavailable,map[string]string{"error":"Live per-inbound routing is disabled until Linux namespace and live Saanei acceptance tests pass. Draft policies can still be saved."});return }
 if !s.authorizedOperator(r) { writeJSON(w,401,map[string]string{"error":"unauthorized"});return }
 panelID:=strings.TrimSpace(r.PathValue("id"));inboundID:=strings.TrimSpace(r.PathValue("inboundID"))
 if !parsePolicyInboundID(inboundID) { writeJSON(w,400,map[string]string{"error":"inbound ID must be a positive integer"});return }
 if u,ok:=s.partnerSession(r);ok&&!s.partnerHasResource(r,u.ID,"saanei_panel",panelID) { writeJSON(w,403,map[string]string{"error":"panel is not assigned to your account"});return }
 var policyID,nodeID,mode,tag,tunnelID string;var mark sql.NullInt64;var backupJSON []byte
 if err:=s.db.QueryRowContext(r.Context(),`SELECT id::text,node_id,mode,inbound_tag,COALESCE(primary_tunnel_id::text,''),fwmark,backup_tunnel_ids FROM saanei_inbound_policies WHERE panel_id=$1::uuid AND inbound_id=$2`,panelID,inboundID).Scan(&policyID,&nodeID,&mode,&tag,&tunnelID,&mark,&backupJSON);err!=nil { writeJSON(w,404,map[string]string{"error":"inbound policy draft not found"});return }
 if mode=="direct" {
  res,err:=s.db.ExecContext(r.Context(),`UPDATE saanei_inbound_policies SET state='active',xray_status='direct',xray_error='',agent_status='not_required',health_state='direct',primary_recovery_count=0,last_active_tunnel_id=NULL,last_error='',updated_at=now() WHERE id=$1::uuid AND state IN ('draft','failed')`,policyID)
  if err!=nil { writeJSON(w,500,map[string]string{"error":"could not activate direct policy"});return };affected,_:=res.RowsAffected();if affected==0{writeJSON(w,409,map[string]string{"error":"policy is not in an editable draft state"});return }
  writeJSON(w,200,map[string]any{"id":policyID,"state":"active","mode":"direct","message":"Direct uses the node's normal routing table; no Xray or Agent route mutation was required."});return
 }
 if mode!="gre"||!mark.Valid||tunnelID=="" { writeJSON(w,409,map[string]string{"error":"GRE policy draft is incomplete"});return }
 ctx,cancel:=context.WithTimeout(r.Context(),15*time.Second);defer cancel()
 tunnel,err:=s.resolvePolicyTunnel(ctx,tunnelID,nodeID);if err!=nil { writeJSON(w,409,map[string]string{"error":err.Error()});return }
 var backups []string;if json.Unmarshal(backupJSON,&backups)!=nil||len(backups)>3{writeJSON(w,409,map[string]string{"error":"backup tunnel configuration is invalid"});return};seenBackups:=map[string]bool{tunnelID:true};for _,backupID:=range backups{if backupID==""||seenBackups[backupID]{writeJSON(w,409,map[string]string{"error":"backup tunnel list contains duplicates"});return};seenBackups[backupID]=true;if _,e:=s.resolvePolicyTunnel(ctx,backupID,nodeID);e!=nil{writeJSON(w,409,map[string]string{"error":"backup GRE tunnel is no longer ready: "+e.Error()});return}}
 var online bool;var version string
 if err=s.db.QueryRowContext(ctx,`SELECT status='online' AND last_seen_at>now()-interval '90 seconds',COALESCE(agent_version,'') FROM nodes WHERE id=$1`,nodeID).Scan(&online,&version);err!=nil||!online||!agentVersionAtLeast(version,"0.14.0") { writeJSON(w,409,map[string]string{"error":"Iran Agent must be online and upgraded to version 0.14.0 or newer"});return }
 payload,_:=json.Marshal(map[string]any{"policy_id":policyID,"panel_id":panelID,"inbound_id":inboundID,"inbound_tag":tag,"tunnel_id":tunnel.ID,"interface":tunnel.Interface,"peer_ip":tunnel.PeerIP,"fwmark":mark.Int64})
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil { writeJSON(w,500,map[string]string{"error":"database error"});return };defer tx.Rollback()
 var state string
 if err=tx.QueryRowContext(ctx,`SELECT state FROM saanei_inbound_policies WHERE id=$1::uuid FOR UPDATE`,policyID).Scan(&state);err!=nil|| (state!="draft"&&state!="failed") { writeJSON(w,409,map[string]string{"error":"policy is not in an editable draft state"});return }
 if _,err=tx.ExecContext(ctx,`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'inbound_policy_route_apply',$2::jsonb,'queued',now()+interval '3 minutes')`,nodeID,string(payload));err!=nil { writeJSON(w,500,map[string]string{"error":"could not queue Agent route installation"});return }
 if _,err=tx.ExecContext(ctx,`UPDATE saanei_inbound_policies SET state='applying',agent_status='queued',xray_status='waiting_agent',last_error='',updated_at=now() WHERE id=$1::uuid`,policyID);err!=nil { writeJSON(w,500,map[string]string{"error":"could not mark policy as applying"});return }
 if err=tx.Commit();err!=nil { writeJSON(w,500,map[string]string{"error":"could not commit policy activation"});return }
 writeJSON(w,http.StatusAccepted,map[string]any{"id":policyID,"state":"applying","agent_status":"queued","xray_status":"waiting_agent","message":"The Iran Agent will install the isolated fwmark route first. Only after its acknowledgement will Darkoob update and verify the Saanei Xray template."})
}

func (s *Server) processInboundPolicyCommandAck(ctx context.Context,tx *sql.Tx,nodeID,commandType,status string,payload,result []byte) error {
 var meta struct{PolicyID string `json:"policy_id"`;DeletePolicy bool `json:"delete_policy"`;TunnelID string `json:"tunnel_id"`;LastActiveTunnelID string `json:"last_active_tunnel_id"`}
 if json.Unmarshal(payload,&meta)!=nil||strings.TrimSpace(meta.PolicyID)=="" { return errors.New("inbound policy command is missing policy_id") }
 switch commandType {
 case "inbound_policy_route_apply":
  if status=="succeeded" {
   _,err:=tx.ExecContext(ctx,`UPDATE saanei_inbound_policies SET agent_status='installed',xray_status='queued',health_state='primary',last_active_tunnel_id=NULLIF($3,'')::uuid,next_health_check_at=now()+interval '30 seconds',updated_at=now() WHERE id=$1::uuid AND node_id=$2 AND state='applying'`,meta.PolicyID,nodeID,meta.TunnelID)
   return err
  }
  _,err:=tx.ExecContext(ctx,`UPDATE saanei_inbound_policies SET state='failed',agent_status='failed',xray_status='not_applied',last_error=$3,updated_at=now() WHERE id=$1::uuid AND node_id=$2 AND state='applying'`,meta.PolicyID,nodeID,inboundPolicyError(result))
  return err
 case "inbound_policy_route_failover_check":
  if status!="succeeded" { _,err:=tx.ExecContext(ctx,`UPDATE saanei_inbound_policies SET health_state='check_failed',primary_recovery_count=0,last_error=$3,next_health_check_at=now()+interval '30 seconds',updated_at=now() WHERE id=$1::uuid AND node_id=$2 AND state='active'`,meta.PolicyID,nodeID,inboundPolicyError(result));return err }
  var report struct{HealthState string `json:"health_state"`;ActiveTunnelID string `json:"active_tunnel_id"`;PrimaryRecoveryCount int `json:"primary_recovery_count"`}
  if json.Unmarshal(result,&report)!=nil||report.HealthState=="" { report.HealthState="check_failed" }
  activeID:=report.ActiveTunnelID;if activeID==""{activeID=meta.LastActiveTunnelID}
  lastError:="";if report.HealthState=="all_down"{lastError="All configured GRE paths are unreachable; inbound traffic is fail-closed"}
  _,err:=tx.ExecContext(ctx,`UPDATE saanei_inbound_policies SET health_state=$3,last_active_tunnel_id=NULLIF($4,'')::uuid,primary_recovery_count=$6,last_health_check_at=now(),next_health_check_at=now()+interval '30 seconds',last_error=$5,updated_at=now() WHERE id=$1::uuid AND node_id=$2 AND state='active'`,meta.PolicyID,nodeID,report.HealthState,activeID,lastError,report.PrimaryRecoveryCount)
  return err
 case "inbound_policy_route_remove":
  if status=="succeeded"&&meta.DeletePolicy { _,err:=tx.ExecContext(ctx,"DELETE FROM saanei_inbound_policies WHERE id=$1::uuid AND node_id=$2 AND state='removing'",meta.PolicyID,nodeID);return err }
  next:="degraded";agentState:="remove_failed";if status=="succeeded"{next="failed";agentState="removed"}
  _,err:=tx.ExecContext(ctx,`UPDATE saanei_inbound_policies SET state=$3,agent_status=$4,last_error=CASE WHEN $3='failed' THEN '' ELSE 'Agent could not confirm route cleanup' END,updated_at=now() WHERE id=$1::uuid AND node_id=$2 AND state='removing'`,meta.PolicyID,nodeID,next,agentState)
  return err
 }
 return nil
}

func (s *Server) runInboundPolicyWorker() {
 ticker:=time.NewTicker(3*time.Second);defer ticker.Stop()
 for range ticker.C {
  ctx,cancel:=context.WithTimeout(context.Background(),75*time.Second)
  _=s.processNextInboundPolicy(ctx)
  _=s.processNextInboundPolicyRemoval(ctx)
  _=s.queueInboundPolicyHealthChecks(ctx)
  _=s.reconcileActiveInboundPolicyXray(ctx)
  cancel()
 }
}

func (s *Server) processNextInboundPolicy(ctx context.Context) error {
 // Recover a worker lease left behind by a process restart. Reapplying is idempotent.
 if _,err:=s.db.ExecContext(ctx,`UPDATE saanei_inbound_policies SET xray_status='queued',updated_at=now() WHERE state='applying' AND agent_status='installed' AND xray_status='applying' AND updated_at<now()-interval '5 minutes'`);err!=nil{return err}
 var id,panelID,inboundTag string;var mark int64
 err:=s.db.QueryRowContext(ctx,`WITH candidate AS (
  SELECT id FROM saanei_inbound_policies WHERE state='applying' AND agent_status='installed' AND xray_status='queued'
  ORDER BY updated_at LIMIT 1 FOR UPDATE SKIP LOCKED
 )
 UPDATE saanei_inbound_policies p SET xray_status='applying',updated_at=now()
 FROM candidate WHERE p.id=candidate.id
 RETURNING p.id::text,p.panel_id::text,p.inbound_tag,p.fwmark`).Scan(&id,&panelID,&inboundTag,&mark)
 if err==sql.ErrNoRows{return nil};if err!=nil{return err}
 return s.applyXrayForInboundPolicy(ctx,id,panelID,inboundTag,uint32(mark))
}

func (s *Server) applyXrayForInboundPolicy(ctx context.Context,policyID,panelID,inboundTag string,mark uint32) error {
 var base,username,authMode string;var encrypted []byte
 if err:=s.db.QueryRowContext(ctx,`SELECT base_url,username,auth_mode,password_ciphertext FROM saanei_panels WHERE id=$1::uuid`,panelID).Scan(&base,&username,&authMode,&encrypted);err!=nil{return s.failInboundPolicyXray(ctx,policyID,errors.New("Saanei panel connection is unavailable"),nil,"",false)}
 secret,err:=s.decryptSaaneiSecret(encrypted);if err!=nil{return s.failInboundPolicyXray(ctx,policyID,errors.New("could not decrypt Saanei credentials"),nil,"",false)}
 client,csrf,err:=saaneiAuthenticatedClient(ctx,base,username,secret,authMode);if err!=nil{return s.failInboundPolicyXray(ctx,policyID,err,nil,"",false)}
 template,err:=saaneiXrayTemplateRequest(ctx,client,base,csrf);if err!=nil{return s.failInboundPolicyXray(ctx,policyID,err,nil,"",false)}
 if !containsTag(template.InboundTags,inboundTag){return s.failInboundPolicyXray(ctx,policyID,errors.New("inbound tag is not listed by the Saanei Xray template API"),nil,"",false)}
 updated,err:=addManagedXrayInboundPolicy([]byte(template.Setting),inboundTag,mark);if err!=nil{return s.failInboundPolicyXray(ctx,policyID,err,nil,"",false)}
 saved:=false
 if err=saaneiSaveXrayTemplate(ctx,client,base,csrf,string(updated),template.OutboundTestURL);err!=nil{return s.failInboundPolicyXray(ctx,policyID,err,[]byte(template.Setting),template.OutboundTestURL,true)}
 saved=true
 if err=saaneiRestartXray(ctx,client,base,csrf);err!=nil{return s.failInboundPolicyXray(ctx,policyID,err,[]byte(template.Setting),template.OutboundTestURL,saved)}
 runtime,err:=saaneiRunningXrayConfig(ctx,client,base,csrf);if err==nil{err=hasManagedXrayInboundPolicy(runtime,inboundTag,mark)}
 if err!=nil{return s.failInboundPolicyXray(ctx,policyID,err,[]byte(template.Setting),template.OutboundTestURL,saved)}
 _,err=s.db.ExecContext(ctx,`UPDATE saanei_inbound_policies SET state='active',xray_status='verified',xray_error='',last_xray_check_at=now(),next_xray_check_at=now()+interval '5 minutes',agent_status='installed',last_error='',updated_at=now() WHERE id=$1::uuid AND state='applying'`,policyID)
 return err
}

func (s *Server) failInboundPolicyXray(ctx context.Context,policyID string,cause error,originalTemplate []byte,originalTestURL string,restoreAttempted bool) error {
 rollbackOK:=true
 if restoreAttempted&&len(originalTemplate)>0 {
  var panelID,base,username,authMode string;var encrypted []byte
  if err:=s.db.QueryRowContext(ctx,`SELECT p.panel_id::text,c.base_url,c.username,c.auth_mode,c.password_ciphertext FROM saanei_inbound_policies p JOIN saanei_panels c ON c.id=p.panel_id WHERE p.id=$1::uuid`,policyID).Scan(&panelID,&base,&username,&authMode,&encrypted);err!=nil{rollbackOK=false}else{
   secret,err:=s.decryptSaaneiSecret(encrypted);if err!=nil{rollbackOK=false}else{
    client,csrf,err:=saaneiAuthenticatedClient(ctx,base,username,secret,authMode);if err!=nil{rollbackOK=false}else if err=saaneiSaveXrayTemplate(ctx,client,base,csrf,string(originalTemplate),originalTestURL);err!=nil{rollbackOK=false}else if err=saaneiRestartXray(ctx,client,base,csrf);err!=nil{rollbackOK=false}
   }
  }
 }
 if !rollbackOK {
  _,_=s.db.ExecContext(ctx,`UPDATE saanei_inbound_policies SET state='degraded',xray_status='rollback_failed',last_error=$2,updated_at=now() WHERE id=$1::uuid`,policyID,cause.Error()+"; Xray rollback could not be verified. The Agent route was deliberately retained.")
  return cause
 }
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 var nodeID string;var payload []byte
 if err=tx.QueryRowContext(ctx,`SELECT node_id FROM saanei_inbound_policies WHERE id=$1::uuid FOR UPDATE`,policyID).Scan(&nodeID);err!=nil{return err}
 err=tx.QueryRowContext(ctx,`SELECT payload FROM node_commands WHERE command_type='inbound_policy_route_apply' AND payload->>'policy_id'=$1 ORDER BY id DESC LIMIT 1`,policyID).Scan(&payload)
 if err!=nil{return err}
 if _,err=tx.ExecContext(ctx,`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'inbound_policy_route_remove',$2::jsonb,'queued',now()+interval '3 minutes')`,nodeID,string(payload));err!=nil{return err}
 if _,err=tx.ExecContext(ctx,`UPDATE saanei_inbound_policies SET state='removing',xray_status='rolled_back',agent_status='cleanup_queued',last_error=$2,updated_at=now() WHERE id=$1::uuid`,policyID,cause.Error());err!=nil{return err}
 return tx.Commit()
}
