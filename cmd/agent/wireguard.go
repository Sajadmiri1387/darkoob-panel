package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var wireGuardIfName = regexp.MustCompile(`^dkwg[0-9a-f]{8}$`)

func wireGuardKeyPath(iface string) (string, error) {
	if !wireGuardIfName.MatchString(iface) {
		return "", fmt.Errorf("invalid WireGuard interface name")
	}
	tokenFile := strings.TrimSpace(os.Getenv("DARKOOB_TOKEN_FILE"))
	if tokenFile == "" {
		home, err := os.UserHomeDir()
		if err != nil { return "", err }
		tokenFile = filepath.Join(home, ".config", "darkoob-agent", "node-token")
	}
	dir := filepath.Join(filepath.Dir(tokenFile), "wireguard")
	if err := os.MkdirAll(dir, 0700); err != nil { return "", fmt.Errorf("create WireGuard key directory: %w", err) }
	return filepath.Join(dir, iface+".key"), nil
}

func wireGuardStatePath(iface string) (string, error) {
	keyPath, err := wireGuardKeyPath(iface)
	if err != nil { return "", err }
	return strings.TrimSuffix(keyPath, ".key") + ".json", nil
}

func persistWireGuardState(iface string, p map[string]any) error {
	path, err := wireGuardStatePath(iface)
	if err != nil { return err }
	state := map[string]any{
		"interface": iface,
		"local_address": stringField(p, "local_address"),
		"peer_address": stringField(p, "peer_address"),
		"listen_port": p["listen_port"],
		"peer_public_key": stringField(p, "peer_public_key"),
		"peer_endpoint": stringField(p, "peer_endpoint"),
	}
	raw, err := json.Marshal(state)
	if err != nil { return err }
	if info, e := os.Lstat(path); e == nil && (!info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0) {
		return fmt.Errorf("WireGuard state path is not a regular file")
	} else if e != nil && !os.IsNotExist(e) { return e }
	if err := os.WriteFile(path, raw, 0600); err != nil { return fmt.Errorf("persist WireGuard recovery state: %w", err) }
	return os.Chmod(path, 0600)
}

// restoreWireGuardState reapplies active local peers after Agent or host restart.
// The private key remains in its separate mode-0600 file and is never serialized.
func restoreWireGuardState() error {
	tokenFile := strings.TrimSpace(os.Getenv("DARKOOB_TOKEN_FILE"))
	if tokenFile == "" {
		home, err := os.UserHomeDir()
		if err != nil { return err }
		tokenFile = filepath.Join(home, ".config", "darkoob-agent", "node-token")
	}
	dir := filepath.Join(filepath.Dir(tokenFile), "wireguard")
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) { return nil }
	if err != nil { return err }
	var failures []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") { continue }
		path := filepath.Join(dir, entry.Name())
		info, err := os.Lstat(path)
		if err != nil { failures = append(failures, entry.Name()+": "+err.Error()); continue }
		if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			failures = append(failures, entry.Name()+": refusing non-regular recovery file")
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil { failures = append(failures, entry.Name()+": "+err.Error()); continue }
		var payload map[string]any
		if err = json.Unmarshal(raw, &payload); err != nil {
			failures = append(failures, entry.Name()+": invalid recovery JSON")
			continue
		}
		if stringField(payload, "interface")+".json" != entry.Name() {
			failures = append(failures, entry.Name()+": interface name does not match recovery file")
			continue
		}
		if err = applyWireGuard(payload); err != nil { failures = append(failures, entry.Name()+": "+err.Error()) }
	}
	if len(failures) > 0 { return fmt.Errorf("WireGuard recovery incomplete: %s", strings.Join(failures, "; ")) }
	return nil
}

func validateWireGuard(p map[string]any) (iface, localAddress, peerAddress string, listenPort int, err error) {
	iface = stringField(p, "interface")
	localAddress = stringField(p, "local_address")
	peerAddress = stringField(p, "peer_address")
	if !wireGuardIfName.MatchString(iface) { err = fmt.Errorf("invalid WireGuard interface name"); return }
	localIP, localNet, e := net.ParseCIDR(localAddress)
	if e != nil || localIP.To4() == nil { err = fmt.Errorf("local WireGuard address must be IPv4 CIDR"); return }
	peerIP, peerNet, e := net.ParseCIDR(peerAddress)
	if e != nil || peerIP.To4() == nil { err = fmt.Errorf("peer WireGuard address must be IPv4 CIDR"); return }
	peerOnes, peerBits := peerNet.Mask.Size()
	if peerBits != 32 || peerOnes != 32 { err = fmt.Errorf("peer WireGuard address must be a single IPv4 /32"); return }
	if localNet == nil || !localNet.Contains(peerIP) || localIP.Equal(peerIP) { err = fmt.Errorf("WireGuard peer address must be a different address in the local IPv4 subnet"); return }
	if n, ok := p["listen_port"].(float64); ok { listenPort = int(n) } else if s, ok := p["listen_port"].(string); ok { listenPort, _ = strconv.Atoi(s) }
	if listenPort < 1 || listenPort > 65535 { err = fmt.Errorf("WireGuard listen port must be between 1 and 65535"); return }
	localAddress = localIP.String() + "/" + fmt.Sprint(maskPrefix(localNet))
	peerAddress = peerIP.String() + "/32"
	return
}

