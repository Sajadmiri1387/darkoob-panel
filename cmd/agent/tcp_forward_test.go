package main

import (
	"io"
	"net"
	"path/filepath"
	"strconv"
	"testing"
	"time"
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

func TestTCPForwardRelaysTrafficAndRollsBack(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "node-token")
	t.Setenv("DARKOOB_TOKEN_FILE", tokenFile)
	target, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }
	defer target.Close()
	targetPort := target.Addr().(*net.TCPAddr).Port
	go func() {
		for {
			conn, acceptErr := target.Accept()
			if acceptErr != nil { return }
			go func(c net.Conn) { defer c.Close(); _, _ = io.Copy(c, c) }(conn)
		}
	}()
	probe, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }
	listenPort := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close()
	if listenPort < 1024 { t.Skip("ephemeral port is privileged") }
	payload := map[string]any{
		"tunnel_id": "123e4567-e89b-12d3-a456-426614174000",
		"forward_id": "dktf1234abcd",
		"listen_port": float64(listenPort),
		"target_host": "127.0.0.1",
		"target_port": float64(targetPort),
	}
	if err := applyTCPForward(payload); err != nil { t.Fatalf("apply TCP forward: %v", err) }
	// Simulate an Agent restart: close the listener but retain the persisted state.
	tcpForwardMu.Lock()
	if current := tcpForwardHandles["dktf1234abcd"]; current != nil { _ = current.listener.Close(); delete(tcpForwardHandles, "dktf1234abcd") }
	tcpForwardMu.Unlock()
	if err := restoreTCPForwardState(); err != nil { t.Fatalf("restore TCP forward after restart: %v", err) }
	defer func() { _ = rollbackTCPForward(map[string]any{"forward_id":"dktf1234abcd"}) }()
	conn, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(listenPort)), 2*time.Second)
	if err != nil { t.Fatalf("connect to forward listener: %v", err) }
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3*time.Second))
	if _, err := conn.Write([]byte("ping")); err != nil { t.Fatal(err) }
	got := make([]byte, 4)
	if _, err := io.ReadFull(conn, got); err != nil { t.Fatalf("read forwarded response: %v", err) }
	if string(got) != "ping" { t.Fatalf("forwarded payload = %q, want ping", got) }
	if err := rollbackTCPForward(map[string]any{"forward_id":"dktf1234abcd"}); err != nil { t.Fatalf("rollback TCP forward: %v", err) }
	if _, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(listenPort)), 150*time.Millisecond); err == nil {
		t.Fatal("TCP forward listener still accepts connections after rollback")
	}
}
