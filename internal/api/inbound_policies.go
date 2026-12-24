package api

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "fmt"
 "net"
 "net/http"
 "strconv"
 "strings"
 "time"
)

type inboundPolicyTunnel struct {
 ID string `json:"id"`
 Interface string `json:"interface"`
 PeerIP string `json:"peer_ip"`
}

func (s *Server) loadPolicyInbound(ctx context.Context, panelID, inboundID string) (string, string, error) {
 var base, username, authMode string
 var encrypted []byte
 if err := s.db.QueryRowContext(ctx, `SELECT base_url,username,auth_mode,password_ciphertext FROM saanei_panels WHERE id=$1::uuid`, panelID).Scan(&base,&username,&authMode,&encrypted); err != nil { return "", "", err }
 secret, err := s.decryptSaaneiSecret(encrypted); if err != nil { return "", "", errors.New("could not decrypt Saanei panel credentials") }
 raw, err := saaneiLoginAndListWithMode(ctx,base,username,secret,authMode); if err != nil { return "", "", fmt.Errorf("could not verify inbound against live Saanei panel: %w",err) }
 var entries []json.RawMessage
 if err=json.Unmarshal(raw,&entries); err!=nil { return "", "", errors.New("Saanei inbound response is not a valid array") }
 for _, entry := range entries {
  fields:=decodeSaaneiObject(entry)
  var idValue any
  if len(fields["id"])>0 { _=json.Unmarshal(fields["id"],&idValue) }
  if fmt.Sprint(idValue)!=inboundID { continue }
  var tag string
  if len(fields["tag"])>0 { _=json.Unmarshal(fields["tag"],&tag) }
  tag=strings.TrimSpace(tag)
  if tag=="" || len(tag)>128 || strings.ContainsAny(tag,"\r\n\x00") { return "", "", errors.New("inbound has no stable Xray tag; per-inbound routing is unsupported for this inbound") }
  return inboundID,tag,nil
 }
 return "", "", errors.New("inbound ID was not found on the live Saanei panel")
}

func (s *Server) resolvePolicyTunnel(ctx context.Context, tunnelID, localNode string) (inboundPolicyTunnel,error) {
 var engine,status,localID string
 var raw []byte
 var localOnline,remoteOnline bool
 err:=s.db.QueryRowContext(ctx,`SELECT t.engine,t.status,l.node_id,t.config,
 ln.status='online' AND ln.last_seen_at>now()-interval '90 seconds',
 rn.status='online' AND rn.last_seen_at>now()-interval '90 seconds'
 FROM tunnels t
 JOIN tunnel_endpoints l ON l.tunnel_id=t.id AND l.side='local'
 JOIN nodes ln ON ln.id=l.node_id
 JOIN tunnel_endpoints r ON r.tunnel_id=t.id AND r.side='remote'
 JOIN nodes rn ON rn.id=r.node_id
 WHERE t.id=$1::uuid`,tunnelID).Scan(&engine,&status,&localID,&raw,&localOnline,&remoteOnline)
 if err!=nil { return inboundPolicyTunnel{},errors.New("GRE tunnel not found or has incomplete endpoints") }
 if engine!="gre" || status!="active" || localID!=localNode || !localOnline || !remoteOnline { return inboundPolicyTunnel{},errors.New("GRE must be active, both Agents online, and its local Iran node must match the Saanei panel node") }
 var cfg struct { RemoteTunnelIP string `json:"remote_tunnel_ip"` }
 if json.Unmarshal(raw,&cfg)!=nil { return inboundPolicyTunnel{},errors.New("GRE tunnel configuration is invalid") }
 ip:=net.ParseIP(strings.TrimSpace(cfg.RemoteTunnelIP))
 if ip==nil || ip.To4()==nil { return inboundPolicyTunnel{},errors.New("GRE remote tunnel IPv4 address is missing or invalid") }
 compactID:=strings.ReplaceAll(tunnelID,"-","")
 if len(compactID)<8 { return inboundPolicyTunnel{},errors.New("GRE tunnel ID is invalid") }
 iface:="dkgre"+compactID[:8]
 return inboundPolicyTunnel{ID:tunnelID,Interface:iface,PeerIP:ip.To4().String()},nil
}

