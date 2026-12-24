package api

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "strings"
 "io"
 "testing"
)

func TestSaaneiLegacyAddClientPayload(t *testing.T) {
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/panel/api/inbounds/addClient"{t.Errorf("unexpected path: %s",r.URL.Path)}
  var outer struct{ID int64 `json:"id"`;Settings string `json:"settings"`}
  if err:=json.NewDecoder(r.Body).Decode(&outer);err!=nil{t.Fatalf("decode legacy request: %v",err)}
  if outer.ID!=17{t.Errorf("inbound id = %d, want 17",outer.ID)}
  var settings struct{Clients []map[string]any `json:"clients"`}
  if err:=json.Unmarshal([]byte(outer.Settings),&settings);err!=nil{t.Fatalf("decode settings string: %v",err)}
  if len(settings.Clients)!=1||settings.Clients[0]["email"]!="legacy@example.test"{t.Fatalf("unexpected clients payload: %#v",settings.Clients)}
  w.Header().Set("Content-Type","application/json")
  _,_=w.Write([]byte("{\"success\":true}"))
 }))
 defer server.Close()
 client:=newSaaneiHTTPClient()
 response,err:=saaneiLegacyClientRequest(context.Background(),client,server.URL,"",17,map[string]any{"id":"00000000-0000-4000-8000-000000000001","email":"legacy@example.test"})
 if err!=nil{t.Fatalf("legacy request failed: %v",err)}
 if err=saaneiMutationResult(response);err!=nil{t.Fatalf("legacy response rejected: %v",err)}
}

func TestSaaneiEndpointMissingDetection(t *testing.T){
 for _,code:=range []int{http.StatusNotFound,http.StatusMethodNotAllowed}{response:=&http.Response{StatusCode:code,Body:io.NopCloser(strings.NewReader("missing"))};if !saaneiEndpointMissing(response){t.Errorf("status %d not detected",code)}}
 response:=&http.Response{StatusCode:http.StatusBadGateway,Body:io.NopCloser(strings.NewReader("error"))}
 if saaneiEndpointMissing(response){t.Fatal("502 should not be treated as a missing endpoint")}
}

func TestSaaneiClientIdentifierValidation(t *testing.T) {
 for _,value:=range []string{"1234567890","user@example.com","darkoob.user+iran","test_name-01"}{if !validSaaneiClientEmail(value){t.Errorf("valid client identifier rejected: %q",value)}}
 for _,value:=range []string{"","has space","bad/path","bad?query","line\nbreak"}{if validSaaneiClientEmail(value){t.Errorf("unsafe client identifier accepted: %q",value)}}
}
