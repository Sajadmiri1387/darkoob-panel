package api

import (
 "encoding/json"
 "net/http"
 "strings"
)

func (s *Server) getSettings(w http.ResponseWriter,r *http.Request){
 if !s.authorizedAdmin(r){writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"});return}
 var name string
 if err:=s.db.QueryRowContext(r.Context(),"SELECT product_name FROM panel_settings WHERE singleton=true").Scan(&name);err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not load settings"});return}
 writeJSON(w,http.StatusOK,map[string]any{"product_name":name})
}
func (s *Server) updateSettings(w http.ResponseWriter,r *http.Request){
 if !s.authorizedAdmin(r){writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"});return}
 var q struct{ProductName string `json:"product_name"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,4096)).Decode(&q);err!=nil{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid JSON"});return}
 q.ProductName=strings.TrimSpace(q.ProductName)
 if q.ProductName==""||len([]rune(q.ProductName))>48{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"product name must contain 1 to 48 characters"});return}
 if _,err:=s.db.ExecContext(r.Context(),"UPDATE panel_settings SET product_name=$1,updated_at=now() WHERE singleton=true",q.ProductName);err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not save settings"});return}
 _,_=s.db.ExecContext(r.Context(),"INSERT INTO events(severity,event_type,payload) VALUES('info','settings.product_name_updated',jsonb_build_object('product_name',$1))",q.ProductName)
 writeJSON(w,http.StatusOK,map[string]any{"product_name":q.ProductName,"status":"updated"})
}
