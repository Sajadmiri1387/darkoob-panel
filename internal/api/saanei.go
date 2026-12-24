package api

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

type saaneiPanel struct {
	ID string `json:"id"`
	Name string `json:"name"`
	BaseURL string `json:"base_url"`
	Username string `json:"username"`
 AuthMode string `json:"auth_mode"`
 NodeID string `json:"node_id"`
	LastStatus string `json:"last_status"`
	LastCheckedAt *time.Time `json:"last_checked_at,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type saaneiEnvelope struct {
	Success bool `json:"success"`
	Msg string `json:"msg"`
	Obj json.RawMessage `json:"obj"`
}

func decodeSaaneiKey(value string) []byte {
	value = strings.TrimSpace(value)
	if b, err := hex.DecodeString(value); err == nil && len(b) == 32 { return b }
	if b, err := base64.StdEncoding.DecodeString(value); err == nil && len(b) == 32 { return b }
	return nil
}

func (s *Server) encryptSaaneiSecret(plain string) ([]byte, error) {
	if len(s.saaneiKey) != 32 { return nil, errors.New("panel encryption key is not configured") }
	block, err := aes.NewCipher(s.saaneiKey); if err != nil { return nil, err }
	gcm, err := cipher.NewGCM(block); if err != nil { return nil, err }
	nonce := make([]byte, gcm.NonceSize())
	if _, err = rand.Read(nonce); err != nil { return nil, err }
	return append(nonce, gcm.Seal(nil, nonce, []byte(plain), []byte("darkoob-saanei-v1"))...), nil
}

func (s *Server) decryptSaaneiSecret(data []byte) (string, error) {
	if len(s.saaneiKey) != 32 { return "", errors.New("panel encryption key is not configured") }
	block, err := aes.NewCipher(s.saaneiKey); if err != nil { return "", err }
	gcm, err := cipher.NewGCM(block); if err != nil { return "", err }
	if len(data) < gcm.NonceSize()+gcm.Overhead() { return "", errors.New("stored panel credential is invalid") }
	nonce, ciphertext := data[:gcm.NonceSize()], data[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, []byte("darkoob-saanei-v1"))
	return string(plain), err
}

func normalizeSaaneiURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) > 2048 { return "", errors.New("panel URL is too long") }
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("enter a valid http:// or https:// panel URL without username, query, or fragment")
	}
	host := u.Hostname()
	if strings.ContainsAny(host, " \t\r\n") { return "", errors.New("invalid panel host") }
	if ip := net.ParseIP(host); ip == nil && !strings.Contains(host, ".") { return "", errors.New("invalid panel host") }
	u.Path = strings.TrimRight(u.Path, "/")
	return strings.TrimRight(u.String(), "/"), nil
}

func newSaaneiHTTPClient() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, Timeout: 12*time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 || len(via) > 0 && !strings.EqualFold(req.URL.Host, via[0].URL.Host) { return http.ErrUseLastResponse }
		return nil
	}}
}

func saaneiRequest(ctx context.Context, client *http.Client, method, endpoint, csrfToken string, body io.Reader, contentType string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body); if err != nil { return nil, err }
	if contentType != "" { req.Header.Set("Content-Type", contentType) }
	if csrfToken != "" { req.Header.Set("X-CSRF-Token", csrfToken) }
	req.Header.Set("Accept", "application/json")
	return client.Do(req)
}


type saaneiBearerTransport struct { token string; base http.RoundTripper }
func (t saaneiBearerTransport) RoundTrip(req *http.Request)(*http.Response,error){
 clone:=req.Clone(req.Context());clone.Header.Set("Authorization","Bearer "+t.token)
 base:=t.base;if base==nil{base=http.DefaultTransport}
 return base.RoundTrip(clone)
}
func newSaaneiHTTPClientWithBearer(token string)*http.Client{
 client:=newSaaneiHTTPClient()
 if strings.TrimSpace(token)!=""{client.Transport=saaneiBearerTransport{token:strings.TrimSpace(token),base:http.DefaultTransport}}
 return client
}

func saaneiLogin(ctx context.Context, baseURL, username, password string) (*http.Client,string,error) {
 client:=newSaaneiHTTPClient()
 csrfToken:=""
 csrfResp,csrfErr:=saaneiRequest(ctx,client,http.MethodGet,baseURL+"/csrf-token","",nil,"")
 if csrfErr==nil {
  csrfBody,readErr:=io.ReadAll(io.LimitReader(csrfResp.Body,1<<20));csrfResp.Body.Close()
  if readErr==nil&&csrfResp.StatusCode>=200&&csrfResp.StatusCode<300 {
   var tokenEnvelope saaneiEnvelope
   if json.Unmarshal(csrfBody,&tokenEnvelope)==nil&&tokenEnvelope.Success&&len(tokenEnvelope.Obj)>0{_ = json.Unmarshal(tokenEnvelope.Obj,&csrfToken)}
  }
 }
 form:=url.Values{"username":{username},"password":{password}}
 resp,err:=saaneiRequest(ctx,client,http.MethodPost,baseURL+"/login",csrfToken,strings.NewReader(form.Encode()),"application/x-www-form-urlencoded")
 if err!=nil{return nil,"",fmt.Errorf("could not reach panel: %w",err)}
 loginBody,readErr:=io.ReadAll(io.LimitReader(resp.Body,1<<20));resp.Body.Close()
 if readErr!=nil{return nil,"",errors.New("could not read panel login response")}
 if resp.StatusCode<200||resp.StatusCode>=300{return nil,"",fmt.Errorf("panel login returned HTTP %d; current 3X-UI may require a valid CSRF session or two-factor code",resp.StatusCode)}
 var login saaneiEnvelope
 if json.Unmarshal(loginBody,&login)==nil&&!login.Success{return nil,"",errors.New("panel rejected the username or password")}
 return client,csrfToken,nil
}

func saaneiLoginAndList(ctx context.Context, baseURL, username, password string) (json.RawMessage,error) {
 client,_,err:=saaneiLogin(ctx,baseURL,username,password)
 if err!=nil{return nil,err}
 listResp,err:=saaneiRequest(ctx,client,http.MethodGet,baseURL+"/panel/api/inbounds/list","",nil,"")
 if err!=nil{return nil,fmt.Errorf("could not request inbound list: %w",err)}
 defer listResp.Body.Close()
 body,err:=io.ReadAll(io.LimitReader(listResp.Body,8<<20))
 if err!=nil{return nil,errors.New("could not read inbound response")}
 if listResp.StatusCode<200||listResp.StatusCode>=300{return nil,fmt.Errorf("inbound API returned HTTP %d",listResp.StatusCode)}
 var envelope saaneiEnvelope
 if err=json.Unmarshal(body,&envelope);err!=nil{return nil,errors.New("panel returned an unrecognized response; check the panel URL and API compatibility")}
 if !envelope.Success{return nil,errors.New("panel authentication succeeded but inbound API returned an error")}
 if len(envelope.Obj)==0||!json.Valid(envelope.Obj){return nil,errors.New("panel returned an invalid inbound list")}
 return envelope.Obj,nil
}


func saaneiLoginAndListWithMode(ctx context.Context,baseURL,username,secret,authMode string)(json.RawMessage,error){
 if authMode!="api_token"{if authMode!=""&&authMode!="password"{return nil,errors.New("unsupported panel authentication mode")};return saaneiLoginAndList(ctx,baseURL,username,secret)}
 client:=newSaaneiHTTPClientWithBearer(secret)
 resp,err:=saaneiRequest(ctx,client,http.MethodGet,baseURL+"/panel/api/inbounds/list","",nil,"")
 if err!=nil{return nil,fmt.Errorf("could not request inbound list: %w",err)}
 defer resp.Body.Close()
 body,err:=io.ReadAll(io.LimitReader(resp.Body,8<<20));if err!=nil{return nil,errors.New("could not read inbound response")}
 if resp.StatusCode<200||resp.StatusCode>=300{return nil,fmt.Errorf("Bearer API authentication returned HTTP %d",resp.StatusCode)}
 var envelope saaneiEnvelope
 if err=json.Unmarshal(body,&envelope);err!=nil{return nil,errors.New("panel returned an unrecognized response; check API token and panel version")}
 if !envelope.Success{return nil,errors.New("panel rejected the API token or inbound-list request")}
 if len(envelope.Obj)==0||!json.Valid(envelope.Obj){return nil,errors.New("panel returned an invalid inbound list")}
 return envelope.Obj,nil
}

func saaneiJSONRequest(ctx context.Context,client *http.Client,baseURL,path,method,csrf string,payload any)(*http.Response,error){
 body,err:=json.Marshal(payload);if err!=nil{return nil,err}
 return saaneiRequest(ctx,client,method,baseURL+path,csrf,strings.NewReader(string(body)),"application/json")
}

func decodeSaaneiObject(raw json.RawMessage) map[string]json.RawMessage {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw,&fields)==nil { return fields }
	var encoded string
	if json.Unmarshal(raw,&encoded)==nil { _=json.Unmarshal([]byte(encoded),&fields) }
	return fields
}

func sanitizeSaaneiInbounds(raw json.RawMessage) (json.RawMessage,error) {
	var source []json.RawMessage
	if err:=json.Unmarshal(raw,&source);err!=nil { return nil,errors.New("panel inbound list is not an array") }
	result:=make([]map[string]any,0,len(source))
	for _,entry:=range source {
		fields:=decodeSaaneiObject(entry)
		view:=map[string]any{}
		for _,key:=range []string{"id","up","down","total","remark","enable","expiryTime","listen","port","protocol","tag"} {
			if value,ok:=fields[key];ok { var decoded any; if json.Unmarshal(value,&decoded)==nil { view[key]=decoded } }
		}
		settings:=decodeSaaneiObject(fields["settings"])
		var rawClients []json.RawMessage
		if value,ok:=settings["clients"];ok { _=json.Unmarshal(value,&rawClients) }
		clients:=make([]map[string]any,0,len(rawClients))
		for _,rawClient:=range rawClients {
			clientFields:=decodeSaaneiObject(rawClient)
			client:=map[string]any{}
			for _,key:=range []string{"email","enable","comment","expiryTime","totalGB","limitIp"} {
				if value,ok:=clientFields[key];ok { var decoded any; if json.Unmarshal(value,&decoded)==nil { client[key]=decoded } }
			}
			clients=append(clients,client)
		}
		view["clients"]=clients
		if value,ok:=fields["clientStats"];ok {
			var rawStats []json.RawMessage
			if json.Unmarshal(value,&rawStats)==nil {
				stats:=make([]map[string]any,0,len(rawStats))
				for _,rawStat:=range rawStats {
					statFields:=decodeSaaneiObject(rawStat); stat:=map[string]any{}
					for _,key:=range []string{"email","up","down","total","expiryTime","enable"} {
						if v,ok:=statFields[key];ok { var decoded any; if json.Unmarshal(v,&decoded)==nil { stat[key]=decoded } }
					}
					stats=append(stats,stat)
				}
				view["clientStats"]=stats
			}
		}
		result=append(result,view)
	}
	out,err:=json.Marshal(result);return out,err
}

func (s *Server) listSaaneiPanels(w http.ResponseWriter, r *http.Request) {
	if !s.authorizedRead(r) { writeJSON(w, http.StatusUnauthorized, map[string]string{"error":"unauthorized"}); return }
	partnerID:=any(nil);if u,ok:=s.partnerSession(r);ok{partnerID=u.ID}
 rows, err := s.db.QueryContext(r.Context(), `SELECT id::text,name,base_url,username,auth_mode,COALESCE(node_id,''),last_status,last_checked_at,created_at FROM saanei_panels WHERE ($1::text IS NULL OR EXISTS(SELECT 1 FROM partner_resource_access a WHERE a.partner_user_id=$1::uuid AND a.resource_type='saanei_panel' AND a.resource_id=saanei_panels.id::text)) ORDER BY name`,partnerID)
	if err != nil { writeJSON(w, 500, map[string]string{"error":"could not load Saanei panels"}); return }
	defer rows.Close()
	items := make([]saaneiPanel, 0)
	for rows.Next() { var p saaneiPanel; var checked *time.Time
		if err := rows.Scan(&p.ID,&p.Name,&p.BaseURL,&p.Username,&p.AuthMode,&p.NodeID,&p.LastStatus,&checked,&p.CreatedAt); err != nil { writeJSON(w,500,map[string]string{"error":"could not read Saanei panels"}); return }
		p.LastCheckedAt = checked; items = append(items,p)
	}
	writeJSON(w,200,map[string]any{"items":items,"encryption_ready":len(s.saaneiKey)==32})
}

func (s *Server) createSaaneiPanel(w http.ResponseWriter, r *http.Request) {
	if !s.authorizedAdmin(r) { writeJSON(w,401,map[string]string{"error":"unauthorized"}); return }
	if len(s.saaneiKey)!=32 { writeJSON(w,503,map[string]string{"error":"panel credential encryption is not configured; update the panel installation first"}); return }
	var q struct { Name string `json:"name"`; BaseURL string `json:"base_url"`; Username string `json:"username"`; Password string `json:"password"`; AuthMode string `json:"auth_mode"`; NodeID string `json:"node_id"` }
	if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16*1024)).Decode(&q);err!=nil { writeJSON(w,400,map[string]string{"error":"invalid JSON"}); return }
	q.Name=strings.TrimSpace(q.Name); q.Username=strings.TrimSpace(q.Username);q.NodeID=strings.TrimSpace(q.NodeID);q.AuthMode=strings.TrimSpace(q.AuthMode);if q.AuthMode==""{q.AuthMode="password"}
	base,err:=normalizeSaaneiURL(q.BaseURL)
	if q.Name=="" || len([]rune(q.Name))>80 || (q.AuthMode=="password"&&(q.Username==""||len(q.Username)>254)) || (q.AuthMode!="password"&&q.AuthMode!="api_token") || q.Password=="" || len(q.Password)>2048 || err!=nil {
		writeJSON(w,400,map[string]string{"error":"name, valid panel URL and the selected authentication secret are required"}); return
	}
	ctx,cancel:=context.WithTimeout(r.Context(),15*time.Second); defer cancel()
	_,err=saaneiLoginAndListWithMode(ctx,base,q.Username,q.Password,q.AuthMode)
	if err!=nil { writeJSON(w,502,map[string]string{"error":"connection test failed: "+err.Error()}); return }
	encrypted,err:=s.encryptSaaneiSecret(q.Password); if err!=nil { writeJSON(w,500,map[string]string{"error":"could not encrypt panel credentials"}); return }
	if q.NodeID!=""{var nodeExists bool;if err=s.db.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM nodes WHERE id=$1 AND status<>'disabled')`,q.NodeID).Scan(&nodeExists);err!=nil||!nodeExists{writeJSON(w,400,map[string]string{"error":"selected server node does not exist or is disabled"});return}}
	var id string
	err=s.db.QueryRowContext(r.Context(),`INSERT INTO saanei_panels(name,base_url,username,auth_mode,password_ciphertext,node_id,last_status,last_checked_at) VALUES($1,$2,$3,$4,$5,NULLIF($6,''),'online',now()) RETURNING id::text`,q.Name,base,q.Username,q.AuthMode,encrypted,q.NodeID).Scan(&id)
	if err!=nil { writeJSON(w,409,map[string]string{"error":"could not save panel connection"}); return }
	_,_=s.db.ExecContext(r.Context(),`INSERT INTO events(severity,event_type,payload) VALUES('info','saanei.panel_connected',jsonb_build_object('panel_id',$1,'name',$2))`,id,q.Name)
	writeJSON(w,201,map[string]any{"id":id,"name":q.Name,"base_url":base,"username":q.Username,"auth_mode":q.AuthMode,"node_id":q.NodeID,"last_status":"online"})
}

