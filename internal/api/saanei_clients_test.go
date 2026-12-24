package api

import (
 "encoding/json"
 "io"
 "net/http"
 "strings"
 "testing"
)

func TestNewSaaneiClientIDIsUUID(t *testing.T){
 id,err:=newSaaneiClientID();if err!=nil{t.Fatal(err)}
 if len(id)!=36||id[8]!='-'||id[13]!='-'||id[18]!='-'||id[23]!='-'{t.Fatalf("invalid UUID %q",id)}
 if id[14]!='4'{t.Fatalf("expected UUID v4, got %q",id)}
}

func TestFindSaaneiClientByEmail(t *testing.T){
 raw:=json.RawMessage(\`[{"id":12,"settings":{"clients":[{"id":"private-id","email":"alpha@example.test","enable":true,"expiryTime":123456,"totalGB":987654321,"limitIp":2},{"id":"other","email":"beta@example.test"}]}}]\`)
 inbound,client,err:=findSaaneiClient(raw,"alpha@example.test")
 if err!=nil{t.Fatal(err)}
 if inbound!=12{t.Fatalf("unexpected inbound id %d",inbound)}
 if client["email"]!="alpha@example.test"||client["id"]!="private-id"{t.Fatalf("unexpected client projection %#v",client)}
 if _,_,err=findSaaneiClient(raw,"missing@example.test");err==nil{t.Fatal("expected missing client error")}
}

func TestSaaneiMutationRejectsPanelFailure(t *testing.T){
 resp:=&http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(\`{"success":false,"msg":"client already exists"}\`))}
 if err:=saaneiMutationResult(resp);err==nil||!strings.Contains(err.Error(),"client already exists"){t.Fatalf("expected panel failure, got %v",err)}
}
