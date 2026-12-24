package api

import (
 "context"
 "crypto/rand"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "net"
 "net/http"
 "net/url"
 "io"
 "strconv"
 "strings"
 "time"
)

type realityInboundInput struct {
 Remark string `json:"remark"`
 Port int `json:"port"`
 Dest string `json:"dest"`
 ServerName string `json:"server_name"`
}

func buildRealityInboundPayload(q realityInboundInput,privateKey,shortID string)(map[string]any,error){
 q.Remark=strings.TrimSpace(q.Remark);q.Dest=strings.TrimSpace(q.Dest);q.ServerName=strings.TrimSpace(strings.ToLower(q.ServerName))
 if q.Remark==""||len([]rune(q.Remark))>120{return nil,errors.New("inbound remark is required and must be at most 120 characters")}
 if q.Port<1||q.Port>65535{return nil,errors.New("inbound port must be between 1 and 65535")}
 host,destPort,err:=net.SplitHostPort(q.Dest)
 if err!=nil||net.ParseIP(host)==nil&&(!strings.Contains(host,".")||strings.ContainsAny(host," /\t"))||destPort!="443"{return nil,errors.New("REALITY destination must be a hostname or IP on port 443")}
 if q.ServerName==""||strings.ContainsAny(q.ServerName," /\t:")||net.ParseIP(q.ServerName)==nil&&!strings.Contains(q.ServerName,"."){return nil,errors.New("a valid SNI hostname is required")}
 if !strings.EqualFold(host,q.ServerName){return nil,errors.New("SNI must match the REALITY destination hostname")}
 if strings.TrimSpace(privateKey)==""||len(shortID)!=16{return nil,errors.New("generated REALITY key material is invalid")}
 settings,_:=json.Marshal(map[string]any{"clients":[]any{},"decryption":"none","encryption":"none"})
 stream,_:=json.Marshal(map[string]any{"network":"tcp","security":"reality","realitySettings":map[string]any{"show":false,"dest":q.Dest,"xver":0,"serverNames":[]string{q.ServerName},"privateKey":privateKey,"shortIds":[]string{shortID},"fingerprint":"chrome","spiderX":"/"}})
 sniffing,_:=json.Marshal(map[string]any{"enabled":true,"destOverride":[]string{"http","tls","quic"},"metadataOnly":false,"routeOnly":false})
 return map[string]any{"remark":q.Remark,"enable":true,"listen":"","port":q.Port,"protocol":"vless","expiryTime":int64(0),"total":int64(0),"settings":string(settings),"streamSettings":string(stream),"sniffing":string(sniffing)},nil
}

