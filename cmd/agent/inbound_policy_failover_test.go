package main

import "testing"

func TestInboundPolicyFailoverAndHysteresis(t *testing.T) {
 primary:=inboundPolicyPath{TunnelID:"primary",Interface:"dkgre00000001",PeerIP:"10.0.0.1"}
 backup1:=inboundPolicyPath{TunnelID:"backup-1",Interface:"dkgre00000002",PeerIP:"10.0.0.2"}
 backup2:=inboundPolicyPath{TunnelID:"backup-2",Interface:"dkgre00000003",PeerIP:"10.0.0.3"}
 probeFor:=func(healthy map[string]bool)func(inboundPolicyPath)bool{return func(p inboundPolicyPath)bool{return healthy[p.TunnelID]}}
 t.Run("primary preferred",func(t *testing.T){
  got,state,pok,bok,count:=chooseInboundPolicyPathWithHysteresis(primary,[]inboundPolicyPath{backup1,backup2},"primary",0,probeFor(map[string]bool{"primary":true,"backup-1":true}))
  if got.TunnelID!="primary"||state!="primary"||!pok||bok||count!=0{t.Fatalf("unexpected result: %#v %s %v %v %d",got,state,pok,bok,count)}
 })
 t.Run("fail over immediately",func(t *testing.T){
  got,state,pok,bok,count:=chooseInboundPolicyPathWithHysteresis(primary,[]inboundPolicyPath{backup1,backup2},"primary",0,probeFor(map[string]bool{"backup-1":true,"backup-2":true}))
  if got.TunnelID!="backup-1"||state!="backup"||pok||!bok||count!=0{t.Fatalf("unexpected result: %#v %s %v %v %d",got,state,pok,bok,count)}
 })
 t.Run("hold backup on first two primary successes",func(t *testing.T){
  for _,prior:=range []int{0,1}{
   got,state,pok,bok,count:=chooseInboundPolicyPathWithHysteresis(primary,[]inboundPolicyPath{backup1,backup2},"backup-1",prior,probeFor(map[string]bool{"primary":true,"backup-1":true}))
   if got.TunnelID!="backup-1"||state!="backup"||!pok||!bok||count!=prior+1{t.Fatalf("prior=%d got %#v %s %v %v %d",prior,got,state,pok,bok,count)}
  }
 })
 t.Run("return to primary after third success",func(t *testing.T){
  got,state,pok,bok,count:=chooseInboundPolicyPathWithHysteresis(primary,[]inboundPolicyPath{backup1,backup2},"backup-1",2,probeFor(map[string]bool{"primary":true,"backup-1":true}))
  if got.TunnelID!="primary"||state!="primary"||!pok||bok||count!=0{t.Fatalf("unexpected result: %#v %s %v %v %d",got,state,pok,bok,count)}
 })
 t.Run("switch immediately if active backup fails",func(t *testing.T){
  got,state,pok,bok,count:=chooseInboundPolicyPathWithHysteresis(primary,[]inboundPolicyPath{backup1,backup2},"backup-1",1,probeFor(map[string]bool{"primary":true,"backup-2":true}))
  if got.TunnelID!="primary"||state!="primary"||!pok||bok||count!=0{t.Fatalf("unexpected result: %#v %s %v %v %d",got,state,pok,bok,count)}
 })
 t.Run("all paths down",func(t *testing.T){
  got,state,pok,bok,count:=chooseInboundPolicyPathWithHysteresis(primary,[]inboundPolicyPath{backup1,backup2},"backup-1",1,probeFor(map[string]bool{}))
  if state!="all_down"||pok||bok||got.TunnelID!=""||count!=0{t.Fatalf("unexpected result: %#v %s %v %v %d",got,state,pok,bok,count)}
 })
}
