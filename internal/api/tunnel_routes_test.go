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
