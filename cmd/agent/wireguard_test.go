package main

import "testing"

func validWireGuardPayload() map[string]any {
	return map[string]any{
		"interface": "dkwg1234abcd",
		"local_address": "10.77.0.1/24",
		"peer_address": "10.77.0.2/32",
		"listen_port": float64(51820),
	}
}

func TestValidateWireGuardAcceptsIPv4Peer(t *testing.T) {
	iface, local, peer, port, err := validateWireGuard(validWireGuardPayload())
	if err != nil { t.Fatalf("valid WireGuard payload rejected: %v", err) }
	if iface != "dkwg1234abcd" || local != "10.77.0.1/24" || peer != "10.77.0.2/32" || port != 51820 {
		t.Fatalf("unexpected normalized payload: %q %q %q %d", iface, local, peer, port)
	}
}

func TestValidateWireGuardRejectsUnsafeInterface(t *testing.T) {
	p := validWireGuardPayload(); p["interface"] = "wg0;id"
	if _, _, _, _, err := validateWireGuard(p); err == nil { t.Fatal("unsafe interface name accepted") }
}

func TestValidateWireGuardRejectsOutOfSubnetPeer(t *testing.T) {
	p := validWireGuardPayload(); p["peer_address"] = "10.78.0.2/32"
	if _, _, _, _, err := validateWireGuard(p); err == nil { t.Fatal("peer outside local subnet accepted") }
}

func TestValidateWireGuardRejectsNonHostAllowedIP(t *testing.T) {
	p := validWireGuardPayload(); p["peer_address"] = "10.77.0.0/24"
	if _, _, _, _, err := validateWireGuard(p); err == nil { t.Fatal("non-host peer AllowedIP accepted") }
}

func TestValidateWireGuardRejectsInvalidPort(t *testing.T) {
	p := validWireGuardPayload(); p["listen_port"] = float64(70000)
	if _, _, _, _, err := validateWireGuard(p); err == nil { t.Fatal("invalid listen port accepted") }
}
