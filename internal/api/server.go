package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

type Node struct {
	ID string `json:"id"`
	Name string `json:"name"`
	OS string `json:"os"`
	Arch string `json:"arch"`
	Status string `json:"status"`
	LastSeenAt time.Time `json:"last_seen_at"`
}
type Server struct { db *sql.DB; token, corsOrigin string }

func New(db *sql.DB, token, corsOrigin string) http.Handler {
	s := &Server{db:db, token:token, corsOrigin:corsOrigin}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /api/v1/nodes", s.listNodes)
	mux.HandleFunc("POST /api/v1/agent/heartbeat", s.heartbeat)
	return s.cors(mux)
}
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx,cancel:=context.WithTimeout(r.Context(),2*time.Second); defer cancel()
	if err:=s.db.PingContext(ctx); err!=nil { writeJSON(w,http.StatusServiceUnavailable,map[string]any{"ok":false,"database":"unavailable"}); return }
	writeJSON(w,http.StatusOK,map[string]any{"ok":true,"service":"mahdieh-panel-api","database":"connected","version":"0.2.0"})
}
func (s *Server) listNodes(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r) { writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"}); return }
	rows,err:=s.db.QueryContext(r.Context(),`SELECT id,name,COALESCE(os,''),COALESCE(architecture,''),status,last_seen_at FROM nodes ORDER BY name`)
	if err!=nil { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not load nodes"}); return }
	defer rows.Close()
	items:=make([]Node,0)
	for rows.Next() { var n Node; var seen sql.NullTime; if err:=rows.Scan(&n.ID,&n.Name,&n.OS,&n.Arch,&n.Status,&seen); err!=nil { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not read nodes"}); return }; if seen.Valid {n.LastSeenAt=seen.Time}; items=append(items,n) }
	if err:=rows.Err(); err!=nil {writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not read nodes"});return}
	writeJSON(w,http.StatusOK,map[string]any{"items":items})
}
func (s *Server) heartbeat(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r) { writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"}); return }
	var n Node
	if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,1<<20)).Decode(&n); err!=nil { writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid JSON"}); return }
	n.ID=strings.TrimSpace(n.ID); n.Name=strings.TrimSpace(n.Name)
	if n.ID=="" || n.Name=="" { writeJSON(w,http.StatusBadRequest,map[string]string{"error":"node id and name are required"}); return }
	n.Status="online"; n.LastSeenAt=time.Now().UTC()
	_,err:=s.db.ExecContext(r.Context(),`INSERT INTO nodes(id,name,os,architecture,status,last_seen_at) VALUES($1,$2,$3,$4,'online',now())
ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,os=EXCLUDED.os,architecture=EXCLUDED.architecture,status='online',last_seen_at=now()`,n.ID,n.Name,n.OS,n.Arch)
	if err!=nil {writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not save node heartbeat"});return}
	writeJSON(w,http.StatusAccepted,map[string]string{"status":"accepted"})
}
func (s *Server) authorized(r *http.Request) bool { return r.Header.Get("Authorization")=="Bearer "+s.token }
func (s *Server) cors(next http.Handler) http.Handler { return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin",s.corsOrigin); w.Header().Set("Access-Control-Allow-Headers","Authorization, Content-Type"); w.Header().Set("Access-Control-Allow-Methods","GET, POST, OPTIONS")
	if r.Method==http.MethodOptions { w.WriteHeader(http.StatusNoContent); return }; next.ServeHTTP(w,r)
})}
func writeJSON(w http.ResponseWriter,status int,v any) { w.Header().Set("Content-Type","application/json"); w.WriteHeader(status); _=json.NewEncoder(w).Encode(v) }
