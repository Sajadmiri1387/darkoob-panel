package api

import (
 "encoding/json"
 "net/http"
 "strings"
 "time"

 "golang.org/x/crypto/bcrypt"
)

type partnerProfile struct {
 UserID string `json:"user_id"`
 Email string `json:"email"`
 DisplayName string `json:"display_name"`
 Enabled bool `json:"enabled"`
 MaxNodes int `json:"max_nodes"`
 MaxTunnels int `json:"max_tunnels"`
 CreditBalance string `json:"credit_balance"`
 CommissionBalance string `json:"commission_balance"`
 QuotaGB string `json:"quota_gb"`
 UsedGB string `json:"used_gb"`
 UserQuota int `json:"user_quota"`
 UsedUsers int `json:"used_users"`
 CreatedAt time.Time `json:"created_at"`
}

func (s *Server) listPartners(w http.ResponseWriter,r *http.Request) {
 w.Header().Set("Cache-Control","no-store")
 if !s.authorizedAdmin(r) { writeJSON(w,401,map[string]string{"error":"unauthorized"}); return }
 rows,err:=s.db.QueryContext(r.Context(),`SELECT u.id::text,u.email,p.display_name,p.enabled,p.max_nodes,p.max_tunnels,p.credit_balance::text,p.commission_balance::text,p.quota_gb::text,p.used_gb::text,p.user_quota,p.used_users,p.created_at FROM partner_profiles p JOIN users u ON u.id=p.user_id ORDER BY p.created_at DESC`)
 if err!=nil { writeJSON(w,500,map[string]string{"error":"could not load partner accounts"}); return }; defer rows.Close()
 items:=make([]partnerProfile,0)
 for rows.Next(){var p partnerProfile;if err=rows.Scan(&p.UserID,&p.Email,&p.DisplayName,&p.Enabled,&p.MaxNodes,&p.MaxTunnels,&p.CreditBalance,&p.CommissionBalance,&p.QuotaGB,&p.UsedGB,&p.UserQuota,&p.UsedUsers,&p.CreatedAt);err!=nil{writeJSON(w,500,map[string]string{"error":"could not read partner accounts"});return};items=append(items,p)}
 if err=rows.Err();err!=nil{writeJSON(w,500,map[string]string{"error":"could not read partner accounts"});return}
 writeJSON(w,200,map[string]any{"items":items})
}

