package api

import ("net/http";"time")

func (s *Server) listPartnerClientAllocations(w http.ResponseWriter,r *http.Request){
 partner,ok:=s.partnerSession(r)
 if !ok{writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"partner account required"});return}
 rows,err:=s.db.QueryContext(r.Context(),`SELECT a.panel_id::text,p.name,a.client_email,a.customer_name,a.inbound_id,a.allocated_gb::text,a.created_at FROM partner_client_allocations a JOIN saanei_panels p ON p.id=a.panel_id WHERE a.partner_user_id=$1 ORDER BY a.created_at DESC LIMIT 500`,partner.ID)
 if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not load partner clients"});return}
 defer rows.Close()
 items:=make([]map[string]any,0)
 for rows.Next(){
  var panelID,panelName,email,customerName,gb string;var inboundID int64;var createdAt time.Time
  if err:=rows.Scan(&panelID,&panelName,&email,&customerName,&inboundID,&gb,&createdAt);err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not read partner client records"});return}
  items=append(items,map[string]any{"panel_id":panelID,"panel_name":panelName,"email":email,"customer_name":customerName,"inbound_id":inboundID,"allocated_gb":gb,"created_at":createdAt})
 }
 if err:=rows.Err();err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not read partner client records"});return}
 w.Header().Set("Cache-Control","no-store")
 writeJSON(w,http.StatusOK,map[string]any{"items":items})
}
