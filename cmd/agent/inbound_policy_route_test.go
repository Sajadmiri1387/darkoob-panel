package main

import "testing"

func TestInboundPolicyIDsReservedRange(t *testing.T) {
 table, priority, err := inboundPolicyIDs(inboundPolicyMarkMin)
 if err != nil || table != "43000" || priority != "43000" { t.Fatalf("first allocation = %q %q %v", table, priority, err) }
 table, priority, err = inboundPolicyIDs(inboundPolicyMarkMax)
 if err != nil || table != "43255" || priority != "43255" { t.Fatalf("last allocation = %q %q %v", table, priority, err) }
 for _, mark := range []uint32{0, inboundPolicyMarkMin-1, inboundPolicyMarkMax+1, 0xffffffff} {
  if _, _, err := inboundPolicyIDs(mark); err == nil { t.Fatalf("mark %#x should be rejected", mark) }
 }
}

func TestValidateInboundPolicyRoute(t *testing.T) {
 p := map[string]any{"interface":"dkgre1234abcd", "peer_ip":"10.77.0.2", "fwmark":float64(0xD001)}
 iface, peer, mark, table, priority, err := validateInboundPolicyRoute(p)
 if err != nil { t.Fatal(err) }
 if iface != "dkgre1234abcd" || peer != "10.77.0.2" || mark != 0xD001 || table != "43001" || priority != "43001" {
  t.Fatalf("unexpected normalized policy: %s %s %#x %s %s", iface, peer, mark, table, priority)
 }
}

func TestValidateInboundPolicyRouteRejectsUnsafePayload(t *testing.T) {
 cases := []map[string]any{
  {"interface":"gre0; reboot", "peer_ip":"10.77.0.2", "fwmark":float64(0xD001)},
  {"interface":"dkgre1234abcd", "peer_ip":"127.0.0.1/8", "fwmark":float64(0xD001)},
  {"interface":"dkgre1234abcd", "peer_ip":"10.77.0.2", "fwmark":float64(100)},
  {"interface":"dkgre1234abcd", "peer_ip":"10.77.0.2", "fwmark":float64(0xD001)+0.5},
 }
 for i, p := range cases { if _,_,_,_,_,err := validateInboundPolicyRoute(p); err == nil { t.Fatalf("case %d should be rejected", i) } }
}

func TestRouteTableOwnershipIsExactAndCoversEveryRoute(t *testing.T) {
 valid := "default via 10.77.0.2 dev dkgre1234abcd proto 186\n10.77.0.0/24 dev dkgre1234abcd proto 186"
 if err := routeTableIsDarkoobOwned(valid); err != nil { t.Fatalf("Darkoob routes should be accepted: %v", err) }
 invalid := []string{
  "default via 10.77.0.2 dev dkgre1234abcd proto 1860",
  "default via 10.77.0.2 dev dkgre1234abcd proto static",
  "10.0.0.0/8 via 192.0.2.1 proto 186\n192.168.0.0/16 dev eth0 proto kernel",
 }
 for _, route := range invalid {
  if err := routeTableIsDarkoobOwned(route); err == nil { t.Errorf("foreign route table content should be rejected: %q", route) }
 }
 if err := routeTableIsDarkoobOwned(""); err != nil { t.Fatalf("empty table should be accepted: %v", err) }
}
