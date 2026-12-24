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
 CreatedAt time.Time `json:"created_at"`
}

func (s *Server) listPartners(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedAdmin(r) { writeJSON(w,401,map[string]string{"error":"unauthorized"}); return }
 rows,err:=s.db.QueryContext(r.Context(),`SELECT u.id::text,u.email,p.display_name,p.enabled,p.max_nodes,p.max_tunnels,p.credit_balance::text,p.created_at FROM partner_profiles p JOIN users u ON u.id=p.user_id ORDER BY p.created_at DESC`)
 if err!=nil { writeJSON(w,500,map[string]string{"error":"could not load partner accounts"}); return }; defer rows.Close()
 items:=make([]partnerProfile,0)
 for rows.Next(){var p partnerProfile;if err=rows.Scan(&p.UserID,&p.Email,&p.DisplayName,&p.Enabled,&p.MaxNodes,&p.MaxTunnels,&p.CreditBalance,&p.CreatedAt);err!=nil{writeJSON(w,500,map[string]string{"error":"could not read partner accounts"});return};items=append(items,p)}
 if err=rows.Err();err!=nil{writeJSON(w,500,map[string]string{"error":"could not read partner accounts"});return}
 writeJSON(w,200,map[string]any{"items":items})
}

func (s *Server) createPartner(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedAdmin(r) { writeJSON(w,401,map[string]string{"error":"unauthorized"}); return }
 var q struct { Email string `json:"email"`; Password string `json:"password"`; DisplayName string `json:"display_name"`; MaxNodes int `json:"max_nodes"`; MaxTunnels int `json:"max_tunnels"`; CreditBalance string `json:"credit_balance"` }
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16*1024)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 q.Email=strings.ToLower(strings.TrimSpace(q.Email));q.DisplayName=strings.TrimSpace(q.DisplayName)
 if !strings.Contains(q.Email,"@")||len(q.Email)>254||len(q.Password)<14||len(q.Password)>1024||q.DisplayName==""||len([]rune(q.DisplayName))>100||q.MaxNodes<0||q.MaxNodes>10000||q.MaxTunnels<0||q.MaxTunnels>10000 {
  writeJSON(w,400,map[string]string{"error":"email, display name, a password of at least 14 characters and valid quotas are required"});return
 }
 if q.CreditBalance=="" { q.CreditBalance="0" }
 hash,err:=bcrypt.GenerateFromPassword([]byte(q.Password),bcrypt.DefaultCost);if err!=nil{writeJSON(w,500,map[string]string{"error":"could not secure partner password"});return}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var id string
 err=tx.QueryRowContext(r.Context(),`INSERT INTO users(email,password_hash,role) VALUES($1,$2,'partner') RETURNING id::text`,q.Email,string(hash)).Scan(&id)
 if err!=nil{writeJSON(w,409,map[string]string{"error":"email already exists or account could not be created"});return}
 _,err=tx.ExecContext(r.Context(),`INSERT INTO partner_profiles(user_id,display_name,max_nodes,max_tunnels,credit_balance) VALUES($1,$2,$3,$4,$5::numeric)`,id,q.DisplayName,q.MaxNodes,q.MaxTunnels,q.CreditBalance)
 if err!=nil{writeJSON(w,400,map[string]string{"error":"invalid partner credit balance or profile"});return}
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not commit partner account"});return}
 _,_=s.db.ExecContext(r.Context(),`INSERT INTO events(severity,event_type,payload) VALUES('info','partner.created',jsonb_build_object('partner_id',$1,'email',$2))`,id,q.Email)
 writeJSON(w,201,map[string]any{"user_id":id,"email":q.Email,"display_name":q.DisplayName,"enabled":true,"max_nodes":q.MaxNodes,"max_tunnels":q.MaxTunnels,"credit_balance":q.CreditBalance})
}

