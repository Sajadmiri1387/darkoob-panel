package api

import (
 "context"
 "crypto/rand"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "regexp"
 "strconv"
 "strings"
 "time"
)

var saaneiClientIdentifierPattern=regexp.MustCompile(`^[A-Za-z0-9._@+-]{1,254}$`)

func validSaaneiClientEmail(value string)bool{return saaneiClientIdentifierPattern.MatchString(strings.TrimSpace(value))}


func randomSaaneiClientID()(string,error){
 var raw [16]byte
 if _,err:=rand.Read(raw[:]);err!=nil{return "",err}
 raw[6]=(raw[6]&0x0f)|0x40;raw[8]=(raw[8]&0x3f)|0x80
 value:=hex.EncodeToString(raw[:])
 return value[:8]+"-"+value[8:12]+"-"+value[12:16]+"-"+value[16:20]+"-"+value[20:],nil
}
func saaneiLegacyClientID(client map[string]any)string{
 for _,key:=range []string{"id","password"}{if value,ok:=client[key].(string);ok&&strings.TrimSpace(value)!=""{return strings.TrimSpace(value)}}
 return ""
}
func saaneiLegacyClientRequest(ctx context.Context,client *http.Client,base,csrf string,inboundID int64,clientData map[string]any)(*http.Response,error){
 settings,err:=json.Marshal(map[string]any{"clients":[]any{clientData}});if err!=nil{return nil,err}
 payload:=map[string]any{"id":inboundID,"settings":string(settings)}
 return saaneiJSONRequest(ctx,client,base,"/panel/api/inbounds/addClient",http.MethodPost,csrf,payload)
}
func saaneiLegacyUpdateClientRequest(ctx context.Context,client *http.Client,base,csrf string,inboundID int64,clientID string,clientData map[string]any)(*http.Response,error){
 settings,err:=json.Marshal(map[string]any{"clients":[]any{clientData}});if err!=nil{return nil,err}
 payload:=map[string]any{"id":inboundID,"settings":string(settings)}
 return saaneiJSONRequest(ctx,client,base,"/panel/api/inbounds/updateClient/"+url.PathEscape(clientID),http.MethodPost,csrf,payload)
}
func saaneiEndpointMissing(resp *http.Response)bool{
 if resp==nil{return false}
 if resp.StatusCode!=http.StatusNotFound&&resp.StatusCode!=http.StatusMethodNotAllowed{return false}
 if resp.Body!=nil{_,_=io.Copy(io.Discard,resp.Body);_ = resp.Body.Close()}
 return true
}

func (s *Server) saaneiPanelSession(r *http.Request,id string)(string,*http.Client,string,error){
 user,ok:=s.sessionUser(r)
 if !ok{return "",nil,"",errors.New("unauthorized")}
 if user.Role!="owner"&&user.Role!="admin"&&user.Role!="operator"&&!(user.Role=="partner"&&s.partnerHasResource(r,user.ID,"saanei_panel",id)){
  return "",nil,"",errors.New("panel is not assigned to this account")
 }
 var base,username,authMode string;var cipher []byte
 if err:=s.db.QueryRowContext(r.Context(),`SELECT base_url,username,password_ciphertext,auth_mode FROM saanei_panels WHERE id=$1`,id).Scan(&base,&username,&cipher,&authMode);err!=nil{return "",nil,"",errors.New("panel not found")}
 password,err:=s.decryptSaaneiSecret(cipher);if err!=nil{return "",nil,"",errors.New("could not decrypt saved panel credentials")}
 ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second);defer cancel()
 var client *http.Client;var csrf string
 if authMode=="api_token"{client=newSaaneiHTTPClientWithBearer(password)}else{client,csrf,err=saaneiLogin(ctx,base,username,password);if err!=nil{return "",nil,"",err}}
 return base,client,csrf,nil
}

func saaneiMutationResult(resp *http.Response)error{
 defer resp.Body.Close()
 body,err:=io.ReadAll(io.LimitReader(resp.Body,2<<20));if err!=nil{return errors.New("could not read panel response")}
 if resp.StatusCode<200||resp.StatusCode>=300{return fmt.Errorf("panel API returned HTTP %d; this 3X-UI version may use a different client API",resp.StatusCode)}
 if len(strings.TrimSpace(string(body)))==0{return nil}
 var envelope saaneiEnvelope
 if err=json.Unmarshal(body,&envelope);err!=nil{return errors.New("panel returned an unrecognized mutation response")}
 if !envelope.Success {
  if strings.TrimSpace(envelope.Msg)!=""{return fmt.Errorf("panel rejected the operation: %s",strings.TrimSpace(envelope.Msg))}
  return errors.New("panel rejected the operation")
 }
 return nil
}



