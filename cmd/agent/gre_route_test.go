package main

import "testing"

func validGRERoutePayload() map[string]any {
 return map[string]any{"interface":"dkgre1234abcd","destination_cidr":"203.0.113.0/24","peer_ip":"10.77.0.2"}
}

func TestValidateGRERouteAcceptsSpecificIPv4Prefix(t *testing.T) {
 iface,cidr,peer,err:=validateGRERoute(validGRERoutePayload())
 if err!=nil {t.Fatalf("expected valid route, got %v",err)}
 if iface!="dkgre1234abcd"||cidr!="203.0.113.0/24"||peer!="10.77.0.2" {t.Fatalf("unexpected normalized route: %s %s %s",iface,cidr,peer)}
}

func TestValidateGRERouteRejectsDefaultRoute(t *testing.T) {
 p:=validGRERoutePayload();p["destination_cidr"]="0.0.0.0/0"
 if _,_,_,err:=validateGRERoute(p);err==nil {t.Fatal("default route must be blocked")}
}

func TestValidateGRERouteRejectsInvalidOrIPv6CIDR(t *testing.T) {
 for _,cidr:=range []string{"not-a-cidr","2001:db8::/32"} {
  p:=validGRERoutePayload();p["destination_cidr"]=cidr
  if _,_,_,err:=validateGRERoute(p);err==nil {t.Fatalf("expected %q to be rejected",cidr)}
 }
}

func TestValidateGRERouteRejectsUnsafeInterfaceAndGateway(t *testing.T) {
 p:=validGRERoutePayload();p["interface"]="gre0;reboot"
 if _,_,_,err:=validateGRERoute(p);err==nil {t.Fatal("unsafe interface must be rejected")}
 p=validGRERoutePayload();p["peer_ip"]="127.0.0.1/8"
 if _,_,_,err:=validateGRERoute(p);err==nil {t.Fatal("gateway with a prefix must be rejected")}
}
