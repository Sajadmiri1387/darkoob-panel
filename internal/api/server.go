package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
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
type Server struct { token, corsOrigin string; mu sync.RWMutex; nodes map[string]Node }

func New(token, corsOrigin string) http.Handler {
	s := &Server{token: token, corsOrigin: corsOrigin, nodes: make(map[string]Node)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /api/v1/nodes", s.listNodes)
	mux.HandleFunc("POST /api/v1/agent/heartbeat", s.heartbeat)
	return s.cors(mux)
}
func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok":true,"service":"mahdieh-panel-api","version":"0.1.0"})
}
func (s *Server) listNodes(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r) { writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"}); return }
	s.mu.RLock(); defer s.mu.RUnlock()
	items:=make([]Node,0,len(s.nodes)); for _,n:=range s.nodes { items=append(items,n) }
	writeJSON(w,http.StatusOK,map[string]any{"items":items})
}
func (s *Server) heartbeat(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r) { writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"}); return }
	var n Node
	if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,1<<20)).Decode(&n); err!=nil { writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid JSON"}); return }
	if strings.TrimSpace(n.ID)=="" || strings.TrimSpace(n.Name)=="" { writeJSON(w,http.StatusBadRequest,map[string]string{"error":"node_id and name are required"}); return }
	n.Status="online"; n.LastSeenAt=time.Now().UTC()
	s.mu.Lock(); s.nodes[n.ID]=n; s.mu.Unlock()
	writeJSON(w,http.StatusAccepted,map[string]string{"status":"accepted"})
}
func (s *Server) authorized(r *http.Request) bool { return r.Header.Get("Authorization")=="Bearer "+s.token }
func (s *Server) cors(next http.Handler) http.Handler { return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin",s.corsOrigin); w.Header().Set("Access-Control-Allow-Headers","Authorization, Content-Type"); w.Header().Set("Access-Control-Allow-Methods","GET, POST, OPTIONS")
	if r.Method==http.MethodOptions { w.WriteHeader(http.StatusNoContent); return }; next.ServeHTTP(w,r)
})}
func writeJSON(w http.ResponseWriter,status int,v any) { w.Header().Set("Content-Type","application/json"); w.WriteHeader(status); _=json.NewEncoder(w).Encode(v) }