func (s *Server) addSaaneiClient(w http.ResponseWriter,r *http.Request){
 id:=r.PathValue("id")
 base,client,csrf,err:=s.saaneiPanelSession(r,id);if err!=nil{writeJSON(w,403,map[string]string{"error":err.Error()});return}
 var q struct{InboundID int64 `json:"inbound_id"`;Email string `json:"email"`;Comment string `json:"comment"`;ExpiryTime int64 `json:"expiry_time"`;TotalGB float64 `json:"total_gb"`;LimitIP int `json:"limit_ip"`;Flow string `json:"flow"`}
 if err=json.NewDecoder(http.MaxBytesReader(w,r.Body,16*1024)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 q.Email=strings.TrimSpace(q.Email);q.Comment=strings.TrimSpace(q.Comment)
 if len([]rune(q.Comment))>120||q.InboundID<=0||!validSaaneiClientEmail(q.Email)||q.TotalGB<0||q.TotalGB>100000||q.LimitIP<0||q.LimitIP>10000||q.ExpiryTime<0||len(q.Flow)>64||strings.ContainsAny(q.Flow," \t\r\n") {writeJSON(w,400,map[string]string{"error":"valid inbound, email, expiry and quota values are required"});return}
 reserved:=false
 partnerID:=""
 if partner,ok:=s.partnerSession(r);ok{
  partnerID=partner.ID
  result,reserveErr:=s.db.ExecContext(r.Context(),`UPDATE partner_profiles SET used_gb=used_gb+$2::numeric,used_users=used_users+1,updated_at=now() WHERE user_id=$1 AND enabled=true AND (quota_gb=0 OR ($2::numeric>0 AND used_gb+$2::numeric<=quota_gb)) AND (user_quota=0 OR used_users+1<=user_quota)`,partnerID,q.TotalGB)
  if reserveErr!=nil{writeJSON(w,500,map[string]string{"error":"could not reserve partner allowance"});return}
  affected,_:=result.RowsAffected()
  if affected==0{writeJSON(w,402,map[string]string{"error":"partner allowance is insufficient: check remaining GB and user count"});return}
  reserved=true
 }
 releaseAllowance:=func(){if reserved{if partnerID!=""{_,_=s.db.ExecContext(r.Context(),`DELETE FROM partner_client_allocations WHERE partner_user_id=$1 AND panel_id=$2 AND client_email=$3`,partnerID,id,q.Email)};_,_=s.db.ExecContext(r.Context(),`UPDATE partner_profiles SET used_gb=GREATEST(0,used_gb-$2::numeric),used_users=GREATEST(0,used_users-1),updated_at=now() WHERE user_id=$1`,partnerID,q.TotalGB);reserved=false}}
 if partnerID!=""{if _,err=s.db.ExecContext(r.Context(),`INSERT INTO partner_client_allocations(partner_user_id,panel_id,client_email,customer_name,inbound_id,allocated_gb) VALUES($1,$2,$3,$4,$5,$6)`,partnerID,id,q.Email,q.Comment,q.InboundID,q.TotalGB);err!=nil{releaseAllowance();writeJSON(w,500,map[string]string{"error":"could not register partner client allocation"});return}}
 totalBytes:=int64(q.TotalGB*1024*1024*1024)
 payload:=map[string]any{"client":map[string]any{"email":q.Email,"comment":q.Comment,"enable":true,"expiryTime":q.ExpiryTime,"totalGB":totalBytes,"limitIp":q.LimitIP,"tgId":0,"reset":0,"flow":q.Flow},"inboundIds":[]int64{q.InboundID}}
 ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second);defer cancel()
 resp,err:=saaneiJSONRequest(ctx,client,base,"/panel/api/clients/add",http.MethodPost,csrf,payload)
 if err!=nil{releaseAllowance();writeJSON(w,502,map[string]string{"error":"could not reach client API"});return}
 if saaneiEndpointMissing(resp){
  legacyID,idErr:=randomSaaneiClientID();if idErr!=nil{releaseAllowance();writeJSON(w,500,map[string]string{"error":"could not generate client credentials"});return}
  legacyClient:=map[string]any{"id":legacyID,"password":legacyID,"email":q.Email,"comment":q.Comment,"enable":true,"expiryTime":q.ExpiryTime,"totalGB":totalBytes,"limitIp":q.LimitIP,"tgId":"","subId":legacyID,"flow":q.Flow}
  resp,err=saaneiLegacyClientRequest(ctx,client,base,csrf,q.InboundID,legacyClient)
  if err!=nil{releaseAllowance();writeJSON(w,502,map[string]string{"error":"could not reach legacy client API"});return}
 }
 if err=saaneiMutationResult(resp);err!=nil{releaseAllowance();writeJSON(w,502,map[string]string{"error":err.Error()});return}
 reserved=false
 w.Header().Set("Cache-Control","no-store")
 writeJSON(w,201,map[string]any{"status":"created","email":q.Email,"message":"Client created on the Saanei panel."})
}

