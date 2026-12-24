package main

import (
 "bytes"
 "context"
 "encoding/json"
 "fmt"
 "io"
 "log"
 "net/http"
 "net/url"
 "net"
 "os/exec"
 "regexp"
 "os"
 "path/filepath"
 "runtime"
 "strings"
 "time"
)

const agentVersion = "0.14.0"

type nodeInfo struct { ID string `json:"id"`; Name string `json:"name"`; OS string `json:"os"`; Arch string `json:"arch"`; CPUPercent float64 `json:"cpu_percent"`; MemoryTotal uint64 `json:"memory_total_bytes"`; MemoryUsed uint64 `json:"memory_used_bytes"`; NetworkRX uint64 `json:"network_rx_bytes"`; NetworkTX uint64 `json:"network_tx_bytes"`; AgentVersion string `json:"agent_version"`; PublicAddress string `json:"public_address"` }
type enrollRequest struct { Token string `json:"token"`; ID string `json:"id"`; Name string `json:"name"`; OS string `json:"os"`; Arch string `json:"arch"` }
type enrollResponse struct { NodeToken string `json:"node_token"`; Error string `json:"error"` }
type agentCommand struct { ID int64 `json:"id"`; Type string `json:"type"`; Payload map[string]any `json:"payload"`; LeaseToken string `json:"lease_token"`; ExpiresAt time.Time `json:"expires_at"` }

func main() {
 if len(os.Args)>1&&os.Args[1]=="--restore-inbound-policy-guards" {
  if err:=restoreInboundPolicyRouteGuards();err!=nil{log.Fatalf("restore inbound policy guards: %v",err)}
  log.Print("Inbound policy fail-closed boot guards restored.")
  return
 }
 apiURL:=strings.TrimRight(os.Getenv("CONTROL_PLANE_URL"),"/")
 token,id,name:=os.Getenv("NODE_TOKEN"),os.Getenv("NODE_ID"),os.Getenv("NODE_NAME")
 enrollment:=os.Getenv("ENROLLMENT_TOKEN")
 tokenFile:=strings.TrimSpace(os.Getenv("DARKOOB_TOKEN_FILE"));if tokenFile==""{home,_:=os.UserHomeDir();tokenFile=filepath.Join(home,".config","darkoob-agent","node-token")}
 if token==""{if saved,err:=os.ReadFile(tokenFile);err==nil{token=strings.TrimSpace(string(saved))}}
 if apiURL==""||id==""||name=="" {log.Fatal("CONTROL_PLANE_URL, NODE_ID and NODE_NAME are required")}
 client:=&http.Client{Timeout:10*time.Second}
 info:=nodeInfo{ID:id,Name:name,OS:runtime.GOOS,Arch:runtime.GOARCH,AgentVersion:agentVersion}
 if err:=restoreInboundPolicyRouteGuards();err!=nil{log.Printf("inbound policy startup guard warning: %v",err)}
 if err:=restoreWireGuardState();err!=nil{log.Printf("WireGuard startup recovery warning: %v",err)}
 if err:=restoreTCPForwardState();err!=nil{log.Printf("TCP forward startup recovery warning: %v",err)}
 if token=="" {
  if enrollment=="" {log.Fatal("set NODE_TOKEN or a one-time ENROLLMENT_TOKEN")}
  issued,err:=enroll(client,apiURL,enrollment,info);if err!=nil{log.Fatalf("enrollment failed: %v",err)}
  token=issued
  if err:=os.MkdirAll(filepath.Dir(tokenFile),0700);err!=nil{log.Fatalf("create token directory: %v",err)}
  if err:=os.WriteFile(tokenFile,[]byte(token+"\n"),0600);err!=nil{log.Fatalf("persist Agent credential: %v",err)}
  log.Print("Agent enrolled and credential stored securely for future restarts.")
 }
 ticker:=time.NewTicker(20*time.Second);defer ticker.Stop()
 lastIPCheck:=time.Time{}
 cycle:=func() {
  cpu,memTotal,memUsed,rx,tx:=collectMetrics()
  info.CPUPercent=cpu;info.MemoryTotal=memTotal;info.MemoryUsed=memUsed;info.NetworkRX=rx;info.NetworkTX=tx
  if time.Since(lastIPCheck)>=5*time.Minute||info.PublicAddress==""{if publicIP,err:=discoverPublicIP(client);err==nil{if publicIP!=info.PublicAddress{log.Printf("public IP changed: %s",publicIP)};info.PublicAddress=publicIP};lastIPCheck=time.Now()}
  if err:=sendHeartbeat(client,apiURL,token,info);err!=nil{log.Printf("heartbeat failed: %v",err);return}
  if err:=pollAndRunOneCommand(client,apiURL,token,info);err!=nil{log.Printf("command poll failed: %v",err)}
 }
 cycle()
 for range ticker.C {cycle()}
}


