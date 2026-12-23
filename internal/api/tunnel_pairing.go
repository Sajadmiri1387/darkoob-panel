package api

import (
 "crypto/rand"
 "database/sql"
 "encoding/json"
 "net/http"
 "strings"
 "time"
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
 if !s.authorizedOperator(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 var q tunnelStartRequest
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,65536)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 q.Name=strings.TrimSpace(q.Name);q.Engine=strings.ToLower(strings.TrimSpace(q.Engine));q.IranNodeID=strings.TrimSpace(q.IranNodeID)
 if q.Name==""||len(q.Name)>120||q.IranNodeID==""{writeJSON(w,400,map[string]string{"error":"name and Iran server are required"});return}
 if q.Engine!="gre"&&(q.Port<1||q.Port>65535){writeJSON(w,400,map[string]string{"error":"port must be between 1 and 65535"});return}
 if q.Engine=="gre"&&q.Port!=0&&(q.Port<1||q.Port>65535){writeJSON(w,400,map[string]string{"error":"invalid GRE port"});return}
 features:=map[string]string{"tcp-forward":"tunnels.basic","wireguard":"tunnels.wireguard","gre":"tunnels.gre","frp":"tunnels.frp","backhaul":"tunnels.backhaul"}
 feature,ok:=features[q.Engine];if !ok{writeJSON(w,400,map[string]string{"error":"unsupported tunnel engine"});return}
 enabled,err:=s.featureEnabled(r,feature);if err!=nil{writeJSON(w,500,map[string]string{"error":"could not verify plan"});return};if !enabled{writeJSON(w,403,map[string]string{"error":"Premium entitlement required","required_feature":feature});return}
 cfg:=q.Config;if len(cfg)==0{cfg=[]byte("{}")};if !json.Valid(cfg){writeJSON(w,400,map[string]string{"error":"config must be valid JSON"});return}
 var address sql.NullString
 if err=s.db.QueryRowContext(r.Context(),"SELECT host(public_address) FROM nodes WHERE id=$1 AND status<>'disabled'",q.IranNodeID).Scan(&address);err!=nil{writeJSON(w,400,map[string]string{"error":"Iran server not found or disabled"});return}
 raw:=make([]byte,24);if _,err=rand.Read(raw);err!=nil{writeJSON(w,500,map[string]string{"error":"could not generate pairing code"});return}
 code:=encodePairCode(raw)
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var tunnelID string
 err=tx.QueryRowContext(r.Context(),"INSERT INTO tunnels(name,engine,status,config) VALUES($1,$2,'awaiting_pair',$3::jsonb) RETURNING id::text",q.Name,q.Engine,string(cfg)).Scan(&tunnelID)
 if err==nil{_,err=tx.ExecContext(r.Context(),"INSERT INTO tunnel_endpoints(tunnel_id,node_id,side,address,port) VALUES($1::uuid,$2,'local',NULLIF($3,'')::inet,NULLIF($4,0))",tunnelID,q.IranNodeID,address.String,q.Port)}
 if err==nil{_,err=tx.ExecContext(r.Context(),"INSERT INTO tunnel_pairings(tunnel_id,code_hash,expires_at) VALUES($1::uuid,$2,now()+interval '15 minutes')",tunnelID,hashToken(code))}
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not create tunnel pairing"});return}
 _,_=tx.ExecContext(r.Context(),"INSERT INTO events(severity,event_type,node_id,payload) VALUES('info','tunnel.pairing_created',$1,jsonb_build_object('tunnel_id',$2,'engine',$3))",q.IranNodeID,tunnelID,q.Engine)
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not commit tunnel pairing"});return}
 writeJSON(w,201,map[string]any{"id":tunnelID,"name":q.Name,"engine":q.Engine,"status":"awaiting_pair","pairing_code":code,"expires_in_seconds":900,"message":"Pairing code created. Enter it on the outside server within 15 minutes."})
}

func (s *Server) pairTunnel(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedOperator(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 var q struct{Code string `json:"code"`;OutsideNodeID string `json:"outside_node_id"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16384)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 q.Code=strings.TrimSpace(q.Code);q.OutsideNodeID=strings.TrimSpace(q.OutsideNodeID)
 if len(q.Code)<24||len(q.Code)>128||q.OutsideNodeID==""{writeJSON(w,400,map[string]string{"error":"valid pairing code and outside server are required"});return}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var tunnelID,iranNodeID string;var port sql.NullInt64;var engine string
 err=tx.QueryRowContext(r.Context(),`SELECT p.tunnel_id::text,e.node_id,e.port,t.engine
 FROM tunnel_pairings p JOIN tunnels t ON t.id=p.tunnel_id
 JOIN tunnel_endpoints e ON e.tunnel_id=t.id AND e.side='local'
 WHERE p.code_hash=$1 AND p.used_at IS NULL AND p.expires_at>now() AND t.status='awaiting_pair'
 FOR UPDATE OF p,t`,hashToken(q.Code)).Scan(&tunnelID,&iranNodeID,&port,&engine)
 if err==sql.ErrNoRows{writeJSON(w,400,map[string]string{"error":"pairing code is invalid, expired, or already used"});return}
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not validate pairing code"});return}
 if iranNodeID==q.OutsideNodeID{writeJSON(w,400,map[string]string{"error":"Iran and outside servers must be different"});return}
 var outsideAddress sql.NullString
 if err=tx.QueryRowContext(r.Context(),"SELECT host(public_address) FROM nodes WHERE id=$1 AND status<>'disabled'",q.OutsideNodeID).Scan(&outsideAddress);err!=nil{writeJSON(w,400,map[string]string{"error":"outside server not found or disabled"});return}
 _,err=tx.ExecContext(r.Context(),"INSERT INTO tunnel_endpoints(tunnel_id,node_id,side,address,port) VALUES($1::uuid,$2,'remote',NULLIF($3,'')::inet,$4)",tunnelID,q.OutsideNodeID,outsideAddress.String,port)
 if err==nil{_,err=tx.ExecContext(r.Context(),"UPDATE tunnel_pairings SET used_at=now(),paired_node_id=$2 WHERE tunnel_id=$1::uuid",tunnelID,q.OutsideNodeID)}
 if err==nil{_,err=tx.ExecContext(r.Context(),"UPDATE tunnels SET status='paired',updated_at=now() WHERE id=$1::uuid",tunnelID)}
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not complete server pairing"});return}
 _,_=tx.ExecContext(r.Context(),"INSERT INTO events(severity,event_type,node_id,payload) VALUES('info','tunnel.servers_paired',$1,jsonb_build_object('tunnel_id',$2,'outside_node_id',$3,'engine',$4))",iranNodeID,tunnelID,q.OutsideNodeID,engine)
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not commit server pairing"});return}
 writeJSON(w,200,map[string]any{"id":tunnelID,"status":"paired","iran_node_id":iranNodeID,"outside_node_id":q.OutsideNodeID,"engine":engine,"message":"Servers paired. Engine deployment is not yet enabled for this tunnel."})
}

func encodePairCode(raw []byte)string {
 const alphabet="ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
 out:=make([]byte,0,39)
 for i,b:=range raw {if i>0&&i%4==0{out=append(out,'-')};out=append(out,alphabet[int(b)&31])}
 return string(out)
}

var _ = time.Second
