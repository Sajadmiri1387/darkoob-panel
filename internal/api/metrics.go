package api

import (
 "net/http"
 "time"
)

func (s *Server) latestMetrics(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedRead(r){writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"});return}
 partnerID:=any(nil);if u,ok:=s.partnerSession(r);ok{partnerID=u.ID}
 rows,err:=s.db.QueryContext(r.Context(),`
 SELECT DISTINCT ON (m.node_id) m.node_id,n.name,m.cpu_percent,m.memory_total_bytes,m.memory_used_bytes,m.network_rx_bytes,m.network_tx_bytes,m.recorded_at,
 COALESCE(GREATEST(0,m.network_rx_bytes-p.network_rx_bytes)::double precision/NULLIF(EXTRACT(EPOCH FROM (m.recorded_at-p.recorded_at)),0),0) AS rx_bytes_sec,
 COALESCE(GREATEST(0,m.network_tx_bytes-p.network_tx_bytes)::double precision/NULLIF(EXTRACT(EPOCH FROM (m.recorded_at-p.recorded_at)),0),0) AS tx_bytes_sec
 FROM node_metrics m JOIN nodes n ON n.id=m.node_id
 LEFT JOIN LATERAL (SELECT network_rx_bytes,network_tx_bytes,recorded_at FROM node_metrics WHERE node_id=m.node_id AND recorded_at<m.recorded_at ORDER BY recorded_at DESC LIMIT 1) p ON true
 WHERE n.status<>'disabled' AND ($1::text IS NULL OR EXISTS(SELECT 1 FROM partner_resource_access a WHERE a.partner_user_id=$1::uuid AND a.resource_type='node' AND a.resource_id=n.id)) ORDER BY m.node_id,m.recorded_at DESC`,partnerID)
 if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not load metrics"});return}
 defer rows.Close()
 items:=make([]map[string]any,0)
 for rows.Next(){
  var id,name string;var cpu float64;var total,used,rx,tx uint64;var at time.Time;var rxRate,txRate float64
  if err:=rows.Scan(&id,&name,&cpu,&total,&used,&rx,&tx,&at,&rxRate,&txRate);err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not read metrics"});return}
  items=append(items,map[string]any{"node_id":id,"node_name":name,"cpu_percent":cpu,"memory_total_bytes":total,"memory_used_bytes":used,"network_rx_bytes":rx,"network_tx_bytes":tx,"rx_bytes_per_second":rxRate,"tx_bytes_per_second":txRate,"recorded_at":at})
 }
 if err:=rows.Err();err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not read metrics"});return}
 writeJSON(w,http.StatusOK,map[string]any{"items":items})
}

// metricsHistory returns bucketed traffic rates derived from successive real Agent counters.
func (s *Server) metricsHistory(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedRead(r){writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"});return}
 window:=r.URL.Query().Get("range")
 var lookback,bucket string
 switch window {case "1h":lookback="1 hour";bucket="1 minute";case "7d":lookback="7 days";bucket="30 minutes";default:window="24h";lookback="24 hours";bucket="5 minutes"}
 partnerID:=any(nil);if u,ok:=s.partnerSession(r);ok{partnerID=u.ID}
 rows,err:=s.db.QueryContext(r.Context(),`
 WITH ordered AS (
  SELECT m.node_id,m.recorded_at,m.network_rx_bytes,m.network_tx_bytes,
   LAG(m.network_rx_bytes) OVER(PARTITION BY m.node_id ORDER BY m.recorded_at) prev_rx,
   LAG(m.network_tx_bytes) OVER(PARTITION BY m.node_id ORDER BY m.recorded_at) prev_tx,
   LAG(m.recorded_at) OVER(PARTITION BY m.node_id ORDER BY m.recorded_at) prev_at
  FROM node_metrics m JOIN nodes n ON n.id=m.node_id
  WHERE n.status<>'disabled' AND ($3::text IS NULL OR EXISTS(SELECT 1 FROM partner_resource_access a WHERE a.partner_user_id=$3::uuid AND a.resource_type='node' AND a.resource_id=n.id)) AND m.recorded_at>=now()-$1::interval-interval '2 minutes'
 ), rates AS (
  SELECT node_id,recorded_at,
   GREATEST(0,network_rx_bytes-prev_rx)::double precision/NULLIF(EXTRACT(EPOCH FROM(recorded_at-prev_at)),0) rx_rate,
   GREATEST(0,network_tx_bytes-prev_tx)::double precision/NULLIF(EXTRACT(EPOCH FROM(recorded_at-prev_at)),0) tx_rate
  FROM ordered WHERE prev_at IS NOT NULL AND recorded_at>=now()-$1::interval
 )
 SELECT date_bin($2::interval,recorded_at,TIMESTAMPTZ '2000-01-01'),COALESCE(sum(rx_rate),0),COALESCE(sum(tx_rate),0),count(DISTINCT node_id)
 FROM rates GROUP BY 1 ORDER BY 1`,lookback,bucket,partnerID)
 if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not load traffic history"});return}
 defer rows.Close()
 points:=make([]map[string]any,0)
 for rows.Next(){var at time.Time;var rx,tx float64;var nodes int;if err:=rows.Scan(&at,&rx,&tx,&nodes);err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not read traffic history"});return};points=append(points,map[string]any{"recorded_at":at,"rx_bytes_per_second":rx,"tx_bytes_per_second":tx,"nodes_reporting":nodes})}
 if err:=rows.Err();err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not read traffic history"});return}
 writeJSON(w,http.StatusOK,map[string]any{"range":window,"bucket":bucket,"unit":"bytes_per_second","items":points})
}
