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

// routeTableIsDarkoobOwned validates every route in the reserved table. Looking
// only at the default route would allow an unrelated prefix route to be hidden
// in the same table and later affected by a policy rule.
func routeTableIsDarkoobOwned(output string) error {
 for _, line := range strings.Split(output, "\n") {
  fields := strings.Fields(strings.TrimSpace(line))
  if len(fields) == 0 { continue }
  owned := false
  for i := 0; i+1 < len(fields); i++ {
   if fields[i] == "proto" && fields[i+1] == "186" { owned = true; break }
  }
  if !owned {
   return fmt.Errorf("routing table contains a route not owned by Darkoob: %s", strings.TrimSpace(line))
  }
 }
 return nil
}

func inspectInboundPolicyRule(priority, mark, table string) (bool, error) {
 out, err := exec.Command("ip", "-4", "rule", "show").CombinedOutput()
 if err != nil { return false, fmt.Errorf("could not inspect policy rules: %s", strings.TrimSpace(string(out))) }
 parsedMark, parseErr := strconv.ParseUint(mark, 10, 32)
 if parseErr != nil { return false, fmt.Errorf("invalid fwmark during rule inspection") }
 expected := []string{"fwmark", fmt.Sprintf("0x%x/0xffffffff", parsedMark), "lookup", table}
 for _, line := range strings.Split(string(out), "\n") {
  fields := strings.Fields(strings.TrimSpace(line))
  if len(fields) == 0 || !strings.HasPrefix(fields[0], priority+":") { continue }
  found := false
  for i := 1; i+len(expected) <= len(fields); i++ {
   match := true
   for j := range expected { if fields[i+j] != expected[j] { match = false; break } }
   if match { found = true; break }
  }
  if found { return true, nil }
  return false, fmt.Errorf("policy rule priority %s is occupied; refusing to overwrite it", priority)
 }
 return false, nil
}

func inspectInboundPolicyTable(table string) (string, error) {
 out, err := exec.Command("ip", "-4", "route", "show", "table", table).CombinedOutput()
 if err != nil { return "", fmt.Errorf("could not inspect dedicated route table: %s", strings.TrimSpace(string(out))) }
 route := strings.TrimSpace(string(out))
 if route != "" {
  if err := routeTableIsDarkoobOwned(route); err != nil {
   return "", fmt.Errorf("dedicated table %s: %w", table, err)
  }
 }
 return route, nil
}

func applyInboundPolicyRoute(p map[string]any) error {
 iface, peer, mark, table, priority, err := validateInboundPolicyRoute(p)
 if err != nil { return err }
 if err = runIP("link", "show", "dev", iface); err != nil { return fmt.Errorf("GRE interface is not available: %w", err) }
 markText := strconv.FormatUint(uint64(mark), 10)
 ruleExists, err := inspectInboundPolicyRule(priority, markText, table)
 if err != nil { return err }
 if _, err = inspectInboundPolicyTable(table); err != nil { return err }
 localState:=inboundPolicyLocalState{Mark:mark,Primary:inboundPolicyPath{TunnelID:stringField(p,"tunnel_id"),Interface:iface,PeerIP:peer},ActiveTunnelID:stringField(p,"tunnel_id")}
 if localState.Primary.TunnelID=="" { localState.Primary.TunnelID=fmt.Sprintf("mark-%04x",mark);localState.ActiveTunnelID=localState.Primary.TunnelID }
 if err=saveInboundPolicyLocalState(localState);err!=nil{return fmt.Errorf("persist local fail-closed policy state: %w",err)}
 if !ruleExists {
  if err = runIP("-4", "rule", "add", "priority", priority, "fwmark", markText+"/0xffffffff", "lookup", table); err != nil { _=removeInboundPolicyLocalState(mark);return err }
 }
 if err = runIP("-4", "route", "replace", "default", "via", peer, "dev", iface, "table", table, "proto", "186"); err != nil {
  if !ruleExists { _ = runIP("-4", "rule", "del", "priority", priority, "fwmark", markText+"/0xffffffff", "lookup", table);_=removeInboundPolicyLocalState(mark) } else if guardErr:=runIP("-4","route","replace","unreachable","default","table",table,"proto","186");guardErr!=nil{return fmt.Errorf("route apply failed and fail-closed guard could not be installed: %v; guard error: %w",err,guardErr)}
  return err
 }
 return nil
}

func removeInboundPolicyRoute(p map[string]any) error {
 _, _, mark, table, priority, err := validateInboundPolicyRoute(p)
 if err != nil { return err }
 markText := strconv.FormatUint(uint64(mark), 10)
 route, err := inspectInboundPolicyTable(table)
 if err != nil { return err }
 ruleExists, err := inspectInboundPolicyRule(priority, markText, table)
 if err != nil { return err }
 if strings.TrimSpace(route) != "" {
  if err = runIP("-4", "route", "flush", "table", table, "proto", "186"); err != nil { return err }
 }
 if ruleExists {
  if err = runIP("-4", "rule", "del", "priority", priority, "fwmark", markText+"/0xffffffff", "lookup", table); err != nil { return err }
 }
 if err=removeInboundPolicyLocalState(mark);err!=nil{return fmt.Errorf("remove local fail-closed policy state: %w",err)}
 return nil
}