func (s *Server) createPartner(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedAdmin(r) { writeJSON(w,401,map[string]string{"error":"unauthorized"}); return }
 var q struct { Email string `json:"email"`; Password string `json:"password"`; DisplayName string `json:"display_name"`; MaxNodes int `json:"max_nodes"`; MaxTunnels int `json:"max_tunnels"`; CreditBalance string `json:"credit_balance"`; QuotaGB string `json:"quota_gb"`; UserQuota int `json:"user_quota"` }
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16*1024)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 q.Email=strings.ToLower(strings.TrimSpace(q.Email));q.DisplayName=strings.TrimSpace(q.DisplayName)
 if !strings.Contains(q.Email,"@")||len(q.Email)>254||len(q.Password)<14||len(q.Password)>1024||q.DisplayName==""||len([]rune(q.DisplayName))>100||q.MaxNodes<0||q.MaxNodes>10000||q.MaxTunnels<0||q.MaxTunnels>10000 {
  writeJSON(w,400,map[string]string{"error":"email, display name, a password of at least 14 characters and valid quotas are required"});return
 }
 if q.CreditBalance=="" { q.CreditBalance="0" };if q.QuotaGB=="" { q.QuotaGB="0" };if !validPartnerMoney(q.CreditBalance)||!validPartnerMoney(q.QuotaGB)||q.UserQuota<0||q.UserQuota>100000{writeJSON(w,400,map[string]string{"error":"invalid initial credit balance"});return}
 hash,err:=bcrypt.GenerateFromPassword([]byte(q.Password),bcrypt.DefaultCost);if err!=nil{writeJSON(w,500,map[string]string{"error":"could not secure partner password"});return}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var id string
 err=tx.QueryRowContext(r.Context(),`INSERT INTO users(email,password_hash,role) VALUES($1,$2,'partner') RETURNING id::text`,q.Email,string(hash)).Scan(&id)
 if err!=nil{writeJSON(w,409,map[string]string{"error":"email already exists or account could not be created"});return}
 _,err=tx.ExecContext(r.Context(),`INSERT INTO partner_profiles(user_id,display_name,max_nodes,max_tunnels,credit_balance,quota_gb,user_quota) VALUES($1,$2,$3,$4,$5::numeric,$6::numeric,$7)`,id,q.DisplayName,q.MaxNodes,q.MaxTunnels,q.CreditBalance,q.QuotaGB,q.UserQuota)
 if err!=nil{writeJSON(w,400,map[string]string{"error":"invalid partner credit balance or profile"});return}
 if _,err=tx.ExecContext(r.Context(),`INSERT INTO partner_ledger(partner_user_id,entry_type,wallet_delta,commission_delta,wallet_balance_after,commission_balance_after,description) SELECT $1,'adjustment',$2::numeric,0,$2::numeric,0,'اعتبار اولیه حساب همکاری' WHERE $2::numeric<>0`,id,q.CreditBalance);err!=nil{writeJSON(w,500,map[string]string{"error":"could not record opening balance"});return}
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not commit partner account"});return}
 _,_=s.db.ExecContext(r.Context(),`INSERT INTO events(severity,event_type,payload) VALUES('info','partner.created',jsonb_build_object('partner_id',$1,'email',$2))`,id,q.Email)
 writeJSON(w,201,map[string]any{"user_id":id,"email":q.Email,"display_name":q.DisplayName,"enabled":true,"max_nodes":q.MaxNodes,"max_tunnels":q.MaxTunnels,"credit_balance":q.CreditBalance,"quota_gb":q.QuotaGB,"used_gb":"0","user_quota":q.UserQuota,"used_users":0})
}

