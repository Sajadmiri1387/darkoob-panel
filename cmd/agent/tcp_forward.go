package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var tcpForwardID = regexp.MustCompile(`^dktf[0-9a-f]{8}$`)

type tcpForwardConfig struct {
	TunnelID   string `json:"tunnel_id"`
	ForwardID  string `json:"forward_id"`
	ListenPort int    `json:"listen_port"`
	TargetHost string `json:"target_host"`
	TargetPort int    `json:"target_port"`
}

type tcpForwardHandle struct {
	listener net.Listener
	target   string
	listenPort int
}

var tcpForwardMu sync.Mutex
var tcpForwardHandles = map[string]*tcpForwardHandle{}

func validateTCPForward(p map[string]any) (tcpForwardConfig, error) {
	var cfg tcpForwardConfig
	cfg.TunnelID = stringField(p, "tunnel_id")
	cfg.ForwardID = stringField(p, "forward_id")
	cfg.TargetHost = stringField(p, "target_host")
	listen, ok := p["listen_port"].(float64)
	if !ok || listen < 1024 || listen > 65535 || listen != float64(int(listen)) {
		return cfg, fmt.Errorf("listen_port must be between 1024 and 65535")
	}
	target, ok := p["target_port"].(float64)
	if !ok || target < 1 || target > 65535 || target != float64(int(target)) {
		return cfg, fmt.Errorf("target_port must be between 1 and 65535")
	}
	cfg.ListenPort, cfg.TargetPort = int(listen), int(target)
	if !tcpForwardID.MatchString(cfg.ForwardID) {
		return cfg, fmt.Errorf("invalid TCP forward identifier")
	}
	ip := net.ParseIP(cfg.TargetHost)
	if ip == nil || ip.To4() == nil || ip.IsUnspecified() || ip.IsMulticast() {
		return cfg, fmt.Errorf("target_host must be a valid unicast IPv4 address")
	}
	cfg.TargetHost = ip.To4().String()
	if cfg.TunnelID == "" {
		return cfg, fmt.Errorf("tunnel_id is required")
	}
	return cfg, nil
}

func tcpForwardStateDir() (string, error) {
	tokenFile := strings.TrimSpace(os.Getenv("DARKOOB_TOKEN_FILE"))
	if tokenFile == "" {
		home, err := os.UserHomeDir()
		if err != nil { return "", err }
		tokenFile = filepath.Join(home, ".config", "darkoob-agent", "node-token")
	}
	dir := filepath.Join(filepath.Dir(tokenFile), "tcp-forward")
	if err := os.MkdirAll(dir, 0700); err != nil { return "", fmt.Errorf("create TCP forward state directory: %w", err) }
	return dir, nil
}

func tcpForwardStatePath(id string) (string, error) {
	if !tcpForwardID.MatchString(id) { return "", fmt.Errorf("invalid TCP forward identifier") }
	dir, err := tcpForwardStateDir()
	if err != nil { return "", err }
	return filepath.Join(dir, id+".json"), nil
}

func applyTCPForward(p map[string]any) error {
	cfg, err := validateTCPForward(p)
	if err != nil { return err }
	target := net.JoinHostPort(cfg.TargetHost, strconv.Itoa(cfg.TargetPort))
	tcpForwardMu.Lock()
	defer tcpForwardMu.Unlock()
	if current, ok := tcpForwardHandles[cfg.ForwardID]; ok {
		if current.target == target && current.listenPort == cfg.ListenPort { return nil }
		return fmt.Errorf("TCP forward already exists with a different configuration")
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort("0.0.0.0", strconv.Itoa(cfg.ListenPort)))
	if err != nil { return fmt.Errorf("listen on TCP port %d: %w", cfg.ListenPort, err) }
	path, err := tcpForwardStatePath(cfg.ForwardID)
	if err != nil { _ = listener.Close(); return err }
	raw, err := json.Marshal(cfg)
	if err != nil { _ = listener.Close(); return err }
	if info, e := os.Lstat(path); e == nil && (!info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0) {
		_ = listener.Close()
		return fmt.Errorf("TCP forward recovery path is not a regular file")
	} else if e != nil && !os.IsNotExist(e) {
		_ = listener.Close()
		return e
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		_ = listener.Close()
		return fmt.Errorf("persist TCP forward state: %w", err)
	}
	if err = os.Chmod(path, 0600); err != nil {
		_ = listener.Close()
		return err
	}
	tcpForwardHandles[cfg.ForwardID] = &tcpForwardHandle{listener: listener, target: target, listenPort: cfg.ListenPort}
	go serveTCPForward(listener, target)
	return nil
}

func serveTCPForward(listener net.Listener, target string) {
	for {
		client, err := listener.Accept()
		if err != nil { return }
		go proxyTCPConnection(client, target)
	}
}

func proxyTCPConnection(client net.Conn, target string) {
	defer client.Close()
	upstream, err := net.DialTimeout("tcp", target, 8*time.Second)
	if err != nil { return }
	defer upstream.Close()
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(upstream, client); if c, ok := upstream.(*net.TCPConn); ok { _ = c.CloseWrite() }; done <- struct{}{} }()
	go func() { _, _ = io.Copy(client, upstream); if c, ok := client.(*net.TCPConn); ok { _ = c.CloseWrite() }; done <- struct{}{} }()
	<-done
	<-done
}

func rollbackTCPForward(p map[string]any) error {
	id := stringField(p, "forward_id")
	if !tcpForwardID.MatchString(id) { return fmt.Errorf("invalid TCP forward identifier") }
	tcpForwardMu.Lock()
	if current, ok := tcpForwardHandles[id]; ok {
		if err := current.listener.Close(); err != nil && !strings.Contains(err.Error(), "use of closed network connection") {
			tcpForwardMu.Unlock()
			return fmt.Errorf("close TCP forward listener: %w", err)
		}
		delete(tcpForwardHandles, id)
	}
	tcpForwardMu.Unlock()
	path, err := tcpForwardStatePath(id)
	if err != nil { return err }
	if err = os.Remove(path); err != nil && !os.IsNotExist(err) { return fmt.Errorf("remove TCP forward state: %w", err) }
	return nil
}

func restoreTCPForwardState() error {
	dir, err := tcpForwardStateDir()
	if err != nil { return err }
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) { return nil }
	if err != nil { return err }
	var failures []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") { continue }
		id := strings.TrimSuffix(entry.Name(), ".json")
		if !tcpForwardID.MatchString(id) { failures = append(failures, entry.Name()+": invalid identifier"); continue }
		path := filepath.Join(dir, entry.Name())
		info, e := os.Lstat(path)
		if e != nil { failures = append(failures, entry.Name()+": "+e.Error()); continue }
		if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 { failures = append(failures, entry.Name()+": refusing non-regular recovery file"); continue }
		raw, e := os.ReadFile(path)
		if e != nil { failures = append(failures, entry.Name()+": "+e.Error()); continue }
		var cfg tcpForwardConfig
		if e = json.Unmarshal(raw, &cfg); e != nil || cfg.ForwardID != id {
			failures = append(failures, entry.Name()+": invalid recovery configuration")
			continue
		}
		payload, _ := json.Marshal(cfg)
		var values map[string]any
		_ = json.Unmarshal(payload, &values)
		if e = applyTCPForward(values); e != nil { failures = append(failures, entry.Name()+": "+e.Error()) }
	}
	if len(failures) > 0 { return fmt.Errorf("TCP forward recovery incomplete: %s", strings.Join(failures, "; ")) }
	return nil
}
