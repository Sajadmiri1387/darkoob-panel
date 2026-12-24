package api

import (
 "context"
 "database/sql"
 "encoding/json"
 "net"
 "net/http"
 "strconv"
 "strings"
 "time"
)

type greRouteRequest struct { DestinationCIDR string `json:"destination_cidr"`; BackupTunnelID string `json:"backup_tunnel_id"`; BackupTunnelIDs []string `json:"backup_tunnel_ids"` }

func agentVersionAtLeast(current,required string)bool{
 parse:=func(v string)[]int{parts:=strings.Split(strings.SplitN(strings.TrimSpace(v),"-",2)[0],".");out:=make([]int,len(parts));for i,p:=range parts{n,err:=strconv.Atoi(p);if err!=nil{return nil};out[i]=n};return out}
 a,b:=parse(current),parse(required);if len(a)==0||len(b)==0{return false}
 for i:=0;i<len(a)&&i<len(b);i++{if a[i]>b[i]{return true};if a[i]<b[i]{return false}}
 return len(a)>=len(b)
}
func normalizeIPv4CIDR(raw string)(string,bool){
 ip,network,err:=net.ParseCIDR(strings.TrimSpace(raw))
 if err!=nil||ip.To4()==nil||network==nil{return "",false}
 ones,_:=network.Mask.Size()
 if ones<8{return "",false}
 return network.String(),true
}