func (s *Server) updatePartner(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedAdmin(r) { writeJSON(w,401,map[string]string{"error":"unauthorized"}); return }
 id:=r.PathValue("id")
 var q struct { DisplayName *string `json:"display_name"`; Enabled *bool `json:"enabled"`; MaxNodes *int `json:"max_nodes"`; MaxTunnels *int `json:"max_tunnels"`; CreditBalance *string `json:"credit_balance"`; QuotaGB *string `json:"quota_gb"`; UserQuota *int `json:"user_quota"`; Password string `json:"password"` }
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16*1024)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 if q.DisplayName==nil&&q.Enabled==nil&&q.MaxNodes==nil&&q.MaxTunnels==nil&&q.CreditBalance==nil&&q.QuotaGB==nil&&q.UserQuota==nil&&q.Password==""{writeJSON(w,400,map[string]string{"error":"no changes supplied"});return}
 if q.DisplayName!=nil { *q.DisplayName=strings.TrimSpace(*q.DisplayName);if *q.DisplayName==""||len([]rune(*q.DisplayName))>100{writeJSON(w,400,map[string]string{"error":"invalid display name"});return} }
 if q.MaxNodes!=nil&&(*q.MaxNodes<0||*q.MaxNodes>10000)||q.MaxTunnels!=nil&&(*q.MaxTunnels<0||*q.MaxTunnels>10000)||len(q.Password)>0&&len(q.Password)<14||q.CreditBalance!=nil&&!validPartnerMoney(*q.CreditBalance)||q.QuotaGB!=nil&&!validPartnerMoney(*q.QuotaGB)||q.UserQuota!=nil&&(*q.UserQuota<0||*q.UserQuota>100000) {writeJSON(w,400,map[string]string{"error":"invalid quota or password"});return}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var oldWallet,oldCommission string
 if err=tx.QueryRowContext(r.Context(),`SELECT credit_balance::text,commission_balance::text FROM partner_profiles WHERE user_id=$1 FOR UPDATE`,id).Scan(&oldWallet,&oldCommission);err!=nil{writeJSON(w,404,map[string]string{"error":"partner not found"});return}
 res,err:=tx.ExecContext(r.Context(),`UPDATE partner_profiles SET display_name=COALESCE($2,display_name),enabled=COALESCE($3,enabled),max_nodes=COALESCE($4,max_nodes),max_tunnels=COALESCE($5,max_tunnels),credit_balance=COALESCE($6::numeric,credit_balance),quota_gb=COALESCE($7::numeric,quota_gb),user_quota=COALESCE($8,user_quota),updated_at=now() WHERE user_id=$1`,id,q.DisplayName,q.Enabled,q.MaxNodes,q.MaxTunnels,q.CreditBalance,q.QuotaGB,q.UserQuota)
 if err!=nil{writeJSON(w,400,map[string]string{"error":"could not update partner profile"});return};n,_:=res.RowsAffected();if n==0{writeJSON(w,404,map[string]string{"error":"partner not found"});return}
 if q.Password!="" {hash,e:=bcrypt.GenerateFromPassword([]byte(q.Password),bcrypt.DefaultCost);if e!=nil{writeJSON(w,500,map[string]string{"error":"could not secure password"});return};if _,e=tx.ExecContext(r.Context(),`UPDATE users SET password_hash=$2 WHERE id=$1 AND role='partner'`,id,string(hash));e!=nil{writeJSON(w,500,map[string]string{"error":"could not update partner password"});return}}
 if q.CreditBalance!=nil {
  var delta string;var changed bool
  if e:=tx.QueryRowContext(r.Context(),`SELECT ($1::numeric-$2::numeric)::text,$1::numeric<>$2::numeric`,*q.CreditBalance,oldWallet).Scan(&delta,&changed);e!=nil{writeJSON(w,400,map[string]string{"error":"invalid credit balance"});return}
  if changed {if _,e:=tx.ExecContext(r.Context(),`INSERT INTO partner_ledger(partner_user_id,entry_type,wallet_delta,commission_delta,wallet_balance_after,commission_balance_after,description) VALUES($1,'adjustment',$2::numeric,0,$3::numeric,$4::numeric,'اصلاح اعتبار توسط مدیر')`,id,delta,*q.CreditBalance,oldCommission);e!=nil{writeJSON(w,500,map[string]string{"error":"could not record credit balance change"});return}}
 }
 if q.Password!="" {if _,e:=tx.ExecContext(r.Context(),`UPDATE admin_sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`,id);e!=nil{writeJSON(w,500,map[string]string{"error":"could not revoke partner sessions"});return}}
 if q.Enabled!=nil&&!*q.Enabled {if _,e:=tx.ExecContext(r.Context(),`UPDATE admin_sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`,id);e!=nil{writeJSON(w,500,map[string]string{"error":"could not revoke partner sessions"});return}}
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not commit partner update"});return}
 writeJSON(w,200,map[string]string{"status":"updated"})
}