func (s *Server) testSaaneiPanel(w http.ResponseWriter, r *http.Request) {
	if !s.authorizedAdmin(r) { writeJSON(w,401,map[string]string{"error":"unauthorized"}); return }
	id:=r.PathValue("id")
	var base,username,authMode string; var encrypted []byte
	if err:=s.db.QueryRowContext(r.Context(),`SELECT base_url,username,password_ciphertext,auth_mode FROM saanei_panels WHERE id=$1`,id).Scan(&base,&username,&encrypted,&authMode);err!=nil { writeJSON(w,404,map[string]string{"error":"panel not found"}); return }
	password,err:=s.decryptSaaneiSecret(encrypted); if err!=nil { writeJSON(w,503,map[string]string{"error":"could not decrypt saved panel credentials; restore the installation encryption key"}); return }
	ctx,cancel:=context.WithTimeout(r.Context(),15*time.Second); defer cancel()
	obj,err:=saaneiLoginAndListWithMode(ctx,base,username,password,authMode)
	status:="online"; if err!=nil { status="offline" }
	_,_=s.db.ExecContext(r.Context(),`UPDATE saanei_panels SET last_status=$2,last_checked_at=now() WHERE id=$1`,id,status)
	if err!=nil { writeJSON(w,502,map[string]string{"status":status,"error":err.Error()}); return }
	count:=0; var items []json.RawMessage
	if json.Unmarshal(obj,&items)==nil { count=len(items) }
	writeJSON(w,200,map[string]any{"status":status,"inbounds":count,"checked_at":time.Now().UTC()})
}

