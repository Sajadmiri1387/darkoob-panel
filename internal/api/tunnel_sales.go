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
 "strings"
 "time"
)

type tunnelSaleCode struct{
 ID string `json:"id"`
 PanelID string `json:"panel_id"`
 InboundID int64 `json:"inbound_id"`
 TotalGB string `json:"total_gb"`
 Days int `json:"days"`
 LimitIP int `json:"limit_ip"`
 Status string `json:"status"`
 CustomerName string `json:"customer_name,omitempty"`
 ClientEmail string `json:"client_email,omitempty"`
 CreatedAt time.Time `json:"created_at"`
 RedeemedAt *time.Time `json:"redeemed_at,omitempty"`
}
func newTunnelSaleCode()(string,error){b:=make([]byte,20);if _,err:=rand.Read(b);err!=nil{return "",err};return "DK-"+strings.ToUpper(hex.EncodeToString(b)),nil}

func (s *Server) listTunnelSaleCodes(w http.ResponseWriter,r *http.Request){
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 rows,err:=s.db.QueryContext(r.Context(),`SELECT id::text,panel_id::text,inbound_id,total_gb::text,days,limit_ip,status,COALESCE(customer_name,''),COALESCE(client_email,''),created_at,redeemed_at FROM tunnel_sale_codes ORDER BY created_at DESC LIMIT 200`)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not load tunnel sale codes"});return};defer rows.Close()
 items:=make([]tunnelSaleCode,0)
 for rows.Next(){var x tunnelSaleCode;if err=rows.Scan(&x.ID,&x.PanelID,&x.InboundID,&x.TotalGB,&x.Days,&x.LimitIP,&x.Status,&x.CustomerName,&x.ClientEmail,&x.CreatedAt,&x.RedeemedAt);err!=nil{writeJSON(w,500,map[string]string{"error":"could not read tunnel sale codes"});return};items=append(items,x)}
 writeJSON(w,200,map[string]any{"items":items})
}
func (s *Server) createTunnelSaleCode(w http.ResponseWriter,r *http.Request){
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 var q struct{PanelID string `json:"panel_id"`;InboundID int64 `json:"inbound_id"`;TotalGB float64 `json:"total_gb"`;Days int `json:"days"`;LimitIP int `json:"limit_ip"`;Flow string `json:"flow"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,8192)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 if q.PanelID==""||q.InboundID<1||q.TotalGB<=0||q.TotalGB>100000||q.Days<1||q.Days>3650||q.LimitIP<0||q.LimitIP>10000||len(q.Flow)>64||strings.ContainsAny(q.Flow," \t\r\n"){writeJSON(w,400,map[string]string{"error":"panel, inbound, positive GB, valid days and device limit are required"});return}
 var base,username,authMode string;var encrypted []byte
 if err:=s.db.QueryRowContext(r.Context(),`SELECT base_url,username,auth_mode,password_ciphertext FROM saanei_panels WHERE id=$1`,q.PanelID).Scan(&base,&username,&authMode,&encrypted);err!=nil{writeJSON(w,404,map[string]string{"error":"Saanei panel not found"});return}
 secret,err:=s.decryptSaaneiSecret(encrypted);if err!=nil{writeJSON(w,503,map[string]string{"error":"could not decrypt Saanei credentials"});return}
 ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second);defer cancel()
 raw,err:=saaneiLoginAndListWithMode(ctx,base,username,secret,authMode);if err!=nil{writeJSON(w,502,map[string]string{"error":"panel validation failed: "+err.Error()});return}
 safe,err:=sanitizeSaaneiInbounds(raw);if err!=nil{writeJSON(w,502,map[string]string{"error":"invalid inbound list"});return}
 var inbounds []map[string]any;if err=json.Unmarshal(safe,&inbounds);err!=nil{writeJSON(w,502,map[string]string{"error":"invalid inbound list"});return}
 found:=false;for _,in:=range inbounds{if fmt.Sprint(in["id"])==fmt.Sprint(q.InboundID)&&in["enable"]!=false{found=true;break}}
 if !found{writeJSON(w,400,map[string]string{"error":"selected inbound does not exist or is disabled"});return}
 code,err:=newTunnelSaleCode();if err!=nil{writeJSON(w,500,map[string]string{"error":"could not generate activation code"});return}
 var id string
 err=s.db.QueryRowContext(r.Context(),`INSERT INTO tunnel_sale_codes(code_hash,panel_id,inbound_id,total_gb,days,limit_ip,flow,status,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,'issued',now()+interval '7 days') RETURNING id::text`,hashToken(code),q.PanelID,q.InboundID,q.TotalGB,q.Days,q.LimitIP,q.Flow).Scan(&id)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not store activation code"});return}
 w.Header().Set("Cache-Control","no-store")
 writeJSON(w,201,map[string]any{"id":id,"code":code,"expires_in_days":7,"total_gb":q.TotalGB,"days":q.Days,"inbound_id":q.InboundID,"warning":"Activation code is shown once. Copy it now."})
}
func (s *Server) redeemTunnelSaleCode(w http.ResponseWriter,r *http.Request){
 var q struct{Code string `json:"code"`;CustomerName string `json:"customer_name"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,8192)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 q.Code=strings.ToUpper(strings.TrimSpace(q.Code));q.CustomerName=strings.TrimSpace(q.CustomerName)
 if len(q.Code)!=43||!strings.HasPrefix(q.Code,"DK-")||q.CustomerName==""||len([]rune(q.CustomerName))>120{writeJSON(w,400,map[string]string{"error":"valid activation code and customer name are required"});return}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var id,panelID string;var inboundID,days,limitIP int;var totalGB float64;var flow string
 err=tx.QueryRowContext(r.Context(),`SELECT id::text,panel_id::text,inbound_id,total_gb,days,limit_ip,flow FROM tunnel_sale_codes WHERE code_hash=$1 AND status='issued' AND expires_at>now() FOR UPDATE`,hashToken(q.Code)).Scan(&id,&panelID,&inboundID,&totalGB,&days,&limitIP,&flow)
 if err!=nil{writeJSON(w,404,map[string]string{"error":"activation code is invalid, expired or already used"});return}
 if _,err=tx.ExecContext(r.Context(),`UPDATE tunnel_sale_codes SET status='redeeming',customer_name=$2 WHERE id=$1::uuid`,id,q.CustomerName);err!=nil{writeJSON(w,500,map[string]string{"error":"could not reserve activation code"});return}
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not reserve activation code"});return}
 fail:=func(message string){_,_=s.db.ExecContext(context.Background(),`UPDATE tunnel_sale_codes SET status='failed' WHERE id=$1::uuid AND status='redeeming'`,id);writeJSON(w,502,map[string]string{"error":message})}
 var base,username,authMode string;var encrypted []byte
 if err=s.db.QueryRowContext(r.Context(),`SELECT base_url,username,auth_mode,password_ciphertext FROM saanei_panels WHERE id=$1`,panelID).Scan(&base,&username,&authMode,&encrypted);err!=nil{fail("assigned panel is unavailable");return}
 secret,err:=s.decryptSaaneiSecret(encrypted);if err!=nil{fail("could not decrypt panel credentials");return}
 ctx,cancel:=context.WithTimeout(r.Context(),25*time.Second);defer cancel()
 var panelClient *http.Client;var csrf string
 if authMode=="api_token"{panelClient=newSaaneiHTTPClientWithBearer(secret)}else{panelClient,csrf,err=saaneiLogin(ctx,base,username,secret);if err!=nil{fail("panel login failed: "+err.Error());return}}
 randomSuffix,err:=newTunnelSaleCode();if err!=nil{fail("could not generate customer identifier");return}
 slug:=strings.ToLower(q.CustomerName);var b strings.Builder
 for _,ch:=range slug{if ch>='a'&&ch<='z'||ch>='0'&&ch<='9'{b.WriteRune(ch)}else if ch==' '||ch=='-'||ch=='_'{b.WriteByte('-')}}
 local:=strings.Trim(b.String(),"-");if local==""{local="customer"};if len(local)>32{local=local[:32]}
 email:=local+"-"+strings.TrimPrefix(randomSuffix,"DK-")[:12]+"@darkoob.local"
 expiry:=time.Now().UTC().Add(time.Duration(days)*24*time.Hour).UnixMilli()
 bytes:=int64(totalGB*1024*1024*1024)
 payload:=map[string]any{"client":map[string]any{"email":email,"comment":q.CustomerName,"enable":true,"expiryTime":expiry,"totalGB":bytes,"limitIp":limitIP,"tgId":0,"reset":0,"flow":flow},"inboundIds":[]int64{inboundID}}
 resp,err:=saaneiJSONRequest(ctx,panelClient,base,"/panel/api/clients/add",http.MethodPost,csrf,payload)
 if err!=nil{fail("could not reach panel client API");return}
 if saaneiEndpointMissing(resp){
  legacyID,idErr:=randomSaaneiClientID();if idErr!=nil{fail("could not generate client credential");return}
  legacy:=map[string]any{"id":legacyID,"password":legacyID,"email":email,"comment":q.CustomerName,"enable":true,"expiryTime":expiry,"totalGB":bytes,"limitIp":limitIP,"tgId":"","subId":legacyID,"flow":flow}
  resp,err=saaneiLegacyClientRequest(ctx,panelClient,base,csrf,int64(inboundID),legacy);if err!=nil{fail("could not reach legacy client API");return}
 }
 if err=saaneiMutationResult(resp);err!=nil{fail("panel rejected activation: "+err.Error());return}
 _,_=s.db.ExecContext(r.Context(),`UPDATE tunnel_sale_codes SET status='redeemed',client_email=$2,redeemed_at=now() WHERE id=$1::uuid`,id,email)
 var links any
 lr,le:=saaneiRequest(ctx,panelClient,http.MethodGet,base+"/panel/api/clients/links/"+url.PathEscape(email),"",nil,"")
 if le==nil&&lr.StatusCode>=200&&lr.StatusCode<300{body,_:=io.ReadAll(io.LimitReader(lr.Body,1<<20));lr.Body.Close();var env saaneiEnvelope;if json.Unmarshal(body,&env)==nil&&env.Success{links=env.Obj}}else if lr!=nil&&lr.Body!=nil{lr.Body.Close()}
 w.Header().Set("Cache-Control","no-store")
 writeJSON(w,200,map[string]any{"status":"activated","customer_name":q.CustomerName,"client_email":email,"expires_at":time.UnixMilli(expiry).UTC(),"total_gb":totalGB,"links":links})
}
