package api

import (
 "context"
 "database/sql"
 "encoding/json"
 "net/http"
 "strconv"
 "strings"
 "time"
)

// Commands are intentionally a closed, typed protocol. No shell/script command is accepted.
func (s *Server) createNodeCommand(w http.ResponseWriter,r *http.Request) {
 nodeID:=strings.TrimSpace(r.PathValue("id"))
 partnerUser,partnerOK:=s.partnerSession(r)
 if !s.authorizedOperator(r) && (!partnerOK || !s.partnerHasResource(r,partnerUser.ID,"node",nodeID)) { writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"}); return }
 var req struct { Type string `json:"type"` }
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,4096)).Decode(&req);err!=nil { writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid JSON"}); return }
 req.Type=strings.TrimSpace(req.Type)
 if req.Type!="health_probe" { writeJSON(w,http.StatusBadRequest,map[string]string{"error":"unsupported command type; only health_probe is currently available"}); return }
 var online bool
 if err:=s.db.QueryRowContext(r.Context(),`SELECT status='online' AND last_seen_at>now()-interval '90 seconds' FROM nodes WHERE id=$1 AND status<>'disabled'`,nodeID).Scan(&online);err!=nil || !online {
  writeJSON(w,http.StatusConflict,map[string]string{"error":"node is not currently online"}); return
 }
 var id int64
 var expires time.Time
 err:=s.db.QueryRowContext(r.Context(),`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'health_probe','{}'::jsonb,'queued',now()+interval '2 minutes') RETURNING id,expires_at`,nodeID).Scan(&id,&expires)
 if err!=nil { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not queue command"}); return }
 _,_=s.db.ExecContext(r.Context(),`INSERT INTO events(severity,event_type,node_id,payload) VALUES('info','agent.command_queued',$1,jsonb_build_object('command_id',$2,'command_type','health_probe'))`,nodeID,id)
 writeJSON(w,http.StatusAccepted,map[string]any{"id":id,"node_id":nodeID,"type":"health_probe","status":"queued","expires_at":expires})
}

func (s *Server) pollAgentCommands(w http.ResponseWriter,r *http.Request) {
 token:=strings.TrimPrefix(r.Header.Get("Authorization"),"Bearer ")
 nodeID:=strings.TrimSpace(r.URL.Query().Get("node_id"))
 if token=="" || token==r.Header.Get("Authorization") || nodeID=="" { writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"}); return }
 var authorized bool
 if err:=s.db.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM agent_tokens WHERE node_id=$1 AND token_hash=$2 AND revoked_at IS NULL)`,nodeID,hashToken(token)).Scan(&authorized);err!=nil || !authorized {
  writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"agent credential is not valid for this node"}); return
 }
 lease,err:=randomToken();if err!=nil { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not create command lease"}); return }
 var id int64
 var kind string
 var payload []byte
 var expires time.Time
 err=s.db.QueryRowContext(r.Context(),`
 WITH candidate AS (
  SELECT id FROM node_commands
  WHERE node_id=$1 AND expires_at>now()
    AND (status='queued' OR (status='leased' AND leased_at<now()-interval '45 seconds'))
  ORDER BY id
  LIMIT 1 FOR UPDATE SKIP LOCKED
 )
 UPDATE node_commands c
 SET status='leased',leased_at=now(),lease_token_hash=$2
 FROM candidate WHERE c.id=candidate.id
 RETURNING c.id,c.command_type,c.payload,c.expires_at`,nodeID,hashToken(lease)).Scan(&id,&kind,&payload,&expires)
 if err==sql.ErrNoRows { w.WriteHeader(http.StatusNoContent); return }
 if err!=nil { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not lease command"}); return }
 var data any
 if json.Unmarshal(payload,&data)!=nil { data=map[string]any{} }
 writeJSON(w,http.StatusOK,map[string]any{"id":id,"type":kind,"payload":data,"lease_token":lease,"expires_at":expires})
}

func (s *Server) ackAgentCommand(w http.ResponseWriter,r *http.Request) {
 token:=strings.TrimPrefix(r.Header.Get("Authorization"),"Bearer ")
 if token=="" || token==r.Header.Get("Authorization") { writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"}); return }
 nodeID:=strings.TrimSpace(r.URL.Query().Get("node_id"))
 if nodeID=="" { writeJSON(w,http.StatusBadRequest,map[string]string{"error":"node_id is required"}); return }
 id,err:=strconv.ParseInt(r.PathValue("id"),10,64)
 if err!=nil || id<1 { writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid command id"}); return }
 var req struct { LeaseToken string `json:"lease_token"`; Status string `json:"status"`; Result json.RawMessage `json:"result"` }
 if err=json.NewDecoder(http.MaxBytesReader(w,r.Body,16384)).Decode(&req);err!=nil { writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid JSON"}); return }
 if req.LeaseToken=="" || (req.Status!="succeeded" && req.Status!="failed") { writeJSON(w,http.StatusBadRequest,map[string]string{"error":"lease_token and a valid final status are required"}); return }
 if len(req.Result)==0 { req.Result=[]byte("{}") };if !json.Valid(req.Result) { writeJSON(w,http.StatusBadRequest,map[string]string{"error":"result must be valid JSON"}); return }
 var authorized bool
 if err=s.db.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM agent_tokens WHERE node_id=$1 AND token_hash=$2 AND revoked_at IS NULL)`,nodeID,hashToken(token)).Scan(&authorized);err!=nil || !authorized {writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"agent credential is not valid for this node"});return}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var commandType string;var payload []byte
 err=tx.QueryRowContext(r.Context(),`UPDATE node_commands SET status=$1,result=$2::jsonb,completed_at=now(),lease_token_hash=NULL
 WHERE id=$3 AND node_id=$4 AND status='leased' AND expires_at>now() AND lease_token_hash=$5
 RETURNING command_type,payload`,req.Status,string(req.Result),id,nodeID,hashToken(req.LeaseToken)).Scan(&commandType,&payload)
 if err==sql.ErrNoRows{writeJSON(w,http.StatusConflict,map[string]string{"error":"command lease expired, was already acknowledged, or belongs to another node"});return}
 if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not acknowledge command"});return}
 severity:="info";if req.Status=="failed"{severity="warning"}
 _,_=tx.ExecContext(r.Context(),`INSERT INTO events(severity,event_type,node_id,payload) VALUES($1,$2,$3,jsonb_build_object('command_id',$4,'status',$5,'command_type',$6))`,severity,"agent.command_"+req.Status,nodeID,id,req.Status,commandType)
 var meta struct{TunnelID string `json:"tunnel_id"`;Interface string `json:"interface"`}
 _=json.Unmarshal(payload,&meta)
 if meta.TunnelID!="" && (commandType=="gre_apply" || commandType=="gre_verify") {
  if req.Status=="failed" {
   rows,e:=tx.QueryContext(r.Context(),`SELECT node_id FROM tunnel_endpoints WHERE tunnel_id=$1::uuid`,meta.TunnelID)
   if e!=nil{writeJSON(w,500,map[string]string{"error":"could not prepare GRE rollback"});return}
   nodes:=make([]string,0,2);for rows.Next(){var n string;if rows.Scan(&n)==nil{nodes=append(nodes,n)}};rows.Close()
   for _,n:=range nodes{rb,_:=json.Marshal(map[string]string{"tunnel_id":meta.TunnelID,"interface":meta.Interface});if _,e=tx.ExecContext(r.Context(),`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'gre_rollback',$2::jsonb,'queued',now()+interval '5 minutes')`,n,string(rb));e!=nil{writeJSON(w,500,map[string]string{"error":"could not queue GRE rollback"});return}}
   if _,e=tx.ExecContext(r.Context(),`UPDATE tunnels SET status='rolling_back',updated_at=now() WHERE id=$1::uuid`,meta.TunnelID);e!=nil{writeJSON(w,500,map[string]string{"error":"could not mark GRE rollback"});return}
  } else if commandType=="gre_apply" {
   var total,succeeded int
   if e:=tx.QueryRowContext(r.Context(),`SELECT count(*),count(*) FILTER(WHERE status='succeeded') FROM node_commands WHERE command_type='gre_apply' AND payload->>'tunnel_id'=$1`,meta.TunnelID).Scan(&total,&succeeded);e!=nil{writeJSON(w,500,map[string]string{"error":"could not verify GRE deployment"});return}
   if total==2&&succeeded==2 {
    rows,e:=tx.QueryContext(r.Context(),`SELECT node_id,payload FROM node_commands WHERE command_type='gre_apply' AND payload->>'tunnel_id'=$1 ORDER BY node_id`,meta.TunnelID)
    if e!=nil{writeJSON(w,500,map[string]string{"error":"could not prepare GRE verification"});return}
    type item struct{node string;payload []byte};jobs:=make([]item,0,2)
    for rows.Next(){var j item;if rows.Scan(&j.node,&j.payload)==nil{jobs=append(jobs,j)}};rows.Close()
    if len(jobs)!=2{writeJSON(w,500,map[string]string{"error":"GRE endpoint command set is incomplete"});return}
    for _,j:=range jobs{if _,e=tx.ExecContext(r.Context(),`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'gre_verify',$2::jsonb,'queued',now()+interval '3 minutes')`,j.node,string(j.payload));e!=nil{writeJSON(w,500,map[string]string{"error":"could not queue GRE peer verification"});return}}
    if _,e=tx.ExecContext(r.Context(),`UPDATE tunnels SET status='verifying',updated_at=now() WHERE id=$1::uuid AND status='applying'`,meta.TunnelID);e!=nil{writeJSON(w,500,map[string]string{"error":"could not update GRE verification state"});return}
   }
  } else {
   var total,succeeded int
   if e:=tx.QueryRowContext(r.Context(),`SELECT count(*),count(*) FILTER(WHERE status='succeeded') FROM node_commands WHERE command_type='gre_verify' AND payload->>'tunnel_id'=$1`,meta.TunnelID).Scan(&total,&succeeded);e!=nil{writeJSON(w,500,map[string]string{"error":"could not verify GRE peer reachability"});return}
   if total==2&&succeeded==2{if _,e:=tx.ExecContext(r.Context(),`UPDATE tunnels SET status='active',updated_at=now() WHERE id=$1::uuid AND status='verifying'`,meta.TunnelID);e!=nil{writeJSON(w,500,map[string]string{"error":"could not activate verified GRE tunnel"});return}}
  }
 }
 if commandType=="tcp_forward_apply" {
  var meta struct{TunnelID string `json:"tunnel_id"`}
  _=json.Unmarshal(payload,&meta)
  if meta.TunnelID!="" {
   next:="failed";if req.Status=="succeeded"{next="active"}
   if _,e:=tx.ExecContext(r.Context(),`UPDATE tunnels SET status=$2,updated_at=now() WHERE id=$1::uuid AND status='applying'`,meta.TunnelID,next);e!=nil{writeJSON(w,500,map[string]string{"error":"could not update TCP Forward deployment state"});return}
  }
 }
 if commandType=="tcp_forward_rollback" {
  var meta struct{TunnelID string `json:"tunnel_id"`}
  _=json.Unmarshal(payload,&meta)
  if meta.TunnelID!="" {
   if req.Status=="succeeded" {
    if _,e:=tx.ExecContext(r.Context(),`DELETE FROM tunnels WHERE id=$1::uuid AND status='removing'`,meta.TunnelID);e!=nil{writeJSON(w,500,map[string]string{"error":"could not finalize TCP Forward removal"});return}
   } else if _,e:=tx.ExecContext(r.Context(),`UPDATE tunnels SET status='degraded',updated_at=now() WHERE id=$1::uuid AND status='removing'`,meta.TunnelID);e!=nil{writeJSON(w,500,map[string]string{"error":"could not record TCP Forward removal failure"});return}
  }
 }
 if strings.HasPrefix(commandType,"wireguard_") { if e:=s.processWireGuardCommandAck(r.Context(),tx,nodeID,commandType,req.Status,payload,req.Result);e!=nil{writeJSON(w,500,map[string]string{"error":"could not process WireGuard command result"});return} }
 if commandType=="gre_route_failover_check" {
  var routeMeta struct{RouteID string `json:"route_id"`};_=json.Unmarshal(payload,&routeMeta)
  if routeMeta.RouteID!="" {
   var previousState,previousActive string
   stateErr:=tx.QueryRowContext(r.Context(),`SELECT failover_state,COALESCE(active_tunnel_id::text,tunnel_id::text) FROM tunnel_routes WHERE id=$1::uuid AND status='active' FOR UPDATE`,routeMeta.RouteID).Scan(&previousState,&previousActive)
   if stateErr!=nil&&stateErr!=sql.ErrNoRows{writeJSON(w,500,map[string]string{"error":"could not inspect GRE failover state"});return}
   if stateErr==nil {
    nextState:="degraded";nextActive:=previousActive
    if req.Status=="failed" {
     if _,e:=tx.ExecContext(r.Context(),`UPDATE tunnel_routes SET failover_state='degraded',primary_reachable=NULL,backup_reachable=NULL,last_check_at=now(),next_check_at=now()+interval '30 seconds' WHERE id=$1::uuid AND status='active'`,routeMeta.RouteID);e!=nil{writeJSON(w,500,map[string]string{"error":"could not record GRE failover check failure"});return}
    } else {
     var result struct{ActiveTunnelID string `json:"active_tunnel_id"`;State string `json:"failover_state"`;PrimaryReachable bool `json:"primary_reachable"`;BackupReachable bool `json:"backup_reachable"`}
     if json.Unmarshal(req.Result,&result)!=nil||(result.State!="primary"&&result.State!="backup"&&result.State!="both_down")||strings.TrimSpace(result.ActiveTunnelID)==""{writeJSON(w,400,map[string]string{"error":"invalid GRE failover result"});return}
     nextState=result.State;nextActive=result.ActiveTunnelID
     res,e:=tx.ExecContext(r.Context(),`UPDATE tunnel_routes SET active_tunnel_id=$2::uuid,failover_state=$3,primary_reachable=$4,backup_reachable=$5,last_check_at=now(),next_check_at=now()+interval '30 seconds' WHERE id=$1::uuid AND status='active' AND (($3='primary' AND tunnel_id=$2::uuid) OR ($3='backup' AND (backup_tunnel_id=$2::uuid OR backup_paths @> jsonb_build_array(jsonb_build_object('tunnel_id',$2::text)))) OR ($3='both_down' AND (tunnel_id=$2::uuid OR backup_tunnel_id=$2::uuid OR backup_paths @> jsonb_build_array(jsonb_build_object('tunnel_id',$2::text)))))`,routeMeta.RouteID,result.ActiveTunnelID,result.State,result.PrimaryReachable,result.BackupReachable)
     if e!=nil{writeJSON(w,500,map[string]string{"error":"could not save GRE failover state"});return}
     affected,_:=res.RowsAffected();if affected==0{writeJSON(w,409,map[string]string{"error":"Agent reported an invalid active GRE tunnel for this route"});return}
    }
    if previousState!=nextState||previousActive!=nextActive {
     severity:="info";if nextState=="backup"||nextState=="both_down"||nextState=="degraded"{severity="warning"}
     _,_=tx.ExecContext(r.Context(),`INSERT INTO events(severity,event_type,node_id,payload) VALUES($1,'tunnel.route_failover_state_changed',$2,jsonb_build_object('route_id',$3,'from_state',$4,'to_state',$5,'previous_active_tunnel_id',$6,'active_tunnel_id',$7))`,severity,nodeID,routeMeta.RouteID,previousState,nextState,previousActive,nextActive)
    }
   }
  }
 }
 if commandType=="gre_route_apply" || commandType=="gre_route_remove" {
  var routeMeta struct{RouteID string `json:"route_id"`}
  _=json.Unmarshal(payload,&routeMeta)
  if routeMeta.RouteID!="" {
   if commandType=="gre_route_apply" {
    state:="failed";if req.Status=="succeeded"{state="active"}
    if _,e:=tx.ExecContext(r.Context(),`UPDATE tunnel_routes SET status=$2,updated_at=now() WHERE id=$1::uuid AND status='applying'`,routeMeta.RouteID,state);e!=nil{writeJSON(w,500,map[string]string{"error":"could not update route apply state"});return}
   } else if req.Status=="succeeded" {
    if _,e:=tx.ExecContext(r.Context(),`DELETE FROM tunnel_routes WHERE id=$1::uuid AND status='removing'`,routeMeta.RouteID);e!=nil{writeJSON(w,500,map[string]string{"error":"could not finalize route removal"});return}
   } else {
    if _,e:=tx.ExecContext(r.Context(),`UPDATE tunnel_routes SET status='degraded',updated_at=now() WHERE id=$1::uuid AND status='removing'`,routeMeta.RouteID);e!=nil{writeJSON(w,500,map[string]string{"error":"could not mark route removal degraded"});return}
   }
  }
 }
 if meta.TunnelID!="" && commandType=="gre_rollback" {
  var total,done,succeeded,failed int
  if e:=tx.QueryRowContext(r.Context(),`SELECT count(*),count(*) FILTER(WHERE status IN ('succeeded','failed')),count(*) FILTER(WHERE status='succeeded'),count(*) FILTER(WHERE status='failed') FROM node_commands WHERE command_type='gre_rollback' AND payload->>'tunnel_id'=$1`,meta.TunnelID).Scan(&total,&done,&succeeded,&failed);e!=nil{writeJSON(w,500,map[string]string{"error":"could not verify GRE rollback"});return}
  if total>=2&&done==total{state:="failed";if failed>0{state="degraded"};if _,e:=tx.ExecContext(r.Context(),`UPDATE tunnels SET status=$2,updated_at=now() WHERE id=$1::uuid AND status='rolling_back'`,meta.TunnelID,state);e!=nil{writeJSON(w,500,map[string]string{"error":"could not finalize GRE rollback"});return}}
 }
 if strings.HasPrefix(commandType,"inbound_policy_route_") { if e:=s.processInboundPolicyCommandAck(r.Context(),tx,nodeID,commandType,req.Status,payload,req.Result);e!=nil{writeJSON(w,500,map[string]string{"error":"could not update inbound policy command state"});return} }
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not commit command acknowledgement"});return}
 writeJSON(w,http.StatusOK,map[string]any{"id":id,"status":req.Status,"command_type":commandType})
}