func maskPrefix(n *net.IPNet) int { ones, _ := n.Mask.Size(); return ones }

func wgBinary() (string, error) {
	path, err := exec.LookPath("wg")
	if err != nil { return "", fmt.Errorf("wireguard-tools is not installed; install the Agent v0.9.0 package") }
	return path, nil
}

func validWireGuardKey(key string) bool {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(key))
	return err == nil && len(raw) == 32
}

func prepareWireGuard(p map[string]any) (string, error) {
	iface, _, _, _, err := validateWireGuard(p)
	if err != nil { return "", err }
	wg, err := wgBinary(); if err != nil { return "", err }
	keyPath, err := wireGuardKeyPath(iface); if err != nil { return "", err }
	var private string
	if info, statErr := os.Lstat(keyPath); statErr == nil {
		if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 { return "", fmt.Errorf("WireGuard private key path is not a regular file") }
		raw, readErr := os.ReadFile(keyPath); if readErr != nil { return "", readErr }
		private = strings.TrimSpace(string(raw))
		if !validWireGuardKey(private) { return "", fmt.Errorf("stored WireGuard private key is invalid; refusing to overwrite it") }
		_ = os.Chmod(keyPath, 0600)
	} else if !os.IsNotExist(statErr) { return "", statErr } else {
		out, genErr := exec.Command(wg, "genkey").Output()
		if genErr != nil { return "", fmt.Errorf("could not generate WireGuard private key: %w", genErr) }
		private = strings.TrimSpace(string(out))
		if !validWireGuardKey(private) { return "", fmt.Errorf("wg genkey returned an invalid private key") }
		if writeErr := os.WriteFile(keyPath, []byte(private+"\n"), 0600); writeErr != nil { return "", fmt.Errorf("store WireGuard private key: %w", writeErr) }
	}
	cmd := exec.Command(wg, "pubkey")
	cmd.Stdin = bytes.NewBufferString(private+"\n")
	pub, err := cmd.Output()
	if err != nil { return "", fmt.Errorf("could not derive WireGuard public key: %w", err) }
	publicKey := strings.TrimSpace(string(pub))
	if !validWireGuardKey(publicKey) { return "", fmt.Errorf("wg pubkey returned an invalid public key") }
	return publicKey, nil
}

func requireNetAdmin() error {
	data, err := os.ReadFile("/proc/self/status")
	if err != nil { return fmt.Errorf("cannot verify network capabilities: %w", err) }
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "CapEff:") {
			var value uint64
			if _, e := fmt.Sscanf(strings.TrimSpace(strings.TrimPrefix(line, "CapEff:")), "%x", &value); e != nil { return fmt.Errorf("cannot read effective capabilities") }
			if value&(1<<12) == 0 { return fmt.Errorf("Agent lacks CAP_NET_ADMIN; reinstall/update Agent service") }
			return nil
		}
	}
	return fmt.Errorf("effective capabilities are unavailable")
}

