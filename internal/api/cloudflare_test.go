package api

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "testing"
 "strings"
)

func TestCloudflareCallUsesBearerTokenAndParsesResult(t *testing.T){
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/client/v4/zones/zone-id"{t.Fatalf("unexpected path: %s",r.URL.Path)}
  if got:=r.Header.Get("Authorization");got!="Bearer test-token"{t.Fatalf("unexpected authorization header: %q",got)}
  w.Header().Set("Content-Type","application/json")
  _=json.NewEncoder(w).Encode(map[string]any{"success":true,"result":map[string]any{"name":"example.com"}})
 }))
 defer server.Close()
 old:=cloudflareAPIBaseURL;cloudflareAPIBaseURL=server.URL+"/client/v4";defer func(){cloudflareAPIBaseURL=old}()
 result,err:=cloudflareCall(context.Background(),"test-token",http.MethodGet,"/zones/zone-id",nil)
 if err!=nil{t.Fatal(err)}
 var zone struct{Name string `json:"name"`}
 if err=json.Unmarshal(result,&zone);err!=nil{t.Fatal(err)}
 if zone.Name!="example.com"{t.Fatalf("unexpected zone name: %q",zone.Name)}
}

func TestCloudflareCallRejectsAPIError(t *testing.T){
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Content-Type","application/json")
  w.WriteHeader(http.StatusForbidden)
  _,_=w.Write([]byte(`{"success":false,"errors":[{"message":"token lacks DNS edit permission"}],"result":null}`))
 }))
 defer server.Close()
 old:=cloudflareAPIBaseURL;cloudflareAPIBaseURL=server.URL+"/client/v4";defer func(){cloudflareAPIBaseURL=old}()
 if _,err:=cloudflareCall(context.Background(),"bad-token",http.MethodGet,"/zones/zone-id",nil);err==nil{t.Fatal("expected Cloudflare API error")}
}

func TestCloudflareDomainValidation(t *testing.T){
 for _,domain:=range []string{"example.com","edge.example.com","vpn-1.example.net"}{
  if !cloudflareDomainPattern.MatchString(domain){t.Errorf("valid domain rejected: %s",domain)}
 }
 for _,domain:=range []string{"https://example.com","example","*.example.com","bad domain.com","-bad.example.com"}{
  if cloudflareDomainPattern.MatchString(domain){t.Errorf("invalid domain accepted: %s",domain)}
 }
}

func TestSyncCloudflareRecordCreatesMissingRecord(t *testing.T){
 var methods []string
 var created map[string]any
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer test-token"{t.Errorf("missing bearer token")}
  methods=append(methods,r.Method)
  if r.Method==http.MethodGet{
   if !strings.Contains(r.URL.RawQuery,"name=gw.example.com")||!strings.Contains(r.URL.RawQuery,"type=A"){t.Errorf("unexpected DNS lookup query: %s",r.URL.RawQuery)}
   _,_=w.Write([]byte(`{"success":true,"result":[]}`));return
  }
  if r.Method!=http.MethodPost{t.Errorf("unexpected mutation method %s",r.Method)}
  if err:=json.NewDecoder(r.Body).Decode(&created);err!=nil{t.Errorf("decode create payload: %v",err)}
  _,_=w.Write([]byte(`{"success":true,"result":{"id":"created-record"}}`))
 }))
 defer server.Close()
 old:=cloudflareAPIBaseURL;cloudflareAPIBaseURL=server.URL+"/client/v4";t.Cleanup(func(){cloudflareAPIBaseURL=old})
 if err:=syncCloudflareRecord(context.Background(),"test-token","zone-1234567890","gw.example.com","A","203.0.113.8",false);err!=nil{t.Fatal(err)}
 if len(methods)!=2||methods[0]!=http.MethodGet||methods[1]!=http.MethodPost{t.Fatalf("unexpected API sequence: %#v",methods)}
 if created["content"]!="203.0.113.8"||created["proxied"]!=false||created["ttl"]!=float64(1){t.Fatalf("unexpected DNS payload: %#v",created)}
}

func TestSyncCloudflareRecordUpdatesExistingRecord(t *testing.T){
 var mutationPath,mutationMethod string
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Method==http.MethodGet{_,_=w.Write([]byte(`{"success":true,"result":[{"id":"record-42","name":"gw.example.com","type":"A"}]}`));return}
  mutationPath=r.URL.Path;mutationMethod=r.Method
  _,_=w.Write([]byte(`{"success":true,"result":{"id":"record-42"}}`))
 }))
 defer server.Close()
 old:=cloudflareAPIBaseURL;cloudflareAPIBaseURL=server.URL+"/client/v4";t.Cleanup(func(){cloudflareAPIBaseURL=old})
 if err:=syncCloudflareRecord(context.Background(),"test-token","zone-1234567890","gw.example.com","A","203.0.113.9",true);err!=nil{t.Fatal(err)}
 if mutationMethod!=http.MethodPatch||mutationPath!="/client/v4/zones/zone-1234567890/dns_records/record-42"{t.Fatalf("unexpected update %s %s",mutationMethod,mutationPath)}
}

func TestSyncCloudflareRecordRejectsAddressFamilyMismatch(t *testing.T){
 if err:=syncCloudflareRecord(context.Background(),"token","zone","gw.example.com","AAAA","203.0.113.8",false);err==nil{t.Fatal("expected IPv4 address to be rejected for AAAA record")}
}
