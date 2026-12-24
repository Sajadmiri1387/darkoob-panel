package api

import (
 "encoding/json"
 "strings"
 "testing"
)

func TestBuildRealityInboundPayload(t *testing.T){
 payload,err:=buildRealityInboundPayload(realityInboundInput{Remark:"Direct Reality",Port:443,Dest:"www.microsoft.com:443",ServerName:"www.microsoft.com"},"private-test-key","0123456789abcdef")
 if err!=nil{t.Fatal(err)}
 if payload["protocol"]!="vless"||payload["port"]!=443{t.Fatalf("unexpected inbound payload: %#v",payload)}
 var stream map[string]any
 if err=json.Unmarshal([]byte(payload["streamSettings"].(string)),&stream);err!=nil{t.Fatal(err)}
 reality:=stream["realitySettings"].(map[string]any)
 if reality["privateKey"]!="private-test-key"{t.Fatal("server-side private key missing from panel config")}
 if reality["fingerprint"]!="chrome"{t.Fatal("expected Chrome fingerprint default")}
 if strings.Contains(payload["settings"].(string),"private-test-key"){t.Fatal("private key leaked into client settings")}
}
func TestBuildRealityInboundPayloadRejectsUnsafeInput(t *testing.T){
 cases:=[]realityInboundInput{
  {Remark:"",Port:443,Dest:"www.microsoft.com:443",ServerName:"www.microsoft.com"},
  {Remark:"x",Port:0,Dest:"www.microsoft.com:443",ServerName:"www.microsoft.com"},
  {Remark:"x",Port:443,Dest:"www.microsoft.com:8443",ServerName:"www.microsoft.com"},
  {Remark:"x",Port:443,Dest:"www.microsoft.com:443",ServerName:"example.org"},
  {Remark:"x",Port:443,Dest:"https://www.microsoft.com:443",ServerName:"www.microsoft.com"},
 }
 for i,q:=range cases{if _,err:=buildRealityInboundPayload(q,"private","0123456789abcdef");err==nil{t.Fatalf("case %d should be rejected",i)}}
}
