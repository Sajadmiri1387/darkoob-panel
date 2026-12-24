//go:build linux

package main

import (
 "fmt"
 "os"
 "os/exec"
 "runtime"
 "strings"
 "testing"
)

const inboundPolicyNetNSHelperEnv = "DARKOOB_RUN_INBOUND_POLICY_NETNS_HELPER"

func runNetNSTestIP(args ...string) error {
 ip,err:=exec.LookPath("ip");if err!=nil{return err}
 out,err:=exec.Command(ip,args...).CombinedOutput()
 if err!=nil{return fmt.Errorf("ip %s: %s: %w",strings.Join(args," "),strings.TrimSpace(string(out)),err)}
 return nil
}

func TestInboundPolicyNetworkNamespace(t *testing.T) {
 if runtime.GOOS!="linux"||os.Geteuid()!=0 { t.Skip("requires Linux root with CAP_NET_ADMIN") }
 if _,err:=exec.LookPath("ip");err!=nil { t.Skip("iproute2 is unavailable") }
 if _,err:=exec.LookPath("ping");err!=nil { t.Skip("iputils-ping is unavailable") }
 suffix:=fmt.Sprint(os.Getpid())
 agentNS,peer1NS,peer2NS:="dk-agent-"+suffix,"dk-peer1-"+suffix,"dk-peer2-"+suffix
 for _,ns:=range []string{agentNS,peer1NS,peer2NS} {
  if err:=runNetNSTestIP("netns","add",ns);err!=nil {
   for _,cleanup:=range []string{agentNS,peer1NS,peer2NS}{_ = runNetNSTestIP("netns","del",cleanup)}
   t.Skipf("network namespaces are not permitted in this runner: %v",err)
  }
 }
 t.Cleanup(func(){for _,ns:=range []string{agentNS,peer1NS,peer2NS}{_ = runNetNSTestIP("netns","del",ns)}})
 setup:=[]string{
  "link","add","dk-test-a1","type","veth","peer","name","dk-test-p1",
 }
 if err:=runNetNSTestIP(setup...);err!=nil{t.Skipf("veth setup unavailable: %v",err)}
 commands:=[][]string{
  {"link","set","dk-test-a1","netns",agentNS},{"link","set","dk-test-p1","netns",peer1NS},
  {"link","add","dk-test-a2","type","veth","peer","name","dk-test-p2"},
  {"link","set","dk-test-a2","netns",agentNS},{"link","set","dk-test-p2","netns",peer2NS},
  {"-n",agentNS,"link","set","lo","up"},
  {"-n",agentNS,"link","set","dk-test-a1","name","dkgre00000001"},
  {"-n",agentNS,"link","set","dk-test-a2","name","dkgre00000002"},
  {"-n",agentNS,"addr","add","10.201.1.1/24","dev","dkgre00000001"},
  {"-n",agentNS,"addr","add","10.201.2.1/24","dev","dkgre00000002"},
  {"-n",agentNS,"link","set","dkgre00000001","up"},
  {"-n",agentNS,"link","set","dkgre00000002","up"},
  {"-n",peer1NS,"link","set","lo","up"},{"-n",peer1NS,"addr","add","10.201.1.2/24","dev","dk-test-p1"},{"-n",peer1NS,"link","set","dk-test-p1","up"},
  {"-n",peer2NS,"link","set","lo","up"},{"-n",peer2NS,"addr","add","10.201.2.2/24","dev","dk-test-p2"},{"-n",peer2NS,"link","set","dk-test-p2","up"},
 }
 for _,args:=range commands{if err:=runNetNSTestIP(args...);err!=nil{t.Skipf("network namespace topology unavailable: %v",err)}}
 ip,_:=exec.LookPath("ip")
 cmd:=exec.Command(ip,"netns","exec",agentNS,os.Args[0],"-test.run=^TestInboundPolicyNetworkNamespaceHelper$")
 cmd.Env=append(os.Environ(),inboundPolicyNetNSHelperEnv+"=1")
 if out,err:=cmd.CombinedOutput();err!=nil{t.Fatalf("namespace integration failed: %v\n%s",err,string(out))}
}

