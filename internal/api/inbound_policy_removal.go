package api

import (
 "context"
 "encoding/json"
 "database/sql"
 "errors"
 "net/http"
 "time"
)

func (s *Server) processNextInboundPolicyRemoval(ctx context.Context) error {
 if _,err:=s.db.ExecContext(ctx,`UPDATE saanei_inbound_policies SET xray_status='remove_queued',updated_at=now() WHERE state='removing' AND agent_status='installed' AND xray_status='removing' AND updated_at<now()-interval '5 minutes'`);err!=nil{return err}
 var id,panelID,inboundTag string;var mark int64
 err:=s.db.QueryRowContext(ctx,`WITH candidate AS (
  SELECT id FROM saanei_inbound_policies WHERE state='removing' AND agent_status='installed' AND xray_status='remove_queued'
  ORDER BY updated_at LIMIT 1 FOR UPDATE SKIP LOCKED
 )
 UPDATE saanei_inbound_policies p SET xray_status='removing',updated_at=now()
 FROM candidate WHERE p.id=candidate.id
 RETURNING p.id::text,p.panel_id::text,p.inbound_tag,p.fwmark`).Scan(&id,&panelID,&inboundTag,&mark)
 if err==sql.ErrNoRows{return nil};if err!=nil{return err}
 return s.removeXrayForInboundPolicy(ctx,id,panelID,inboundTag,uint32(mark))
}

func (s *Server) removeXrayForInboundPolicy(ctx context.Context,policyID,panelID,inboundTag string,mark uint32) error {
 var base,username,authMode string;var encrypted []byte
 if err:=s.db.QueryRowContext(ctx,`SELECT base_url,username,auth_mode,password_ciphertext FROM saanei_panels WHERE id=$1::uuid`,panelID).Scan(&base,&username,&authMode,&encrypted);err!=nil{return s.restorePolicyAfterXrayRemovalFailure(ctx,policyID,errors.New("Saanei panel connection is unavailable"),nil,"",false)}
 secret,err:=s.decryptSaaneiSecret(encrypted);if err!=nil{return s.restorePolicyAfterXrayRemovalFailure(ctx,policyID,errors.New("could not decrypt Saanei credentials"),nil,"",false)}
 client,csrf,err:=saaneiAuthenticatedClient(ctx,base,username,secret,authMode);if err!=nil{return s.restorePolicyAfterXrayRemovalFailure(ctx,policyID,err,nil,"",false)}
 template,err:=saaneiXrayTemplateRequest(ctx,client,base,csrf);if err!=nil{return s.restorePolicyAfterXrayRemovalFailure(ctx,policyID,err,nil,"",false)}
 updated,err:=removeManagedXrayInboundPolicy([]byte(template.Setting),inboundTag,mark);if err!=nil{return s.restorePolicyAfterXrayRemovalFailure(ctx,policyID,err,nil,"",false)}
 if err=saaneiSaveXrayTemplate(ctx,client,base,csrf,string(updated),template.OutboundTestURL);err!=nil{return s.restorePolicyAfterXrayRemovalFailure(ctx,policyID,err,[]byte(template.Setting),template.OutboundTestURL,true)}
 if err=saaneiRestartXray(ctx,client,base,csrf);err!=nil{return s.restorePolicyAfterXrayRemovalFailure(ctx,policyID,err,[]byte(template.Setting),template.OutboundTestURL,true)}
 runtime,err:=saaneiRunningXrayConfig(ctx,client,base,csrf);if err==nil{err=managedXrayPolicyAbsent(runtime,inboundTag,mark)}
 if err!=nil{return s.restorePolicyAfterXrayRemovalFailure(ctx,policyID,err,[]byte(template.Setting),template.OutboundTestURL,true)}
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 var nodeID string;var payload []byte
 if err=tx.QueryRowContext(ctx,`SELECT node_id FROM saanei_inbound_policies WHERE id=$1::uuid FOR UPDATE`,policyID).Scan(&nodeID);err!=nil{return err}
 if err=tx.QueryRowContext(ctx,`SELECT payload FROM node_commands WHERE command_type='inbound_policy_route_apply' AND payload->>'policy_id'=$1 ORDER BY id DESC LIMIT 1`,policyID).Scan(&payload);err!=nil{return err}
 var routePayload map[string]any
 if json.Unmarshal(payload,&routePayload)!=nil{return errors.New("stored Agent route payload is invalid")}
 routePayload["delete_policy"]=true
 payload,_=json.Marshal(routePayload)
 if _,err=tx.ExecContext(ctx,`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'inbound_policy_route_remove',$2::jsonb,'queued',now()+interval '3 minutes')`,nodeID,string(payload));err!=nil{return err}
 if _,err=tx.ExecContext(ctx,`UPDATE saanei_inbound_policies SET xray_status='removed',agent_status='cleanup_queued',updated_at=now() WHERE id=$1::uuid AND state='removing'`,policyID);err!=nil{return err}
 return tx.Commit()
}

func (s *Server) restorePolicyAfterXrayRemovalFailure(ctx context.Context,policyID string,cause error,originalTemplate []byte,originalTestURL string,restore bool) error {
 if !restore||len(originalTemplate)==0 {
  _,_=s.db.ExecContext(ctx,`UPDATE saanei_inbound_policies SET state='active',xray_status='active',agent_status='installed',last_error=$2,updated_at=now() WHERE id=$1::uuid AND state='removing'`,policyID,cause.Error())
  return cause
 }
 var base,username,authMode string;var encrypted []byte
 if err:=s.db.QueryRowContext(ctx,`SELECT c.base_url,c.username,c.auth_mode,c.password_ciphertext FROM saanei_inbound_policies p JOIN saanei_panels c ON c.id=p.panel_id WHERE p.id=$1::uuid`,policyID).Scan(&base,&username,&authMode,&encrypted);err!=nil {
  _,_=s.db.ExecContext(ctx,`UPDATE saanei_inbound_policies SET state='degraded',xray_status='rollback_failed',last_error=$2,updated_at=now() WHERE id=$1::uuid`,policyID,cause.Error()+"; original Xray config could not be restored")
  return cause
 }
 secret,err:=s.decryptSaaneiSecret(encrypted);if err==nil {
  var client *http.Client;var csrf string
  client,csrf,err=saaneiAuthenticatedClient(ctx,base,username,secret,authMode)
  if err==nil{err=saaneiSaveXrayTemplate(ctx,client,base,csrf,string(originalTemplate),originalTestURL)}
  if err==nil{err=saaneiRestartXray(ctx,client,base,csrf)}
 }
 if err!=nil {
  _,_=s.db.ExecContext(ctx,`UPDATE saanei_inbound_policies SET state='degraded',xray_status='rollback_failed',last_error=$2,updated_at=now() WHERE id=$1::uuid`,policyID,cause.Error()+"; original Xray config could not be restored: "+err.Error())
  return cause
 }
 _,_=s.db.ExecContext(ctx,`UPDATE saanei_inbound_policies SET state='active',xray_status='active',agent_status='installed',last_error=$2,updated_at=now() WHERE id=$1::uuid AND state='removing'`,policyID,cause.Error())
 return cause
}