func findSaaneiClient(inbounds json.RawMessage,email string)(int64,map[string]any,error){
 var entries []json.RawMessage
 if err:=json.Unmarshal(inbounds,&entries);err!=nil{return 0,nil,errors.New("invalid inbound list")}
 for _,entry:=range entries{
  fields:=decodeSaaneiObject(entry);var inboundID int64
  if raw,ok:=fields["id"];ok{_ = json.Unmarshal(raw,&inboundID)}
  settings:=decodeSaaneiObject(fields["settings"]);var rawClients []json.RawMessage
  if raw,ok:=settings["clients"];ok{_ = json.Unmarshal(raw,&rawClients)}
  for _,rawClient:=range rawClients{
   fields:=decodeSaaneiObject(rawClient);var found string
   if raw,ok:=fields["email"];ok{_ = json.Unmarshal(raw,&found)}
   if found==email{
    result:=map[string]any{}
    for k,v:=range fields{var decoded any;if json.Unmarshal(v,&decoded)==nil{result[k]=decoded}}
    return inboundID,result,nil
   }
  }
 }
 return 0,nil,errors.New("client not found on the selected panel")
}

func (s *Server) updateSaaneiClient(w http.ResponseWriter,r *http.Request){
 id:=r.PathValue("id");email:=strings.TrimSpace(r.PathValue("email"))
 if !validSaaneiClientEmail(email){writeJSON(w,400,map[string]string{"error":"valid client email is required"});return}
 base,client,csrf,err:=s.saaneiPanelSession(r,id);if err!=nil{writeJSON(w,403,map[string]string{"error":err.Error()});return}
 var q struct{Enable *bool `json:"enable"`;ExpiryTime *int64 `json:"expiry_time"`;TotalGB *float64 `json:"total_gb"`;LimitIP *int `json:"limit_ip"`}
 if err=json.NewDecoder(http.MaxBytesReader(w,r.Body,16*1024)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 if q.Enable==nil&&q.ExpiryTime==nil&&q.TotalGB==nil&&q.LimitIP==nil{writeJSON(w,400,map[string]string{"error":"no client changes supplied"});return}
 if q.ExpiryTime!=nil&&*q.ExpiryTime<0||q.TotalGB!=nil&&(*q.TotalGB<0||*q.TotalGB>100000)||q.LimitIP!=nil&&(*q.LimitIP<0||*q.LimitIP>10000){writeJSON(w,400,map[string]string{"error":"invalid expiry or quota values"});return}
 ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second);defer cancel()
 raw,err:=saaneiRequest(ctx,client,http.MethodGet,base+"/panel/api/inbounds/list","",nil,"")
 if err!=nil{writeJSON(w,502,map[string]string{"error":"could not read panel clients"});return}
 body,err:=io.ReadAll(io.LimitReader(raw.Body,8<<20));raw.Body.Close()
 if err!=nil{writeJSON(w,502,map[string]string{"error":"could not read panel response"});return}
 var envelope saaneiEnvelope
 if err=json.Unmarshal(body,&envelope);err!=nil||!envelope.Success{writeJSON(w,502,map[string]string{"error":"panel returned an invalid inbound list"});return}
 inboundID,clientData,err:=findSaaneiClient(envelope.Obj,email)
 if err!=nil{writeJSON(w,404,map[string]string{"error":err.Error()});return}
 partnerDelta:=0.0;partnerOwner:="";if partner,ok:=s.partnerSession(r);ok{
  partnerOwner=partner.ID
  var oldGB float64
  if err:=s.db.QueryRowContext(r.Context(),`SELECT allocated_gb FROM partner_client_allocations WHERE partner_user_id=$1 AND panel_id=$2 AND client_email=$3`,partner.ID,id,email).Scan(&oldGB);err!=nil{writeJSON(w,403,map[string]string{"error":"this client is not assigned to your partner account"});return}
  if q.TotalGB!=nil{
   if *q.TotalGB<=0{writeJSON(w,400,map[string]string{"error":"partner clients must keep a positive finite GB allocation"});return}
   partnerDelta=*q.TotalGB-oldGB
   if partnerDelta>0{res,err:=s.db.ExecContext(r.Context(),`UPDATE partner_profiles SET used_gb=used_gb+$2::numeric,updated_at=now() WHERE user_id=$1 AND enabled=true AND (quota_gb=0 OR used_gb+$2::numeric<=quota_gb)`,partner.ID,partnerDelta);if err!=nil{writeJSON(w,500,map[string]string{"error":"could not reserve additional partner quota"});return};n,_:=res.RowsAffected();if n==0{writeJSON(w,402,map[string]string{"error":"remaining partner GB quota is insufficient"});return}}
  }
 }
 if q.Enable!=nil{clientData["enable"]=*q.Enable}
 if q.ExpiryTime!=nil{clientData["expiryTime"]=*q.ExpiryTime}
 if q.TotalGB!=nil{clientData["totalGB"]=int64(*q.TotalGB*1024*1024*1024)}
 if q.LimitIP!=nil{clientData["limitIp"]=*q.LimitIP}
 path:="/panel/api/clients/update/"+url.PathEscape(email)
 resp,err:=saaneiJSONRequest(ctx,client,base,path,http.MethodPost,csrf,clientData)
 if err!=nil{if partnerDelta>0{_,_=s.db.ExecContext(r.Context(),`UPDATE partner_profiles SET used_gb=GREATEST(0,used_gb-$2::numeric) WHERE user_id=$1`,partnerOwner,partnerDelta)};writeJSON(w,502,map[string]string{"error":"could not reach client update API"});return}
 if saaneiEndpointMissing(resp){
  clientID:=saaneiLegacyClientID(clientData)
  if clientID==""{if partnerDelta>0{_,_=s.db.ExecContext(r.Context(),`UPDATE partner_profiles SET used_gb=GREATEST(0,used_gb-$2::numeric) WHERE user_id=$1`,partnerOwner,partnerDelta)};writeJSON(w,502,map[string]string{"error":"legacy panel client has no usable identifier"});return}
  resp,err=saaneiLegacyUpdateClientRequest(ctx,client,base,csrf,inboundID,clientID,clientData)
  if err!=nil{if partnerDelta>0{_,_=s.db.ExecContext(r.Context(),`UPDATE partner_profiles SET used_gb=GREATEST(0,used_gb-$2::numeric) WHERE user_id=$1`,partnerOwner,partnerDelta)};writeJSON(w,502,map[string]string{"error":"could not reach legacy client update API"});return}
 }
 if err=saaneiMutationResult(resp);err!=nil{if partnerDelta>0{_,_=s.db.ExecContext(r.Context(),`UPDATE partner_profiles SET used_gb=GREATEST(0,used_gb-$2::numeric) WHERE user_id=$1`,partnerOwner,partnerDelta)};writeJSON(w,502,map[string]string{"error":err.Error()});return}
 if partnerOwner!=""&&q.TotalGB!=nil{tx,e:=s.db.BeginTx(r.Context(),nil);if e!=nil{writeJSON(w,500,map[string]string{"error":"client updated on panel but partner quota reconciliation could not start"});return};_,e=tx.ExecContext(r.Context(),`UPDATE partner_client_allocations SET allocated_gb=$4::numeric,updated_at=now() WHERE partner_user_id=$1 AND panel_id=$2 AND client_email=$3`,partnerOwner,id,email,*q.TotalGB);if e==nil&&partnerDelta<0{_,e=tx.ExecContext(r.Context(),`UPDATE partner_profiles SET used_gb=GREATEST(0,used_gb+$2::numeric),updated_at=now() WHERE user_id=$1`,partnerOwner,partnerDelta)};if e==nil{e=tx.Commit()}else{_ = tx.Rollback()};if e!=nil{writeJSON(w,500,map[string]string{"error":"client updated on panel but partner quota reconciliation failed; retry reconciliation"});return}}
 w.Header().Set("Cache-Control","no-store")
 writeJSON(w,200,map[string]any{"status":"updated","email":email})
}

