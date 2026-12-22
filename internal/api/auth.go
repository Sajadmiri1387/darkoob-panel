package api

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type authUser struct {
	ID string `json:"id"`
	Email string `json:"email"`
	Role string `json:"role"`
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req struct { Email string `json:"email"`; Password string `json:"password"` }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error":"invalid request"})
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if req.Email == "" || req.Password == "" || len(req.Password) > 1024 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error":"email or password is incorrect"})
		return
	}
	var user authUser
	var passwordHash string
	err := s.db.QueryRowContext(r.Context(), `SELECT id::text,email,role,password_hash FROM users WHERE lower(email)=$1`, req.Email).Scan(&user.ID,&user.Email,&user.Role,&passwordHash)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)) != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error":"email or password is incorrect"})
		return
	}
	raw, err := randomToken()
	if err != nil { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not create session"}); return }
	expires := time.Now().UTC().Add(12*time.Hour)
	if _,err=s.db.ExecContext(r.Context(),`INSERT INTO admin_sessions(user_id,token_hash,expires_at) VALUES($1,$2,$3)`,user.ID,hashToken(raw),expires); err!=nil {
		writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not save session"}); return
	}
	http.SetCookie(w,&http.Cookie{Name:"mah_session",Value:raw,Path:"/",HttpOnly:true,Secure:s.secureCookie,SameSite:http.SameSiteStrictMode,Expires:expires,MaxAge:12*60*60})
	writeJSON(w,http.StatusOK,map[string]any{"authenticated":true,"user":user,"expires_at":expires})
}

func (s *Server) logout(w http.ResponseWriter,r *http.Request) {
	if cookie,err:=r.Cookie("mah_session");err==nil {
		_,_=s.db.ExecContext(r.Context(),`UPDATE admin_sessions SET revoked_at=now() WHERE token_hash=$1 AND revoked_at IS NULL`,hashToken(cookie.Value))
	}
	http.SetCookie(w,&http.Cookie{Name:"mah_session",Value:"",Path:"/",HttpOnly:true,Secure:s.secureCookie,SameSite:http.SameSiteStrictMode,MaxAge:-1,Expires:time.Unix(1,0)})
	writeJSON(w,http.StatusOK,map[string]bool{"authenticated":false})
}

func (s *Server) me(w http.ResponseWriter,r *http.Request) {
	user,ok:=s.sessionUser(r)
	if !ok { writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"not authenticated"}); return }
	writeJSON(w,http.StatusOK,map[string]any{"authenticated":true,"user":user})
}

func (s *Server) sessionUser(r *http.Request) (authUser,bool) {
	cookie,err:=r.Cookie("mah_session")
	if err!=nil || cookie.Value=="" { return authUser{},false }
	var user authUser
	err=s.db.QueryRowContext(r.Context(),`SELECT u.id::text,u.email,u.role FROM admin_sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at>now()`,hashToken(cookie.Value)).Scan(&user.ID,&user.Email,&user.Role)
	return user,err==nil
}

func (s *Server) validSession(r *http.Request) bool { _,ok:=s.sessionUser(r); return ok }

func newSessionEntropy() (string,error) {
	b:=make([]byte,32)
	if _,err:=rand.Read(b);err!=nil{return "",err}
	return base64.RawURLEncoding.EncodeToString(b),nil
}

var _ = sql.ErrNoRows
