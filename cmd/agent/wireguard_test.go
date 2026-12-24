package main

import (
 "encoding/json"
 "os"
 "path/filepath"
 "testing"
)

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

func TestPersistWireGuardStateKeepsPrivateKeyOutOfRecoveryFile(t *testing.T) {
	dir := t.TempDir()
	tokenFile := filepath.Join(dir, "node-token")
	t.Setenv("DARKOOB_TOKEN_FILE", tokenFile)
	payload := map[string]any{
		"interface": "dkwg1234abcd",
		"local_address": "10.77.0.1/24",
		"peer_address": "10.77.0.2/32",
		"listen_port": float64(51820),
		"peer_public_key": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		"peer_endpoint": "192.0.2.10:51820",
		"private_key": "must-never-be-persisted",
	}
	if err := persistWireGuardState("dkwg1234abcd", payload); err != nil {
		t.Fatalf("persist recovery state: %v", err)
	}
	path := filepath.Join(dir, "wireguard", "dkwg1234abcd.json")
	info, err := os.Stat(path)
	if err != nil { t.Fatal(err) }
	if info.Mode().Perm() != 0600 { t.Fatalf("recovery file mode = %o, want 600", info.Mode().Perm()) }
	raw, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	var saved map[string]any
	if err := json.Unmarshal(raw, &saved); err != nil { t.Fatal(err) }
	if _, ok := saved["private_key"]; ok { t.Fatal("private key was written to recovery state") }
	if saved["peer_public_key"] != payload["peer_public_key"] { t.Fatal("public key missing from recovery state") }
}

func TestWireGuardStatePathRejectsInvalidInterface(t *testing.T) {
	if _, err := wireGuardStatePath("wg0;id"); err == nil { t.Fatal("unsafe interface name accepted") }
}
