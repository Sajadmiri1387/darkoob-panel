package api

import (
 "crypto/rand"
 "database/sql"
 "encoding/json"
 "net/http"
 "net"
 "strconv"
 "strings"
)

type tunnelStartRequest struct {
 Name string `json:"name"`
 Engine string `json:"engine"`
 IranNodeID string `json:"iran_node_id"`
 Port int `json:"port"`
 Config json.RawMessage `json:"config"`
}

// createTunnelWithPairCode creates the Iran-side tunnel record and issues a
// short-lived, single-use pairing secret. The secret itself is never persisted.
func (s *Server) createTunnelWithPairCode(w http.ResponseWriter,r *http.Request) {
 partnerUser,partnerAllowed:=s.authorizedTunnelManager(r);if !partnerAllowed{writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 var q tunnelStartRequest
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,65536)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 q.Name=strings.TrimSpace(q.Name);q.Engine=strings.ToLower(strings.TrimSpace(q.Engine));q.IranNodeID=strings.TrimSpace(q.IranNodeID)
 if q.Name==""||len(q.Name)>120||q.IranNodeID==""{writeJSON(w,400,map[string]string{"error":"name and Iran server are required"});return}
 if q.Engine!="gre"&&(q.Port<1||q.Port>65535){writeJSON(w,400,map[string]string{"error":"port must be between 1 and 65535"});return}
 if q.Engine=="gre"&&q.Port!=0&&(q.Port<1||q.Port>65535){writeJSON(w,400,map[string]string{"error":"invalid GRE port"});return}
 features:=map[string]string{"tcp-forward":"tunnels.basic","wireguard":"tunnels.wireguard","gre":"tunnels.gre","frp":"tunnels.frp","backhaul":"tunnels.backhaul"}
 feature,ok:=features[q.Engine];if !ok{writeJSON(w,400,map[string]string{"error":"unsupported tunnel engine"});return}
 if !tunnelEngineImplemented(q.Engine) {writeJSON(w,http.StatusNotImplemented,map[string]string{"error":"این موتور هنوز آداپتور اجرایی ندارد؛ فعلاً GRE و WireGuard قابل نصب و تست هستند."});return}
 enabled,err:=s.featureEnabled(r,feature);if err!=nil{writeJSON(w,500,map[string]string{"error":"could not verify plan"});return};if !enabled{writeJSON(w,403,map[string]string{"error":"Premium entitlement required","required_feature":feature});return}
 cfg:=q.Config;if len(cfg)==0{cfg=[]byte("{}")};if !json.Valid(cfg){writeJSON(w,400,map[string]string{"error":"config must be valid JSON"});return};if q.Engine=="wireguard"{var wgCfg struct{InterfaceAddress string `json:"interface_address"`;PeerAllowedIPs string `json:"peer_allowed_ips"`;ListenPort int `json:"listen_port"`};if json.Unmarshal(cfg,&wgCfg)!=nil{writeJSON(w,400,map[string]string{"error":"invalid WireGuard configuration"});return};if wgCfg.ListenPort!=q.Port{writeJSON(w,400,map[string]string{"error":"WireGuard listen_port must match the selected tunnel port"});return};if _,e:=validWireGuardAddressPair(wgCfg.InterfaceAddress,wgCfg.PeerAllowedIPs);e!=nil{writeJSON(w,400,map[string]string{"error":e.Error()});return}};if q.Engine=="tcp-forward"&&q.Port<1024{writeJSON(w,400,map[string]string{"error":"TCP Forward listen port must be between 1024 and 65535"});return};if q.Engine=="tcp-forward"{var tcpCfg struct{TargetPort int `json:"target_port"`};if json.Unmarshal(cfg,&tcpCfg)!=nil||tcpCfg.TargetPort<1||tcpCfg.TargetPort>65535{writeJSON(w,400,map[string]string{"error":"TCP Forward requires a valid destination port on the outside server"});return}}
 if partnerUser.ID!="" {
  if !s.partnerHasResource(r,partnerUser.ID,"node",q.IranNodeID){writeJSON(w,403,map[string]string{"error":"Iran server is not assigned to your partner account"});return}
  var count,max int
  if err=s.db.QueryRowContext(r.Context(),`SELECT count(*),p.max_tunnels FROM tunnels t CROSS JOIN partner_profiles p WHERE p.user_id=$1 AND (t.owner_user_id=$1 OR EXISTS(SELECT 1 FROM partner_resource_access a WHERE a.partner_user_id=$1 AND a.resource_type='tunnel' AND a.resource_id=t.id::text)) GROUP BY p.max_tunnels`,partnerUser.ID).Scan(&count,&max);err!=nil&&err!=sql.ErrNoRows{writeJSON(w,500,map[string]string{"error":"could not verify partner tunnel quota"});return}
  if max>0&&count>=max{writeJSON(w,403,map[string]string{"error":"partner tunnel quota reached"});return}
 }
 var address sql.NullString
 if err=s.db.QueryRowContext(r.Context(),"SELECT host(public_address) FROM nodes WHERE id=$1 AND status<>'disabled'",q.IranNodeID).Scan(&address);err!=nil{writeJSON(w,400,map[string]string{"error":"Iran server not found or disabled"});return}
 raw:=make([]byte,24);if _,err=rand.Read(raw);err!=nil{writeJSON(w,500,map[string]string{"error":"could not generate pairing code"});return}
 code:=encodePairCode(raw)
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var tunnelID string
 ownerID:=any(nil);if partnerUser.ID!=""{ownerID=partnerUser.ID}
 err=tx.QueryRowContext(r.Context(),"INSERT INTO tunnels(name,engine,status,config,owner_user_id) VALUES($1,$2,'awaiting_pair',$3::jsonb,$4) RETURNING id::text",q.Name,q.Engine,string(cfg),ownerID).Scan(&tunnelID)
 if err==nil{_,err=tx.ExecContext(r.Context(),"INSERT INTO tunnel_endpoints(tunnel_id,node_id,side,address,port) VALUES($1::uuid,$2,'local',NULLIF($3,'')::inet,NULLIF($4,0))",tunnelID,q.IranNodeID,address.String,q.Port)}
 if err==nil{_,err=tx.ExecContext(r.Context(),"INSERT INTO tunnel_pairings(tunnel_id,code_hash,expires_at) VALUES($1::uuid,$2,now()+interval '15 minutes')",tunnelID,hashToken(code))}
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not create tunnel pairing"});return}
 _,_=tx.ExecContext(r.Context(),"INSERT INTO events(severity,event_type,node_id,payload) VALUES('info','tunnel.pairing_created',$1,jsonb_build_object('tunnel_id',$2,'engine',$3))",q.IranNodeID,tunnelID,q.Engine)
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not commit tunnel pairing"});return}
 writeJSON(w,201,map[string]any{"id":tunnelID,"name":q.Name,"engine":q.Engine,"status":"awaiting_pair","pairing_code":code,"expires_in_seconds":900,"message":"Pairing code created. Enter it on the outside server within 15 minutes."})
}

