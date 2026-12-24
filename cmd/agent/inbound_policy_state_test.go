package main

import (
 "os"
 "testing"
)

func TestInboundPolicyLocalStateRoundTrip(t *testing.T) {
 t.Setenv("DARKOOB_AGENT_STATE_DIR",t.TempDir())
 item:=inboundPolicyLocalState{Mark:0xD001,Primary:inboundPolicyPath{TunnelID:"primary",Interface:"dkgre00000001",PeerIP:"10.0.0.1"},Backups:[]inboundPolicyPath{{TunnelID:"backup",Interface:"dkgre00000002",PeerIP:"10.0.0.2"}},ActiveTunnelID:"backup",PrimaryRecoveryCount:2}
 if err:=saveInboundPolicyLocalState(item);err!=nil{t.Fatal(err)}
 loaded,err:=loadInboundPolicyLocalStates();if err!=nil{t.Fatal(err)}
 if len(loaded.Policies)!=1||loaded.Policies[0].Mark!=item.Mark||loaded.Policies[0].ActiveTunnelID!="backup"||loaded.Policies[0].PrimaryRecoveryCount!=2{t.Fatalf("unexpected persisted state: %#v",loaded)}
 info,err:=os.Stat(inboundPolicyStatePath());if err!=nil{t.Fatal(err)}
 if info.Mode().Perm()!=0600{t.Fatalf("state file permissions = %o, want 600",info.Mode().Perm())}
 if err=removeInboundPolicyLocalState(item.Mark);err!=nil{t.Fatal(err)}
 loaded,err=loadInboundPolicyLocalStates();if err!=nil{t.Fatal(err)}
 if len(loaded.Policies)!=0{t.Fatalf("policy state was not removed: %#v",loaded)}
}
