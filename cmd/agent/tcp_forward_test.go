package main

import (
	"path/filepath"
	"testing"
)

func validTCPForwardPayload() map[string]any {
	return map[string]any{
		"tunnel_id": "123e4567-e89b-12d3-a456-426614174000",
		"forward_id": "dktf1234abcd",
		"listen_port": float64(8443),
		"target_host": "192.0.2.10",
		"target_port": float64(443),
	}
}

func TestValidateTCPForward(t *testing.T) {
	cfg, err := validateTCPForward(validTCPForwardPayload())
	if err != nil { t.Fatalf("valid TCP forward rejected: %v", err) }
	if cfg.ListenPort != 8443 || cfg.TargetPort != 443 || cfg.TargetHost != "192.0.2.10" {
		t.Fatalf("unexpected normalized config: %+v", cfg)
	}
}

func TestValidateTCPForwardRejectsUnsafeTargets(t *testing.T) {
	tests := []struct{name string; mutate func(map[string]any)}{
		{"hostname", func(p map[string]any){p["target_host"]="example.com"}},
		{"loopback wildcard", func(p map[string]any){p["target_host"]="0.0.0.0"}},
		{"multicast", func(p map[string]any){p["target_host"]="224.0.0.1"}},
		{"invalid listen port", func(p map[string]any){p["listen_port"]=float64(0)}},
		{"invalid target port", func(p map[string]any){p["target_port"]=float64(65536)}},
		{"unsafe forward id", func(p map[string]any){p["forward_id"]="dktf1234;id"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := validTCPForwardPayload(); tt.mutate(p)
			if _, err := validateTCPForward(p); err == nil { t.Fatal("invalid TCP forward payload accepted") }
		})
	}
}

func TestTCPForwardStatePathUsesDedicatedDirectory(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "node-token")
	t.Setenv("DARKOOB_TOKEN_FILE", tokenFile)
	path, err := tcpForwardStatePath("dktf1234abcd")
	if err != nil { t.Fatal(err) }
	if filepath.Base(path) != "dktf1234abcd.json" { t.Fatalf("unexpected state path %q", path) }
	if filepath.Base(filepath.Dir(path)) != "tcp-forward" { t.Fatalf("unexpected state directory %q", filepath.Dir(path)) }
}
