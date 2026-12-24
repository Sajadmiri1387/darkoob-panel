package api

import (
 "context"
 "net/http"
 "net/http/httptest"
 "testing"
)

func TestSaaneiBearerTokenMode(t *testing.T) {
 var sawBearer bool
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/panel/api/inbounds/list"{t.Errorf("unexpected path: %s",r.URL.Path)}
  if r.Method!=http.MethodGet{t.Errorf("unexpected method: %s",r.Method)}
  sawBearer=r.Header.Get("Authorization")=="Bearer test-api-token"
  w.Header().Set("Content-Type","application/json")
  _,_=w.Write([]byte("{\"success\":true,\"obj\":[]}"))
 }))
 defer server.Close()
 obj,err:=saaneiLoginAndListWithMode(context.Background(),server.URL,"","test-api-token","api_token")
 if err!=nil{t.Fatalf("Bearer mode request failed: %v",err)}
 if string(obj)!="[]"{t.Fatalf("unexpected inbound payload: %s",obj)}
 if !sawBearer{t.Fatal("Bearer authorization header was not sent")}
}

func TestSaaneiAuthModeRejectsUnknown(t *testing.T) {
 if _,err:=saaneiLoginAndListWithMode(context.Background(),"http://127.0.0.1:1","","secret","unsupported");err==nil{t.Fatal("expected unsupported auth mode to fail")}
}
