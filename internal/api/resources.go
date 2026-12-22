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
type tunnelCreateRequest struct { Name string `json:"name"`; Engine string `json:"engine"`; Config json.RawMessage `json:"config"` }

func (s *Server) createNode(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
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
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 id:=strings.TrimSpace(r.PathValue("id"))
 var q struct{Name *string `json:"name"`;PublicAddress *string `json:"public_address"`}
 if e:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16384)).Decode(&q);e!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 if q.Name==nil&&q.PublicAddress==nil{writeJSON(w,400,map[string]string{"error":"no fields to update"});return}
 name:="";if q.Name!=nil{name=strings.TrimSpace(*q.Name);if name==""||len(name)>120{writeJSON(w,400,map[string]string{"error":"invalid name"});return}}
 address:="";if q.PublicAddress!=nil{address=strings.TrimSpace(*q.PublicAddress);if address!=""&&net.ParseIP(address)==nil{writeJSON(w,400,map[string]string{"error":"invalid IP address"});return}}
 result,e:=s.db.ExecContext(r.Context(),"UPDATE nodes SET name=CASE WHEN $2='' THEN name ELSE $2 END,public_address=CASE WHEN $3 THEN NULLIF($4,'')::inet ELSE public_address END WHERE id=$1 AND status<>'disabled'",id,name,q.PublicAddress!=nil,address)
 if e!=nil{writeJSON(w,500,map[string]string{"error":"could not update node"});return};n,_:=result.RowsAffected();if n==0{writeJSON(w,404,map[string]string{"error":"node not found"});return}
 _,_=s.db.ExecContext(r.Context(),"INSERT INTO events(severity,event_type,node_id) VALUES('info','node.updated',$1)",id)
 writeJSON(w,200,map[string]string{"status":"updated"})
}

func (s *Server) deleteNode(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 id:=strings.TrimSpace(r.PathValue("id"))
 tx,e:=s.db.BeginTx(r.Context(),nil);if e!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 result,e:=tx.ExecContext(r.Context(),"UPDATE nodes SET status='disabled' WHERE id=$1 AND status<>'disabled'",id)
 if e!=nil{writeJSON(w,500,map[string]string{"error":"could not disable node"});return};n,_:=result.RowsAffected();if n==0{writeJSON(w,404,map[string]string{"error":"node not found"});return}
 if _,e=tx.ExecContext(r.Context(),"UPDATE agent_tokens SET revoked_at=now() WHERE node_id=$1 AND revoked_at IS NULL",id);e!=nil{writeJSON(w,500,map[string]string{"error":"could not revoke credentials"});return}
 _,_=tx.ExecContext(r.Context(),"INSERT INTO events(severity,event_type,node_id) VALUES('warning','node.disabled',$1)",id)
 if e=tx.Commit();e!=nil{writeJSON(w,500,map[string]string{"error":"commit failed"});return};w.WriteHeader(204)
}

func (s *Server) summary(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 var total,online,tunnels,active int
 e:=s.db.QueryRowContext(r.Context(),"SELECT count(*),count(*) FILTER(WHERE status='online' AND last_seen_at>now()-interval '90 seconds') FROM nodes WHERE status<>'disabled'").Scan(&total,&online)
 if e==nil{e=s.db.QueryRowContext(r.Context(),"SELECT count(*),count(*) FILTER(WHERE status='active') FROM tunnels").Scan(&tunnels,&active)}
 if e!=nil{writeJSON(w,500,map[string]string{"error":"could not load summary"});return}
 writeJSON(w,200,map[string]any{"nodes_total":total,"nodes_online":online,"tunnels_total":tunnels,"tunnels_active":active,"generated_at":time.Now().UTC()})
}

func (s *Server) listEvents(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 rows,e:=s.db.QueryContext(r.Context(),"SELECT id,severity,event_type,COALESCE(node_id,''),payload,created_at FROM events ORDER BY id DESC LIMIT 100")
 if e!=nil{writeJSON(w,500,map[string]string{"error":"could not load events"});return};defer rows.Close()
 items:=make([]map[string]any,0)
 for rows.Next(){var id int64;var severity,kind,node string;var payload []byte;var created time.Time;if e:=rows.Scan(&id,&severity,&kind,&node,&payload,&created);e!=nil{writeJSON(w,500,map[string]string{"error":"could not read events"});return};var data any;_=json.Unmarshal(payload,&data);items=append(items,map[string]any{"id":id,"severity":severity,"type":kind,"node_id":node,"payload":data,"created_at":created})}
 writeJSON(w,200,map[string]any{"items":items})
}

func (s *Server) listTunnels(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 rows,e:=s.db.QueryContext(r.Context(),"SELECT id::text,name,engine,status,config,created_at,updated_at FROM tunnels ORDER BY created_at DESC")
 if e!=nil{writeJSON(w,500,map[string]string{"error":"could not load tunnels"});return};defer rows.Close()
 items:=make([]map[string]any,0)
 for rows.Next(){var id,name,engine,status string;var cfg []byte;var created,updated time.Time;if e:=rows.Scan(&id,&name,&engine,&status,&cfg,&created,&updated);e!=nil{writeJSON(w,500,map[string]string{"error":"could not read tunnels"});return};var config any;_=json.Unmarshal(cfg,&config);items=append(items,map[string]any{"id":id,"name":name,"engine":engine,"status":status,"config":config,"created_at":created,"updated_at":updated})}
 writeJSON(w,200,map[string]any{"items":items})
}

func (s *Server) createTunnel(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 var q tunnelCreateRequest
 if e:=json.NewDecoder(http.MaxBytesReader(w,r.Body,65536)).Decode(&q);e!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 q.Name=strings.TrimSpace(q.Name);q.Engine=strings.ToLower(strings.TrimSpace(q.Engine))
 if q.Name==""||len(q.Name)>120{writeJSON(w,400,map[string]string{"error":"invalid tunnel name"});return}
 features:=map[string]string{"tcp-forward":"tunnels.basic","wireguard":"tunnels.wireguard","gre":"tunnels.gre","frp":"tunnels.frp","backhaul":"tunnels.backhaul"}
 feature,ok:=features[q.Engine];if !ok{writeJSON(w,400,map[string]string{"error":"unsupported tunnel engine"});return}
 enabled,e:=s.featureEnabled(r,feature);if e!=nil{writeJSON(w,500,map[string]string{"error":"could not verify plan"});return};if !enabled{writeJSON(w,403,map[string]string{"error":"Premium entitlement required","required_feature":feature});return}
 cfg:=q.Config;if len(cfg)==0{cfg=[]byte("{}")};if !json.Valid(cfg){writeJSON(w,400,map[string]string{"error":"config must be valid JSON"});return}
 var id string
 e=s.db.QueryRowContext(r.Context(),"INSERT INTO tunnels(name,engine,status,config) VALUES($1,$2,'draft',$3::jsonb) RETURNING id::text",q.Name,q.Engine,string(cfg)).Scan(&id)
 if e!=nil{writeJSON(w,500,map[string]string{"error":"could not save tunnel draft"});return}
 _,_=s.db.ExecContext(r.Context(),"INSERT INTO events(severity,event_type,payload) VALUES('info','tunnel.draft_created',jsonb_build_object('tunnel_id',$1,'engine',$2))",id,q.Engine)
 writeJSON(w,201,map[string]any{"id":id,"name":q.Name,"engine":q.Engine,"status":"draft","message":"Saved as draft; a compatible agent and engine adapter are required to apply it."})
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