func (s *Server) expireTunnelCommands(ctx context.Context) error {
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 rows,err:=tx.QueryContext(ctx,`UPDATE node_commands SET status='expired',completed_at=now(),lease_token_hash=NULL
 WHERE status IN ('queued','leased') AND expires_at<=now()
 RETURNING node_id,command_type,payload`)
 if err!=nil{return err}
 type expired struct{nodeID string;kind string;payload []byte}
 all:=make([]expired,0)
 for rows.Next(){var e expired;if err=rows.Scan(&e.nodeID,&e.kind,&e.payload);err!=nil{rows.Close();return err};all=append(all,e)}
 if err=rows.Err();err!=nil{rows.Close();return err};rows.Close()
 rollback:=map[string]string{}
 degraded:=map[string]bool{}
 wireguardRollback:=map[string]string{}
 wireguardDegraded:=map[string]bool{}
 for _,e:=range all{
  var p struct{TunnelID string `json:"tunnel_id"`;Interface string `json:"interface"`}
  _=json.Unmarshal(e.payload,&p)
  if strings.HasPrefix(e.kind,"inbound_policy_route_") {
   var policyMeta map[string]any;_=json.Unmarshal(e.payload,&policyMeta);policyID,_:=policyMeta["policy_id"].(string)
   if policyID!="" {
    if e.kind=="inbound_policy_route_failover_check" { if _,err=tx.ExecContext(ctx,"UPDATE saanei_inbound_policies SET health_state='check_expired',primary_recovery_count=0,last_error='Agent health-check command expired',next_health_check_at=now()+interval '30 seconds',updated_at=now() WHERE id=$1::uuid AND state='active'",policyID);err!=nil{return err} } else { if _,err=tx.ExecContext(ctx,"UPDATE saanei_inbound_policies SET state='degraded',agent_status='command_expired',last_error='Agent route command expired without acknowledgement; verify host state before retrying',updated_at=now() WHERE id=$1::uuid AND state IN ('applying','removing')",policyID);err!=nil{return err} }
   }
   continue
  }
  if p.TunnelID==""{continue}
  if e.kind=="gre_apply"||e.kind=="gre_verify"{rollback[p.TunnelID]=p.Interface}
  if e.kind=="gre_rollback"{degraded[p.TunnelID]=true}
  if e.kind=="wireguard_prepare"||e.kind=="wireguard_apply"||e.kind=="wireguard_verify"{wireguardRollback[p.TunnelID]=p.Interface}
  if e.kind=="wireguard_rollback"{wireguardDegraded[p.TunnelID]=true}
  if e.kind=="tcp_forward_apply" {
   var meta struct{ForwardID string `json:"forward_id"`}
   _=json.Unmarshal(e.payload,&meta)
   res,updateErr:=tx.ExecContext(ctx,`UPDATE tunnels SET status='removing',updated_at=now() WHERE id=$1::uuid AND status='applying'`,p.TunnelID)
   if updateErr!=nil{return updateErr}
   affected,_:=res.RowsAffected()
   if affected>0 {
    rollbackPayload,_:=json.Marshal(map[string]string{"tunnel_id":p.TunnelID,"forward_id":meta.ForwardID})
    if _,err=tx.ExecContext(ctx,`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'tcp_forward_rollback',$2::jsonb,'queued',now()+interval '3 minutes')`,e.nodeID,string(rollbackPayload));err!=nil{return err}
   }
  }
  if e.kind=="tcp_forward_rollback" {if _,err=tx.ExecContext(ctx,`UPDATE tunnels SET status='degraded',updated_at=now() WHERE id=$1::uuid AND status='removing'`,p.TunnelID);err!=nil{return err}}
  if e.kind=="gre_route_failover_check"{
   var routeMeta struct{RouteID string `json:"route_id"`};_=json.Unmarshal(e.payload,&routeMeta)
   if routeMeta.RouteID!=""{if _,err=tx.ExecContext(ctx,`UPDATE tunnel_routes SET failover_state='degraded',primary_reachable=NULL,backup_reachable=NULL,last_check_at=now(),next_check_at=now()+interval '30 seconds' WHERE id=$1::uuid AND status='active'`,routeMeta.RouteID);err!=nil{return err}}
  }
  if e.kind=="gre_route_apply"||e.kind=="gre_route_remove"{
   var routeMeta struct{RouteID string `json:"route_id"`};_=json.Unmarshal(e.payload,&routeMeta)
   if routeMeta.RouteID!=""{if _,err=tx.ExecContext(ctx,`UPDATE tunnel_routes SET status='degraded',updated_at=now() WHERE id=$1::uuid AND status IN ('applying','removing')`,routeMeta.RouteID);err!=nil{return err}}
  }
 }
 for tunnelID,iface:=range rollback{
  nodes,queryErr:=tx.QueryContext(ctx,`SELECT node_id FROM tunnel_endpoints WHERE tunnel_id=$1::uuid`,tunnelID);if queryErr!=nil{return queryErr}
  ids:=make([]string,0,2);for nodes.Next(){var id string;if scanErr:=nodes.Scan(&id);scanErr!=nil{nodes.Close();return scanErr};ids=append(ids,id)};if queryErr=nodes.Err();queryErr!=nil{nodes.Close();return queryErr};nodes.Close()
  for _,nodeID:=range ids{payload,_:=json.Marshal(map[string]string{"tunnel_id":tunnelID,"interface":iface});if _,err=tx.ExecContext(ctx,`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'gre_rollback',$2::jsonb,'queued',now()+interval '3 minutes')`,nodeID,string(payload));err!=nil{return err}}
  if _,err=tx.ExecContext(ctx,`UPDATE tunnels SET status='rolling_back',updated_at=now() WHERE id=$1::uuid AND status IN ('applying','verifying')`,tunnelID);err!=nil{return err}
 }
 for tunnelID:=range degraded{if _,err=tx.ExecContext(ctx,`UPDATE tunnels SET status='degraded',updated_at=now() WHERE id=$1::uuid AND status='rolling_back'`,tunnelID);err!=nil{return err}}
 for tunnelID,iface:=range wireguardRollback{
  res,e:=tx.ExecContext(ctx,`UPDATE tunnels SET status='rolling_back',updated_at=now() WHERE id=$1::uuid AND status IN ('applying','verifying')`,tunnelID);if e!=nil{return e}
  n,_:=res.RowsAffected();if n>0{if e=queueWireGuardRollback(ctx,tx,tunnelID,iface);e!=nil{return e}}
 }
 for tunnelID:=range wireguardDegraded{if _,err=tx.ExecContext(ctx,`UPDATE tunnels SET status='degraded',updated_at=now() WHERE id=$1::uuid AND status='rolling_back'`,tunnelID);err!=nil{return err}}
 return tx.Commit()
}
