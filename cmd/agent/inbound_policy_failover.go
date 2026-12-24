package main

import (
 "fmt"
 "net"
 "strconv"
 "strings"
)

type inboundPolicyPath struct {
 TunnelID string `json:"tunnel_id"`
 Interface string `json:"interface"`
 PeerIP string `json:"peer_ip"`
}

func validateInboundPolicyPath(path inboundPolicyPath) error {
 if path.TunnelID=="" { return fmt.Errorf("tunnel ID is required") }
 if !greIfName.MatchString(path.Interface) { return fmt.Errorf("invalid GRE interface name") }
 ip:=net.ParseIP(path.PeerIP)
 if ip==nil||ip.To4()==nil { return fmt.Errorf("GRE peer must be an IPv4 address") }
 return nil
}

func inboundPolicyPathReachable(path inboundPolicyPath) bool {
 return probeGREPeer(path.Interface,path.PeerIP)
}

const inboundPolicyPrimaryRecoveryChecks = 3

func chooseInboundPolicyPathWithHysteresis(primary inboundPolicyPath,backups []inboundPolicyPath,activeID string,recoveryCount int,probe func(inboundPolicyPath)bool)(inboundPolicyPath,string,bool,bool,int) {
 primaryOK:=probe(primary)
 findBackup:=func(id string)(inboundPolicyPath,bool) {
  for _,path:=range backups { if path.TunnelID==id { return path,true } }
  return inboundPolicyPath{},false
 }
 if activeID!=""&&activeID!=primary.TunnelID {
  if current,exists:=findBackup(activeID);exists {
   currentOK:=probe(current)
   if currentOK {
    if !primaryOK { return current,"backup",false,true,0 }
    recoveryCount++
    if recoveryCount<inboundPolicyPrimaryRecoveryChecks { return current,"backup",true,true,recoveryCount }
    return primary,"primary",true,false,0
   }
  }
 }
 if primaryOK { return primary,"primary",true,false,0 }
 for _,backup:=range backups {
  if backup.TunnelID==activeID { continue }
  if probe(backup) { return backup,"backup",false,true,0 }
 }
 return inboundPolicyPath{},"all_down",false,false,0
}

func checkInboundPolicyRouteFailover(payload map[string]any)(map[string]any,error) {
 primary:=inboundPolicyPath{TunnelID:stringField(payload,"primary_tunnel_id"),Interface:stringField(payload,"primary_interface"),PeerIP:stringField(payload,"primary_peer_ip")}
 if err:=validateInboundPolicyPath(primary);err!=nil{return nil,err}
 backups:=make([]inboundPolicyPath,0,3)
 if raw,ok:=payload["backup_paths"].([]any);ok {
  if len(raw)>3{return nil,fmt.Errorf("too many backup paths")}
  seen:=map[string]bool{primary.TunnelID:true}
  for _,item:=range raw {
   obj,ok:=item.(map[string]any);if !ok{return nil,fmt.Errorf("invalid backup path payload")}
   path:=inboundPolicyPath{TunnelID:stringField(obj,"tunnel_id"),Interface:stringField(obj,"interface"),PeerIP:stringField(obj,"peer_ip")}
   if err:=validateInboundPolicyPath(path);err!=nil{return nil,err}
   if seen[path.TunnelID]{return nil,fmt.Errorf("duplicate GRE failover tunnel")};seen[path.TunnelID]=true
   backups=append(backups,path)
  }
 }
 routePayload:=map[string]any{"interface":primary.Interface,"peer_ip":primary.PeerIP,"fwmark":payload["fwmark"]}
 _,_,mark,table,priority,err:=validateInboundPolicyRoute(routePayload);if err!=nil{return nil,err}
 markText:=strconv.FormatUint(uint64(mark),10)
 ruleExists,err:=inspectInboundPolicyRule(priority,markText,table);if err!=nil{return nil,err}
 routes,err:=inspectInboundPolicyTable(table);if err!=nil{return nil,err}
 hasDefault:=false
 for _,line:=range strings.Split(routes,"\n"){fields:=strings.Fields(line);if len(fields)>0&&(fields[0]=="default"||fields[0]=="unreachable"){hasDefault=true;break}}
 // If a rule survived while its table route did not, install an unreachable
 // guard immediately so marked traffic cannot fall through to the main table.
 if ruleExists&&!hasDefault {
  if err=runIP("-4","route","replace","unreachable","default","table",table,"proto","186");err!=nil{return nil,fmt.Errorf("could not restore fail-closed route guard: %w",err)}
  hasDefault=true
 }
 activeID:=stringField(payload,"last_active_tunnel_id")
 recoveryCount:=0
 switch v:=payload["primary_recovery_count"].(type) {
 case float64: recoveryCount=int(v)
 case int: recoveryCount=v
 }
 if recoveryCount<0||recoveryCount>=inboundPolicyPrimaryRecoveryChecks { recoveryCount=0 }
 selected,state,primaryOK,backupOK,nextRecoveryCount:=chooseInboundPolicyPathWithHysteresis(primary,backups,activeID,recoveryCount,inboundPolicyPathReachable)
 localActiveID:=activeID;if state!="all_down"{localActiveID=selected.TunnelID}
 localState:=inboundPolicyLocalState{Mark:mark,Primary:primary,Backups:backups,ActiveTunnelID:localActiveID,PrimaryRecoveryCount:nextRecoveryCount}
 if err=saveInboundPolicyLocalState(localState);err!=nil{return nil,fmt.Errorf("persist fail-closed route state before path change: %w",err)}
 if state=="all_down" {
  if err=runIP("-4","route","replace","unreachable","default","table",table,"proto","186");err!=nil{return nil,fmt.Errorf("all GRE paths are unreachable and fail-closed route could not be installed: %w",err)}
  if !ruleExists { if err=runIP("-4","rule","add","priority",priority,"fwmark",markText+"/0xffffffff","lookup",table);err!=nil{return nil,err} }
  return map[string]any{"health_state":"all_down","active_tunnel_id":activeID,"primary_reachable":false,"backup_reachable":false,"route_action":"fail_closed","primary_recovery_count":0},nil
 }
 if !ruleExists {
  if err=runIP("-4","route","flush","table",table,"proto","186");err!=nil{return nil,err}
  if err=runIP("-4","route","replace","unreachable","default","table",table,"proto","186");err!=nil{return nil,fmt.Errorf("could not install fail-closed route before restoring fwmark rule: %w",err)}
  if err=runIP("-4","rule","add","priority",priority,"fwmark",markText+"/0xffffffff","lookup",table);err!=nil{return nil,err}
 }
 if err=runIP("-4","route","replace","default","via",selected.PeerIP,"dev",selected.Interface,"table",table,"proto","186");err!=nil {
  if guardErr:=runIP("-4","route","replace","unreachable","default","table",table,"proto","186");guardErr!=nil{return nil,fmt.Errorf("GRE route switch failed: %v; fail-closed guard also failed: %w",err,guardErr)}
  return nil,fmt.Errorf("GRE route switch failed; unreachable guard installed: %w",err)
 }
 state="primary";if selected.TunnelID!=primary.TunnelID{state="backup"}
 return map[string]any{"health_state":state,"active_tunnel_id":selected.TunnelID,"primary_reachable":primaryOK,"backup_reachable":backupOK,"route_action":"switched","primary_recovery_count":nextRecoveryCount},nil
}