func normalizePublicIP(raw string)string{
 ip:=net.ParseIP(strings.TrimSpace(raw))
 if ip==nil||!ip.IsGlobalUnicast()||ip.IsPrivate()||ip.IsLoopback()||ip.IsLinkLocalUnicast()||ip.IsUnspecified(){return ""}
 return ip.String()
}

func discoverPublicIP(client *http.Client)(string,error){
 endpoints:=[]string{"https://api.ipify.org","https://checkip.amazonaws.com"}
 var lastErr error
 for _,endpoint:=range endpoints{
  ctx,cancel:=context.WithTimeout(context.Background(),4*time.Second)
  req,err:=http.NewRequestWithContext(ctx,http.MethodGet,endpoint,nil)
  if err!=nil{cancel();lastErr=err;continue}
  resp,err:=client.Do(req)
  if err!=nil{cancel();lastErr=err;continue}
  body,readErr:=io.ReadAll(io.LimitReader(resp.Body,128));resp.Body.Close();cancel()
  if readErr!=nil{lastErr=readErr;continue}
  if resp.StatusCode<200||resp.StatusCode>=300{lastErr=fmt.Errorf("public IP service returned HTTP %d",resp.StatusCode);continue}
  ip:=normalizePublicIP(string(body))
  if ip==""{lastErr=fmt.Errorf("public IP service returned a non-public address");continue}
  return ip,nil
 }
 if lastErr==nil{lastErr=fmt.Errorf("public IP discovery failed")}
 return "",lastErr
}

func sendHeartbeat(client *http.Client,apiURL,token string,info nodeInfo)error{
 body,err:=json.Marshal(info);if err!=nil{return err}
 req,err:=http.NewRequest(http.MethodPost,apiURL+"/api/v1/agent/heartbeat",bytes.NewReader(body));if err!=nil{return err}
 req.Header.Set("Authorization","Bearer "+token);req.Header.Set("Content-Type","application/json")
 resp,err:=client.Do(req);if err!=nil{return err};defer resp.Body.Close()
 if resp.StatusCode>=300 {data,_:=io.ReadAll(io.LimitReader(resp.Body,2048));return fmt.Errorf("heartbeat rejected: %s: %s",resp.Status,strings.TrimSpace(string(data)))}
 return nil
}

