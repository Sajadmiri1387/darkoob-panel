package api

import (
 "database/sql"
 "encoding/json"
 "net"
 "net/http"
 "strings"
 "time"
)

type greRouteRequest struct { DestinationCIDR string `json:"destination_cidr"` }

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
 var exists bool
 if err:=s.db.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM tunnels WHERE id=$1::uuid)`,tunnelID).Scan(&exists);err!=nil||!exists{writeJSON(w,404,map[string]string{"error":"tunnel not found"});return}
 rows,err:=s.db.QueryContext(r.Context(),`SELECT id::text,node_id,destination_cidr::text,host(peer_ip),status,created_at,updated_at FROM tunnel_routes WHERE tunnel_id=$1::uuid ORDER BY created_at DESC`,tunnelID)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not load tunnel routes"});return}
 defer rows.Close()
 items:=make([]map[string]any,0)
 for rows.Next(){var id,node,cidr,peer,status string;var created,updated time.Time
  if err=rows.Scan(&id,&node,&cidr,&peer,&status,&created,&updated);err!=nil{writeJSON(w,500,map[string]string{"error":"could not read tunnel routes"});return}
  items=append(items,map[string]any{"id":id,"node_id":node,"destination_cidr":cidr,"peer_ip":peer,"status":status,"created_at":created,"updated_at":updated})
 }
 if err=rows.Err();err!=nil{writeJSON(w,500,map[string]string{"error":"could not read tunnel routes"});return}
 writeJSON(w,200,map[string]any{"items":items})
}

func (s *Server) createTunnelRoute(w http.ResponseWriter,r *http.Request){
 if !s.authorizedOperator(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 enabled,featureErr:=s.featureEnabled(r,"tunnels.gre");if featureErr!=nil{writeJSON(w,500,map[string]string{"error":"could not verify plan"});return};if !enabled{writeJSON(w,403,map[string]string{"error":"Premium entitlement required","required_feature":"tunnels.gre"});return}
 tunnelID:=strings.TrimSpace(r.PathValue("id"))
 var q greRouteRequest
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,8192)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 cidr,ok:=normalizeIPv4CIDR(q.DestinationCIDR)
 if !ok{writeJSON(w,400,map[string]string{"error":"یک شبکه IPv4 معتبر وارد کن؛ مسیر پیش‌فرض 0.0.0.0/0 عمداً مجاز نیست."});return}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var engine,status,localNode,remoteNode string
 var cfgRaw []byte
 var localOnline,remoteOnline bool
 err=tx.QueryRowContext(r.Context(),`SELECT t.engine,t.status,local_ep.node_id,remote_ep.node_id,t.config,
 local_n.status='online' AND local_n.last_seen_at>now()-interval '90 seconds',
 remote_n.status='online' AND remote_n.last_seen_at>now()-interval '90 seconds'
 FROM tunnels t
 JOIN tunnel_endpoints local_ep ON local_ep.tunnel_id=t.id AND local_ep.side='local'
 JOIN nodes local_n ON local_n.id=local_ep.node_id
 JOIN tunnel_endpoints remote_ep ON remote_ep.tunnel_id=t.id AND remote_ep.side='remote'
 JOIN nodes remote_n ON remote_n.id=remote_ep.node_id
 WHERE t.id=$1::uuid
 FOR UPDATE OF t`,tunnelID).Scan(&engine,&status,&localNode,&remoteNode,&cfgRaw,&localOnline,&remoteOnline)
 if err==sql.ErrNoRows{writeJSON(w,404,map[string]string{"error":"tunnel not found or not paired"});return}
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not inspect tunnel"});return}
 if engine!="gre"||status!="active"{writeJSON(w,409,map[string]string{"error":"فقط تونل GRE فعال امکان دریافت Route دارد."});return}
 if !localOnline||!remoteOnline{writeJSON(w,409,map[string]string{"error":"Agent هر دو سرور باید آنلاین باشند."});return}
 var cfg struct{RemoteTunnelIP string `json:"remote_tunnel_ip"`}
 if json.Unmarshal(cfgRaw,&cfg)!=nil||net.ParseIP(cfg.RemoteTunnelIP)==nil||net.ParseIP(cfg.RemoteTunnelIP).To4()==nil{writeJSON(w,409,map[string]string{"error":"GRE peer address is missing or invalid"});return}
 iface:="dkgre"+strings.ReplaceAll(tunnelID,"-","")[:8]
 var routeID string
 err=tx.QueryRowContext(r.Context(),`INSERT INTO tunnel_routes(tunnel_id,node_id,destination_cidr,peer_ip,status)
 VALUES($1::uuid,$2,$3::cidr,$4::inet,'applying') RETURNING id::text`,tunnelID,localNode,cidr,cfg.RemoteTunnelIP).Scan(&routeID)
 if err!=nil{writeJSON(w,409,map[string]string{"error":"این Route قبلاً برای این تونل ثبت شده یا ذخیره آن ممکن نیست."});return}
 payload,_:=json.Marshal(map[string]string{"route_id":routeID,"tunnel_id":tunnelID,"interface":iface,"destination_cidr":cidr,"peer_ip":cfg.RemoteTunnelIP})
 _,err=tx.ExecContext(r.Context(),`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at)
 VALUES($1,'gre_route_apply',$2::jsonb,'queued',now()+interval '5 minutes')`,localNode,string(payload))
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not queue route command"});return}
 _,_=tx.ExecContext(r.Context(),`INSERT INTO events(severity,event_type,node_id,payload) VALUES('info','tunnel.route_queued',$1,jsonb_build_object('tunnel_id',$2,'route_id',$3,'destination_cidr',$4))`,localNode,tunnelID,routeID,cidr)
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not commit route request"});return}
 writeJSON(w,202,map[string]any{"id":routeID,"tunnel_id":tunnelID,"node_id":localNode,"destination_cidr":cidr,"peer_ip":cfg.RemoteTunnelIP,"status":"applying","message":"Route command queued on Iran Agent. It will be active after acknowledgement."})
}

func (s *Server) deleteTunnelRoute(w http.ResponseWriter,r *http.Request){
 if !s.authorizedOperator(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 routeID:=strings.TrimSpace(r.PathValue("id"))
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var tunnelID,nodeID,cidr,peer,status string
 err=tx.QueryRowContext(r.Context(),`SELECT tunnel_id::text,node_id,host(destination_cidr),host(peer_ip),status FROM tunnel_routes WHERE id=$1::uuid FOR UPDATE`,routeID).Scan(&tunnelID,&nodeID,&cidr,&peer,&status)
 if err==sql.ErrNoRows{writeJSON(w,404,map[string]string{"error":"route not found"});return}
 if err!=nil{writeJSON(w,400,map[string]string{"error":"invalid route id"});return}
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
