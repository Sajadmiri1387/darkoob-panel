package main

import (
 "encoding/json"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "strings"
)

type inboundPolicyLocalState struct {
 Mark uint32 `json:"mark"`
 Primary inboundPolicyPath `json:"primary"`
 Backups []inboundPolicyPath `json:"backups"`
 ActiveTunnelID string `json:"active_tunnel_id"`
 PrimaryRecoveryCount int `json:"primary_recovery_count"`
}

type inboundPolicyLocalStateFile struct {
 Version int `json:"version"`
 Policies []inboundPolicyLocalState `json:"policies"`
}

func inboundPolicyStatePath() string {
 dir:=strings.TrimSpace(os.Getenv("DARKOOB_AGENT_STATE_DIR"))
 if dir=="" { dir="/var/lib/darkoob-agent" }
 return filepath.Join(dir,"inbound-policy-state.json")
}

func loadInboundPolicyLocalStates() (inboundPolicyLocalStateFile,error) {
 var state inboundPolicyLocalStateFile
 raw,err:=os.ReadFile(inboundPolicyStatePath())
 if errors.Is(err,os.ErrNotExist) { return inboundPolicyLocalStateFile{Version:1,Policies:[]inboundPolicyLocalState{}},nil }
 if err!=nil{return state,err}
 if err=json.Unmarshal(raw,&state);err!=nil{return state,fmt.Errorf("inbound policy state file is invalid: %w",err)}
 if state.Version!=1{return state,fmt.Errorf("unsupported inbound policy state version %d",state.Version)}
 if state.Policies==nil{state.Policies=[]inboundPolicyLocalState{}}
 return state,nil
}

func writeInboundPolicyLocalStates(state inboundPolicyLocalStateFile) error {
 path:=inboundPolicyStatePath()
 dir:=filepath.Dir(path)
 if err:=os.MkdirAll(dir,0700);err!=nil{return fmt.Errorf("create Agent state directory: %w",err)}
 raw,err:=json.MarshalIndent(state,"","  ");if err!=nil{return err}
 tmp,err:=os.CreateTemp(dir,".inbound-policy-state-*");if err!=nil{return err}
 tmpName:=tmp.Name()
 cleanup:=func(){_ = os.Remove(tmpName)}
 if err=tmp.Chmod(0600);err!=nil{tmp.Close();cleanup();return err}
 if _,err=tmp.Write(raw);err!=nil{tmp.Close();cleanup();return err}
 if err=tmp.Sync();err!=nil{tmp.Close();cleanup();return err}
 if err=tmp.Close();err!=nil{cleanup();return err}
 if err=os.Rename(tmpName,path);err!=nil{cleanup();return err}
 if err=os.Chmod(path,0600);err!=nil{return err}
 return nil
}

func saveInboundPolicyLocalState(item inboundPolicyLocalState) error {
 if item.Mark<inboundPolicyMarkMin||item.Mark>inboundPolicyMarkMax{return fmt.Errorf("invalid fwmark in local Agent policy state")}
 if err:=validateInboundPolicyPath(item.Primary);err!=nil{return fmt.Errorf("invalid primary path in local Agent state: %w",err)}
 if item.PrimaryRecoveryCount<0||item.PrimaryRecoveryCount>=inboundPolicyPrimaryRecoveryChecks{return fmt.Errorf("invalid primary recovery counter")}
 if len(item.Backups)>3{return fmt.Errorf("too many backup paths in local Agent state")}
 seen:=map[string]bool{item.Primary.TunnelID:true}
 for _,backup:=range item.Backups{if err:=validateInboundPolicyPath(backup);err!=nil{return err};if seen[backup.TunnelID]{return fmt.Errorf("duplicate tunnel in local Agent state")};seen[backup.TunnelID]=true}
 if item.ActiveTunnelID!=""&&!seen[item.ActiveTunnelID]{return fmt.Errorf("active tunnel is not present in the local policy paths")}
 state,err:=loadInboundPolicyLocalStates();if err!=nil{return err}
 replaced:=false
 for i:=range state.Policies{if state.Policies[i].Mark==item.Mark{state.Policies[i]=item;replaced=true;break}}
 if !replaced{state.Policies=append(state.Policies,item)}
 return writeInboundPolicyLocalStates(state)
}

func removeInboundPolicyLocalState(mark uint32) error {
 state,err:=loadInboundPolicyLocalStates();if err!=nil{return err}
 kept:=make([]inboundPolicyLocalState,0,len(state.Policies))
 for _,item:=range state.Policies{if item.Mark!=mark{kept=append(kept,item)}}
 state.Policies=kept
 return writeInboundPolicyLocalStates(state)
}

func restoreInboundPolicyRouteGuards() error {
 state,err:=loadInboundPolicyLocalStates();if err!=nil{return err}
 for _,item:=range state.Policies{
  if err=validateInboundPolicyPath(item.Primary);err!=nil{return fmt.Errorf("invalid persisted primary path for mark %d: %w",item.Mark,err)}
  payload:=map[string]any{"interface":item.Primary.Interface,"peer_ip":item.Primary.PeerIP,"fwmark":float64(item.Mark)}
  _,_,mark,table,priority,err:=validateInboundPolicyRoute(payload);if err!=nil{return fmt.Errorf("policy mark %d: %w",item.Mark,err)}
  if _,err=inspectInboundPolicyTable(table);err!=nil{return fmt.Errorf("policy mark %d table ownership check: %w",item.Mark,err)}
  if err=runIP("-4","route","flush","table",table,"proto","186");err!=nil{return fmt.Errorf("policy mark %d owned route flush: %w",item.Mark,err)}
  if err=runIP("-4","route","replace","unreachable","default","table",table,"proto","186");err!=nil{return fmt.Errorf("policy mark %d fail-closed route restore: %w",item.Mark,err)}
  exists,err:=inspectInboundPolicyRule(priority,fmt.Sprint(mark),table);if err!=nil{return fmt.Errorf("policy mark %d rule ownership check: %w",item.Mark,err)}
  if !exists{if err=runIP("-4","rule","add","priority",priority,"fwmark",fmt.Sprint(mark)+"/0xffffffff","lookup",table);err!=nil{return fmt.Errorf("policy mark %d rule restore: %w",item.Mark,err)}}
 }
 return nil
}