func (s *Server) listTunnelRoutes(w http.ResponseWriter,r *http.Request){
 if !s.authorizedRead(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 tunnelID:=strings.TrimSpace(r.PathValue("id"))
 if u,ok:=s.partnerSession(r);ok&&!s.partnerOwnsTunnel(r,u.ID,tunnelID)&&!s.partnerHasResource(r,u.ID,"tunnel",tunnelID){writeJSON(w,403,map[string]string{"error":"tunnel is not assigned to your account"});return}
 var exists bool
 if err:=s.db.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM tunnels WHERE id=$1::uuid)`,tunnelID).Scan(&exists);err!=nil||!exists{writeJSON(w,404,map[string]string{"error":"tunnel not found"});return}
 rows,err:=s.db.QueryContext(r.Context(),`SELECT id::text,node_id,destination_cidr::text,host(peer_ip),status,COALESCE(backup_tunnel_id::text,''),COALESCE(active_tunnel_id::text,''),failover_state,primary_reachable,backup_reachable,last_check_at,created_at,updated_at,COALESCE(backup_paths,'[]'::jsonb) FROM tunnel_routes WHERE tunnel_id=$1::uuid ORDER BY created_at DESC`,tunnelID)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not load tunnel routes"});return}
 defer rows.Close()
 items:=make([]map[string]any,0)
 for rows.Next(){var id,node,cidr,peer,status,backupID,activeID,failoverState string;var primaryReach,backupReach sql.NullBool;var lastCheck sql.NullTime;var created,updated time.Time;var backupPaths []byte
  if err=rows.Scan(&id,&node,&cidr,&peer,&status,&backupID,&activeID,&failoverState,&primaryReach,&backupReach,&lastCheck,&created,&updated,&backupPaths);err!=nil{writeJSON(w,500,map[string]string{"error":"could not read tunnel routes"});return}
  var primaryValue,backupValue,lastCheckValue any
  if primaryReach.Valid{primaryValue=primaryReach.Bool};if backupReach.Valid{backupValue=backupReach.Bool};if lastCheck.Valid{lastCheckValue=lastCheck.Time}
  items=append(items,map[string]any{"id":id,"node_id":node,"destination_cidr":cidr,"peer_ip":peer,"status":status,"backup_tunnel_id":backupID,"backup_tunnels":json.RawMessage(backupPaths),"active_tunnel_id":activeID,"failover_state":failoverState,"primary_reachable":primaryValue,"backup_reachable":backupValue,"last_check_at":lastCheckValue,"created_at":created,"updated_at":updated})
 }
 if err=rows.Err();err!=nil{writeJSON(w,500,map[string]string{"error":"could not read tunnel routes"});return}
 writeJSON(w,200,map[string]any{"items":items})
}

func (s *Server) createTunnelRoute(w http.ResponseWriter,r *http.Request){
 partnerUser,partnerAllowed:=s.authorizedTunnelManager(r);if !partnerAllowed{writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 enabled,featureErr:=s.featureEnabled(r,"tunnels.gre");if featureErr!=nil{writeJSON(w,500,map[string]string{"error":"could not verify plan"});return};if !enabled{writeJSON(w,403,map[string]string{"error":"Premium entitlement required","required_feature":"tunnels.gre"});return}
 tunnelID:=strings.TrimSpace(r.PathValue("id"))
 if partnerUser.ID!=""&&!s.partnerOwnsTunnel(r,partnerUser.ID,tunnelID){writeJSON(w,403,map[string]string{"error":"only your own tunnels can receive routes"});return}
 var q greRouteRequest
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,8192)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 cidr,ok:=normalizeIPv4CIDR(q.DestinationCIDR);if !ok{writeJSON(w,400,map[string]string{"error":"یک شبکه IPv4 معتبر وارد کن؛ مسیر پیش‌فرض 0.0.0.0/0 عمداً مجاز نیست."});return}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var engine,status,localNode,remoteNode,localAgentVersion string;var cfgRaw []byte;var localOnline,remoteOnline bool
 err=tx.QueryRowContext(r.Context(),`SELECT t.engine,t.status,local_ep.node_id,remote_ep.node_id,t.config,COALESCE(local_n.agent_version,''),local_n.status='online' AND local_n.last_seen_at>now()-interval '90 seconds',remote_n.status='online' AND remote_n.last_seen_at>now()-interval '90 seconds' FROM tunnels t JOIN tunnel_endpoints local_ep ON local_ep.tunnel_id=t.id AND local_ep.side='local' JOIN nodes local_n ON local_n.id=local_ep.node_id JOIN tunnel_endpoints remote_ep ON remote_ep.tunnel_id=t.id AND remote_ep.side='remote' JOIN nodes remote_n ON remote_n.id=remote_ep.node_id WHERE t.id=$1::uuid FOR UPDATE OF t`,tunnelID).Scan(&engine,&status,&localNode,&remoteNode,&cfgRaw,&localAgentVersion,&localOnline,&remoteOnline)
 if err==sql.ErrNoRows{writeJSON(w,404,map[string]string{"error":"tunnel not found or not paired"});return};if err!=nil{writeJSON(w,500,map[string]string{"error":"could not inspect tunnel"});return}
 if engine!="gre"||status!="active"{writeJSON(w,409,map[string]string{"error":"فقط تونل GRE فعال امکان دریافت Route دارد."});return};if !localOnline||!remoteOnline{writeJSON(w,409,map[string]string{"error":"Agent هر دو سرور باید آنلاین باشند."});return}
 var cfg struct{RemoteTunnelIP string `json:"remote_tunnel_ip"`};if json.Unmarshal(cfgRaw,&cfg)!=nil||net.ParseIP(cfg.RemoteTunnelIP)==nil||net.ParseIP(cfg.RemoteTunnelIP).To4()==nil{writeJSON(w,409,map[string]string{"error":"GRE peer address is missing or invalid"});return}
 iface:="dkgre"+strings.ReplaceAll(tunnelID,"-","")[:8]
 ids:=append([]string(nil),q.BackupTunnelIDs...);if len(ids)==0&&strings.TrimSpace(q.BackupTunnelID)!=""{ids=append(ids,strings.TrimSpace(q.BackupTunnelID))};if len(ids)>5{writeJSON(w,400,map[string]string{"error":"حداکثر پنج تونل پشتیبان با اولویت قابل تعریف است."});return}
 if len(ids)>0&&!agentVersionAtLeast(localAgentVersion,"0.8.0"){writeJSON(w,409,map[string]string{"error":"برای Failover چندمسیره، Agent سرور ایران باید به نسخه 0.8.0 یا جدیدتر به‌روزرسانی شود."});return}
 seen:=map[string]bool{tunnelID:true};backupPaths:=make([]map[string]string,0,len(ids))
 for _,id:=range ids{id=strings.TrimSpace(id);if id==""||seen[id]{writeJSON(w,400,map[string]string{"error":"تونل پشتیبان تکراری یا نامعتبر است."});return};seen[id]=true
  if partnerUser.ID!=""&&!s.partnerOwnsTunnel(r,partnerUser.ID,id){writeJSON(w,403,map[string]string{"error":"backup tunnel is not owned by your partner account"});return}
  var be,bs,bl string;var raw []byte;var blo,bro bool
  err=tx.QueryRowContext(r.Context(),`SELECT bt.engine,bt.status,bl.node_id,bt.config,bln.status='online' AND bln.last_seen_at>now()-interval '90 seconds',brn.status='online' AND brn.last_seen_at>now()-interval '90 seconds' FROM tunnels bt JOIN tunnel_endpoints bl ON bl.tunnel_id=bt.id AND bl.side='local' JOIN nodes bln ON bln.id=bl.node_id JOIN tunnel_endpoints br ON br.tunnel_id=bt.id AND br.side='remote' JOIN nodes brn ON brn.id=br.node_id WHERE bt.id=$1::uuid FOR UPDATE OF bt`,id).Scan(&be,&bs,&bl,&raw,&blo,&bro)
  if err!=nil||be!="gre"||bs!="active"||bl!=localNode||!blo||!bro{writeJSON(w,409,map[string]string{"error":"هر تونل پشتیبان باید GRE فعال از همان سرور ایران باشد و هر دو Agent آن آنلاین باشند."});return}
  var bc struct{RemoteTunnelIP string `json:"remote_tunnel_ip"`};if json.Unmarshal(raw,&bc)!=nil||net.ParseIP(bc.RemoteTunnelIP)==nil||net.ParseIP(bc.RemoteTunnelIP).To4()==nil{writeJSON(w,409,map[string]string{"error":"آدرس GRE تونل پشتیبان معتبر نیست."});return}
  backupPaths=append(backupPaths,map[string]string{"tunnel_id":id,"interface":"dkgre"+strings.ReplaceAll(id,"-","")[:8],"peer_ip":bc.RemoteTunnelIP})
 }
 backupID,backupIface,backupPeer:="","","";if len(backupPaths)>0{backupID=backupPaths[0]["tunnel_id"];backupIface=backupPaths[0]["interface"];backupPeer=backupPaths[0]["peer_ip"]}
 if _,err=tx.ExecContext(r.Context(),`SELECT pg_advisory_xact_lock(hashtext($1),hashtext($2))`,localNode,cidr);err!=nil{writeJSON(w,500,map[string]string{"error":"could not lock destination route"});return}
 var routeExists bool;if err=tx.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM tunnel_routes WHERE node_id=$1 AND destination_cidr=$2::cidr AND status IN ('applying','active','removing','degraded'))`,localNode,cidr).Scan(&routeExists);err!=nil{writeJSON(w,500,map[string]string{"error":"could not inspect existing destination routes"});return};if routeExists{writeJSON(w,409,map[string]string{"error":"برای این شبکه مقصد روی سرور ایران از قبل Route فعال یا در حال اجرا وجود دارد."});return}
 backupJSON,_:=json.Marshal(backupPaths);var routeID string
 err=tx.QueryRowContext(r.Context(),`INSERT INTO tunnel_routes(tunnel_id,node_id,destination_cidr,peer_ip,backup_tunnel_id,backup_interface,backup_peer_ip,backup_paths,active_tunnel_id,failover_state,next_check_at,status) VALUES($1::uuid,$2,$3::cidr,$4::inet,NULLIF($5,'')::uuid,NULLIF($6,''),NULLIF($7,'')::inet,$8::jsonb,$1::uuid,'primary',CASE WHEN $9::int>0 THEN now()+interval '20 seconds' ELSE NULL END,'applying') RETURNING id::text`,tunnelID,localNode,cidr,cfg.RemoteTunnelIP,backupID,backupIface,backupPeer,string(backupJSON),len(backupPaths)).Scan(&routeID)
 if err!=nil{writeJSON(w,409,map[string]string{"error":"این Route قبلاً برای این تونل ثبت شده یا ذخیره آن ممکن نیست."});return}
 payload,_:=json.Marshal(map[string]any{"route_id":routeID,"tunnel_id":tunnelID,"interface":iface,"destination_cidr":cidr,"peer_ip":cfg.RemoteTunnelIP,"backup_tunnel_id":backupID,"backup_interface":backupIface,"backup_peer_ip":backupPeer,"backup_paths":backupPaths,"active_tunnel_id":tunnelID})
 _,err=tx.ExecContext(r.Context(),`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'gre_route_apply',$2::jsonb,'queued',now()+interval '5 minutes')`,localNode,string(payload));if err!=nil{writeJSON(w,500,map[string]string{"error":"could not queue route command"});return}
 _,_=tx.ExecContext(r.Context(),`INSERT INTO events(severity,event_type,node_id,payload) VALUES('info','tunnel.route_queued',$1,jsonb_build_object('tunnel_id',$2,'route_id',$3,'destination_cidr',$4,'backup_count',$5))`,localNode,tunnelID,routeID,cidr,len(backupPaths))
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not commit route request"});return}
 writeJSON(w,202,map[string]any{"id":routeID,"tunnel_id":tunnelID,"node_id":localNode,"destination_cidr":cidr,"peer_ip":cfg.RemoteTunnelIP,"backup_tunnels":backupPaths,"status":"applying","message":"Route command queued on Iran Agent. It will be active after acknowledgement."})
}

