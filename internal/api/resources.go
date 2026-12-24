package api

import (
 "database/sql"
 "encoding/json"
 "net"
 "net/http"
 "strings"
 "time"
)

type nodeCreateRequest struct { ID string `json:"id"`; Name string `json:"name"`; PublicAddress string `json:"public_address"` }
type tunnelCreateRequest struct {
 Name string `json:"name"`
 Engine string `json:"engine"`
 Config json.RawMessage `json:"config"`
 SourceNodeID string `json:"source_node_id"`
 DestinationNodeID string `json:"destination_node_id"`
 Port int `json:"port"`
}

func (s *Server) createNode(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedOperator(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 var q nodeCreateRequest
 if e:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16384)).Decode(&q);e!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 q.ID=strings.TrimSpace(q.ID);q.Name=strings.TrimSpace(q.Name);q.PublicAddress=strings.TrimSpace(q.PublicAddress)
 if q.ID==""||len(q.ID)>96||q.Name==""||len(q.Name)>120{writeJSON(w,400,map[string]string{"error":"id and name are required"});return}
 if q.PublicAddress!=""&&net.ParseIP(q.PublicAddress)==nil{writeJSON(w,400,map[string]string{"error":"public_address must be an IP address"});return}
 _,e:=s.db.ExecContext(r.Context(),"INSERT INTO nodes(id,name,public_address,status) VALUES($1,$2,NULLIF($3,'')::inet,'pending')",q.ID,q.Name,q.PublicAddress)
 if e!=nil{writeJSON(w,409,map[string]string{"error":"could not create node; id may already exist"});return}
 _,_=s.db.ExecContext(r.Context(),"INSERT INTO events(severity,event_type,node_id) VALUES('info','node.created',$1)",q.ID)
 writeJSON(w,201,map[string]any{"id":q.ID,"name":q.Name,"status":"pending"})
}

func (s *Server) updateNode(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedOperator(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 id:=strings.TrimSpace(r.PathValue("id"))
 var q struct{Name *string `json:"name"`;PublicAddress *string `json:"public_address"`}
 if e:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16384)).Decode(&q);e!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 if q.Name==nil&&q.PublicAddress==nil{writeJSON(w,400,map[string]string{"error":"no fields to update"});return}
 name:="";if q.Name!=nil{name=strings.TrimSpace(*q.Name);if name==""||len(name)>120{writeJSON(w,400,map[string]string{"error":"invalid name"});return}}
 address:="";if q.PublicAddress!=nil{address=strings.TrimSpace(*q.PublicAddress);if address!=""&&net.ParseIP(address)==nil{writeJSON(w,400,map[string]string{"error":"invalid IP address"});return}}
 result,e:=s.db.ExecContext(r.Context(),"UPDATE nodes SET name=CASE WHEN $2='' THEN name ELSE $2 END,public_address=CASE WHEN $3 THEN NULLIF($4,'')::inet ELSE public_address END WHERE id=$1 AND status<>'disabled'",id,name,q.PublicAddress!=nil,address)
 if e!=nil{writeJSON(w,500,map[string]string{"error":"could not update node"});return};n,_:=result.RowsAffected();if n==0{writeJSON(w,404,map[string]string{"error":"node not found"});return}
 _,_=s.db.ExecContext(r.Context(),"INSERT INTO events(severity,event_type,node_id) VALUES('info','node.updated',$1)",id)
 if q.PublicAddress!=nil&&address!=""{s.syncCloudflareForNode(r.Context(),id)}
 writeJSON(w,200,map[string]string{"status":"updated"})
}

