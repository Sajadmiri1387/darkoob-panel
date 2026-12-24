package api

import (
 "context"
 "encoding/json"
 "net/http"
 "strconv"
 "strings"
 "time"
)

func (s *Server) setSaaneiInboundEnabled(w http.ResponseWriter,r *http.Request,enabled bool){
 if !s.authorizedOperator(r){writeJSON(w,401,map[string]string{"error":"operator role required"});return}
 panelID,inboundID:=r.PathValue("id"),strings.TrimSpace(r.PathValue("inboundID"))
 if _,parseErr:=strconv.ParseInt(inboundID,10,64);parseErr!=nil{writeJSON(w,400,map[string]string{"error":"inbound id must be numeric"});return}
 base,client,csrf,err:=s.saaneiPanelSession(r,panelID);if err!=nil{writeJSON(w,403,map[string]string{"error":err.Error()});return}
 ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second);defer cancel()
 resp,err:=saaneiJSONRequest(ctx,client,base,"/panel/api/inbounds/setEnable/"+inboundID,http.MethodPost,csrf,map[string]bool{"enable":enabled})
 if err!=nil{writeJSON(w,502,map[string]string{"error":"could not reach inbound API"});return}
 if err=saaneiMutationResult(resp);err!=nil{writeJSON(w,502,map[string]string{"error":err.Error()});return}
 writeJSON(w,200,map[string]any{"status":"updated","inbound_id":inboundID,"enabled":enabled})
}
func (s *Server) enableSaaneiInbound(w http.ResponseWriter,r *http.Request){s.setSaaneiInboundEnabled(w,r,true)}
func (s *Server) disableSaaneiInbound(w http.ResponseWriter,r *http.Request){s.setSaaneiInboundEnabled(w,r,false)}

func (s *Server) deleteSaaneiInbound(w http.ResponseWriter,r *http.Request){
 if !s.authorizedOperator(r){writeJSON(w,401,map[string]string{"error":"operator role required"});return}
 panelID,inboundID:=r.PathValue("id"),strings.TrimSpace(r.PathValue("inboundID"))
 if _,parseErr:=strconv.ParseInt(inboundID,10,64);parseErr!=nil{writeJSON(w,400,map[string]string{"error":"inbound id must be numeric"});return}
 base,client,csrf,err:=s.saaneiPanelSession(r,panelID);if err!=nil{writeJSON(w,403,map[string]string{"error":err.Error()});return}
 ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second);defer cancel()
 resp,err:=saaneiRequest(ctx,client,http.MethodPost,base+"/panel/api/inbounds/del/"+inboundID,csrf,nil,"")
 if err!=nil{writeJSON(w,502,map[string]string{"error":"could not reach inbound delete API"});return}
 if err=saaneiMutationResult(resp);err!=nil{writeJSON(w,502,map[string]string{"error":err.Error()});return}
 w.WriteHeader(http.StatusNoContent)
}