func (s *Server) deletePartner(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedAdmin(r) { writeJSON(w,401,map[string]string{"error":"unauthorized"}); return }
 id:=r.PathValue("id")
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var exists bool
 if err=tx.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM partner_profiles WHERE user_id=$1)`,id).Scan(&exists);err!=nil||!exists{writeJSON(w,404,map[string]string{"error":"partner not found"});return}
 if _,err=tx.ExecContext(r.Context(),`UPDATE admin_sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`,id);err!=nil{writeJSON(w,500,map[string]string{"error":"could not revoke partner sessions"});return}
 if _,err=tx.ExecContext(r.Context(),`DELETE FROM users WHERE id=$1 AND role='partner'`,id);err!=nil{writeJSON(w,500,map[string]string{"error":"could not delete partner"});return}
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not commit partner deletion"});return}
 w.WriteHeader(http.StatusNoContent)
}

func (s *Server) partnerMe(w http.ResponseWriter,r *http.Request) {
 w.Header().Set("Cache-Control","no-store")
 user,ok:=s.sessionUser(r);if !ok||user.Role!="partner"{writeJSON(w,403,map[string]string{"error":"partner account required"});return}
 var p partnerProfile
 err:=s.db.QueryRowContext(r.Context(),`SELECT u.id::text,u.email,p.display_name,p.enabled,p.max_nodes,p.max_tunnels,p.credit_balance::text,p.commission_balance::text,p.quota_gb::text,p.used_gb::text,p.user_quota,p.used_users,p.created_at FROM partner_profiles p JOIN users u ON u.id=p.user_id WHERE u.id=$1`,user.ID).Scan(&p.UserID,&p.Email,&p.DisplayName,&p.Enabled,&p.MaxNodes,&p.MaxTunnels,&p.CreditBalance,&p.CommissionBalance,&p.QuotaGB,&p.UsedGB,&p.UserQuota,&p.UsedUsers,&p.CreatedAt)
 if err!=nil||!p.Enabled{writeJSON(w,403,map[string]string{"error":"partner account is disabled"});return}
 var assignedNodes,assignedTunnels,assignedPanels int
 _=s.db.QueryRowContext(r.Context(),`SELECT count(*) FILTER(WHERE resource_type='node'),count(*) FILTER(WHERE resource_type='tunnel'),count(*) FILTER(WHERE resource_type='saanei_panel') FROM partner_resource_access WHERE partner_user_id=$1`,user.ID).Scan(&assignedNodes,&assignedTunnels,&assignedPanels)
 writeJSON(w,200,map[string]any{"partner":p,"resources":map[string]int{"nodes":assignedNodes,"tunnels":assignedTunnels,"saanei_panels":assignedPanels}})
}

func (s *Server) setPartnerResources(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedAdmin(r) { writeJSON(w,401,map[string]string{"error":"unauthorized"}); return }
 id:=r.PathValue("id")
 var exists bool
 if err:=s.db.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM partner_profiles WHERE user_id=$1)`,id).Scan(&exists);err!=nil||!exists{writeJSON(w,404,map[string]string{"error":"partner not found"});return}
 var q struct { Nodes []string `json:"nodes"`; Tunnels []string `json:"tunnels"`; SaaneiPanels []string `json:"saanei_panels"` }
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,64*1024)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 if len(q.Nodes)+len(q.Tunnels)+len(q.SaaneiPanels)>500{writeJSON(w,400,map[string]string{"error":"too many assigned resources"});return}
 var maxNodes,maxTunnels int
 if err:=s.db.QueryRowContext(r.Context(),`SELECT max_nodes,max_tunnels FROM partner_profiles WHERE user_id=$1`,id).Scan(&maxNodes,&maxTunnels);err!=nil{writeJSON(w,404,map[string]string{"error":"partner not found"});return}
 if maxNodes>0&&len(q.Nodes)>maxNodes||maxTunnels>0&&len(q.Tunnels)>maxTunnels{writeJSON(w,400,map[string]string{"error":"resource assignments exceed this partner's quota"});return}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 if _,err=tx.ExecContext(r.Context(),`DELETE FROM partner_resource_access WHERE partner_user_id=$1`,id);err!=nil{writeJSON(w,500,map[string]string{"error":"could not clear old assignments"});return}
 add:=func(kind string,items []string,query string) error {
  for _,raw:=range items { value:=strings.TrimSpace(raw);if value==""||len(value)>128{return http.ErrBodyNotAllowed};var ok bool;if e:=tx.QueryRowContext(r.Context(),query,value).Scan(&ok);e!=nil||!ok{return http.ErrMissingFile};if _,e:=tx.ExecContext(r.Context(),`INSERT INTO partner_resource_access(partner_user_id,resource_type,resource_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`,id,kind,value);e!=nil{return e} }
  return nil
 }
 if err=add("node",q.Nodes,`SELECT EXISTS(SELECT 1 FROM nodes WHERE id=$1 AND status<>'disabled')`);err==nil{err=add("tunnel",q.Tunnels,`SELECT EXISTS(SELECT 1 FROM tunnels WHERE id=$1::uuid)`)};if err==nil{err=add("saanei_panel",q.SaaneiPanels,`SELECT EXISTS(SELECT 1 FROM saanei_panels WHERE id=$1::uuid)`)}
 if err!=nil{writeJSON(w,400,map[string]string{"error":"one or more assigned resources do not exist or have invalid identifiers"});return}
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not save resource assignments"});return}
 writeJSON(w,200,map[string]any{"status":"updated","nodes":len(q.Nodes),"tunnels":len(q.Tunnels),"saanei_panels":len(q.SaaneiPanels)})
}

