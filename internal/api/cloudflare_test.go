package api

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "testing"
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
