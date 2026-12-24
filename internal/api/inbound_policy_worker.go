package api

import (
 "encoding/json"
 "errors"
 "fmt"
 "strings"
)

func hasManagedXrayInboundPolicy(raw []byte,inboundTag string,mark uint32) error {
 config,err:=decodeXrayConfig(raw);if err!=nil{return err}
 outbound,_,err:=managedXrayPolicyObjects(inboundTag,mark);if err!=nil{return err}
 outboundTag:=outbound["tag"].(string)
 outboundCount:=0
 for _,item:=range config["outbounds"].([]any) {
  existing,ok:=item.(map[string]any);if !ok{return errors.New("running Xray outbounds contains an invalid entry")}
  if existing["tag"]!=outboundTag{continue}
  outboundCount++
  if existing["protocol"]!="freedom"{return errors.New("running Xray outbound protocol does not match the managed policy")}
  stream,_:=existing["streamSettings"].(map[string]any);sockopt,_:=stream["sockopt"].(map[string]any)
  if fmt.Sprint(sockopt["mark"])!=fmt.Sprint(mark){return errors.New("running Xray outbound socket mark does not match the managed policy")}
 }
 if outboundCount!=1{return fmt.Errorf("expected exactly one managed Xray outbound, found %d",outboundCount)}
 rules:=config["routing"].(map[string]any)["rules"].([]any)
 managedRuleIndex:=-1
 managedRuleCount:=0
 for i,item:=range rules {
  existing,ok:=item.(map[string]any);if !ok{return errors.New("running Xray routing contains an invalid rule")}
  if existing["type"]!="field"||existing["outboundTag"]!=outboundTag{continue}
  tags,_:=existing["inboundTag"].([]any)
  for _,tag:=range tags{if tag==inboundTag{managedRuleCount++;managedRuleIndex=i}}
 }
 if managedRuleCount!=1{return fmt.Errorf("expected exactly one managed inbound routing rule, found %d",managedRuleCount)}
 // The managed rule is inserted at the top. A preceding rule that can match
 // this inbound may shadow it, so report drift rather than claim the policy works.
 for i:=0;i<managedRuleIndex;i++ {
  earlier:=rules[i].(map[string]any)
  if earlier["type"]!="field"{continue}
  tags,hasInboundFilter:=earlier["inboundTag"].([]any)
  if !hasInboundFilter{return errors.New("managed inbound routing rule is shadowed by a preceding rule without an inboundTag filter")}
  for _,tag:=range tags{if tag==inboundTag{return errors.New("managed inbound routing rule is shadowed by a preceding rule for the same inbound")}}
 }
 return nil
}

func inboundPolicyError(result []byte) string {
 var fields map[string]any
 if json.Unmarshal(result,&fields)==nil {
  if message,ok:=fields["error"].(string);ok&&strings.TrimSpace(message)!="" { return strings.TrimSpace(message) }
 }
 return "Agent could not apply the inbound policy route"
}

func managedXrayPolicyAbsent(raw []byte,inboundTag string,mark uint32) error {
 config,err:=decodeXrayConfig(raw);if err!=nil{return err}
 outbound,rule,err:=managedXrayPolicyObjects(inboundTag,mark);if err!=nil{return err}
 outboundTag:=outbound["tag"]
 for _,item:=range config["outbounds"].([]any) {
  existing,ok:=item.(map[string]any);if !ok{return errors.New("running Xray outbounds contains an invalid entry")}
  if existing["tag"]==outboundTag{return errors.New("managed outbound is still present in running Xray config")}
 }
 for _,item:=range config["routing"].(map[string]any)["rules"].([]any) {
  existing,ok:=item.(map[string]any);if !ok{return errors.New("running Xray routing contains an invalid rule")}
  if jsonEqual(existing,rule){return errors.New("managed inbound routing rule is still present in running Xray config")}
  tags,_:=existing["inboundTag"].([]any)
  for _,tag:=range tags{if tag==inboundTag&&existing["outboundTag"]==outboundTag{return errors.New("a non-identical rule still references the managed outbound")}}
 }
 return nil
}