func (s *Server) deleteSaaneiClient(w http.ResponseWriter,r *http.Request){
 id:=r.PathValue("id");email:=strings.TrimSpace(r.PathValue("email"))
 if !validSaaneiClientEmail(email){writeJSON(w,400,map[string]string{"error":"valid client email is required"});return}
 base,client,csrf,err:=s.saaneiPanelSession(r,id);if err!=nil{writeJSON(w,403,map[string]string{"error":err.Error()});return}
 partnerID:="";if partner,ok:=s.partnerSession(r);ok{partnerID=partner.ID;var allocated float64;if err:=s.db.QueryRowContext(r.Context(),`SELECT allocated_gb FROM partner_client_allocations WHERE partner_user_id=$1 AND panel_id=$2 AND client_email=$3`,partnerID,id,email).Scan(&allocated);err!=nil{writeJSON(w,403,map[string]string{"error":"this client is not assigned to your partner account"});return}}
 ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second);defer cancel()
 resp,err:=saaneiRequest(ctx,client,http.MethodPost,base+"/panel/api/clients/del/"+url.PathEscape(email),csrf,nil,"")
 if err!=nil{writeJSON(w,502,map[string]string{"error":"could not reach client delete API"});return}
 if saaneiEndpointMissing(resp){
  listResp,listErr:=saaneiRequest(ctx,client,http.MethodGet,base+"/panel/api/inbounds/list","",nil,"")
  if listErr!=nil{writeJSON(w,502,map[string]string{"error":"could not inspect legacy client"});return}
  body,readErr:=io.ReadAll(io.LimitReader(listResp.Body,8<<20));listResp.Body.Close()
  var envelope saaneiEnvelope
  if readErr!=nil||json.Unmarshal(body,&envelope)!=nil||!envelope.Success{writeJSON(w,502,map[string]string{"error":"could not read legacy inbound list"});return}
  inboundID,clientData,findErr:=findSaaneiClient(envelope.Obj,email);if findErr!=nil{writeJSON(w,404,map[string]string{"error":findErr.Error()});return}
  clientID:=saaneiLegacyClientID(clientData);if clientID==""{writeJSON(w,502,map[string]string{"error":"legacy client has no usable identifier"});return}
  resp,err=saaneiRequest(ctx,client,http.MethodPost,base+"/panel/api/inbounds/"+strconv.FormatInt(inboundID,10)+"/delClient/"+url.PathEscape(clientID),csrf,strings.NewReader(""),"application/x-www-form-urlencoded")
  if err!=nil{writeJSON(w,502,map[string]string{"error":"could not reach legacy client delete API"});return}
 }
 if err=saaneiMutationResult(resp);err!=nil{writeJSON(w,502,map[string]string{"error":err.Error()});return}
 if partnerID!=""{tx,e:=s.db.BeginTx(r.Context(),nil);if e!=nil{writeJSON(w,500,map[string]string{"error":"client deleted but partner quota reconciliation is pending"});return};var gb float64;e=tx.QueryRowContext(r.Context(),`SELECT allocated_gb FROM partner_client_allocations WHERE partner_user_id=$1 AND panel_id=$2 AND client_email=$3 FOR UPDATE`,partnerID,id,email).Scan(&gb);if e==nil{_,e=tx.ExecContext(r.Context(),`UPDATE partner_profiles SET used_gb=GREATEST(0,used_gb-$2::numeric),used_users=GREATEST(0,used_users-1),updated_at=now() WHERE user_id=$1`,partnerID,gb)};if e==nil{_,e=tx.ExecContext(r.Context(),`DELETE FROM partner_client_allocations WHERE partner_user_id=$1 AND panel_id=$2 AND client_email=$3`,partnerID,id,email)};if e==nil{e=tx.Commit()}else{_ = tx.Rollback()};if e!=nil{writeJSON(w,500,map[string]string{"error":"client deleted but partner quota reconciliation failed"});return}}
 w.WriteHeader(http.StatusNoContent)
}

