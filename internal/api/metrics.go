package api

import (
 "net/http"
 "time"
)

func (s *Server) latestMetrics(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedAdmin(r){writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"});return}
 rows,err:=s.db.QueryContext(r.Context(),"SELECT DISTINCT ON (m.node_id) m.node_id,m.cpu_percent,m.memory_total_bytes,m.memory_used_bytes,m.network_rx_bytes,m.network_tx_bytes,m.recorded_at FROM node_metrics m JOIN nodes n ON n.id=m.node_id WHERE n.status<>'disabled' ORDER BY m.node_id,m.recorded_at DESC")
 if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not load metrics"});return}
 defer rows.Close()
 items:=make([]map[string]any,0)
 for rows.Next(){
  var id string;var cpu float64;var total,used,rx,tx uint64;var at time.Time
  if err:=rows.Scan(&id,&cpu,&total,&used,&rx,&tx,&at);err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not read metrics"});return}
  items=append(items,map[string]any{"node_id":id,"cpu_percent":cpu,"memory_total_bytes":total,"memory_used_bytes":used,"network_rx_bytes":rx,"network_tx_bytes":tx,"recorded_at":at})
 }
 if err:=rows.Err();err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not read metrics"});return}
 writeJSON(w,http.StatusOK,map[string]any{"items":items})
}
