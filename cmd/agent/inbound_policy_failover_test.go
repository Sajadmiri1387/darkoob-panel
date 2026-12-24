package main

import "testing"

func TestChooseInboundPolicyPathPriority(t *testing.T) {
 primary:=inboundPolicyPath{TunnelID:"primary",Interface:"dkgre00000001",PeerIP:"10.0.0.1"}
 backup1:=inboundPolicyPath{TunnelID:"backup-1",Interface:"dkgre00000002",PeerIP:"10.0.0.2"}
 backup2:=inboundPolicyPath{TunnelID:"backup-2",Interface:"dkgre00000003",PeerIP:"10.0.0.3"}
 tests:=[]struct{name string;healthy map[string]bool;wantID,wantState string;primaryOK,backupOK bool}{
  {"primary preferred",map[string]bool{"primary":true,"backup-1":true},"primary","primary",true,false},
  {"first healthy backup",map[string]bool{"backup-1":true,"backup-2":true},"backup-1","backup",false,true},
  {"ordered fallback",map[string]bool{"backup-2":true},"backup-2","backup",false,true},
 }
 for _,tt:=range tests{t.Run(tt.name,func(t *testing.T){
  got,state,pok,bok:=chooseInboundPolicyPath(primary,[]inboundPolicyPath{backup1,backup2},func(p inboundPolicyPath)bool{return tt.healthy[p.TunnelID]})
  if got.TunnelID!=tt.wantID||state!=tt.wantState||pok!=tt.primaryOK||bok!=tt.backupOK{t.Fatalf("got %#v %s %v %v",got,state,pok,bok)}
 })}
}

func TestChooseInboundPolicyPathAllDown(t *testing.T) {
 primary:=inboundPolicyPath{TunnelID:"primary",Interface:"dkgre00000001",PeerIP:"10.0.0.1"}
 got,state,pok,bok:=chooseInboundPolicyPath(primary,nil,func(inboundPolicyPath)bool{return false})
 if state!="all_down"||pok||bok||got.TunnelID!=""{t.Fatalf("unexpected all-down result: %#v %s %v %v",got,state,pok,bok)}
}