func (s *Server) renewSaaneiClient(w http.ResponseWriter,r *http.Request){
 var q struct{ExpiryTime int64 `json:"expiry_time"`;Days int `json:"days"`;TotalGB *float64 `json:"total_gb"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,8192)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 if q.ExpiryTime<0||q.Days<0||q.Days>3650||q.TotalGB!=nil&&(*q.TotalGB<0||*q.TotalGB>100000){writeJSON(w,400,map[string]string{"error":"invalid renewal values"});return}
 if q.Days>0{base,client,_,err:=s.saaneiPanelSession(r,r.PathValue("id"));if err!=nil{writeJSON(w,403,map[string]string{"error":err.Error()});return};ctx,cancel:=context.WithTimeout(r.Context(),15*time.Second);defer cancel();resp,err:=saaneiRequest(ctx,client,http.MethodGet,base+"/panel/api/inbounds/list","",nil,"");if err!=nil{writeJSON(w,502,map[string]string{"error":"could not inspect current client expiry"});return};body,err:=io.ReadAll(io.LimitReader(resp.Body,8<<20));resp.Body.Close();var envelope saaneiEnvelope;if err!=nil||json.Unmarshal(body,&envelope)!=nil||!envelope.Success{writeJSON(w,502,map[string]string{"error":"could not inspect current client expiry"});return};_,data,err:=findSaaneiClient(envelope.Obj,strings.TrimSpace(r.PathValue("email")));if err!=nil{writeJSON(w,404,map[string]string{"error":"client not found"});return};current:=int64(0);switch v:=data["expiryTime"].(type){case float64:current=int64(v);case int64:current=v};now:=time.Now().UnixMilli();if current<now{current=now};q.ExpiryTime=current+int64(q.Days)*24*time.Hour.Milliseconds()}
 if q.ExpiryTime==0{writeJSON(w,400,map[string]string{"error":"expiry_time or positive days is required"});return}
 payload:=map[string]any{"expiry_time":q.ExpiryTime}
 if q.TotalGB!=nil{payload["total_gb"]=*q.TotalGB}
 body,_:=json.Marshal(payload)
 r.Body=io.NopCloser(strings.NewReader(string(body)))
 s.updateSaaneiClient(w,r)
}

func (s *Server) setSaaneiClientEnabled(w http.ResponseWriter,r *http.Request,enabled bool){
 body,_:=json.Marshal(map[string]bool{"enable":enabled})
 r.Body=io.NopCloser(strings.NewReader(string(body)))
 s.updateSaaneiClient(w,r)
}
func (s *Server) enableSaaneiClient(w http.ResponseWriter,r *http.Request){s.setSaaneiClientEnabled(w,r,true)}
func (s *Server) disableSaaneiClient(w http.ResponseWriter,r *http.Request){s.setSaaneiClientEnabled(w,r,false)}

func (s *Server) getSaaneiClientLinks(w http.ResponseWriter,r *http.Request){
 id,email:=r.PathValue("id"),strings.TrimSpace(r.PathValue("email"))
 if !validSaaneiClientEmail(email){writeJSON(w,400,map[string]string{"error":"valid client email is required"});return}
 base,client,_,err:=s.saaneiPanelSession(r,id);if err!=nil{writeJSON(w,403,map[string]string{"error":err.Error()});return}
 ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second);defer cancel()
 resp,err:=saaneiRequest(ctx,client,http.MethodGet,base+"/panel/api/clients/links/"+url.PathEscape(email),"",nil,"")
 if err!=nil{writeJSON(w,502,map[string]string{"error":"could not request client subscription links"});return}
 defer resp.Body.Close()
 body,err:=io.ReadAll(io.LimitReader(resp.Body,2<<20));if err!=nil{writeJSON(w,502,map[string]string{"error":"could not read subscription links"});return}
 if resp.StatusCode<200||resp.StatusCode>=300{writeJSON(w,502,map[string]string{"error":"subscription link API is not supported by this panel version"});return}
 var envelope saaneiEnvelope
 if err=json.Unmarshal(body,&envelope);err!=nil||!envelope.Success{writeJSON(w,502,map[string]string{"error":"panel returned invalid subscription links"});return}
 w.Header().Set("Cache-Control","no-store")
 writeJSON(w,200,map[string]any{"email":email,"links":envelope.Obj})
}

func (s *Server) getSaaneiClientTraffic(w http.ResponseWriter,r *http.Request){
 id,email:=r.PathValue("id"),strings.TrimSpace(r.PathValue("email"))
 if !validSaaneiClientEmail(email){writeJSON(w,400,map[string]string{"error":"valid client email is required"});return}
 base,client,_,err:=s.saaneiPanelSession(r,id);if err!=nil{writeJSON(w,403,map[string]string{"error":err.Error()});return}
 ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second);defer cancel()
 resp,err:=saaneiRequest(ctx,client,http.MethodGet,base+"/panel/api/clients/traffic/"+url.PathEscape(email),"",nil,"")
 if err!=nil{writeJSON(w,502,map[string]string{"error":"could not request client traffic"});return}
 if saaneiEndpointMissing(resp){
  resp,err=saaneiRequest(ctx,client,http.MethodGet,base+"/panel/api/inbounds/getClientTraffics/"+url.PathEscape(email),"",nil,"")
  if err!=nil{writeJSON(w,502,map[string]string{"error":"could not request legacy client traffic"});return}
 }
 defer resp.Body.Close()
 body,err:=io.ReadAll(io.LimitReader(resp.Body,2<<20));if err!=nil{writeJSON(w,502,map[string]string{"error":"could not read client traffic"});return}
 var envelope saaneiEnvelope
 if resp.StatusCode<200||resp.StatusCode>=300||json.Unmarshal(body,&envelope)!=nil||!envelope.Success{writeJSON(w,502,map[string]string{"error":"client traffic API is unavailable on this panel version"});return}
 w.Header().Set("Cache-Control","no-store")
 writeJSON(w,200,map[string]any{"email":email,"traffic":envelope.Obj})
}

func (s *Server) resetSaaneiClientTraffic(w http.ResponseWriter,r *http.Request){
 id,email:=r.PathValue("id"),strings.TrimSpace(r.PathValue("email"))
 if !validSaaneiClientEmail(email){writeJSON(w,400,map[string]string{"error":"valid client email is required"});return}
 base,client,csrf,err:=s.saaneiPanelSession(r,id);if err!=nil{writeJSON(w,403,map[string]string{"error":err.Error()});return}
 ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second);defer cancel()
 resp,err:=saaneiRequest(ctx,client,http.MethodPost,base+"/panel/api/clients/resetTraffic/"+url.PathEscape(email),csrf,nil,"")
 if err!=nil{writeJSON(w,502,map[string]string{"error":"could not reach traffic reset API"});return}
 if saaneiEndpointMissing(resp){
  listResp,listErr:=saaneiRequest(ctx,client,http.MethodGet,base+"/panel/api/inbounds/list","",nil,"")
  if listErr!=nil{writeJSON(w,502,map[string]string{"error":"could not inspect inbound for traffic reset"});return}
  body,readErr:=io.ReadAll(io.LimitReader(listResp.Body,8<<20));listResp.Body.Close()
  var envelope saaneiEnvelope
  if readErr!=nil||json.Unmarshal(body,&envelope)!=nil||!envelope.Success{writeJSON(w,502,map[string]string{"error":"could not read inbound list for traffic reset"});return}
  inboundID,_,findErr:=findSaaneiClient(envelope.Obj,email);if findErr!=nil{writeJSON(w,404,map[string]string{"error":findErr.Error()});return}
  resp,err=saaneiRequest(ctx,client,http.MethodPost,base+"/panel/api/inbounds/"+strconv.FormatInt(inboundID,10)+"/resetClientTraffic/"+url.PathEscape(email),csrf,nil,"")
  if err!=nil{writeJSON(w,502,map[string]string{"error":"could not reach legacy traffic reset API"});return}
 }
 if err=saaneiMutationResult(resp);err!=nil{writeJSON(w,502,map[string]string{"error":err.Error()});return}
 w.WriteHeader(http.StatusNoContent)
}