func pollAndRunOneCommand(client *http.Client,apiURL,token string,info nodeInfo)error{
 endpoint:=apiURL+"/api/v1/agent/commands?node_id="+url.QueryEscape(info.ID)
 req,err:=http.NewRequest(http.MethodGet,endpoint,nil);if err!=nil{return err}
 req.Header.Set("Authorization","Bearer "+token)
 resp,err:=client.Do(req);if err!=nil{return err};defer resp.Body.Close()
 if resp.StatusCode==http.StatusNoContent{return nil}
 if resp.StatusCode!=http.StatusOK {data,_:=io.ReadAll(io.LimitReader(resp.Body,2048));return fmt.Errorf("command poll rejected: %s: %s",resp.Status,strings.TrimSpace(string(data)))}
 var cmd agentCommand
 if err=json.NewDecoder(io.LimitReader(resp.Body,1<<20)).Decode(&cmd);err!=nil{return err}
 status:="succeeded"
 result:=map[string]any{"agent_version":agentVersion,"node_id":info.ID,"checked_at":time.Now().UTC()}
 // Closed allow-list. The Agent deliberately does not execute shell commands or arbitrary scripts.
 switch cmd.Type {
 case "health_probe":
  result["health"]="ok";result["os"]=runtime.GOOS;result["architecture"]=runtime.GOARCH
 case "gre_apply":
  if err:=applyGRE(cmd.Payload);err!=nil {status="failed";result["error"]=err.Error()} else {result["health"]="gre_interface_up"}
 case "gre_verify":
  if err:=verifyGRE(cmd.Payload);err!=nil {status="failed";result["error"]=err.Error()} else {result["health"]="peer_reachable"}
 case "gre_rollback":
  if err:=rollbackGRE(cmd.Payload);err!=nil {status="failed";result["error"]=err.Error()} else {result["health"]="gre_interface_removed"}
 case "gre_route_apply":
  if err:=applyGRERoute(cmd.Payload);err!=nil {status="failed";result["error"]=err.Error()} else {result["health"]="gre_route_installed"}
 case "gre_route_remove":
  if err:=removeGRERoute(cmd.Payload);err!=nil {status="failed";result["error"]=err.Error()} else {result["health"]="gre_route_removed"}
 case "inbound_policy_route_apply":
  if err:=applyInboundPolicyRoute(cmd.Payload);err!=nil {status="failed";result["error"]=err.Error()} else {result["health"]="inbound_policy_route_installed"}
 case "inbound_policy_route_remove":
  if err:=removeInboundPolicyRoute(cmd.Payload);err!=nil {status="failed";result["error"]=err.Error()} else {result["health"]="inbound_policy_route_removed"}
 case "inbound_policy_route_failover_check":
  failoverResult,err:=checkInboundPolicyRouteFailover(cmd.Payload);if err!=nil{status="failed";result["error"]=err.Error()}else{for k,v:=range failoverResult{result[k]=v}}
 case "gre_route_failover_check":
  failoverResult,err:=checkGRERouteFailover(cmd.Payload);if err!=nil{status="failed";result["error"]=err.Error()}else{for k,v:=range failoverResult{result[k]=v}}
 case "wireguard_prepare":
  publicKey,err:=prepareWireGuard(cmd.Payload);if err!=nil{status="failed";result["error"]=err.Error()}else{result["public_key"]=publicKey;result["health"]="wireguard_key_prepared"}
 case "wireguard_apply":
  if err:=applyWireGuard(cmd.Payload);err!=nil{status="failed";result["error"]=err.Error()}else{result["health"]="wireguard_interface_up"}
 case "wireguard_verify":
  if err:=verifyWireGuard(cmd.Payload);err!=nil{status="failed";result["error"]=err.Error()}else{result["health"]="wireguard_peer_handshake_verified"}
 case "wireguard_rollback":
  if err:=rollbackWireGuard(cmd.Payload);err!=nil{status="failed";result["error"]=err.Error()}else{result["health"]="wireguard_interface_and_key_removed"}
 case "tcp_forward_apply":
  if err:=applyTCPForward(cmd.Payload);err!=nil{status="failed";result["error"]=err.Error()}else{result["health"]="tcp_forward_listener_active"}
 case "tcp_forward_rollback":
  if err:=rollbackTCPForward(cmd.Payload);err!=nil{status="failed";result["error"]=err.Error()}else{result["health"]="tcp_forward_listener_removed"}
 default:
  status="failed";result["error"]="unsupported command type"
 }
 ackBody,err:=json.Marshal(map[string]any{"lease_token":cmd.LeaseToken,"status":status,"result":result});if err!=nil{return err}
 ackURL:=apiURL+"/api/v1/agent/commands/"+fmt.Sprint(cmd.ID)+"/ack?node_id="+url.QueryEscape(info.ID)
 ack,err:=http.NewRequest(http.MethodPost,ackURL,bytes.NewReader(ackBody));if err!=nil{return err}
 ack.Header.Set("Authorization","Bearer "+token);ack.Header.Set("Content-Type","application/json")
 ackResp,err:=client.Do(ack);if err!=nil{return err};defer ackResp.Body.Close()
 if ackResp.StatusCode>=300 {data,_:=io.ReadAll(io.LimitReader(ackResp.Body,2048));return fmt.Errorf("command acknowledgement rejected: %s: %s",ackResp.Status,strings.TrimSpace(string(data)))}
 log.Printf("command %d (%s): %s",cmd.ID,cmd.Type,status)
 return nil
}

func enroll(client *http.Client,apiURL,token string,info nodeInfo)(string,error){
 body,err:=json.Marshal(enrollRequest{Token:token,ID:info.ID,Name:info.Name,OS:info.OS,Arch:info.Arch});if err!=nil{return "",err}
 req,err:=http.NewRequest(http.MethodPost,apiURL+"/api/v1/agent/enroll",bytes.NewReader(body));if err!=nil{return "",err}
 req.Header.Set("Content-Type","application/json")
 resp,err:=client.Do(req);if err!=nil{return "",err};defer resp.Body.Close()
 var result enrollResponse
 if err:=json.NewDecoder(io.LimitReader(resp.Body,1<<20)).Decode(&result);err!=nil{return "",err}
 if resp.StatusCode>=300{return "",fmt.Errorf("server returned %s: %s",resp.Status,result.Error)}
 if result.NodeToken==""{return "",fmt.Errorf("server did not return a node credential")}
 return result.NodeToken,nil
}

