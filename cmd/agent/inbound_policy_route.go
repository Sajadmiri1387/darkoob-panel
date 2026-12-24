package main

import (
 "fmt"
 "net"
 "os/exec"
 "strconv"
 "strings"
)

const (
 inboundPolicyMarkMin = uint32(0xD000)
 inboundPolicyMarkMax = uint32(0xD0FF)
 inboundPolicyBaseTable = 43000
 inboundPolicyBasePref = 43000
)

// inboundPolicyIDs reserves a small, deterministic namespace. The control plane
// allocates each mark once per node and persists it until both Xray and Agent
// cleanup have been acknowledged.
func inboundPolicyIDs(mark uint32) (table, priority string, err error) {
 if mark < inboundPolicyMarkMin || mark > inboundPolicyMarkMax {
  return "", "", fmt.Errorf("fwmark is outside Darkoob's reserved range")
 }
 offset := int(mark - inboundPolicyMarkMin)
 return strconv.Itoa(inboundPolicyBaseTable + offset), strconv.Itoa(inboundPolicyBasePref + offset), nil
}

func validateInboundPolicyRoute(p map[string]any) (iface, peer string, mark uint32, table, priority string, err error) {
 iface = stringField(p, "interface")
 peer = stringField(p, "peer_ip")
 if !greIfName.MatchString(iface) {
  err = fmt.Errorf("invalid GRE interface name")
  return
 }
 gateway := net.ParseIP(peer)
 if gateway == nil || gateway.To4() == nil {
  err = fmt.Errorf("GRE peer gateway must be an IPv4 address")
  return
 }
 switch v := p["fwmark"].(type) {
 case float64:
  if v < 0 || v > 4294967295 || v != float64(uint32(v)) { err = fmt.Errorf("fwmark must be an unsigned 32-bit integer"); return }
  mark = uint32(v)
 case string:
  parsed, e := strconv.ParseUint(strings.TrimSpace(v), 0, 32)
  if e != nil { err = fmt.Errorf("fwmark must be an unsigned 32-bit integer"); return }
  mark = uint32(parsed)
 default:
  err = fmt.Errorf("fwmark is required")
  return
 }
 table, priority, err = inboundPolicyIDs(mark)
 return
}

func inspectInboundPolicyRule(priority, mark, table string) (bool, error) {
 out, err := exec.Command("ip", "-4", "rule", "show").CombinedOutput()
 if err != nil { return false, fmt.Errorf("could not inspect policy rules: %s", strings.TrimSpace(string(out))) }
 parsedMark, parseErr := strconv.ParseUint(mark, 10, 32)
 if parseErr != nil { return false, fmt.Errorf("invalid fwmark during rule inspection") }
 expected := fmt.Sprintf("fwmark 0x%x/0xffffffff lookup %s", parsedMark, table)
 for _, line := range strings.Split(string(out), "\n") {
  line = strings.TrimSpace(line)
  if !strings.HasPrefix(line, priority+":") { continue }
  normalized := strings.Join(strings.Fields(line), " ")
  if strings.Contains(normalized, expected) { return true, nil }
  return false, fmt.Errorf("policy rule priority %s is occupied; refusing to overwrite it", priority)
 }
 return false, nil
}

func applyInboundPolicyRoute(p map[string]any) error {
 iface, peer, mark, table, priority, err := validateInboundPolicyRoute(p)
 if err != nil { return err }
 if err = runIP("link", "show", "dev", iface); err != nil { return fmt.Errorf("GRE interface is not available: %w", err) }
 markText := strconv.FormatUint(uint64(mark), 10)
 ruleExists, err := inspectInboundPolicyRule(priority, markText, table)
 if err != nil { return err }
 out, err := exec.Command("ip", "-4", "route", "show", "table", table, "default").CombinedOutput()
 if err != nil { return fmt.Errorf("could not inspect dedicated route table: %s", strings.TrimSpace(string(out))) }
 route := strings.TrimSpace(string(out))
 if route != "" && !strings.Contains(route, "proto 186") {
  return fmt.Errorf("dedicated table %s contains a route not owned by Darkoob", table)
 }
 if !ruleExists {
  if err = runIP("-4", "rule", "add", "priority", priority, "fwmark", markText+"/0xffffffff", "lookup", table); err != nil { return err }
 }
 if err = runIP("-4", "route", "replace", "default", "via", peer, "dev", iface, "table", table, "proto", "186"); err != nil {
  if !ruleExists { _ = runIP("-4", "rule", "del", "priority", priority, "fwmark", markText+"/0xffffffff", "lookup", table) }
  return err
 }
 return nil
}

func removeInboundPolicyRoute(p map[string]any) error {
 _, _, mark, table, priority, err := validateInboundPolicyRoute(p)
 if err != nil { return err }
 markText := strconv.FormatUint(uint64(mark), 10)
 out, err := exec.Command("ip", "-4", "route", "show", "table", table, "default").CombinedOutput()
 if err != nil { return fmt.Errorf("could not inspect dedicated route table during removal: %s", strings.TrimSpace(string(out))) }
 route := strings.TrimSpace(string(out))
 if route != "" && !strings.Contains(route, "proto 186") {
  return fmt.Errorf("route table %s is not owned by Darkoob; refusing to alter it", table)
 }
 ruleExists, err := inspectInboundPolicyRule(priority, markText, table)
 if err != nil { return err }
 if route != "" {
  if err = runIP("-4", "route", "del", "default", "table", table, "proto", "186"); err != nil { return err }
 }
 if ruleExists {
  if err = runIP("-4", "rule", "del", "priority", priority, "fwmark", markText+"/0xffffffff", "lookup", table); err != nil { return err }
 }
 return nil
}
