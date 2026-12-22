package api

import (
 "encoding/json"
 "net/http"
 "strings"
)

func (s *Server) updateTunnel(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedAdmin(r) { writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"}); return }
 id:=strings.TrimSpace(r.PathValue("id"))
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
 if !s.authorizedAdmin(r) {writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"});return}
 id:=strings.TrimSpace(r.PathValue("id"))
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil {writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"database error"});return};defer tx.Rollback()
 res,err:=tx.ExecContext(r.Context(),`DELETE FROM tunnels WHERE id=$1::uuid AND status='draft'`,id)
 if err!=nil {writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid tunnel id"});return}
 n,_:=res.RowsAffected();if n==0 {writeJSON(w,http.StatusConflict,map[string]string{"error":"only draft tunnels can be deleted"});return}
 _,_=tx.ExecContext(r.Context(),`INSERT INTO events(severity,event_type,payload) VALUES('warning','tunnel.draft_deleted',jsonb_build_object('tunnel_id',$1))`,id)
 if err=tx.Commit();err!=nil {writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"commit failed"});return}
 w.WriteHeader(http.StatusNoContent)
}