func (s *Server) pairTunnel(w http.ResponseWriter,r *http.Request) {
 partnerUser,partnerAllowed:=s.authorizedTunnelManager(r);if !partnerAllowed{writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 var q struct{Code string `json:"code"`;OutsideNodeID string `json:"outside_node_id"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16384)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 q.Code=strings.TrimSpace(q.Code);q.OutsideNodeID=strings.TrimSpace(q.OutsideNodeID)
 if len(q.Code)<24||len(q.Code)>128||q.OutsideNodeID==""{writeJSON(w,400,map[string]string{"error":"valid pairing code and outside server are required"});return}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var tunnelID,iranNodeID,iranAgentVersion,ownerUserID string;var port sql.NullInt64;var engine string;var cfgRaw []byte;var iranPublic sql.NullString;var iranOnline bool
 err=tx.QueryRowContext(r.Context(),`SELECT p.tunnel_id::text,e.node_id,e.port,t.engine,t.config,host(n.public_address),n.status='online' AND n.last_seen_at>now()-interval '90 seconds',COALESCE(n.agent_version,''),COALESCE(t.owner_user_id::text,'')
 FROM tunnel_pairings p JOIN tunnels t ON t.id=p.tunnel_id
 JOIN tunnel_endpoints e ON e.tunnel_id=t.id AND e.side='local'
 JOIN nodes n ON n.id=e.node_id
 WHERE p.code_hash=$1 AND p.used_at IS NULL AND p.expires_at>now() AND t.status='awaiting_pair'
 FOR UPDATE OF p,t`,hashToken(q.Code)).Scan(&tunnelID,&iranNodeID,&port,&engine,&cfgRaw,&iranPublic,&iranOnline,&iranAgentVersion,&ownerUserID)
 if err==sql.ErrNoRows{writeJSON(w,400,map[string]string{"error":"pairing code is invalid, expired, or already used"});return}
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not validate pairing code"});return}
 if iranNodeID==q.OutsideNodeID{writeJSON(w,400,map[string]string{"error":"Iran and outside servers must be different"});return}
 if partnerUser.ID!="" && (ownerUserID!=partnerUser.ID || !s.partnerHasResource(r,partnerUser.ID,"node",iranNodeID) || !s.partnerHasResource(r,partnerUser.ID,"node",q.OutsideNodeID)){writeJSON(w,403,map[string]string{"error":"pairing code or one of the servers is outside your assigned resources"});return}
 var outsideAddress sql.NullString;var outsideOnline bool;var outsideAgentVersion string
 if err=tx.QueryRowContext(r.Context(),`SELECT host(public_address),status='online' AND last_seen_at>now()-interval '90 seconds',COALESCE(agent_version,'') FROM nodes WHERE id=$1 AND status<>'disabled'`,q.OutsideNodeID).Scan(&outsideAddress,&outsideOnline,&outsideAgentVersion);err!=nil{writeJSON(w,400,map[string]string{"error":"outside server not found or disabled"});return}
 _,err=tx.ExecContext(r.Context(),"INSERT INTO tunnel_endpoints(tunnel_id,node_id,side,address,port) VALUES($1::uuid,$2,'remote',NULLIF($3,'')::inet,$4)",tunnelID,q.OutsideNodeID,outsideAddress.String,port)
 if err==nil{_,err=tx.ExecContext(r.Context(),"UPDATE tunnel_pairings SET used_at=now(),paired_node_id=$2 WHERE tunnel_id=$1::uuid",tunnelID,q.OutsideNodeID)}
 nextStatus:="paired"
 if err==nil && engine=="wireguard" {
  if !iranOnline||!outsideOnline {writeJSON(w,409,map[string]string{"error":"برای اجرای WireGuard هر دو Agent باید آنلاین باشند."});return}
  if !agentVersionAtLeast(iranAgentVersion,"0.9.0")||!agentVersionAtLeast(outsideAgentVersion,"0.9.0") {writeJSON(w,409,map[string]string{"error":"برای WireGuard باید Agent نسخه 0.9.0 یا جدیدتر روی هر دو سرور نصب باشد."});return}
  if net.ParseIP(iranPublic.String)==nil||net.ParseIP(iranPublic.String).To4()==nil||net.ParseIP(outsideAddress.String)==nil||net.ParseIP(outsideAddress.String).To4()==nil {writeJSON(w,400,map[string]string{"error":"WireGuard currently requires public IPv4 addresses on both nodes"});return}
  var cfg struct{InterfaceAddress string `json:"interface_address"`;PeerAllowedIPs string `json:"peer_allowed_ips"`}
  if json.Unmarshal(cfgRaw,&cfg)!=nil {writeJSON(w,400,map[string]string{"error":"invalid WireGuard configuration"});return}
  peerIP,e:=validWireGuardAddressPair(cfg.InterfaceAddress,cfg.PeerAllowedIPs);if e!=nil{writeJSON(w,400,map[string]string{"error":e.Error()});return}
  localIP,localNet,_:=net.ParseCIDR(cfg.InterfaceAddress);prefix,_:=localNet.Mask.Size()
  remoteAddress:=peerIP+"/"+strconv.Itoa(prefix)
  iface:="dkwg"+strings.ReplaceAll(tunnelID,"-","")[:8]
  iranPayload,_:=json.Marshal(map[string]any{"tunnel_id":tunnelID,"interface":iface,"local_address":localIP.String()+"/"+strconv.Itoa(prefix),"peer_address":peerIP+"/32","listen_port":port.Int64})
  outsidePayload,_:=json.Marshal(map[string]any{"tunnel_id":tunnelID,"interface":iface,"local_address":remoteAddress,"peer_address":localIP.String()+"/32","listen_port":port.Int64})
  _,err=tx.ExecContext(r.Context(),`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'wireguard_prepare',$2::jsonb,'queued',now()+interval '5 minutes'),($3,'wireguard_prepare',$4::jsonb,'queued',now()+interval '5 minutes')`,iranNodeID,string(iranPayload),q.OutsideNodeID,string(outsidePayload))
  nextStatus="applying"
 }
 if err==nil && engine=="tcp-forward" {
  if !iranOnline||!outsideOnline {writeJSON(w,409,map[string]string{"error":"برای اجرای TCP Forward هر دو Agent باید آنلاین باشند."});return}
  if !agentVersionAtLeast(iranAgentVersion,"0.10.0") {writeJSON(w,409,map[string]string{"error":"برای TCP Forward باید Agent نسخه 0.10.0 یا جدیدتر روی سرور ایران نصب باشد."});return}
  ip:=net.ParseIP(outsideAddress.String);if ip==nil||ip.To4()==nil||ip.IsPrivate()||ip.IsLoopback()||ip.IsLinkLocalUnicast()||ip.IsUnspecified()||ip.IsMulticast() {writeJSON(w,400,map[string]string{"error":"TCP Forward currently requires a routable public IPv4 address on the outside node"});return}
  var cfg struct{TargetPort int `json:"target_port"`}
  if json.Unmarshal(cfgRaw,&cfg)!=nil||cfg.TargetPort<1||cfg.TargetPort>65535 {writeJSON(w,400,map[string]string{"error":"invalid TCP Forward destination port"});return}
  forwardID:="dktf"+strings.ReplaceAll(tunnelID,"-","")[:8]
  payload,_:=json.Marshal(map[string]any{"tunnel_id":tunnelID,"forward_id":forwardID,"listen_port":port.Int64,"target_host":ip.To4().String(),"target_port":cfg.TargetPort})
  _,err=tx.ExecContext(r.Context(),`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'tcp_forward_apply',$2::jsonb,'queued',now()+interval '5 minutes')`,iranNodeID,string(payload))
  nextStatus="applying"
 }
 if err==nil && engine=="gre" {
  if !iranOnline||!outsideOnline {writeJSON(w,409,map[string]string{"error":"برای اجرای GRE هر دو Agent باید آنلاین باشند."});return}
  var cfg struct{Local string `json:"local_tunnel_ip"`;Remote string `json:"remote_tunnel_ip"`}
  if json.Unmarshal(cfgRaw,&cfg)!=nil||!validGREPointToPointPair(cfg.Local,cfg.Remote) {writeJSON(w,400,map[string]string{"error":"GRE tunnel IPs must be the two distinct addresses of the same IPv4 /31 point-to-point subnet"});return}
  if net.ParseIP(iranPublic.String)==nil||net.ParseIP(iranPublic.String).To4()==nil||net.ParseIP(outsideAddress.String)==nil||net.ParseIP(outsideAddress.String).To4()==nil {writeJSON(w,400,map[string]string{"error":"GRE currently requires valid public IPv4 addresses on both nodes"});return}
  iface:="dkgre"+strings.ReplaceAll(tunnelID,"-","")[:8]
  iranPayload,_:=json.Marshal(map[string]string{"tunnel_id":tunnelID,"interface":iface,"local_public_ip":iranPublic.String,"remote_public_ip":outsideAddress.String,"local_tunnel_ip":cfg.Local,"remote_tunnel_ip":cfg.Remote})
  outsidePayload,_:=json.Marshal(map[string]string{"tunnel_id":tunnelID,"interface":iface,"local_public_ip":outsideAddress.String,"remote_public_ip":iranPublic.String,"local_tunnel_ip":cfg.Remote,"remote_tunnel_ip":cfg.Local})
  _,err=tx.ExecContext(r.Context(),`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'gre_apply',$2::jsonb,'queued',now()+interval '5 minutes'),($3,'gre_apply',$4::jsonb,'queued',now()+interval '5 minutes')`,iranNodeID,string(iranPayload),q.OutsideNodeID,string(outsidePayload))
  nextStatus="applying"
 }
 if err==nil{_,err=tx.ExecContext(r.Context(),"UPDATE tunnels SET status=$2,updated_at=now() WHERE id=$1::uuid",tunnelID,nextStatus)}
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not complete server pairing"});return}
 _,_=tx.ExecContext(r.Context(),"INSERT INTO events(severity,event_type,node_id,payload) VALUES('info','tunnel.servers_paired',$1,jsonb_build_object('tunnel_id',$2,'outside_node_id',$3,'engine',$4))",iranNodeID,tunnelID,q.OutsideNodeID,engine)
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not commit server pairing"});return}
 message:="Servers paired. Engine deployment is not yet enabled for this tunnel."
 if nextStatus=="applying"&&engine=="gre"{message="GRE apply commands queued on both nodes. The tunnel becomes active only after both Agents confirm success."}
 if nextStatus=="applying"&&engine=="wireguard"{message="WireGuard key generation queued on both nodes. Private keys remain on their respective servers; activation follows peer verification."}
 if nextStatus=="applying"&&engine=="tcp-forward"{message="TCP Forward listener deployment queued on the Iran node; activation follows a successful listener bind."}
 writeJSON(w,200,map[string]any{"id":tunnelID,"status":nextStatus,"iran_node_id":iranNodeID,"outside_node_id":q.OutsideNodeID,"engine":engine,"message":message})
}


// validGREPointToPointPair ensures the configured endpoint addresses form
// the two usable addresses of one RFC 3021 IPv4 /31 point-to-point link.
func validGREPointToPointPair(local, remote string) bool {
 localIP, remoteIP := net.ParseIP(strings.TrimSpace(local)).To4(), net.ParseIP(strings.TrimSpace(remote)).To4()
 if localIP == nil || remoteIP == nil { return false }
 for i := 0; i < 3; i++ { if localIP[i] != remoteIP[i] { return false } }
 return localIP[3]^remoteIP[3] == 1
}

func encodePairCode(raw []byte)string {
 const alphabet="ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
 out:=make([]byte,0,39)
 for i,b:=range raw {if i>0&&i%4==0{out=append(out,'-')};out=append(out,alphabet[int(b)&31])}
 return string(out)
}


// tunnelEngineImplemented is deliberately allow-listed: pairing must never
// imply that an engine is deployable before its Agent adapter exists.
func tunnelEngineImplemented(engine string) bool { return engine == "gre" || engine == "wireguard" || engine == "tcp-forward" }