var greIfName = regexp.MustCompile(`^dkgre[0-9a-f]{8}$`)

func runIP(args ...string) error {
 ip,err:=exec.LookPath("ip");if err!=nil{return fmt.Errorf("iproute2 is not installed")}
 out,err:=exec.Command(ip,args...).CombinedOutput()
 if err!=nil{return fmt.Errorf("ip %s failed: %s",strings.Join(args," "),strings.TrimSpace(string(out)))}
 return nil
}
func stringField(p map[string]any,k string) string {v,_:=p[k].(string);return strings.TrimSpace(v)}
func validateGRE(p map[string]any)(iface,localPublic,remotePublic,localTunnel,remoteTunnel string,err error){
 iface=stringField(p,"interface");localPublic=stringField(p,"local_public_ip");remotePublic=stringField(p,"remote_public_ip");localTunnel=stringField(p,"local_tunnel_ip");remoteTunnel=stringField(p,"remote_tunnel_ip")
 if !greIfName.MatchString(iface){err=fmt.Errorf("invalid GRE interface name");return}
 for name,value:=range map[string]string{"local public IP":localPublic,"remote public IP":remotePublic,"local tunnel IP":localTunnel,"remote tunnel IP":remoteTunnel}{
  ip:=net.ParseIP(value);if ip==nil||ip.To4()==nil{err=fmt.Errorf("%s must be an IPv4 address",name);return}
 }
 if localPublic==remotePublic||localTunnel==remoteTunnel{err=fmt.Errorf("GRE endpoints must use different addresses");return}
 return
}
func applyGRE(p map[string]any)error{
 iface,localPub,remotePub,localTun,remoteTun,err:=validateGRE(p);if err!=nil{return err}
 // Require CAP_NET_ADMIN before changing network state.
 data,err:=os.ReadFile("/proc/self/status");if err!=nil{return fmt.Errorf("cannot verify network capabilities: %w",err)}
 capable:=false
 for _,line:=range strings.Split(string(data),"\n"){if strings.HasPrefix(line,"CapEff:"){var value uint64;_,scanErr:=fmt.Sscanf(strings.TrimSpace(strings.TrimPrefix(line,"CapEff:")),"%x",&value);if scanErr==nil{capable=value&(1<<12)!=0};break}}
 if !capable{return fmt.Errorf("Agent lacks CAP_NET_ADMIN; reinstall/update Agent service with network capability enabled")}
 created:=false
 showErr:=runIP("tunnel","show","dev",iface)
 if showErr!=nil{
  if err=runIP("tunnel","add","dev",iface,"mode","gre","local",localPub,"remote",remotePub,"ttl","255");err!=nil{return err}
  created=true
 }else{
  out,e:=exec.Command("ip","tunnel","show","dev",iface).CombinedOutput();if e!=nil{return e}
  text:=string(out);if !strings.Contains(text,"local "+localPub)||!strings.Contains(text,"remote "+remotePub){return fmt.Errorf("GRE interface exists with different endpoints; refusing to overwrite it")}
 }
 if err=runIP("-4","addr","replace",localTun+"/31","peer",remoteTun+"/32","dev",iface);err!=nil{if created{_=runIP("link","delete",iface)};return err}
 if err=runIP("link","set","dev",iface,"up");err!=nil{if created{_=runIP("link","delete",iface)};return err}
 return nil
}
func verifyGRE(p map[string]any)error{
 iface,_,_,_,remoteTun,err:=validateGRE(p);if err!=nil{return err}
 ping,err:=exec.LookPath("ping");if err!=nil{return fmt.Errorf("iputils-ping is not installed")}
 out,err:=exec.Command(ping,"-4","-c","3","-W","2","-I",iface,remoteTun).CombinedOutput()
 if err!=nil{return fmt.Errorf("GRE peer health check failed: %s",strings.TrimSpace(string(out)))}
 return nil
}
func rollbackGRE(p map[string]any)error{
 iface:=stringField(p,"interface");if !greIfName.MatchString(iface){return fmt.Errorf("invalid GRE interface name")}
 ip,err:=exec.LookPath("ip");if err!=nil{return fmt.Errorf("iproute2 is not installed")}
 out,showErr:=exec.Command(ip,"link","show","dev",iface).CombinedOutput()
 if showErr!=nil{
  msg:=strings.ToLower(string(out))
  if strings.Contains(msg,"does not exist")||strings.Contains(msg,"cannot find device"){return nil}
  return fmt.Errorf("could not inspect GRE interface: %s",strings.TrimSpace(string(out)))
 }
 return runIP("link","delete",iface)
}

