package api

import (
 "context"
 "database/sql"
 "errors"
 "fmt"
)

type inboundPolicyXrayCheck struct {
 ID string
 PanelID string
 InboundTag string
 Mark int64
}

func (s *Server) reconcileActiveInboundPolicyXray(ctx context.Context) error {
 tx,err:=s.db.BeginTx(ctx,nil)
 if err!=nil{return err}
 rows,err:=tx.QueryContext(ctx,"WITH candidate AS (SELECT id FROM saanei_inbound_policies WHERE state='active' AND mode='gre' AND next_xray_check_at<=now() ORDER BY next_xray_check_at LIMIT 5 FOR UPDATE SKIP LOCKED) UPDATE saanei_inbound_policies p SET next_xray_check_at=now()+interval '5 minutes' FROM candidate WHERE p.id=candidate.id RETURNING p.id::text,p.panel_id::text,p.inbound_tag,p.fwmark")
 if err!=nil{tx.Rollback();return err}
 candidates:=make([]inboundPolicyXrayCheck,0,5)
 for rows.Next(){var item inboundPolicyXrayCheck;if err=rows.Scan(&item.ID,&item.PanelID,&item.InboundTag,&item.Mark);err!=nil{rows.Close();tx.Rollback();return err};candidates=append(candidates,item)}
 if err=rows.Err();err!=nil{rows.Close();tx.Rollback();return err}
 rows.Close()
 if err=tx.Commit();err!=nil{return err}
 for _,item:=range candidates {
  drift,checkErr:=s.verifyInboundPolicyXray(ctx,item.PanelID,item.InboundTag,uint32(item.Mark))
  status:="verified"
  message:=""
  delay:="5 minutes"
  if checkErr!=nil {
   message=checkErr.Error()
   if drift {status="drift"} else {status="check_failed";delay="1 minute"}
  }
  _,err=s.db.ExecContext(ctx,"UPDATE saanei_inbound_policies SET xray_status=$2,xray_error=$3,last_xray_check_at=now(),next_xray_check_at=now()+$4::interval,updated_at=now() WHERE id=$1::uuid AND state='active' AND mode='gre'",item.ID,status,message,delay)
  if err!=nil{return fmt.Errorf("save Xray policy health for %s: %w",item.ID,err)}
 }
 return nil
}

func (s *Server) verifyInboundPolicyXray(ctx context.Context,panelID,inboundTag string,mark uint32)(bool,error) {
 var base,username,authMode string
 var encrypted []byte
 if err:=s.db.QueryRowContext(ctx,"SELECT base_url,username,auth_mode,password_ciphertext FROM saanei_panels WHERE id=$1::uuid",panelID).Scan(&base,&username,&authMode,&encrypted);err!=nil{return false,errors.New("Saanei panel connection is unavailable for Xray drift check")}
 secret,err:=s.decryptSaaneiSecret(encrypted)
 if err!=nil{return false,errors.New("could not decrypt Saanei credentials for Xray drift check")}
 client,csrf,err:=saaneiAuthenticatedClient(ctx,base,username,secret,authMode)
 if err!=nil{return false,fmt.Errorf("Saanei authentication failed during Xray drift check: %w",err)}
 template,err:=saaneiXrayTemplateRequest(ctx,client,base,csrf)
 if err!=nil{return false,err}
 if !containsTag(template.InboundTags,inboundTag){return true,fmt.Errorf("Xray policy drift: inbound tag %q is no longer present in the saved Saanei template",inboundTag)}
 if err=hasManagedXrayInboundPolicy([]byte(template.Setting),inboundTag,mark);err!=nil{return true,fmt.Errorf("Xray policy drift in saved template: %w",err)}
 runtime,err:=saaneiRunningXrayConfig(ctx,client,base,csrf)
 if err!=nil{return false,err}
 if err=hasManagedXrayInboundPolicy(runtime,inboundTag,mark);err!=nil{return true,fmt.Errorf("Xray policy drift in running config: %w",err)}
 return false,nil
}

var _ = sql.ErrNoRows
