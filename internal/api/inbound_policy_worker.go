package api

import (
 "bytes"
 "encoding/json"
 "errors"
 "fmt"
 "strings"
)

func hasManagedXrayInboundPolicy(raw []byte,inboundTag string,mark uint32) error {
 config,err:=decodeXrayConfig(raw);if err!=nil{return err}
 outbound,rule,err:=managedXrayPolicyObjects(inboundTag,mark);if err!=nil{return err}
 outboundFound,ruleFound:=false,false
 for _,item:=range config["outbounds"].([]any) {
  existing,ok:=item.(map[string]any);if !ok{return errors.New("running Xray outbounds contains an invalid entry")}
  if existing["tag"]==outbound["tag"] {
   if !jsonEqual(existing,outbound){return errors.New("running Xray outbound does not match the managed policy")}
   outboundFound=true
  }
 }
 for _,item:=range config["routing"].(map[string]any)["rules"].([]any) {
  existing,ok:=item.(map[string]any);if !ok{return errors.New("running Xray routing contains an invalid rule")}
  if jsonEqual(existing,rule){ruleFound=true}
 }
 if !outboundFound||!ruleFound{return fmt.Errorf("running Xray config is missing the managed inbound route objects")}
 return nil
}

func restoreXrayTemplate(clientTemplate []byte,updatedTemplate []byte) bool {
 return !bytes.Equal(clientTemplate,updatedTemplate)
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
