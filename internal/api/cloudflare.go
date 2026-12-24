package api

import (
 "context"
 "crypto/aes"
 "crypto/cipher"
 "crypto/rand"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net"
 "net/http"
 "net/url"
 "regexp"
 "strings"
 "time"
)

type cloudflareConnection struct {
 ID string `json:"id"`
 Name string `json:"name"`
 ZoneID string `json:"zone_id"`
 Domain string `json:"domain"`
 RecordType string `json:"record_type"`
 Proxied bool `json:"proxied"`
 UpdatedAt time.Time `json:"updated_at"`
}

var cloudflareAPIBaseURL="https://api.cloudflare.com/client/v4"
var cloudflareDomainPattern=regexp.MustCompile(`^(?i)(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
func (s *Server) encryptCloudflareToken(value string)([]byte,error){
 if len(s.saaneiKey)!=32{return nil,errors.New("secret encryption key is unavailable")}
 block,err:=aes.NewCipher(s.saaneiKey);if err!=nil{return nil,err}
 gcm,err:=cipher.NewGCM(block);if err!=nil{return nil,err}
 nonce:=make([]byte,gcm.NonceSize());if _,err=rand.Read(nonce);err!=nil{return nil,err}
 return append(nonce,gcm.Seal(nil,nonce,[]byte(value),[]byte("darkoob-cloudflare-v1"))...),nil
}
func (s *Server) decryptCloudflareToken(data []byte)(string,error){
 if len(s.saaneiKey)!=32{return "",errors.New("secret encryption key is unavailable")}
 block,err:=aes.NewCipher(s.saaneiKey);if err!=nil{return "",err}
 gcm,err:=cipher.NewGCM(block);if err!=nil{return "",err}
 if len(data)<gcm.NonceSize()+gcm.Overhead(){return "",errors.New("stored Cloudflare token is invalid")}
 plain,err:=gcm.Open(nil,data[:gcm.NonceSize()],data[gcm.NonceSize():],[]byte("darkoob-cloudflare-v1"))
 return string(plain),err
}
type cloudflareEnvelope struct{
 Success bool `json:"success"`
 Errors []struct{Message string `json:"message"`} `json:"errors"`
 Result json.RawMessage `json:"result"`
}
func cloudflareCall(ctx context.Context,token,method,path string,body any)(json.RawMessage,error){
 var reader io.Reader
 if body!=nil{b,err:=json.Marshal(body);if err!=nil{return nil,err};reader=strings.NewReader(string(b))}
 req,err:=http.NewRequestWithContext(ctx,method,cloudflareAPIBaseURL+path,reader);if err!=nil{return nil,err}
 req.Header.Set("Authorization","Bearer "+token);req.Header.Set("Accept","application/json")
 if body!=nil{req.Header.Set("Content-Type","application/json")}
 client:=&http.Client{Timeout:15*time.Second}
 resp,err:=client.Do(req);if err!=nil{return nil,err};defer resp.Body.Close()
 raw,err:=io.ReadAll(io.LimitReader(resp.Body,2<<20));if err!=nil{return nil,err}
 var envelope cloudflareEnvelope
 if err=json.Unmarshal(raw,&envelope);err!=nil{return nil,errors.New("Cloudflare returned an invalid response")}
 if resp.StatusCode<200||resp.StatusCode>=300||!envelope.Success{
  if len(envelope.Errors)>0{return nil,fmt.Errorf("Cloudflare: %s",envelope.Errors[0].Message)}
  return nil,fmt.Errorf("Cloudflare API returned HTTP %d",resp.StatusCode)
 }
 return envelope.Result,nil
}
func (s *Server) listCloudflareConnections(w http.ResponseWriter,r *http.Request){
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 rows,err:=s.db.QueryContext(r.Context(),`SELECT id::text,name,zone_id,domain,record_type,proxied,updated_at FROM cloudflare_connections ORDER BY name`)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not load Cloudflare connections"});return};defer rows.Close()
 items:=make([]cloudflareConnection,0)
 for rows.Next(){var c cloudflareConnection;if err=rows.Scan(&c.ID,&c.Name,&c.ZoneID,&c.Domain,&c.RecordType,&c.Proxied,&c.UpdatedAt);err!=nil{writeJSON(w,500,map[string]string{"error":"could not read Cloudflare connections"});return};items=append(items,c)}
 writeJSON(w,200,map[string]any{"items":items,"encryption_ready":len(s.saaneiKey)==32})
}
func (s *Server) createCloudflareConnection(w http.ResponseWriter,r *http.Request){
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 var q struct{Name string `json:"name"`;ZoneID string `json:"zone_id"`;Domain string `json:"domain"`;RecordType string `json:"record_type"`;Proxied bool `json:"proxied"`;Token string `json:"token"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16*1024)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 q.Name=strings.TrimSpace(q.Name);q.ZoneID=strings.TrimSpace(q.ZoneID);q.Domain=strings.ToLower(strings.TrimSpace(q.Domain));q.RecordType=strings.ToUpper(strings.TrimSpace(q.RecordType))
 if q.Name==""||len(q.Name)>80||len(q.ZoneID)<10||len(q.ZoneID)>64||!cloudflareDomainPattern.MatchString(q.Domain)||(q.RecordType!="A"&&q.RecordType!="AAAA")||len(q.Token)<20||len(q.Token)>512{writeJSON(w,400,map[string]string{"error":"name, zone id, domain, A/AAAA record type and API token are required"});return}
 if len(s.saaneiKey)!=32{writeJSON(w,503,map[string]string{"error":"encryption key is not configured"});return}
 ctx,cancel:=context.WithTimeout(r.Context(),15*time.Second);defer cancel()
 raw,err:=cloudflareCall(ctx,q.Token,http.MethodGet,"/zones/"+url.PathEscape(q.ZoneID),nil);if err!=nil{writeJSON(w,502,map[string]string{"error":"Cloudflare connection test failed: "+err.Error()});return}
 var zone struct{Name string `json:"name"`};if err=json.Unmarshal(raw,&zone);err!=nil||!strings.EqualFold(zone.Name,strings.TrimPrefix(q.Domain,"www."))&&!strings.HasSuffix(q.Domain,"."+zone.Name){writeJSON(w,400,map[string]string{"error":"domain does not belong to the selected Cloudflare zone"});return}
 encrypted,err:=s.encryptCloudflareToken(q.Token);if err!=nil{writeJSON(w,500,map[string]string{"error":"could not encrypt API token"});return}
 var id string
 err=s.db.QueryRowContext(r.Context(),`INSERT INTO cloudflare_connections(name,zone_id,domain,record_type,proxied,token_ciphertext) VALUES($1,$2,$3,$4,$5,$6) RETURNING id::text`,q.Name,q.ZoneID,q.Domain,q.RecordType,q.Proxied,encrypted).Scan(&id)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not save Cloudflare connection"});return}
 writeJSON(w,201,map[string]any{"id":id,"name":q.Name,"domain":q.Domain,"record_type":q.RecordType,"proxied":q.Proxied})
}
func (s *Server) syncCloudflareDNS(w http.ResponseWriter,r *http.Request){
 if !s.authorizedOperator(r){writeJSON(w,401,map[string]string{"error":"operator role required"});return}
 var q struct{ConnectionID string `json:"connection_id"`;NodeID string `json:"node_id"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,8192)).Decode(&q);err!=nil||q.ConnectionID==""||q.NodeID==""{writeJSON(w,400,map[string]string{"error":"connection_id and node_id are required"});return}
 var zoneID,domain,recordType string;var proxied bool;var cipherText []byte
 if err:=s.db.QueryRowContext(r.Context(),`SELECT zone_id,domain,record_type,proxied,token_ciphertext FROM cloudflare_connections WHERE id=$1`,q.ConnectionID).Scan(&zoneID,&domain,&recordType,&proxied,&cipherText);err!=nil{writeJSON(w,404,map[string]string{"error":"Cloudflare connection not found"});return}
 var ip string
 if err:=s.db.QueryRowContext(r.Context(),`SELECT host(public_address) FROM nodes WHERE id=$1 AND status<>'disabled'`,q.NodeID).Scan(&ip);err!=nil{writeJSON(w,404,map[string]string{"error":"active node address not found"});return}
 parsed:=net.ParseIP(ip);if parsed==nil||(recordType=="A"&&parsed.To4()==nil)||(recordType=="AAAA"&&parsed.To4()!=nil){writeJSON(w,400,map[string]string{"error":"selected server IP does not match the DNS record type"});return}
 token,err:=s.decryptCloudflareToken(cipherText);if err!=nil{writeJSON(w,503,map[string]string{"error":"could not decrypt Cloudflare token; restore the installation key"});return}
 ctx,cancel:=context.WithTimeout(r.Context(),25*time.Second);defer cancel()
 query:=url.Values{};query.Set("name",domain);query.Set("type",recordType)
 raw,err:=cloudflareCall(ctx,token,http.MethodGet,"/zones/"+url.PathEscape(zoneID)+"/dns_records?"+query.Encode(),nil);if err!=nil{writeJSON(w,502,map[string]string{"error":"could not read DNS records: "+err.Error()});return}
 var records []struct{ID string `json:"id"`;Name string `json:"name"`;Type string `json:"type"`;Content string `json:"content"`;Proxied bool `json:"proxied"`}
 if err=json.Unmarshal(raw,&records);err!=nil{writeJSON(w,502,map[string]string{"error":"invalid DNS record response"});return}
 payload:=map[string]any{"type":recordType,"name":domain,"content":ip,"ttl":1,"proxied":proxied}
 method,path:=http.MethodPost,"/zones/"+url.PathEscape(zoneID)+"/dns_records"
 if len(records)>0{method=http.MethodPatch;path+="/"+url.PathEscape(records[0].ID)}
 if _,err=cloudflareCall(ctx,token,method,path,payload);err!=nil{writeJSON(w,502,map[string]string{"error":"DNS update failed: "+err.Error()});return}
 _,_=s.db.ExecContext(r.Context(),`UPDATE cloudflare_connections SET updated_at=now() WHERE id=$1`,q.ConnectionID)
 _,_=s.db.ExecContext(r.Context(),`INSERT INTO events(severity,event_type,node_id,payload) VALUES('info','cloudflare.dns_synced',$1,jsonb_build_object('domain',$2,'record_type',$3,'ip',$4))`,q.NodeID,domain,recordType,ip)
 writeJSON(w,200,map[string]any{"status":"updated","domain":domain,"record_type":recordType,"ip":ip,"node_id":q.NodeID})
}
func (s *Server) deleteCloudflareConnection(w http.ResponseWriter,r *http.Request){
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 res,err:=s.db.ExecContext(r.Context(),`DELETE FROM cloudflare_connections WHERE id=$1`,r.PathValue("id"));if err!=nil{writeJSON(w,500,map[string]string{"error":"could not delete Cloudflare connection"});return}
 n,_:=res.RowsAffected();if n==0{writeJSON(w,404,map[string]string{"error":"connection not found"});return};w.WriteHeader(http.StatusNoContent)
}