func (s *Server) updatePartner(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedAdmin(r) { writeJSON(w,401,map[string]string{"error":"unauthorized"}); return }
 id:=r.PathValue("id")
 var q struct { DisplayName *string `json:"display_name"`; Enabled *bool `json:"enabled"`; MaxNodes *int `json:"max_nodes"`; MaxTunnels *int `json:"max_tunnels"`; CreditBalance *string `json:"credit_balance"`; Password string `json:"password"` }
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16*1024)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 if q.DisplayName==nil&&q.Enabled==nil&&q.MaxNodes==nil&&q.MaxTunnels==nil&&q.CreditBalance==nil&&q.Password==""{writeJSON(w,400,map[string]string{"error":"no changes supplied"});return}
 if q.DisplayName!=nil { *q.DisplayName=strings.TrimSpace(*q.DisplayName);if *q.DisplayName==""||len([]rune(*q.DisplayName))>100{writeJSON(w,400,map[string]string{"error":"invalid display name"});return} }
 if q.MaxNodes!=nil&&(*q.MaxNodes<0||*q.MaxNodes>10000)||q.MaxTunnels!=nil&&(*q.MaxTunnels<0||*q.MaxTunnels>10000)||len(q.Password)>0&&len(q.Password)<14 {writeJSON(w,400,map[string]string{"error":"invalid quota or password"});return}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 res,err:=tx.ExecContext(r.Context(),`UPDATE partner_profiles SET display_name=COALESCE($2,display_name),enabled=COALESCE($3,enabled),max_nodes=COALESCE($4,max_nodes),max_tunnels=COALESCE($5,max_tunnels),credit_balance=COALESCE($6::numeric,credit_balance),updated_at=now() WHERE user_id=$1`,id,q.DisplayName,q.Enabled,q.MaxNodes,q.MaxTunnels,q.CreditBalance)
 if err!=nil{writeJSON(w,400,map[string]string{"error":"could not update partner profile"});return};n,_:=res.RowsAffected();if n==0{writeJSON(w,404,map[string]string{"error":"partner not found"});return}
 if q.Password!="" {hash,e:=bcrypt.GenerateFromPassword([]byte(q.Password),bcrypt.DefaultCost);if e!=nil{writeJSON(w,500,map[string]string{"error":"could not secure password"});return};if _,e=tx.ExecContext(r.Context(),`UPDATE users SET password_hash=$2 WHERE id=$1 AND role='partner'`,id,string(hash));e!=nil{writeJSON(w,500,map[string]string{"error":"could not update partner password"});return}}
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not commit partner update"});return}
 writeJSON(w,200,map[string]string{"status":"updated"})
}

func (s *Server) deletePartner(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedAdmin(r) { writeJSON(w,401,map[string]string{"error":"unauthorized"}); return }
 id:=r.PathValue("id")
 res,err:=s.db.ExecContext(r.Context(),`DELETE FROM users WHERE id=$1 AND role='partner'`,id)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not delete partner"});return};n,_:=res.RowsAffected();if n==0{writeJSON(w,404,map[string]string{"error":"partner not found"});return}
 w.WriteHeader(http.StatusNoContent)
}

func (s *Server) partnerMe(w http.ResponseWriter,r *http.Request) {
 user,ok:=s.sessionUser(r);if !ok||user.Role!="partner"{writeJSON(w,403,map[string]string{"error":"partner account required"});return}
 var p partnerProfile
 err:=s.db.QueryRowContext(r.Context(),`SELECT u.id::text,u.email,p.display_name,p.enabled,p.max_nodes,p.max_tunnels,p.credit_balance::text,p.created_at FROM partner_profiles p JOIN users u ON u.id=p.user_id WHERE u.id=$1`,user.ID).Scan(&p.UserID,&p.Email,&p.DisplayName,&p.Enabled,&p.MaxNodes,&p.MaxTunnels,&p.CreditBalance,&p.CreatedAt)
 if err!=nil||!p.Enabled{writeJSON(w,403,map[string]string{"error":"partner account is disabled"});return}
 var assignedNodes,assignedTunnels,assignedPanels int
 _=s.db.QueryRowContext(r.Context(),`SELECT count(*) FILTER(WHERE resource_type='node'),count(*) FILTER(WHERE resource_type='tunnel'),count(*) FILTER(WHERE resource_type='saanei_panel') FROM partner_resource_access WHERE partner_user_id=$1`,user.ID).Scan(&assignedNodes,&assignedTunnels,&assignedPanels)
 writeJSON(w,200,map[string]any{"partner":p,"resources":map[string]int{"nodes":assignedNodes,"tunnels":assignedTunnels,"saanei_panels":assignedPanels}})
}