func (s *Server) resolvePolicyTunnelForHealth(ctx context.Context,tunnelID,localNode string)(inboundPolicyTunnel,error) {
 var engine,status,localID string;var raw []byte
 err:=s.db.QueryRowContext(ctx,`SELECT t.engine,t.status,l.node_id,t.config FROM tunnels t JOIN tunnel_endpoints l ON l.tunnel_id=t.id AND l.side='local' WHERE t.id=$1::uuid`,tunnelID).Scan(&engine,&status,&localID,&raw)
 if err!=nil{return inboundPolicyTunnel{},errors.New("GRE tunnel record is unavailable")}
 if engine!="gre"||(status!="active"&&status!="degraded"&&status!="failed")||localID!=localNode{return inboundPolicyTunnel{},errors.New("GRE tunnel is not attached to this Iran node")}
 var cfg struct{RemoteTunnelIP string `json:"remote_tunnel_ip"`}
 if json.Unmarshal(raw,&cfg)!=nil{return inboundPolicyTunnel{},errors.New("GRE tunnel configuration is invalid")}
 ip:=net.ParseIP(strings.TrimSpace(cfg.RemoteTunnelIP));if ip==nil||ip.To4()==nil{return inboundPolicyTunnel{},errors.New("GRE remote tunnel IPv4 address is invalid")}
 compact:=strings.ReplaceAll(tunnelID,"-","");if len(compact)<8{return inboundPolicyTunnel{},errors.New("GRE tunnel ID is invalid")}
 return inboundPolicyTunnel{ID:tunnelID,Interface:"dkgre"+compact[:8],PeerIP:ip.To4().String()},nil
}

func (s *Server) listInboundPolicies(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedRead(r) { writeJSON(w,401,map[string]string{"error":"unauthorized"}); return }
 panelID:=strings.TrimSpace(r.PathValue("id"))
 if u,ok:=s.partnerSession(r);ok&&!s.partnerHasResource(r,u.ID,"saanei_panel",panelID) { writeJSON(w,403,map[string]string{"error":"panel is not assigned to your account"}); return }
 rows,err:=s.db.QueryContext(r.Context(),`SELECT id::text,panel_id::text,inbound_id,inbound_tag,node_id,mode,COALESCE(primary_tunnel_id::text,''),backup_tunnel_ids,fwmark,state,xray_status,COALESCE(xray_error,''),last_xray_check_at,agent_status,COALESCE(last_error,''),health_state,COALESCE(last_active_tunnel_id::text,''),primary_recovery_count,last_health_check_at,created_at,updated_at
 FROM saanei_inbound_policies WHERE panel_id=$1::uuid ORDER BY created_at DESC`,panelID)
 if err!=nil { writeJSON(w,500,map[string]string{"error":"could not load inbound policies"}); return }
 defer rows.Close()
 items:=make([]map[string]any,0)
 for rows.Next() {
  var id,pid,inboundID,tag,node,mode,primary,state,xrayStatus,xrayError,agentStatus,lastError,healthState,lastActiveTunnel string
  var backups []byte
  var mark sql.NullInt64
  var recoveryCount int
  var lastXrayCheck,lastHealthCheck sql.NullTime
  var created,updated time.Time
  if err=rows.Scan(&id,&pid,&inboundID,&tag,&node,&mode,&primary,&backups,&mark,&state,&xrayStatus,&xrayError,&lastXrayCheck,&agentStatus,&lastError,&healthState,&lastActiveTunnel,&recoveryCount,&lastHealthCheck,&created,&updated);err!=nil { writeJSON(w,500,map[string]string{"error":"could not read inbound policies"}); return }
  var backupIDs any=[]string{}
  _=json.Unmarshal(backups,&backupIDs)
  var markValue any
  if mark.Valid { markValue=mark.Int64 }
  var lastCheck,lastXrayCheckValue any
  if lastHealthCheck.Valid { lastCheck=lastHealthCheck.Time }
  if lastXrayCheck.Valid { lastXrayCheckValue=lastXrayCheck.Time }
  items=append(items,map[string]any{"id":id,"panel_id":pid,"inbound_id":inboundID,"inbound_tag":tag,"node_id":node,"mode":mode,"primary_tunnel_id":primary,"backup_tunnel_ids":backupIDs,"fwmark":markValue,"state":state,"xray_status":xrayStatus,"xray_error":xrayError,"last_xray_check_at":lastXrayCheckValue,"agent_status":agentStatus,"last_error":lastError,"health_state":healthState,"last_active_tunnel_id":lastActiveTunnel,"primary_recovery_count":recoveryCount,"primary_recovery_required":3,"last_health_check_at":lastCheck,"applied":state=="active","created_at":created,"updated_at":updated})
 }
 if err=rows.Err();err!=nil { writeJSON(w,500,map[string]string{"error":"could not read inbound policies"}); return }
 notice:="Live Xray/Agent activation is disabled by default. Enable DARKOOB_INBOUND_POLICY_EXECUTION_ENABLED=true only after Linux namespace and live Saanei acceptance tests pass.";enabled:=inboundPolicyExecutionEnabled();if enabled{notice="Live per-inbound activation is enabled by the explicit server feature flag."};writeJSON(w,200,map[string]any{"items":items,"execution_enabled":enabled,"notice":notice})
}