func TestInboundPolicyNetworkNamespaceHelper(t *testing.T) {
 if os.Getenv(inboundPolicyNetNSHelperEnv)!="1"{return}
 t.Setenv("DARKOOB_AGENT_STATE_DIR",t.TempDir())
 primary:=inboundPolicyPath{TunnelID:"primary",Interface:"dkgre00000001",PeerIP:"10.201.1.2"}
 backup:=inboundPolicyPath{TunnelID:"backup",Interface:"dkgre00000002",PeerIP:"10.201.2.2"}
 primaryRoute:=map[string]any{"tunnel_id":primary.TunnelID,"interface":primary.Interface,"peer_ip":primary.PeerIP,"fwmark":float64(0xD001)}
 secondRoute:=map[string]any{"tunnel_id":"second-policy","interface":primary.Interface,"peer_ip":primary.PeerIP,"fwmark":float64(0xD002)}
 if err:=applyInboundPolicyRoute(primaryRoute);err!=nil{t.Fatal(err)}
 if err:=applyInboundPolicyRoute(secondRoute);err!=nil{t.Fatal(err)}
 if !probeGREPeer(primary.Interface,primary.PeerIP)||!probeGREPeer(backup.Interface,backup.PeerIP){t.Fatal("both GRE test peers must initially respond")}
 if err:=restoreInboundPolicyRouteGuards();err!=nil{t.Fatal(err)}
 guardedPrimary,err:=inspectInboundPolicyTable("43001");if err!=nil{t.Fatal(err)}
 guardedSecond,err:=inspectInboundPolicyTable("43002");if err!=nil{t.Fatal(err)}
 if !strings.Contains(guardedPrimary,"unreachable default")||!strings.Contains(guardedSecond,"unreachable default"){t.Fatalf("boot recovery did not fail-close both marks: %q / %q",guardedPrimary,guardedSecond)}
 if err:=runIP("link","set","dev",primary.Interface,"down");err!=nil{t.Fatal(err)}
 payload:=map[string]any{"fwmark":float64(0xD001),"primary_tunnel_id":primary.TunnelID,"primary_interface":primary.Interface,"primary_peer_ip":primary.PeerIP,"backup_paths":[]any{map[string]any{"tunnel_id":backup.TunnelID,"interface":backup.Interface,"peer_ip":backup.PeerIP}},"last_active_tunnel_id":primary.TunnelID}
 report,err:=checkInboundPolicyRouteFailover(payload);if err!=nil{t.Fatal(err)}
 if report["health_state"]!="backup"||report["active_tunnel_id"]!=backup.TunnelID{t.Fatalf("expected backup failover, got %#v",report)}
 tablePrimary,err:=inspectInboundPolicyTable("43001");if err!=nil{t.Fatal(err)}
 tableSecond,err:=inspectInboundPolicyTable("43002");if err!=nil{t.Fatal(err)}
 if !strings.Contains(tablePrimary,"dev "+backup.Interface){t.Fatalf("first mark did not move to backup: %s",tablePrimary)}
 if !strings.Contains(tableSecond,"unreachable default"){t.Fatalf("second mark was modified by first mark failover: %s",tableSecond)}
 if err=runIP("link","set","dev",backup.Interface,"down");err!=nil{t.Fatal(err)}
 payload["last_active_tunnel_id"]=backup.TunnelID
 report,err=checkInboundPolicyRouteFailover(payload);if err!=nil{t.Fatal(err)}
 if report["health_state"]!="all_down"||report["route_action"]!="fail_closed"{t.Fatalf("expected fail-closed state, got %#v",report)}
 if _,err=exec.Command("ip","-4","route","get","203.0.113.10","mark","0xD001").CombinedOutput();err==nil{t.Fatal("marked traffic unexpectedly fell through after every GRE path failed")}
 if err=removeInboundPolicyRoute(primaryRoute);err!=nil{t.Fatal(err)}
 if err=removeInboundPolicyRoute(secondRoute);err!=nil{t.Fatal(err)}
}