func (s *Server) listSaaneiInbounds(w http.ResponseWriter, r *http.Request) {
	id:=r.PathValue("id")
 partnerUser,partnerOK:=s.partnerSession(r)
 if !s.authorizedOperator(r) && (!partnerOK || !s.partnerHasResource(r,partnerUser.ID,"saanei_panel",id)) { writeJSON(w,401,map[string]string{"error":"unauthorized"}); return }
	var base,username,authMode string; var encrypted []byte
	if err:=s.db.QueryRowContext(r.Context(),`SELECT base_url,username,password_ciphertext,auth_mode FROM saanei_panels WHERE id=$1`,id).Scan(&base,&username,&encrypted,&authMode);err!=nil { writeJSON(w,404,map[string]string{"error":"panel not found"}); return }
	password,err:=s.decryptSaaneiSecret(encrypted); if err!=nil { writeJSON(w,503,map[string]string{"error":"could not decrypt saved panel credentials"}); return }
	ctx,cancel:=context.WithTimeout(r.Context(),15*time.Second); defer cancel()
	obj,err:=saaneiLoginAndListWithMode(ctx,base,username,password,authMode)
	if err!=nil { _,_=s.db.ExecContext(r.Context(),`UPDATE saanei_panels SET last_status='offline',last_checked_at=now() WHERE id=$1`,id); writeJSON(w,502,map[string]string{"error":"could not load inbounds from panel"}); return }
	_,_=s.db.ExecContext(r.Context(),`UPDATE saanei_panels SET last_status='online',last_checked_at=now() WHERE id=$1`,id)
	safeItems,sanitizeErr:=sanitizeSaaneiInbounds(obj); if sanitizeErr!=nil { writeJSON(w,502,map[string]string{"error":"panel returned an invalid inbound list"}); return }
	w.Header().Set("Cache-Control","no-store")
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(200)
	_,_=w.Write([]byte(`{"items":`)); _,_=w.Write(safeItems); _,_=w.Write([]byte("}"))
}

