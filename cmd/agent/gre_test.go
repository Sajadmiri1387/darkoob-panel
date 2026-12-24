package main

import "testing"

func validGREPayload() map[string]any {
 return map[string]any{
  "interface":"dkgre1234abcd",
  "local_public_ip":"192.0.2.10",
  "remote_public_ip":"198.51.100.20",
  "local_tunnel_ip":"10.77.0.1",
  "remote_tunnel_ip":"10.77.0.2",
 }
}

func TestValidateGREAcceptsIPv4PointToPointPayload(t *testing.T) {
 iface,local,remote,localTun,remoteTun,err:=validateGRE(validGREPayload())
 if err!=nil {t.Fatalf("expected valid GRE payload, got %v",err)}
 if iface!="dkgre1234abcd"||local!="192.0.2.10"||remote!="198.51.100.20"||localTun!="10.77.0.1"||remoteTun!="10.77.0.2" {t.Fatalf("unexpected normalized payload: %q %q %q %q %q",iface,local,remote,localTun,remoteTun)}
}

func TestValidateGRERejectsUnsafeInterfaceName(t *testing.T) {
 p:=validGREPayload();p["interface"]="gre0;touch"
 if _,_,_,_,_,err:=validateGRE(p);err==nil {t.Fatal("expected invalid interface name to be rejected")}
}

func TestValidateGRERejectsNonIPv4Addresses(t *testing.T) {
 p:=validGREPayload();p["remote_public_ip"]="2001:db8::1"
 if _,_,_,_,_,err:=validateGRE(p);err==nil {t.Fatal("expected IPv6 public address to be rejected by IPv4 GRE adapter")}
}

func TestValidateGRERejectsDuplicateTunnelAddresses(t *testing.T) {
 p:=validGREPayload();p["remote_tunnel_ip"]="10.77.0.1"
 if _,_,_,_,_,err:=validateGRE(p);err==nil {t.Fatal("expected duplicate tunnel addresses to be rejected")}
}
