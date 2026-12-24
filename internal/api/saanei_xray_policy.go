package api

import (
 "bytes"
 "encoding/json"
 "errors"
 "fmt"
 "strings"
)

func decodeXrayConfig(raw []byte) (map[string]any, error) {
 var config map[string]any
 if err := json.Unmarshal(raw, &config); err != nil || config == nil {
  return nil, errors.New("Xray config must be a JSON object")
 }
 if _, ok := config["inbounds"].([]any); !ok { return nil, errors.New("Xray config has no valid inbounds array") }
 if _, ok := config["outbounds"].([]any); !ok { return nil, errors.New("Xray config has no valid outbounds array") }
 routing, ok := config["routing"].(map[string]any)
 if !ok { return nil, errors.New("Xray config has no valid routing object") }
 if _, ok := routing["rules"].([]any); !ok { return nil, errors.New("Xray config has no valid routing rules array") }
 return config, nil
}

func managedXrayPolicyObjects(inboundTag string, mark uint32) (map[string]any, map[string]any, error) {
 inboundTag = strings.TrimSpace(inboundTag)
 if inboundTag == "" || len(inboundTag) > 128 || strings.ContainsAny(inboundTag, "\r\n\x00") {
  return nil, nil, errors.New("inbound tag is invalid")
 }
 if mark < 0xD000 || mark > 0xD0FF { return nil, nil, errors.New("fwmark is outside Darkoob's reserved range") }
 outboundTag := fmt.Sprintf("darkoob-egress-%04x", mark)
 outbound := map[string]any{
  "tag": outboundTag,
  "protocol": "freedom",
  "settings": map[string]any{"domainStrategy":"AsIs"},
  "streamSettings": map[string]any{"sockopt":map[string]any{"mark":mark}},
 }
 rule := map[string]any{"type":"field","inboundTag":[]any{inboundTag},"outboundTag":outboundTag}
 return outbound, rule, nil
}

func jsonEqual(a, b any) bool {
 aa, errA := json.Marshal(a); bb, errB := json.Marshal(b)
 return errA == nil && errB == nil && bytes.Equal(aa, bb)
}

// addManagedXrayInboundPolicy prepends an exact-match inbound rule so a broad
// catch-all cannot shadow it. It refuses to overwrite user rules or tag collisions.
func addManagedXrayInboundPolicy(raw []byte, inboundTag string, mark uint32) ([]byte, error) {
 config, err := decodeXrayConfig(raw); if err != nil { return nil, err }
 outbound, rule, err := managedXrayPolicyObjects(inboundTag, mark); if err != nil { return nil, err }
 inboundExists := false
 for _, item := range config["inbounds"].([]any) { inbound, ok := item.(map[string]any); if !ok { return nil, errors.New("Xray inbounds contains an invalid entry") }; if inbound["tag"] == strings.TrimSpace(inboundTag) { inboundExists = true } }
 if !inboundExists { return nil, errors.New("inbound tag does not exist in the current Xray config") }
 outbounds := config["outbounds"].([]any)
 outboundTag := outbound["tag"].(string)
 outboundFound := false
 for _, item := range outbounds {
  existing, ok := item.(map[string]any); if !ok { return nil, errors.New("Xray outbounds contains an invalid entry") }
  if existing["tag"] == outboundTag {
   if !jsonEqual(existing, outbound) { return nil, errors.New("managed outbound tag is already used by a different Xray outbound") }
   outboundFound = true
  }
 }
 routing := config["routing"].(map[string]any)
 rules := routing["rules"].([]any)
 ruleFound := false
 for _, item := range rules {
  existing, ok := item.(map[string]any); if !ok { return nil, errors.New("Xray routing contains an invalid rule") }
  tags, _ := existing["inboundTag"].([]any)
  for _, tag := range tags {
   if tag == inboundTag {
    if !jsonEqual(existing, rule) { return nil, errors.New("inbound already has a user-managed routing rule; refusing to override it") }
    ruleFound = true
   }
  }
 }
 if !outboundFound { config["outbounds"] = append(outbounds, outbound) }
 if !ruleFound { routing["rules"] = append([]any{rule}, rules...) }
 return json.Marshal(config)
}

func removeManagedXrayInboundPolicy(raw []byte, inboundTag string, mark uint32) ([]byte, error) {
 config, err := decodeXrayConfig(raw); if err != nil { return nil, err }
 outbound, rule, err := managedXrayPolicyObjects(inboundTag, mark); if err != nil { return nil, err }
 outboundTag := outbound["tag"].(string)
 outbounds := config["outbounds"].([]any)
 keptOutbounds := make([]any, 0, len(outbounds))
 for _, item := range outbounds {
  existing, ok := item.(map[string]any); if !ok { return nil, errors.New("Xray outbounds contains an invalid entry") }
  if existing["tag"] == outboundTag {
   if !jsonEqual(existing, outbound) { return nil, errors.New("refusing to remove an outbound not owned by Darkoob") }
   continue
  }
  keptOutbounds = append(keptOutbounds, item)
 }
 routing := config["routing"].(map[string]any)
 rules := routing["rules"].([]any)
 keptRules := make([]any, 0, len(rules))
 for _, item := range rules {
  existing, ok := item.(map[string]any); if !ok { return nil, errors.New("Xray routing contains an invalid rule") }
  if jsonEqual(existing, rule) { continue }
  tags, _ := existing["inboundTag"].([]any)
  for _, tag := range tags { if tag == inboundTag && existing["outboundTag"] == outboundTag { return nil, errors.New("refusing to remove a non-identical rule using the managed outbound") } }
  keptRules = append(keptRules, item)
 }
 config["outbounds"] = keptOutbounds
 routing["rules"] = keptRules
 return json.Marshal(config)
}