func (s *Server) upsertInboundPolicy(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedOperator(r) { writeJSON(w,401,map[string]string{"error":"unauthorized"}); return }
 panelID:=strings.TrimSpace(r.PathValue("id"))
 inboundID:=strings.TrimSpace(r.PathValue("inboundID"))
 if !parsePolicyInboundID(inboundID) { writeJSON(w,400,map[string]string{"error":"inbound ID must be a positive integer"});return }
 partner,partnerOK:=s.partnerSession(r)
 if partnerOK&&!s.partnerHasResource(r,partner.ID,"saanei_panel",panelID) { writeJSON(w,403,map[string]string{"error":"panel is not assigned to your account"}); return }
 var req struct {
  Mode string `json:"mode"`
  TunnelID string `json:"tunnel_id"`
  BackupTunnelIDs []string `json:"backup_tunnel_ids"`
 }
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16*1024)).Decode(&req);err!=nil { writeJSON(w,400,map[string]string{"error":"invalid JSON"}); return }
 req.Mode=strings.ToLower(strings.TrimSpace(req.Mode));req.TunnelID=strings.TrimSpace(req.TunnelID)
 if req.Mode!="direct"&&req.Mode!="gre" { writeJSON(w,400,map[string]string{"error":"mode must be direct or gre"});return }
 if len(req.BackupTunnelIDs)>3 { writeJSON(w,400,map[string]string{"error":"up to three backup GRE tunnels are supported"});return }
 if req.Mode=="direct"&&(req.TunnelID!=""||len(req.BackupTunnelIDs)>0) { writeJSON(w,400,map[string]string{"error":"direct mode cannot include GRE tunnels"});return }
 if req.Mode=="gre"&&req.TunnelID=="" { writeJSON(w,400,map[string]string{"error":"a primary GRE tunnel is required"});return }
 var nodeID string
 if err:=s.db.QueryRowContext(r.Context(),`SELECT COALESCE(node_id,'') FROM saanei_panels WHERE id=$1::uuid`,panelID).Scan(&nodeID);err!=nil||nodeID=="" { writeJSON(w,409,map[string]string{"error":"Saanei panel must be mapped to its Iran node before configuring inbound routing"});return }
 if partnerOK&&!s.partnerHasResource(r,partner.ID,"node",nodeID) { writeJSON(w,403,map[string]string{"error":"the mapped Iran node is not assigned to your account"});return }
 ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second);defer cancel()
 _,tag,err:=s.loadPolicyInbound(ctx,panelID,inboundID)
 if err!=nil { writeJSON(w,409,map[string]string{"error":err.Error()});return }
 primary:=inboundPolicyTunnel{}
 backups:=make([]inboundPolicyTunnel,0,len(req.BackupTunnelIDs))
 if req.Mode=="gre" {
  primary,err=s.resolvePolicyTunnel(ctx,req.TunnelID,nodeID);if err!=nil { writeJSON(w,409,map[string]string{"error":err.Error()});return }
  seen:=map[string]bool{req.TunnelID:true}
  for _,id:=range req.BackupTunnelIDs {
   id=strings.TrimSpace(id)
   if id==""||seen[id] { writeJSON(w,400,map[string]string{"error":"backup tunnel IDs must be unique and non-empty"});return }
   seen[id]=true
   b,e:=s.resolvePolicyTunnel(ctx,id,nodeID);if e!=nil { writeJSON(w,409,map[string]string{"error":"backup tunnel "+id+": "+e.Error()});return }
   backups=append(backups,b)
  }
 }
 if req.Mode=="gre" {
  var online bool;var version string
  if err=s.db.QueryRowContext(ctx,`SELECT status='online' AND last_seen_at>now()-interval '90 seconds',COALESCE(agent_version,'') FROM nodes WHERE id=$1`,nodeID).Scan(&online,&version);err!=nil||!online||!agentVersionAtLeast(version,"0.14.0") { writeJSON(w,409,map[string]string{"error":"Iran Agent must be online and upgraded to version 0.14.0 or newer"});return }
 }
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil { writeJSON(w,500,map[string]string{"error":"database error"});return };defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,`SELECT pg_advisory_xact_lock(hashtext($1),hashtext($2))`,panelID,inboundID);err!=nil { writeJSON(w,500,map[string]string{"error":"could not lock inbound policy"});return }
 var mark sql.NullInt64
 var currentState string
 lookupErr:=tx.QueryRowContext(ctx,`SELECT fwmark,state FROM saanei_inbound_policies WHERE panel_id=$1::uuid AND inbound_id=$2 FOR UPDATE`,panelID,inboundID).Scan(&mark,&currentState)
 if lookupErr!=nil&&lookupErr!=sql.ErrNoRows { writeJSON(w,500,map[string]string{"error":"could not inspect existing inbound policy"});return }
 if currentState!=""&&currentState!="draft"&&currentState!="failed" { writeJSON(w,409,map[string]string{"error":"only draft or failed policies can be edited until live reconciliation is enabled"});return }
 if req.Mode=="gre"&&!mark.Valid {
  if _,err=tx.ExecContext(ctx,`SELECT pg_advisory_xact_lock(hashtext($1),43000)`,nodeID);err!=nil { writeJSON(w,500,map[string]string{"error":"could not reserve policy mark"});return }
  err=tx.QueryRowContext(ctx,`SELECT candidate FROM generate_series(53248,53503) candidate WHERE NOT EXISTS(SELECT 1 FROM saanei_inbound_policies p WHERE p.node_id=$1 AND p.fwmark=candidate) ORDER BY candidate LIMIT 1`,nodeID).Scan(&mark)
  if err==sql.ErrNoRows { writeJSON(w,409,map[string]string{"error":"all per-inbound routing marks are allocated on this node"});return }
  if err!=nil { writeJSON(w,500,map[string]string{"error":"could not allocate fwmark"});return }
 }
 if req.Mode=="direct" { mark=sql.NullInt64{} }
 backupJSON,_:=json.Marshal(req.BackupTunnelIDs)
 var id string
 err=tx.QueryRowContext(ctx,`INSERT INTO saanei_inbound_policies(panel_id,inbound_id,inbound_tag,node_id,mode,primary_tunnel_id,backup_tunnel_ids,fwmark,state,xray_status,agent_status,last_error)
 VALUES($1::uuid,$2,$3,$4,$5,NULLIF($6,'')::uuid,$7::jsonb,$8,'draft','not_applied','not_applied','')
 ON CONFLICT(panel_id,inbound_id) DO UPDATE SET inbound_tag=EXCLUDED.inbound_tag,node_id=EXCLUDED.node_id,mode=EXCLUDED.mode,primary_tunnel_id=EXCLUDED.primary_tunnel_id,backup_tunnel_ids=EXCLUDED.backup_tunnel_ids,fwmark=EXCLUDED.fwmark,state='draft',xray_status='not_applied',xray_error='',last_xray_check_at=NULL,next_xray_check_at=now(),agent_status='not_applied',last_error='',health_state='unknown',last_active_tunnel_id=NULL,primary_recovery_count=0,last_health_check_at=NULL,next_health_check_at=now(),updated_at=now()
 WHERE saanei_inbound_policies.state IN ('draft','failed')
 RETURNING id::text`,panelID,inboundID,tag,nodeID,req.Mode,primary.ID,string(backupJSON),mark).Scan(&id)
 if errors.Is(err,sql.ErrNoRows) { writeJSON(w,409,map[string]string{"error":"remove the active policy and wait for Agent cleanup before editing it"});return };if err!=nil { writeJSON(w,500,map[string]string{"error":"could not save inbound policy"});return }
 _,_=tx.ExecContext(ctx,`INSERT INTO events(severity,event_type,node_id,payload) VALUES('info','saanei.inbound_policy_drafted',$1,jsonb_build_object('panel_id',$2,'inbound_id',$3,'mode',$4))`,nodeID,panelID,inboundID,req.Mode)
 if err=tx.Commit();err!=nil { writeJSON(w,500,map[string]string{"error":"could not commit inbound policy"});return }
 var markValue any;if mark.Valid{markValue=mark.Int64}
 writeJSON(w,202,map[string]any{"id":id,"panel_id":panelID,"inbound_id":inboundID,"inbound_tag":tag,"node_id":nodeID,"mode":req.Mode,"primary_tunnel":primary,"backup_tunnels":backups,"fwmark":markValue,"state":"draft","applied":false,"message":"Policy saved as a draft. It has not changed Xray or host routing."})
}

