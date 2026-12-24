package main

import (
 "fmt"
 "net"
 "os/exec"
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
 if runIP("link","show","dev",path.Interface)!=nil { return false }
 return exec.Command("ping","-c","1","-W","2","-I",path.Interface,path.PeerIP).Run()==nil
}

func chooseInboundPolicyPath(primary inboundPolicyPath,backups []inboundPolicyPath,probe func(inboundPolicyPath)bool)(inboundPolicyPath,string,bool,bool) {
 if probe(primary) { return primary,"primary",true,false }
 for _,backup:=range backups {
  if probe(backup) { return backup,"backup",false,true }
 }
 return inboundPolicyPath{},"all_down",false,false
}

func checkInboundPolicyRouteFailover(payload map[string]any)(map[string]any,error) {
 primary:=inboundPolicyPath{TunnelID:stringField(payload,"primary_tunnel_id"),Interface:stringField(payload,"primary_interface"),PeerIP:stringField(payload,"primary_peer_ip")}
 if err:=validateInboundPolicyPath(primary);err!=nil{return nil,err}
 backups:=make([]inboundPolicyPath,0,3)
 if raw,ok:=payload["backup_paths"].([]any);ok {
  if len(raw)>3{return nil,fmt.Errorf("too many backup paths")}
  for _,item:=range raw {
   obj,ok:=item.(map[string]any);if !ok{return nil,fmt.Errorf("invalid backup path payload")}
   path:=inboundPolicyPath{TunnelID:stringField(obj,"tunnel_id"),Interface:stringField(obj,"interface"),PeerIP:stringField(obj,"peer_ip")}
   if err:=validateInboundPolicyPath(path);err!=nil{return nil,err}
   backups=append(backups,path)
  }
 }
 routePayload:=map[string]any{"interface":primary.Interface,"peer_ip":primary.PeerIP,"fwmark":payload["fwmark"]}
 _,_,mark,table,priority,err:=validateInboundPolicyRoute(routePayload);if err!=nil{return nil,err}
 markText:=strconv.FormatUint(uint64(mark),10)
 exists,err:=inspectInboundPolicyRule(priority,markText,table);if err!=nil{return nil,err};if !exists{return nil,fmt.Errorf("inbound policy fwmark rule is missing")}
 routes,err:=inspectInboundPolicyTable(table);if err!=nil{return nil,err}
 if !strings.Contains(routes,"default"){return nil,fmt.Errorf("inbound policy route table has no default route to fail over")}
 selected,state,primaryOK,backupOK:=chooseInboundPolicyPath(primary,backups,inboundPolicyPathReachable)
 activeID:=stringField(payload,"last_active_tunnel_id")
 if state=="all_down" {
  if err=runIP("-4","route","replace","unreachable","default","table",table,"proto","186");err!=nil{return nil,fmt.Errorf("all GRE paths are unreachable and fail-closed route could not be installed: %w",err)}
  return map[string]any{"health_state":"all_down","active_tunnel_id":activeID,"primary_reachable":false,"backup_reachable":false,"route_action":"fail_closed"},nil
 }
 if err=runIP("-4","route","replace","default","via",selected.PeerIP,"dev",selected.Interface,"table",table,"proto","186");err!=nil{return nil,err}
 return map[string]any{"health_state":state,"active_tunnel_id":selected.TunnelID,"primary_reachable":primaryOK,"backup_reachable":backupOK,"route_action":"switched"},nil
}
