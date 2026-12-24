package api

import "testing"

func TestNormalizeIPv4CIDR(t *testing.T) {
 got,ok:=normalizeIPv4CIDR("192.168.10.7/24")
 if !ok||got!="192.168.10.0/24"{t.Fatalf("expected normalized IPv4 network, got %q %v",got,ok)}
}

func TestNormalizeIPv4CIDRRejectsDefaultRoute(t *testing.T) {
 if _,ok:=normalizeIPv4CIDR("0.0.0.0/0");ok{t.Fatal("default route must be rejected")}
}

func TestNormalizeIPv4CIDRRejectsIPv6AndInvalidInput(t *testing.T) {
 for _,input:=range []string{"2001:db8::/32","not-a-cidr","192.168.1.1"} {
  if _,ok:=normalizeIPv4CIDR(input);ok{t.Fatalf("expected %q to be rejected",input)}
 }
}

func TestNormalizeIPv4CIDRRejectsOverlyBroadPrefixes(t *testing.T) {
 if _,ok:=normalizeIPv4CIDR("10.0.0.0/7");ok{t.Fatal("prefixes broader than /8 must be rejected")}
}
func TestAgentVersionAtLeast(t *testing.T) {
 cases:=[]struct{current,required string;want bool}{
  {"0.7.0","0.7.0",true},{"0.7.1","0.7.0",true},{"0.8.0","0.7.0",true},
  {"1.0.0","0.7.0",true},{"0.6.9","0.7.0",false},{"unknown","0.7.0",false},
 }
 for _,tc:=range cases{if got:=agentVersionAtLeast(tc.current,tc.required);got!=tc.want{t.Errorf("agentVersionAtLeast(%q,%q)=%v, want %v",tc.current,tc.required,got,tc.want)}}
}