func (s *Server) deleteInboundPolicy(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedOperator(r) { writeJSON(w,401,map[string]string{"error":"unauthorized"});return }
 panelID:=strings.TrimSpace(r.PathValue("id"));inboundID:=strings.TrimSpace(r.PathValue("inboundID"))
 if !parsePolicyInboundID(inboundID) { writeJSON(w,400,map[string]string{"error":"inbound ID must be a positive integer"});return }
 if u,ok:=s.partnerSession(r);ok&&!s.partnerHasResource(r,u.ID,"saanei_panel",panelID) { writeJSON(w,403,map[string]string{"error":"panel is not assigned to your account"});return }
 var id,mode,state string
 err:=s.db.QueryRowContext(r.Context(),`SELECT id::text,mode,state FROM saanei_inbound_policies WHERE panel_id=$1::uuid AND inbound_id=$2`,panelID,inboundID).Scan(&id,&mode,&state)
 if err==sql.ErrNoRows { writeJSON(w,404,map[string]string{"error":"inbound policy not found"});return }
 if err!=nil { writeJSON(w,400,map[string]string{"error":"invalid policy identifier"});return }
 if state=="draft"||state=="failed"||(state=="active"&&mode=="direct") {
  if _,err=s.db.ExecContext(r.Context(),`DELETE FROM saanei_inbound_policies WHERE id=$1::uuid AND state IN ('draft','failed','active')`,id);err!=nil { writeJSON(w,500,map[string]string{"error":"could not delete inbound policy"});return }
  writeJSON(w,200,map[string]any{"deleted":true,"applied":false});return
 }
 if state=="active"&&mode=="gre" {
  res,e:=s.db.ExecContext(r.Context(),`UPDATE saanei_inbound_policies SET state='removing',xray_status='remove_queued',agent_status='installed',last_error='',updated_at=now() WHERE id=$1::uuid AND state='active'`,id)
  if e!=nil { writeJSON(w,500,map[string]string{"error":"could not queue inbound policy removal"});return }
  affected,_:=res.RowsAffected();if affected==0 { writeJSON(w,409,map[string]string{"error":"policy state changed; refresh and retry"});return }
  writeJSON(w,http.StatusAccepted,map[string]any{"id":id,"state":"removing","message":"Darkoob will remove and verify the Xray routing rule first, then ask the Iran Agent to remove the dedicated fwmark route. The fwmark remains reserved until Agent confirmation."});return
 }
 writeJSON(w,409,map[string]string{"error":"policy is applying, removing, or degraded; reconcile it before deleting"})
}

func parsePolicyInboundID(raw string) bool { n,err:=strconv.ParseInt(raw,10,64);return err==nil&&n>0 }