const greRouteTable = "42000"
const greRoutePriority = "42000"

func validateGRERoute(p map[string]any)(iface,cidr,peer string,err error){
 iface=stringField(p,"interface");cidr=stringField(p,"destination_cidr");peer=stringField(p,"peer_ip")
 if !greIfName.MatchString(iface){err=fmt.Errorf("invalid GRE interface name");return}
 ip,network,e:=net.ParseCIDR(cidr);if e!=nil||ip.To4()==nil||network==nil{err=fmt.Errorf("destination must be a valid IPv4 CIDR");return}
 ones,_:=network.Mask.Size();if ones==0{err=fmt.Errorf("default route is deliberately blocked; add a specific destination network");return}
 cidr=network.String()
 gateway:=net.ParseIP(peer);if gateway==nil||gateway.To4()==nil{err=fmt.Errorf("GRE peer gateway must be an IPv4 address");return}
 return
}
func applyGRERoute(p map[string]any)error{
 iface,cidr,peer,err:=validateGRERoute(p);if err!=nil{return err}
 if err=runIP("link","show","dev",iface);err!=nil{return fmt.Errorf("GRE interface is not available: %w",err)}
 // Refuse to take over a rule priority already used by another service.
 out,err:=exec.Command("ip","-4","rule","show").CombinedOutput();if err!=nil{return fmt.Errorf("could not inspect policy rules: %s",strings.TrimSpace(string(out)))}
 exact:=false
 for _,line:=range strings.Split(string(out),"\n"){
  line=strings.TrimSpace(line);if !strings.HasPrefix(line,greRoutePriority+":"){continue}
  normalized:=strings.Join(strings.Fields(line)," ")
  if strings.Contains(normalized,"to "+cidr)&&strings.Contains(normalized,"lookup "+greRouteTable){exact=true;continue}
  return fmt.Errorf("policy rule priority %s is already occupied; refusing to overwrite it",greRoutePriority)
 }
 routeOut,routeErr:=exec.Command("ip","-4","route","show","table",greRouteTable,"exact",cidr).CombinedOutput()
 if routeErr!=nil{return fmt.Errorf("could not inspect Darkoob route table: %s",strings.TrimSpace(string(routeOut)))}
 if strings.TrimSpace(string(routeOut))!=""&&!strings.Contains(string(routeOut),"proto 186"){return fmt.Errorf("destination already has a route not owned by Darkoob in table %s; refusing to overwrite it",greRouteTable)}
 if !exact{
  if err=runIP("-4","rule","add","priority",greRoutePriority,"to",cidr,"lookup",greRouteTable);err!=nil{return err}
 }
 if err=runIP("-4","route","replace",cidr,"via",peer,"dev",iface,"table",greRouteTable,"proto","186");err!=nil{
  if !exact{_=runIP("-4","rule","del","priority",greRoutePriority,"to",cidr,"lookup",greRouteTable)}
  return err
 }
 return nil
}
func removeGRERoute(p map[string]any)error{
 _,cidr,_,err:=validateGRERoute(p);if err!=nil{return err}
 out,e:=exec.Command("ip","-4","route","show","table",greRouteTable,"exact",cidr).CombinedOutput()
 if e!=nil{return fmt.Errorf("could not inspect route table during removal: %s",strings.TrimSpace(string(out)))}
 existing:=strings.TrimSpace(string(out))
 if existing!=""&&!strings.Contains(existing,"proto 186"){return fmt.Errorf("route in table %s is not owned by Darkoob; refusing to alter it",greRouteTable)}
 // Remove the policy rule only after ownership of the route has been established.
 ruleErr:=runIP("-4","rule","del","priority",greRoutePriority,"to",cidr,"lookup",greRouteTable)
 if ruleErr!=nil{
  rules,showErr:=exec.Command("ip","-4","rule","show").CombinedOutput()
  if showErr!=nil{return fmt.Errorf("could not inspect policy rules during removal: %s",strings.TrimSpace(string(rules)))}
  if strings.Contains(string(rules),greRoutePriority+":")&&strings.Contains(string(rules),"to "+cidr){return ruleErr}
 }
 if existing!=""{if err=runIP("-4","route","del",cidr,"table",greRouteTable,"proto","186");err!=nil{return err}}
 return nil
}