func applyWireGuard(p map[string]any) error {
	iface, localAddress, peerAddress, listenPort, err := validateWireGuard(p)
	if err != nil { return err }
	if err = requireNetAdmin(); err != nil { return err }
	wg, err := wgBinary(); if err != nil { return err }
	peerKey := stringField(p, "peer_public_key")
	if !validWireGuardKey(peerKey) { return fmt.Errorf("peer public key is invalid") }
	endpoint := stringField(p, "peer_endpoint")
	host, portText, e := net.SplitHostPort(endpoint)
	if e != nil || net.ParseIP(host) == nil || net.ParseIP(host).To4() == nil { return fmt.Errorf("peer endpoint must be a public IPv4 address and UDP port") }
	port, e := strconv.Atoi(portText)
	if e != nil || port < 1 || port > 65535 { return fmt.Errorf("peer endpoint port is invalid") }
	keyPath, err := wireGuardKeyPath(iface); if err != nil { return err }
	if _, err = os.Stat(keyPath); err != nil { return fmt.Errorf("WireGuard private key is missing; prepare phase must run first") }
	created := false
	if err = runIP("link", "show", "dev", iface); err != nil {
		if err = runIP("link", "add", "dev", iface, "type", "wireguard"); err != nil { return fmt.Errorf("create WireGuard interface: %w", err) }
		created = true
	} else {
		out, e := exec.Command("ip", "-details", "link", "show", "dev", iface).CombinedOutput()
		if e != nil || !strings.Contains(strings.ToLower(string(out)), "wireguard") { return fmt.Errorf("existing interface name is not a WireGuard device; refusing to modify it") }
	}
	cleanup := func(cause error) error { if created { _ = runIP("link", "delete", "dev", iface) }; return cause }
	if err = runIP("address", "replace", localAddress, "dev", iface); err != nil { return cleanup(err) }
	if err = runIP("link", "set", "dev", iface, "up"); err != nil { return cleanup(err) }
	out, err := exec.Command(wg, "set", iface, "private-key", keyPath, "listen-port", strconv.Itoa(listenPort),
		"peer", peerKey, "endpoint", net.JoinHostPort(host, portText), "allowed-ips", peerAddress, "persistent-keepalive", "25").CombinedOutput()
	if err != nil { return cleanup(fmt.Errorf("configure WireGuard peer: %s", strings.TrimSpace(string(out)))) }
	if err = persistWireGuardState(iface, p); err != nil { return cleanup(err) }
	return nil
}

func verifyWireGuard(p map[string]any) error {
	iface, _, peerAddress, _, err := validateWireGuard(p)
	if err != nil { return err }
	wg, err := wgBinary(); if err != nil { return err }
	peerIP, _, _ := net.ParseCIDR(peerAddress)
	ping, err := exec.LookPath("ping")
	if err != nil { return fmt.Errorf("iputils-ping is not installed") }
	// Generate traffic to initiate a handshake. ICMP may be filtered by the peer firewall;
	// a fresh WireGuard handshake is the authoritative transport check.
	_, _ = exec.Command(ping, "-4", "-c", "2", "-W", "2", "-I", iface, peerIP.String()).CombinedOutput()
	latest, err := exec.Command(wg, "show", iface, "latest-handshakes").CombinedOutput()
	if err != nil { return fmt.Errorf("could not inspect WireGuard handshake: %s", strings.TrimSpace(string(latest))) }
	found := false
	now := time.Now().Unix()
	for _, line := range strings.Split(strings.TrimSpace(string(latest)), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 {
			ts, parseErr := strconv.ParseInt(fields[1], 10, 64)
			if parseErr == nil && ts > 0 && now-ts >= 0 && now-ts <= 180 { found = true }
		}
	}
	if !found { return fmt.Errorf("WireGuard handshake has not completed") }
	return nil
}

func rollbackWireGuard(p map[string]any) error {
	iface := stringField(p, "interface")
	if !wireGuardIfName.MatchString(iface) { return fmt.Errorf("invalid WireGuard interface name") }
	if _, err := exec.LookPath("ip"); err != nil { return fmt.Errorf("iproute2 is not installed") }
	out, err := exec.Command("ip", "link", "show", "dev", iface).CombinedOutput()
	if err == nil {
		details, inspectErr := exec.Command("ip", "-details", "link", "show", "dev", iface).CombinedOutput()
		if inspectErr != nil || !strings.Contains(strings.ToLower(string(details)), "wireguard") { return fmt.Errorf("refusing to delete an interface not identified as WireGuard") }
		if e := runIP("link", "delete", "dev", iface); e != nil { return e }
	} else {
		msg := strings.ToLower(string(out))
		if !strings.Contains(msg, "does not exist") && !strings.Contains(msg, "cannot find device") { return fmt.Errorf("could not inspect WireGuard interface: %s", strings.TrimSpace(string(out))) }
	}
	keyPath, err := wireGuardKeyPath(iface); if err != nil { return err }
	if err = os.Remove(keyPath); err != nil && !os.IsNotExist(err) { return fmt.Errorf("remove WireGuard private key: %w", err) }
	statePath, err := wireGuardStatePath(iface); if err != nil { return err }
	if err = os.Remove(statePath); err != nil && !os.IsNotExist(err) { return fmt.Errorf("remove WireGuard recovery state: %w", err) }
	return nil
}