func (s *Server) deleteSaaneiPanel(w http.ResponseWriter, r *http.Request) {
	if !s.authorizedAdmin(r) { writeJSON(w,401,map[string]string{"error":"unauthorized"}); return }
	id:=r.PathValue("id")
	res,err:=s.db.ExecContext(r.Context(),`DELETE FROM saanei_panels WHERE id=$1`,id)
	if err!=nil { writeJSON(w,500,map[string]string{"error":"could not delete panel"}); return }
	n,_:=res.RowsAffected(); if n==0 { writeJSON(w,404,map[string]string{"error":"panel not found"}); return }
	_,_=s.db.ExecContext(r.Context(),`INSERT INTO events(severity,event_type,payload) VALUES('warning','saanei.panel_removed',jsonb_build_object('panel_id',$1))`,id)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) updateSaaneiPanel(w http.ResponseWriter, r *http.Request) {
	if !s.authorizedAdmin(r) { writeJSON(w,401,map[string]string{"error":"unauthorized"}); return }
	if len(s.saaneiKey)!=32 { writeJSON(w,503,map[string]string{"error":"panel credential encryption is not configured"}); return }
	id:=r.PathValue("id")
	var q struct { Name *string `json:"name"`; BaseURL *string `json:"base_url"`; Username *string `json:"username"`; Password string `json:"password"`; AuthMode *string `json:"auth_mode"`; NodeID *string `json:"node_id"` }
	if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16*1024)).Decode(&q);err!=nil { writeJSON(w,400,map[string]string{"error":"invalid JSON"}); return }
	var oldBase,oldUser,oldAuthMode,oldNodeID string; var oldCipher []byte
	if err:=s.db.QueryRowContext(r.Context(),`SELECT base_url,username,password_ciphertext,auth_mode,COALESCE(node_id,'') FROM saanei_panels WHERE id=$1`,id).Scan(&oldBase,&oldUser,&oldCipher,&oldAuthMode,&oldNodeID);err!=nil { writeJSON(w,404,map[string]string{"error":"panel not found"}); return }
	name:= ""; if q.Name!=nil { name=strings.TrimSpace(*q.Name) } else { _=s.db.QueryRowContext(r.Context(),`SELECT name FROM saanei_panels WHERE id=$1`,id).Scan(&name) }
	base:=oldBase; var err error; if q.BaseURL!=nil { base,err=normalizeSaaneiURL(*q.BaseURL) }
	username:=oldUser; if q.Username!=nil { username=strings.TrimSpace(*q.Username) }
 authMode:=oldAuthMode;if q.AuthMode!=nil{authMode=strings.TrimSpace(*q.AuthMode)}
	nodeID:=oldNodeID;if q.NodeID!=nil{nodeID=strings.TrimSpace(*q.NodeID)}
	if nodeID!=""{var nodeExists bool;if err=s.db.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM nodes WHERE id=$1 AND status<>'disabled')`,nodeID).Scan(&nodeExists);err!=nil||!nodeExists{writeJSON(w,400,map[string]string{"error":"selected server node does not exist or is disabled"});return}}
	password:=q.Password
	if password=="" { password,err=s.decryptSaaneiSecret(oldCipher) }
	if err!=nil || name=="" || len([]rune(name))>80 || (authMode=="password"&&(username==""||len(username)>254)) || (authMode!="password"&&authMode!="api_token") || len(password)>2048 {
		writeJSON(w,400,map[string]string{"error":"name, valid panel URL and a valid authentication mode are required"}); return
	}
	ctx,cancel:=context.WithTimeout(r.Context(),15*time.Second); defer cancel()
	if _,err=saaneiLoginAndListWithMode(ctx,base,username,password,authMode);err!=nil { writeJSON(w,502,map[string]string{"error":"updated connection test failed: "+err.Error()}); return }
	encrypted,err:=s.encryptSaaneiSecret(password); if err!=nil { writeJSON(w,500,map[string]string{"error":"could not encrypt panel credentials"}); return }
	_,err=s.db.ExecContext(r.Context(),`UPDATE saanei_panels SET name=$2,base_url=$3,username=$4,auth_mode=$5,password_ciphertext=$6,node_id=NULLIF($7,''),last_status='online',last_checked_at=now(),updated_at=now() WHERE id=$1`,id,name,base,username,authMode,encrypted,nodeID)
	if err!=nil { writeJSON(w,500,map[string]string{"error":"could not update panel connection"}); return }
	_,_=s.db.ExecContext(r.Context(),`INSERT INTO events(severity,event_type,payload) VALUES('info','saanei.panel_updated',jsonb_build_object('panel_id',$1,'name',$2))`,id,name)
	writeJSON(w,200,map[string]any{"id":id,"name":name,"base_url":base,"username":username,"auth_mode":authMode,"node_id":nodeID,"last_status":"online"})
}
