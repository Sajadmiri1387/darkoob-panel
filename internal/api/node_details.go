package api

import (
 "database/sql"
 "net/http"
 "time"
)

func (s *Server) getNodeDetails(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedRead(r) { writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"}); return }
 id:=r.PathValue("id")
 if u,ok:=s.partnerSession(r);ok&&!s.partnerHasResource(r,u.ID,"node",id){writeJSON(w,http.StatusForbidden,map[string]string{"error":"node is not assigned to your account"});return}
 var name,osName,arch,status,agentVersion string
 var address sql.NullString
 var lastSeen sql.NullTime
 err:=s.db.QueryRowContext(r.Context(),`SELECT name,COALESCE(os,''),COALESCE(architecture,''),status,COALESCE(agent_version,''),host(public_address),last_seen_at FROM nodes WHERE id=$1`,id).Scan(&name,&osName,&arch,&status,&agentVersion,&address,&lastSeen)
 if err==sql.ErrNoRows { writeJSON(w,http.StatusNotFound,map[string]string{"error":"node not found"}); return }
 if err!=nil { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not load node"}); return }
 if status=="online" && (!lastSeen.Valid || time.Since(lastSeen.Time)>90*time.Second) { status="offline" }
 var metric any
 var cpu float64
 var total,used,rx,tx uint64
 var recorded time.Time
 err=s.db.QueryRowContext(r.Context(),`SELECT cpu_percent,memory_total_bytes,memory_used_bytes,network_rx_bytes,network_tx_bytes,recorded_at FROM node_metrics WHERE node_id=$1 ORDER BY recorded_at DESC LIMIT 1`,id).Scan(&cpu,&total,&used,&rx,&tx,&recorded)
 if err==nil { metric=map[string]any{"cpu_percent":cpu,"memory_total_bytes":total,"memory_used_bytes":used,"network_rx_bytes":rx,"network_tx_bytes":tx,"recorded_at":recorded} } else if err!=sql.ErrNoRows { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not load node telemetry"});return }
 var seen any
 if lastSeen.Valid { seen=lastSeen.Time }
 var ip any
 if address.Valid { ip=address.String }
 writeJSON(w,http.StatusOK,map[string]any{"id":id,"name":name,"os":osName,"arch":arch,"status":status,"agent_version":agentVersion,"public_address":ip,"last_seen_at":seen,"metrics":metric})
}