func (s *Server) createSaaneiRealityInbound(w http.ResponseWriter,r *http.Request){
 if !s.authorizedOperator(r){writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"operator role required"});return}
 var q realityInboundInput
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,8192)).Decode(&q);err!=nil{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid JSON"});return}
 if _,err:=buildRealityInboundPayload(q,"validation-key","0123456789abcdef");err!=nil{writeJSON(w,http.StatusBadRequest,map[string]string{"error":err.Error()});return}
 panelID:=r.PathValue("id")
 base,client,csrf,err:=s.saaneiPanelSession(r,panelID);if err!=nil{writeJSON(w,http.StatusForbidden,map[string]string{"error":err.Error()});return}
 ctx,cancel:=context.WithTimeout(r.Context(),45*time.Second);defer cancel()
 probeForm:=url.Values{"target":{q.Dest},"sni":{q.ServerName},"xver":{"0"}}
 probeResp,err:=saaneiRequest(ctx,client,http.MethodPost,base+"/panel/api/server/scanRealityTarget",csrf,strings.NewReader(probeForm.Encode()),"application/x-www-form-urlencoded")
 if err!=nil{writeJSON(w,http.StatusBadGateway,map[string]string{"error":"could not verify REALITY destination from the panel server"});return}
 probeBody,err:=readSaaneiResponse(probeResp,1<<20)
 if err!=nil{writeJSON(w,http.StatusBadGateway,map[string]string{"error":"live REALITY scanning is not supported by this panel version; upgrade the panel before automatic creation"});return}
 var probeEnvelope saaneiEnvelope
 var probe struct{Feasible bool `json:"feasible"`;Reason string `json:"reason"`;LatencyMS float64 `json:"latencyMs"`;TLSVersion string `json:"tlsVersion"`;H2 bool `json:"h2"`;X25519 bool `json:"x25519"`;CertValid bool `json:"certValid"`}
 if json.Unmarshal(probeBody,&probeEnvelope)!=nil||!probeEnvelope.Success||json.Unmarshal(probeEnvelope.Obj,&probe)!=nil{writeJSON(w,http.StatusBadGateway,map[string]string{"error":"panel returned an invalid REALITY feasibility result"});return}
 if !probe.Feasible{reason:=strings.TrimSpace(probe.Reason);if reason==""{reason="TLS 1.3, HTTP/2, X25519 or certificate checks did not pass"};writeJSON(w,http.StatusUnprocessableEntity,map[string]any{"error":"REALITY destination is not feasible from this server","reason":reason,"latency_ms":probe.LatencyMS});return}
 listResp,err:=saaneiRequest(ctx,client,http.MethodGet,base+"/panel/api/inbounds/list","",nil,"")
 if err!=nil{writeJSON(w,http.StatusBadGateway,map[string]string{"error":"could not inspect existing inbounds"});return}
 listBody,err:=readSaaneiResponse(listResp,8<<20)
 if err!=nil{writeJSON(w,http.StatusBadGateway,map[string]string{"error":err.Error()});return}
 var listEnvelope saaneiEnvelope
 if json.Unmarshal(listBody,&listEnvelope)!=nil||!listEnvelope.Success{writeJSON(w,http.StatusBadGateway,map[string]string{"error":"panel returned an invalid inbound list"});return}
 safe,err:=sanitizeSaaneiInbounds(listEnvelope.Obj);if err!=nil{writeJSON(w,http.StatusBadGateway,map[string]string{"error":"could not inspect inbound ports"});return}
 var existing []map[string]any
 if json.Unmarshal(safe,&existing)!=nil{writeJSON(w,http.StatusBadGateway,map[string]string{"error":"invalid inbound list"});return}
 for _,in:=range existing{if fmt.Sprint(in["port"])==strconv.Itoa(q.Port)&&in["enable"]!=false{writeJSON(w,http.StatusConflict,map[string]string{"error":"an enabled inbound already uses this port"});return}}
 keyResp,err:=saaneiRequest(ctx,client,http.MethodGet,base+"/panel/api/server/getNewX25519Cert","",nil,"")
 if err!=nil{writeJSON(w,http.StatusBadGateway,map[string]string{"error":"panel does not expose the X25519 key generator required for REALITY"});return}
 keyBody,err:=readSaaneiResponse(keyResp,1<<20)
 if err!=nil{writeJSON(w,http.StatusBadGateway,map[string]string{"error":"could not read REALITY key response"});return}
 var keyEnvelope saaneiEnvelope
 if json.Unmarshal(keyBody,&keyEnvelope)!=nil||!keyEnvelope.Success{writeJSON(w,http.StatusBadGateway,map[string]string{"error":"panel could not generate REALITY keys; check 3X-UI version"});return}
 var keys struct{PrivateKey string `json:"privateKey"`;PublicKey string `json:"publicKey"`}
 if json.Unmarshal(keyEnvelope.Obj,&keys)!=nil||keys.PrivateKey==""||keys.PublicKey==""{writeJSON(w,http.StatusBadGateway,map[string]string{"error":"panel returned incomplete REALITY keys"});return}
 raw:=make([]byte,8);if _,err=rand.Read(raw);err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not generate short ID"});return}
 shortID:=hex.EncodeToString(raw)
 payload,err:=buildRealityInboundPayload(q,keys.PrivateKey,shortID)
 if err!=nil{writeJSON(w,http.StatusBadRequest,map[string]string{"error":err.Error()});return}
 resp,err:=saaneiJSONRequest(ctx,client,base,"/panel/api/inbounds/add",http.MethodPost,csrf,payload)
 if err!=nil{writeJSON(w,http.StatusBadGateway,map[string]string{"error":"could not reach inbound creation API"});return}
 if err=saaneiMutationResult(resp);err!=nil{writeJSON(w,http.StatusBadGateway,map[string]string{"error":err.Error()});return}
 createdID:=int64(0)
 checkResp,checkErr:=saaneiRequest(ctx,client,http.MethodGet,base+"/panel/api/inbounds/list","",nil,"")
 if checkErr==nil{if b,e:=readSaaneiResponse(checkResp,8<<20);e==nil{var env saaneiEnvelope;if json.Unmarshal(b,&env)==nil&&env.Success{var rows []map[string]json.RawMessage;if json.Unmarshal(env.Obj,&rows)==nil{for _,row:=range rows{var remark string;var port int;var id int64;_ = json.Unmarshal(row["remark"],&remark);_ = json.Unmarshal(row["port"],&port);_ = json.Unmarshal(row["id"],&id);if remark==q.Remark&&port==q.Port{createdID=id;break}}}}}}
 w.Header().Set("Cache-Control","no-store")
 writeJSON(w,http.StatusCreated,map[string]any{"status":"created","inbound_id":createdID,"protocol":"vless","security":"reality","port":q.Port,"server_name":q.ServerName,"dest":q.Dest,"public_key":keys.PublicKey,"short_id":shortID,"flow":"xtls-rprx-vision","private_key_saved_on_panel":true,"warning":"Private key remains on the Saanei panel and is never returned.","verified":true,"probe_latency_ms":probe.LatencyMS,"probe_tls_version":probe.TLSVersion,"probe_h2":probe.H2,"probe_x25519":probe.X25519,"probe_certificate_valid":probe.CertValid})
}

func readSaaneiResponse(resp *http.Response,max int64)([]byte,error){
 if resp==nil{return nil,errors.New("empty panel response")}
 defer resp.Body.Close()
 body,err:=io.ReadAll(io.LimitReader(resp.Body,max))
 if err!=nil{return nil,errors.New("could not read panel response")}
 if resp.StatusCode<200||resp.StatusCode>=300{return nil,fmt.Errorf("panel returned HTTP %d",resp.StatusCode)}
 return body,nil
}
