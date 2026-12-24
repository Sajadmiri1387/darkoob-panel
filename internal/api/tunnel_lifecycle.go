package api

import (
 "database/sql"
 "encoding/json"
 "net/http"
 "strings"
)

func (s *Server) updateTunnel(w http.ResponseWriter,r *http.Request) {
 id:=strings.TrimSpace(r.PathValue("id"))
 partnerUser,partnerOK:=s.partnerSession(r)
 if !s.authorizedAdmin(r) && (!partnerOK || !s.partnerOwnsTunnel(r,partnerUser.ID,id)) { writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"}); return }
 var q struct { Name *string `json:"name"`; Config json.RawMessage `json:"config"` }
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,65536)).Decode(&q);err!=nil { writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid JSON"});return }
 if q.Name==nil && len(q.Config)==0 { writeJSON(w,http.StatusBadRequest,map[string]string{"error":"no fields to update"});return }
 name:="";if q.Name!=nil { name=strings.TrimSpace(*q.Name);if name==""||len(name)>120 {writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid tunnel name"});return} }
 if len(q.Config)>0 && !json.Valid(q.Config) {writeJSON(w,http.StatusBadRequest,map[string]string{"error":"config must be valid JSON"});return}
 config:="{}";if len(q.Config)>0 {config=string(q.Config)}
 var result string
 err:=s.db.QueryRowContext(r.Context(),`UPDATE tunnels SET name=CASE WHEN $2='' THEN name ELSE $2 END,config=CASE WHEN $3::boolean THEN $4::jsonb ELSE config END,updated_at=now() WHERE id=$1::uuid AND status='draft' RETURNING id::text`,id,name,len(q.Config)>0,config).Scan(&result)
 if err!=nil {writeJSON(w,http.StatusNotFound,map[string]string{"error":"draft tunnel not found or cannot be edited"});return}
 _,_=s.db.ExecContext(r.Context(),`INSERT INTO events(severity,event_type,payload) VALUES('info','tunnel.draft_updated',jsonb_build_object('tunnel_id',$1))`,result)
 writeJSON(w,http.StatusOK,map[string]any{"id":result,"status":"draft","message":"Tunnel draft updated."})
}

func (s *Server) deleteTunnel(w http.ResponseWriter,r *http.Request) {
 id:=strings.TrimSpace(r.PathValue("id"))
 partnerUser,partnerOK:=s.partnerSession(r)
 if !s.authorizedAdmin(r) && (!partnerOK || !s.partnerOwnsTunnel(r,partnerUser.ID,id)) {writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"});return}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil {writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var status,engine string
 var localNode sql.NullString
 if err=tx.QueryRowContext(r.Context(),`SELECT status,engine,(SELECT node_id FROM tunnel_endpoints WHERE tunnel_id=tunnels.id AND side='local' LIMIT 1) FROM tunnels WHERE id=$1::uuid FOR UPDATE`,id).Scan(&status,&engine,&localNode);err!=nil {if err==sql.ErrNoRows{writeJSON(w,http.StatusNotFound,map[string]string{"error":"tunnel not found"})}else{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid tunnel id"})};return}
 if status=="draft"||status=="awaiting_pair"||status=="paired"||(status=="failed"&&engine!="tcp-forward") {
  if _,err=tx.ExecContext(r.Context(),`DELETE FROM tunnels WHERE id=$1::uuid`,id);err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not delete tunnel"});return}
  _,_=tx.ExecContext(r.Context(),`INSERT INTO events(severity,event_type,payload) VALUES('warning','tunnel.deleted',jsonb_build_object('tunnel_id',$1,'engine',$2))`,id,engine)
  if err=tx.Commit();err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"commit failed"});return}
  w.WriteHeader(http.StatusNoContent);return
 }
 if engine!="tcp-forward"||(status!="active"&&status!="failed"&&status!="degraded")||!localNode.Valid {
  writeJSON(w,http.StatusConflict,map[string]string{"error":"this tunnel cannot be removed automatically in its current state"});return
 }
 forwardID:="dktf"+strings.ReplaceAll(id,"-","")[:8]
 payload,_:=json.Marshal(map[string]string{"tunnel_id":id,"forward_id":forwardID})
 if _,err=tx.ExecContext(r.Context(),`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'tcp_forward_rollback',$2::jsonb,'queued',now()+interval '3 minutes')`,localNode.String,string(payload));err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not queue TCP Forward removal"});return}
 if _,err=tx.ExecContext(r.Context(),`UPDATE tunnels SET status='removing',updated_at=now() WHERE id=$1::uuid AND status IN ('active','failed','degraded')`,id);err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not mark TCP Forward for removal"});return}
 if err=tx.Commit();err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"commit failed"});return}
 writeJSON(w,http.StatusAccepted,map[string]any{"id":id,"status":"removing","message":"TCP Forward removal command queued on the Iran node."})
}