func (s *Server) deleteTunnelRoute(w http.ResponseWriter,r *http.Request){
 partnerUser,partnerAllowed:=s.authorizedTunnelManager(r);if !partnerAllowed{writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 routeID:=strings.TrimSpace(r.PathValue("id"))
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var tunnelID,nodeID,cidr,peer,status string
 err=tx.QueryRowContext(r.Context(),`SELECT tunnel_id::text,node_id,destination_cidr::text,host(peer_ip),status FROM tunnel_routes WHERE id=$1::uuid FOR UPDATE`,routeID).Scan(&tunnelID,&nodeID,&cidr,&peer,&status)
 if err==sql.ErrNoRows{writeJSON(w,404,map[string]string{"error":"route not found"});return}
 if err!=nil{writeJSON(w,400,map[string]string{"error":"invalid route id"});return}
 if partnerUser.ID!=""&&!s.partnerOwnsTunnel(r,partnerUser.ID,tunnelID){writeJSON(w,403,map[string]string{"error":"route does not belong to your tunnel"});return}
 if status=="removing"{writeJSON(w,409,map[string]string{"error":"route removal is already in progress"});return}
 var online bool
 if err=tx.QueryRowContext(r.Context(),`SELECT status='online' AND last_seen_at>now()-interval '90 seconds' FROM nodes WHERE id=$1`,nodeID).Scan(&online);err!=nil||!online{writeJSON(w,409,map[string]string{"error":"Agent این سرور آنلاین نیست؛ Route حذف نشد."});return}
 var iface string
 iface="dkgre"+strings.ReplaceAll(tunnelID,"-","")[:8]
 payload,_:=json.Marshal(map[string]string{"route_id":routeID,"tunnel_id":tunnelID,"interface":iface,"destination_cidr":cidr,"peer_ip":peer})
 if _,err=tx.ExecContext(r.Context(),`UPDATE tunnel_routes SET status='removing',updated_at=now() WHERE id=$1::uuid`,routeID);err!=nil{writeJSON(w,500,map[string]string{"error":"could not mark route for removal"});return}
 if _,err=tx.ExecContext(r.Context(),`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'gre_route_remove',$2::jsonb,'queued',now()+interval '5 minutes')`,nodeID,string(payload));err!=nil{writeJSON(w,500,map[string]string{"error":"could not queue route removal"});return}
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not commit route removal"});return}
 writeJSON(w,202,map[string]any{"id":routeID,"status":"removing","message":"Route removal queued; the record will be deleted after Agent confirmation."})
}

func (s *Server) queueDueGREFailoverChecks(ctx context.Context,nodeID string)error{
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 rows,err:=tx.QueryContext(ctx,`SELECT r.id::text,r.tunnel_id::text,r.destination_cidr::text,host(r.peer_ip),COALESCE(r.backup_paths,'[]'::jsonb),COALESCE(r.active_tunnel_id::text,r.tunnel_id::text),COALESCE(n.agent_version,'') FROM tunnel_routes r JOIN nodes n ON n.id=r.node_id JOIN tunnels primary_t ON primary_t.id=r.tunnel_id WHERE r.node_id=$1 AND r.status='active' AND jsonb_array_length(COALESCE(r.backup_paths,'[]'::jsonb))>0 AND r.next_check_at IS NOT NULL AND r.next_check_at<=now() AND primary_t.status='active' AND NOT EXISTS(SELECT 1 FROM node_commands c WHERE c.node_id=r.node_id AND c.command_type='gre_route_failover_check' AND c.payload->>'route_id'=r.id::text AND c.status IN ('queued','leased')) ORDER BY r.next_check_at LIMIT 10 FOR UPDATE OF r SKIP LOCKED`,nodeID)
 if err!=nil{return err}
 type routeCheck struct{route,tunnel,cidr,peer,active,agentVersion string;backups []byte};checks:=make([]routeCheck,0)
 for rows.Next(){var v routeCheck;if err=rows.Scan(&v.route,&v.tunnel,&v.cidr,&v.peer,&v.backups,&v.active,&v.agentVersion);err!=nil{rows.Close();return err};checks=append(checks,v)}
 if err=rows.Err();err!=nil{rows.Close();return err};rows.Close()
 for _,v:=range checks{
  if !agentVersionAtLeast(v.agentVersion,"0.8.0"){if _,err=tx.ExecContext(ctx,`UPDATE tunnel_routes SET next_check_at=now()+interval '5 minutes',failover_state='degraded' WHERE id=$1::uuid`,v.route);err!=nil{return err};continue}
  payload,_:=json.Marshal(map[string]any{"route_id":v.route,"tunnel_id":v.tunnel,"destination_cidr":v.cidr,"peer_ip":v.peer,"interface":"dkgre"+strings.ReplaceAll(v.tunnel,"-","")[:8],"backup_paths":json.RawMessage(v.backups),"active_tunnel_id":v.active})
  if _,err=tx.ExecContext(ctx,`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'gre_route_failover_check',$2::jsonb,'queued',now()+interval '2 minutes')`,nodeID,string(payload));err!=nil{return err}
  if _,err=tx.ExecContext(ctx,`UPDATE tunnel_routes SET next_check_at=now()+interval '30 seconds' WHERE id=$1::uuid`,v.route);err!=nil{return err}
 }
 return tx.Commit()
}