func (s *Server) deleteNode(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedOperator(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 id:=strings.TrimSpace(r.PathValue("id"))
 tx,e:=s.db.BeginTx(r.Context(),nil);if e!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 result,e:=tx.ExecContext(r.Context(),"UPDATE nodes SET status='disabled' WHERE id=$1 AND status<>'disabled'",id)
 if e!=nil{writeJSON(w,500,map[string]string{"error":"could not disable node"});return};n,_:=result.RowsAffected();if n==0{writeJSON(w,404,map[string]string{"error":"node not found"});return}
 if _,e=tx.ExecContext(r.Context(),"UPDATE agent_tokens SET revoked_at=now() WHERE node_id=$1 AND revoked_at IS NULL",id);e!=nil{writeJSON(w,500,map[string]string{"error":"could not revoke credentials"});return}
 _,_=tx.ExecContext(r.Context(),"INSERT INTO events(severity,event_type,node_id) VALUES('warning','node.disabled',$1)",id)
 if e=tx.Commit();e!=nil{writeJSON(w,500,map[string]string{"error":"commit failed"});return};w.WriteHeader(204)
}

func (s *Server) summary(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedRead(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 if _,ok:=s.partnerSession(r);ok{writeJSON(w,403,map[string]string{"error":"use the partner workspace summary"});return}
 var total,online,tunnels,active int
 e:=s.db.QueryRowContext(r.Context(),"SELECT count(*),count(*) FILTER(WHERE status='online' AND last_seen_at>now()-interval '90 seconds') FROM nodes WHERE status<>'disabled'").Scan(&total,&online)
 if e==nil{e=s.db.QueryRowContext(r.Context(),"SELECT count(*),count(*) FILTER(WHERE status='active') FROM tunnels").Scan(&tunnels,&active)}
 if e!=nil{writeJSON(w,500,map[string]string{"error":"could not load summary"});return}
 writeJSON(w,200,map[string]any{"nodes_total":total,"nodes_online":online,"tunnels_total":tunnels,"tunnels_active":active,"generated_at":time.Now().UTC()})
}

func (s *Server) listEvents(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedRead(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 if _,ok:=s.partnerSession(r);ok{writeJSON(w,403,map[string]string{"error":"event log is not available in partner accounts"});return}
 rows,e:=s.db.QueryContext(r.Context(),"SELECT id,severity,event_type,COALESCE(node_id,''),payload,created_at FROM events ORDER BY id DESC LIMIT 100")
 if e!=nil{writeJSON(w,500,map[string]string{"error":"could not load events"});return};defer rows.Close()
 items:=make([]map[string]any,0)
 for rows.Next(){var id int64;var severity,kind,node string;var payload []byte;var created time.Time;if e:=rows.Scan(&id,&severity,&kind,&node,&payload,&created);e!=nil{writeJSON(w,500,map[string]string{"error":"could not read events"});return};var data any;_=json.Unmarshal(payload,&data);items=append(items,map[string]any{"id":id,"severity":severity,"type":kind,"node_id":node,"payload":data,"created_at":created})}
 writeJSON(w,200,map[string]any{"items":items})
}

func (s *Server) listTunnels(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedRead(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 if err:=s.expireTunnelCommands(r.Context());err!=nil{writeJSON(w,500,map[string]string{"error":"could not reconcile expired tunnel commands"});return}
 partnerID:=any(nil);if u,ok:=s.partnerSession(r);ok{partnerID=u.ID}
 rows,e:=s.db.QueryContext(r.Context(),`SELECT t.id::text,t.name,t.engine,t.status,t.config,t.created_at,t.updated_at,
 COALESCE((SELECT json_agg(json_build_object('node_id',e.node_id,'node_name',n.name,'side',e.side,'address',host(e.address),'port',e.port) ORDER BY e.side) FROM tunnel_endpoints e JOIN nodes n ON n.id=e.node_id WHERE e.tunnel_id=t.id),'[]'::json)
 FROM tunnels t WHERE ($1::text IS NULL OR t.owner_user_id=$1::uuid OR EXISTS(SELECT 1 FROM partner_resource_access a WHERE a.partner_user_id=$1::uuid AND a.resource_type='tunnel' AND a.resource_id=t.id::text)) ORDER BY t.created_at DESC`, partnerID)
 if e!=nil{writeJSON(w,500,map[string]string{"error":"could not load tunnels"});return};defer rows.Close()
 items:=make([]map[string]any,0)
 for rows.Next(){var id,name,engine,status string;var cfg,endpoints []byte;var created,updated time.Time;if e:=rows.Scan(&id,&name,&engine,&status,&cfg,&created,&updated,&endpoints);e!=nil{writeJSON(w,500,map[string]string{"error":"could not read tunnels"});return};var config,endpointData any;_=json.Unmarshal(cfg,&config);_=json.Unmarshal(endpoints,&endpointData);items=append(items,map[string]any{"id":id,"name":name,"engine":engine,"status":status,"config":config,"endpoints":endpointData,"created_at":created,"updated_at":updated})}
 if e:=rows.Err();e!=nil{writeJSON(w,500,map[string]string{"error":"could not read tunnels"});return}
 writeJSON(w,200,map[string]any{"items":items})
}

func (s *Server) createTunnel(w http.ResponseWriter,r *http.Request) {
 partnerUser,partnerAllowed:=s.authorizedTunnelManager(r);if !partnerAllowed{writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 var q tunnelCreateRequest
 if e:=json.NewDecoder(http.MaxBytesReader(w,r.Body,65536)).Decode(&q);e!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 q.Name=strings.TrimSpace(q.Name);q.Engine=strings.ToLower(strings.TrimSpace(q.Engine))
 q.SourceNodeID=strings.TrimSpace(q.SourceNodeID);q.DestinationNodeID=strings.TrimSpace(q.DestinationNodeID)
 if q.Name==""||len(q.Name)>120{writeJSON(w,400,map[string]string{"error":"invalid tunnel name"});return}
 if q.SourceNodeID==""||q.DestinationNodeID==""||q.SourceNodeID==q.DestinationNodeID{writeJSON(w,400,map[string]string{"error":"two different source and destination servers are required"});return}
 if q.Engine=="gre" { if q.Port!=0&&(q.Port<1||q.Port>65535){writeJSON(w,400,map[string]string{"error":"port must be empty or between 1 and 65535"});return} } else if q.Port<1||q.Port>65535 {writeJSON(w,400,map[string]string{"error":"port must be between 1 and 65535"});return}
 features:=map[string]string{"tcp-forward":"tunnels.basic","wireguard":"tunnels.wireguard","gre":"tunnels.gre","frp":"tunnels.frp","backhaul":"tunnels.backhaul"}
 feature,ok:=features[q.Engine];if !ok{writeJSON(w,400,map[string]string{"error":"unsupported tunnel engine"});return}
 enabled,e:=s.featureEnabled(r,feature);if e!=nil{writeJSON(w,500,map[string]string{"error":"could not verify plan"});return};if !enabled{writeJSON(w,403,map[string]string{"error":"Premium entitlement required","required_feature":feature});return}
 cfg:=q.Config;if len(cfg)==0{cfg=[]byte("{}")};if !json.Valid(cfg){writeJSON(w,400,map[string]string{"error":"config must be valid JSON"});return}
 if partnerUser.ID!="" {
  if !s.partnerHasResource(r,partnerUser.ID,"node",q.SourceNodeID)||!s.partnerHasResource(r,partnerUser.ID,"node",q.DestinationNodeID){writeJSON(w,403,map[string]string{"error":"both tunnel endpoints must be assigned to your partner account"});return}
  var count,max int
  if e=s.db.QueryRowContext(r.Context(),`SELECT count(*),p.max_tunnels FROM tunnels t CROSS JOIN partner_profiles p WHERE p.user_id=$1 AND (t.owner_user_id=$1 OR EXISTS(SELECT 1 FROM partner_resource_access a WHERE a.partner_user_id=$1 AND a.resource_type='tunnel' AND a.resource_id=t.id::text)) GROUP BY p.max_tunnels`,partnerUser.ID).Scan(&count,&max);e!=nil&&e!=sql.ErrNoRows{writeJSON(w,500,map[string]string{"error":"could not verify partner quota"});return}
  if max>0&&count>=max{writeJSON(w,403,map[string]string{"error":"partner tunnel quota reached"});return}
 }
 var sourceAddress,destinationAddress sql.NullString
 if e=s.db.QueryRowContext(r.Context(),"SELECT host(public_address) FROM nodes WHERE id=$1 AND status<>'disabled'",q.SourceNodeID).Scan(&sourceAddress);e!=nil{writeJSON(w,400,map[string]string{"error":"source server not found or disabled"});return}
 if e=s.db.QueryRowContext(r.Context(),"SELECT host(public_address) FROM nodes WHERE id=$1 AND status<>'disabled'",q.DestinationNodeID).Scan(&destinationAddress);e!=nil{writeJSON(w,400,map[string]string{"error":"destination server not found or disabled"});return}
 tx,e:=s.db.BeginTx(r.Context(),nil);if e!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var id string
 ownerID:=any(nil);if partnerUser.ID!=""{ownerID=partnerUser.ID}
 e=tx.QueryRowContext(r.Context(),"INSERT INTO tunnels(name,engine,status,config,owner_user_id) VALUES($1,$2,'draft',$3::jsonb,$4) RETURNING id::text",q.Name,q.Engine,string(cfg),ownerID).Scan(&id)
 if e==nil{_,e=tx.ExecContext(r.Context(),"INSERT INTO tunnel_endpoints(tunnel_id,node_id,side,address,port) VALUES($1::uuid,$2,'local',NULLIF($3,'')::inet,NULLIF($4,0)),($1::uuid,$5,'remote',NULLIF($6,'')::inet,NULLIF($4,0))",id,q.SourceNodeID,sourceAddress.String,q.Port,q.DestinationNodeID,destinationAddress.String)}
 if e!=nil{writeJSON(w,500,map[string]string{"error":"could not save tunnel draft and endpoints"});return}
 _,_=tx.ExecContext(r.Context(),"INSERT INTO events(severity,event_type,payload) VALUES('info','tunnel.draft_created',jsonb_build_object('tunnel_id',$1,'engine',$2,'source_node_id',$3,'destination_node_id',$4))",id,q.Engine,q.SourceNodeID,q.DestinationNodeID)
 if e=tx.Commit();e!=nil{writeJSON(w,500,map[string]string{"error":"could not commit tunnel draft"});return}
 writeJSON(w,201,map[string]any{"id":id,"name":q.Name,"engine":q.Engine,"status":"draft","source_node_id":q.SourceNodeID,"destination_node_id":q.DestinationNodeID,"port":q.Port,"message":"Saved as draft with server endpoints; a compatible agent and engine adapter are still required to apply it."})
}

func (s *Server) featureEnabled(r *http.Request,feature string)(bool,error) {
 var raw,sig []byte;var expires time.Time
 e:=s.db.QueryRowContext(r.Context(),"SELECT license_payload,license_signature,expires_at FROM panel_license WHERE singleton=true AND license_payload IS NOT NULL").Scan(&raw,&sig,&expires)
 if e==sql.ErrNoRows{return containsFeature(standardFeatures,feature),nil};if e!=nil{return false,e}
 if time.Now().UTC().After(expires)||!verifyLicense(raw,sig){return containsFeature(standardFeatures,feature),nil}
 var payload signedLicensePayload;if e=json.Unmarshal(raw,&payload);e!=nil{return false,nil}
 var install string;if e=s.db.QueryRowContext(r.Context(),"SELECT installation_id::text FROM panel_license WHERE singleton=true").Scan(&install);e!=nil{return false,e}
 if payload.InstallationID!=install||payload.Tier!="premium"{return containsFeature(standardFeatures,feature),nil}
 return containsFeature(payload.Features,feature),nil
}
func containsFeature(fs []string,want string)bool{for _,f:=range fs{if f==want{return true}};return false}