func (s *Server) partnerResources(w http.ResponseWriter,r *http.Request) {
 user,ok:=s.sessionUser(r);if !ok||user.Role!="partner"{writeJSON(w,403,map[string]string{"error":"partner account required"});return}
 var enabled bool
 if err:=s.db.QueryRowContext(r.Context(),`SELECT enabled FROM partner_profiles WHERE user_id=$1`,user.ID).Scan(&enabled);err!=nil||!enabled{writeJSON(w,403,map[string]string{"error":"partner account is disabled"});return}
 rows,err:=s.db.QueryContext(r.Context(),`SELECT resource_type,resource_id FROM partner_resource_access WHERE partner_user_id=$1 ORDER BY resource_type,resource_id`,user.ID)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not load assigned resources"});return};defer rows.Close()
 result:=map[string][]string{"nodes":{},"tunnels":{},"saanei_panels":{}}
 for rows.Next(){var kind,id string;if err=rows.Scan(&kind,&id);err!=nil{writeJSON(w,500,map[string]string{"error":"could not read assigned resources"});return};key:=map[string]string{"node":"nodes","tunnel":"tunnels","saanei_panel":"saanei_panels"}[kind];if key!=""{result[key]=append(result[key],id)}}
 writeJSON(w,200,map[string]any{"items":result})
}

func (s *Server) partnerSession(r *http.Request) (authUser,bool) {
 u,ok:=s.sessionUser(r);if !ok||u.Role!="partner"{return authUser{},false}
 var enabled bool
 if err:=s.db.QueryRowContext(r.Context(),`SELECT enabled FROM partner_profiles WHERE user_id=$1`,u.ID).Scan(&enabled);err!=nil||!enabled{return authUser{},false}
 return u,true
}
func (s *Server) partnerHasResource(r *http.Request,userID,kind,resourceID string) bool {
 var ok bool
 err:=s.db.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM partner_resource_access WHERE partner_user_id=$1 AND resource_type=$2 AND resource_id=$3)`,userID,kind,resourceID).Scan(&ok)
 return err==nil&&ok
}
func (s *Server) authorizedTunnelManager(r *http.Request) (authUser,bool) {
 if s.authorizedOperator(r){return authUser{},true}
 u,ok:=s.partnerSession(r);return u,ok
}

func (s *Server) getPartnerResources(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 id:=r.PathValue("id")
 rows,err:=s.db.QueryContext(r.Context(),`SELECT resource_type,resource_id FROM partner_resource_access WHERE partner_user_id=$1 ORDER BY resource_type,resource_id`,id)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not load partner assignments"});return};defer rows.Close()
 result:=map[string][]string{"nodes":{},"tunnels":{},"saanei_panels":{}}
 for rows.Next(){var kind,resource string;if err=rows.Scan(&kind,&resource);err!=nil{writeJSON(w,500,map[string]string{"error":"could not read partner assignments"});return};key:=map[string]string{"node":"nodes","tunnel":"tunnels","saanei_panel":"saanei_panels"}[kind];if key!=""{result[key]=append(result[key],resource)}}
 writeJSON(w,200,result)
}

func (s *Server) partnerOwnsTunnel(r *http.Request,userID,tunnelID string) bool {
 var ok bool
 err:=s.db.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM tunnels WHERE id=$1::uuid AND owner_user_id=$2)`,tunnelID,userID).Scan(&ok)
 return err==nil&&ok
}