func probeGREPeer(iface,peer string)bool{
 if !greIfName.MatchString(iface)||net.ParseIP(peer)==nil||net.ParseIP(peer).To4()==nil{return false}
 ping,err:=exec.LookPath("ping");if err!=nil{return false}
 ctx,cancel:=context.WithTimeout(context.Background(),4*time.Second);defer cancel()
 out,err:=exec.CommandContext(ctx,ping,"-4","-c","2","-W","1","-I",iface,peer).CombinedOutput()
 return err==nil&&len(out)>0
}
func checkGRERouteFailover(p map[string]any)(map[string]any,error){
 iface,cidr,peer,err:=validateGRERoute(p);if err!=nil{return nil,err}
 primaryTunnel:=stringField(p,"tunnel_id");activeTunnel:=stringField(p,"active_tunnel_id")
 if primaryTunnel==""||activeTunnel==""{return nil,fmt.Errorf("primary or active tunnel identity is missing")}

 backups:=make([]greBackupPath,0,5)
 if raw,ok:=p["backup_paths"].([]any);ok {
  if len(raw)>5{return nil,fmt.Errorf("at most five backup paths are supported")}
  for _,item:=range raw {m,ok:=item.(map[string]any);if !ok{return nil,fmt.Errorf("invalid backup path payload")};b:=greBackupPath{TunnelID:stringField(m,"tunnel_id"),Interface:stringField(m,"interface"),PeerIP:stringField(m,"peer_ip")};if b.TunnelID==""||!greIfName.MatchString(b.Interface)||net.ParseIP(b.PeerIP)==nil||net.ParseIP(b.PeerIP).To4()==nil{return nil,fmt.Errorf("backup GRE path is incomplete or invalid")};if b.TunnelID==primaryTunnel{return nil,fmt.Errorf("primary tunnel cannot be its own backup")};for _,old:=range backups{if old.TunnelID==b.TunnelID{return nil,fmt.Errorf("duplicate backup tunnel")}};backups=append(backups,b)}
 } else {
  // Backward compatibility with Agent 0.7.x payloads.
  id,iface,ip:=stringField(p,"backup_tunnel_id"),stringField(p,"backup_interface"),stringField(p,"backup_peer_ip")
  if id!=""||iface!=""||ip!="" {if id==""||!greIfName.MatchString(iface)||net.ParseIP(ip)==nil||net.ParseIP(ip).To4()==nil{return nil,fmt.Errorf("legacy backup GRE path is incomplete")};backups=append(backups,greBackupPath{TunnelID:id,Interface:iface,PeerIP:ip})}
 }
 if len(backups)==0{return nil,fmt.Errorf("at least one backup GRE path is required")}
 primaryOK:=probeGREPeer(iface,peer);selected,found,backupOK:=selectFirstReachableBackup(backups,probeGREPeer)
 targetTunnel,targetIface,targetPeer,state:=activeTunnel,iface,peer,"primary"
 if primaryOK { targetTunnel=primaryTunnel } else { state="both_down";if found{targetTunnel=selected.TunnelID;targetIface=selected.Interface;targetPeer=selected.PeerIP;state="backup"} }
 if state!="both_down"&&targetTunnel!=activeTunnel {
  routeOut,inspectErr:=exec.Command("ip","-4","route","show","table",greRouteTable,"exact",cidr).CombinedOutput()
  if inspectErr!=nil{return nil,fmt.Errorf("could not inspect Darkoob route before failover: %s",strings.TrimSpace(string(routeOut)))}
  if !strings.Contains(string(routeOut),"proto 186"){return nil,fmt.Errorf("refusing to switch a route not marked as Darkoob-owned")}
  if err=runIP("-4","route","replace",cidr,"via",targetPeer,"dev",targetIface,"table",greRouteTable,"proto","186");err!=nil{return nil,fmt.Errorf("could not switch GRE route to %s path: %w",state,err)}
 }
 return map[string]any{"active_tunnel_id":targetTunnel,"failover_state":state,"primary_reachable":primaryOK,"backup_reachable":backupOK},nil
}
