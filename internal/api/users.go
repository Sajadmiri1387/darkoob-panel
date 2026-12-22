package api

import (
 "encoding/json"
 "net/http"
 "strings"
 "time"

 "golang.org/x/crypto/bcrypt"
)

func (s *Server) ownerOnly(r *http.Request) bool {
 u,ok:=s.sessionUser(r)
 return ok && u.Role=="owner"
}

func (s *Server) listUsers(w http.ResponseWriter,r *http.Request) {
 if !s.ownerOnly(r){writeJSON(w,http.StatusForbidden,map[string]string{"error":"owner role required"});return}
 rows,err:=s.db.QueryContext(r.Context(),`SELECT id::text,email,role,created_at FROM users ORDER BY CASE role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 WHEN 'operator' THEN 2 ELSE 3 END,email`)
 if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not load users"});return}
 defer rows.Close()
 items:=make([]map[string]any,0)
 for rows.Next(){var id,email,role string;var created time.Time;if err:=rows.Scan(&id,&email,&role,&created);err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not read users"});return};items=append(items,map[string]any{"id":id,"email":email,"role":role,"created_at":created})}
 if err:=rows.Err();err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not read users"});return}
 writeJSON(w,http.StatusOK,map[string]any{"items":items})
}

func (s *Server) createUser(w http.ResponseWriter,r *http.Request) {
 if !s.ownerOnly(r){writeJSON(w,http.StatusForbidden,map[string]string{"error":"owner role required"});return}
 var q struct{Email string `json:"email"`;Password string `json:"password"`;Role string `json:"role"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,8192)).Decode(&q);err!=nil{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid JSON"});return}
 q.Email=strings.ToLower(strings.TrimSpace(q.Email));q.Role=strings.ToLower(strings.TrimSpace(q.Role))
 if q.Email==""||len(q.Email)>254||!strings.Contains(q.Email,"@"){writeJSON(w,http.StatusBadRequest,map[string]string{"error":"a valid email is required"});return}
 if len(q.Password)<14||len(q.Password)>1024{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"password must be at least 14 characters"});return}
 if q.Role!="admin"&&q.Role!="operator"&&q.Role!="viewer"{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"role must be admin, operator, or viewer"});return}
 hash,err:=bcrypt.GenerateFromPassword([]byte(q.Password),bcrypt.DefaultCost);if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not secure password"});return}
 var id string
 err=s.db.QueryRowContext(r.Context(),`INSERT INTO users(email,password_hash,role) VALUES($1,$2,$3) RETURNING id::text`,q.Email,string(hash),q.Role).Scan(&id)
 if err!=nil{writeJSON(w,http.StatusConflict,map[string]string{"error":"could not create user; email may already exist"});return}
 _,_=s.db.ExecContext(r.Context(),`INSERT INTO events(severity,event_type,payload) VALUES('info','user.created',jsonb_build_object('user_id',$1,'email',$2,'role',$3))`,id,q.Email,q.Role)
 writeJSON(w,http.StatusCreated,map[string]any{"id":id,"email":q.Email,"role":q.Role})
}

func (s *Server) updateUser(w http.ResponseWriter,r *http.Request) {
 if !s.ownerOnly(r){writeJSON(w,http.StatusForbidden,map[string]string{"error":"owner role required"});return}
 id:=strings.TrimSpace(r.PathValue("id"))
 var q struct{Role *string `json:"role"`;Password *string `json:"password"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,8192)).Decode(&q);err!=nil{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid JSON"});return}
 if q.Role==nil&&q.Password==nil{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"no fields to update"});return}
 var currentRole string
 if err:=s.db.QueryRowContext(r.Context(),`SELECT role FROM users WHERE id=$1`,id).Scan(&currentRole);err!=nil{writeJSON(w,http.StatusNotFound,map[string]string{"error":"user not found"});return}
 if currentRole=="owner"{writeJSON(w,http.StatusForbidden,map[string]string{"error":"owner account cannot be modified here"});return}
 if q.Role!=nil{role:=strings.ToLower(strings.TrimSpace(*q.Role));if role!="admin"&&role!="operator"&&role!="viewer"{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"role must be admin, operator, or viewer"});return};if _,err:=s.db.ExecContext(r.Context(),`UPDATE users SET role=$2 WHERE id=$1`,id,role);err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not update role"});return}}
 if q.Password!=nil{if len(*q.Password)<14||len(*q.Password)>1024{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"password must be at least 14 characters"});return};hash,err:=bcrypt.GenerateFromPassword([]byte(*q.Password),bcrypt.DefaultCost);if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not secure password"});return};if _,err=s.db.ExecContext(r.Context(),`UPDATE users SET password_hash=$2 WHERE id=$1`,id,string(hash));err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not update password"});return};_,_=s.db.ExecContext(r.Context(),`UPDATE admin_sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`,id)}
 _,_=s.db.ExecContext(r.Context(),`INSERT INTO events(severity,event_type,payload) VALUES('warning','user.updated',jsonb_build_object('user_id',$1))`,id)
 writeJSON(w,http.StatusOK,map[string]string{"status":"updated"})
}

func (s *Server) deleteUser(w http.ResponseWriter,r *http.Request) {
 if !s.ownerOnly(r){writeJSON(w,http.StatusForbidden,map[string]string{"error":"owner role required"});return}
 id:=strings.TrimSpace(r.PathValue("id"))
 var role string
 if err:=s.db.QueryRowContext(r.Context(),`SELECT role FROM users WHERE id=$1`,id).Scan(&role);err!=nil{writeJSON(w,http.StatusNotFound,map[string]string{"error":"user not found"});return}
 if role=="owner"{writeJSON(w,http.StatusForbidden,map[string]string{"error":"owner account cannot be deleted"});return}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"database error"});return};defer tx.Rollback()
 if _,err=tx.ExecContext(r.Context(),`UPDATE admin_sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`,id);err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not revoke sessions"});return}
 if _,err=tx.ExecContext(r.Context(),`DELETE FROM users WHERE id=$1`,id);err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not delete user"});return}
 if err=tx.Commit();err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not commit user deletion"});return}
 _,_=s.db.ExecContext(r.Context(),`INSERT INTO events(severity,event_type,payload) VALUES('warning','user.deleted',jsonb_build_object('user_id',$1))`,id)
 w.WriteHeader(http.StatusNoContent)
}
