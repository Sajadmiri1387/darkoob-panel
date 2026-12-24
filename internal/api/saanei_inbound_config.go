package api

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "strconv"
 "strings"
 "time"
)

func decodeInboundPayload(body []byte)(map[string]any,error){
 var payload map[string]any
 if err:=json.Unmarshal(body,&payload);err!=nil||payload==nil{return nil,errors.New("inbound payload must be a JSON object")}
 protocol,_:=payload["protocol"].(string);protocol=strings.ToLower(strings.TrimSpace(protocol))
 allowed:=map[string]bool{"vless":true,"vmess":true,"trojan":true,"shadowsocks":true,"socks":true,"http":true,"mixed":true,"dokodemo-door":true,"wireguard":true,"hysteria":true,"tuic":true,"masque":true,"mtproto":true}
 if !allowed[protocol]{return nil,errors.New("unsupported inbound protocol")}
 port,ok:=payload["port"].(float64);if !ok||port<1||port>65535||port!=float64(int(port)){return nil,errors.New("inbound port must be between 1 and 65535")}
 remark,_:=payload["remark"].(string);if strings.TrimSpace(remark)==""||len([]rune(remark))>120{return nil,errors.New("inbound remark is required and must be at most 120 characters")}
 for _,key:=range []string{"settings","streamSettings","sniffing"}{if _,ok:=payload[key];!ok{return nil,errors.New("inbound payload must include "+key)}}
 return payload,nil
}

func (s *Server) addSaaneiInbound(w http.ResponseWriter,r *http.Request){
 if !s.authorizedOperator(r){writeJSON(w,401,map[string]string{"error":"operator role required"});return}
 panelID:=r.PathValue("id");base,client,csrf,err:=s.saaneiPanelSession(r,panelID);if err!=nil{writeJSON(w,403,map[string]string{"error":err.Error()});return}
 body,err:=io.ReadAll(http.MaxBytesReader(w,r.Body,256*1024));if err!=nil{writeJSON(w,400,map[string]string{"error":"inbound payload is too large"});return}
 payload,err:=decodeInboundPayload(body);if err!=nil{writeJSON(w,400,map[string]string{"error":err.Error()});return}
 ctx,cancel:=context.WithTimeout(r.Context(),25*time.Second);defer cancel()
 resp,err:=saaneiJSONRequest(ctx,client,base,"/panel/api/inbounds/add",http.MethodPost,csrf,payload);if err!=nil{writeJSON(w,502,map[string]string{"error":"could not reach inbound API"});return}
 if err=saaneiMutationResult(resp);err!=nil{writeJSON(w,502,map[string]string{"error":err.Error()});return}
 writeJSON(w,201,map[string]string{"status":"created"})
}

func (s *Server) updateSaaneiInbound(w http.ResponseWriter,r *http.Request){
 if !s.authorizedOperator(r){writeJSON(w,401,map[string]string{"error":"operator role required"});return}
 panelID,inboundID:=r.PathValue("id"),strings.TrimSpace(r.PathValue("inboundID"))
 if _,err:=strconv.ParseInt(inboundID,10,64);err!=nil{writeJSON(w,400,map[string]string{"error":"inbound id must be numeric"});return}
 base,client,csrf,err:=s.saaneiPanelSession(r,panelID);if err!=nil{writeJSON(w,403,map[string]string{"error":err.Error()});return}
 body,err:=io.ReadAll(http.MaxBytesReader(w,r.Body,256*1024));if err!=nil{writeJSON(w,400,map[string]string{"error":"inbound payload is too large"});return}
 payload,err:=decodeInboundPayload(body);if err!=nil{writeJSON(w,400,map[string]string{"error":err.Error()});return}
 ctx,cancel:=context.WithTimeout(r.Context(),25*time.Second);defer cancel()
 resp,err:=saaneiJSONRequest(ctx,client,base,"/panel/api/inbounds/update/"+inboundID,http.MethodPost,csrf,payload);if err!=nil{writeJSON(w,502,map[string]string{"error":"could not reach inbound update API"});return}
 if err=saaneiMutationResult(resp);err!=nil{writeJSON(w,502,map[string]string{"error":err.Error()});return}
 writeJSON(w,200,map[string]string{"status":"updated","warning":"3X-UI keeps the existing client list and enable flag when replacing inbound configuration."})
}

func (s *Server) getSaaneiInboundConfig(w http.ResponseWriter,r *http.Request){
 if !s.authorizedOperator(r){writeJSON(w,401,map[string]string{"error":"operator role required"});return}
 panelID,inboundID:=r.PathValue("id"),strings.TrimSpace(r.PathValue("inboundID"))
 if _,err:=strconv.ParseInt(inboundID,10,64);err!=nil{writeJSON(w,400,map[string]string{"error":"inbound id must be numeric"});return}
 base,client,_,err:=s.saaneiPanelSession(r,panelID);if err!=nil{writeJSON(w,403,map[string]string{"error":err.Error()});return}
 ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second);defer cancel()
 resp,err:=saaneiRequest(ctx,client,http.MethodGet,base+"/panel/api/inbounds/get/"+inboundID,"",nil,"")
 if err!=nil{writeJSON(w,502,map[string]string{"error":"could not reach inbound API"});return}
 defer resp.Body.Close()
 body,err:=io.ReadAll(io.LimitReader(resp.Body,4<<20));if err!=nil{writeJSON(w,502,map[string]string{"error":"could not read inbound config"});return}
 var envelope saaneiEnvelope
 if resp.StatusCode<200||resp.StatusCode>=300||json.Unmarshal(body,&envelope)!=nil||!envelope.Success||len(envelope.Obj)==0{writeJSON(w,502,map[string]string{"error":"inbound configuration could not be loaded"});return}
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("Content-Type","application/json")
 w.WriteHeader(200)
 _,_=w.Write(envelope.Obj)
}
