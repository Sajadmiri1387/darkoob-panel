package api

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "database/sql"
 "encoding/base64"
 "encoding/hex"
 "encoding/json"
 "net/http"
 "net"
 "os"
 "strings"
 "time"
)

type Node struct {
 ID string `json:"id"`
 Name string `json:"name"`
 OS string `json:"os"`
 Arch string `json:"arch"`
 Status string `json:"status"`
 LastSeenAt time.Time `json:"last_seen_at"`
 PublicAddress string `json:"public_address"`
 AgentVersion string `json:"agent_version"`
}
type Server struct { db *sql.DB; token, corsOrigin string; secureCookie bool; saaneiKey []byte }

func New(db *sql.DB, token, corsOrigin string) http.Handler {
 s:=&Server{db:db,token:token,corsOrigin:corsOrigin,secureCookie:strings.EqualFold(strings.TrimSpace(os.Getenv("COOKIE_SECURE")),"true"),saaneiKey:decodeSaaneiKey(os.Getenv("PANEL_ENCRYPTION_KEY"))}
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /healthz",s.health)
 mux.HandleFunc("POST /api/v1/auth/login",s.login)
 mux.HandleFunc("POST /api/v1/auth/logout",s.logout)
 mux.HandleFunc("GET /api/v1/auth/me",s.me)
 mux.HandleFunc("GET /api/v1/users",s.listUsers)
 mux.HandleFunc("POST /api/v1/users",s.createUser)
 mux.HandleFunc("PATCH /api/v1/users/{id}",s.updateUser)
 mux.HandleFunc("DELETE /api/v1/users/{id}",s.deleteUser)
 mux.HandleFunc("GET /api/v1/partners",s.listPartners)
 mux.HandleFunc("POST /api/v1/partners",s.createPartner)
 mux.HandleFunc("PATCH /api/v1/partners/{id}",s.updatePartner)
 mux.HandleFunc("DELETE /api/v1/partners/{id}",s.deletePartner)
 mux.HandleFunc("GET /api/v1/partners/{id}/resources",s.getPartnerResources)
 mux.HandleFunc("PUT /api/v1/partners/{id}/resources",s.setPartnerResources)
 mux.HandleFunc("GET /api/v1/partner/me",s.partnerMe)
 mux.HandleFunc("GET /api/v1/partner/resources",s.partnerResources)
 mux.HandleFunc("GET /api/v1/partner/clients",s.listPartnerClientAllocations)
 mux.HandleFunc("GET /api/v1/partner/customers",s.listPartnerCustomers)
 mux.HandleFunc("POST /api/v1/partner/customers",s.createPartnerCustomer)
 mux.HandleFunc("PATCH /api/v1/partner/customers/{customerID}",s.updatePartnerCustomer)
 mux.HandleFunc("DELETE /api/v1/partner/customers/{customerID}",s.deletePartnerCustomer)
 mux.HandleFunc("GET /api/v1/partner/prices",s.listPartnerPrices)
 mux.HandleFunc("POST /api/v1/partner/sales",s.createPartnerSale)
 mux.HandleFunc("GET /api/v1/partner/sales",s.listPartnerSales)
 mux.HandleFunc("GET /api/v1/partner/ledger",s.partnerLedger)
 mux.HandleFunc("GET /api/v1/partners/{id}/prices",s.listAdminPartnerPrices)
 mux.HandleFunc("PUT /api/v1/partners/{id}/prices",s.replacePartnerPrices)
 mux.HandleFunc("POST /api/v1/partners/{id}/wallet",s.adjustPartnerWallet)
 mux.HandleFunc("POST /api/v1/partners/{id}/commission/payout",s.payPartnerCommission)
 mux.HandleFunc("GET /api/v1/partners/{id}/sales",s.listAdminPartnerSales)
 mux.HandleFunc("GET /api/v1/partners/{id}/ledger",s.adminPartnerLedger)
 mux.HandleFunc("GET /api/v1/partners/{id}/report",s.partnerSalesReport)
 mux.HandleFunc("GET /api/v1/plan",s.getPlan)
 mux.HandleFunc("GET /api/v1/settings",s.getSettings)
 mux.HandleFunc("PUT /api/v1/settings",s.updateSettings)
 mux.HandleFunc("GET /api/v1/saanei/panels",s.listSaaneiPanels)
 mux.HandleFunc("POST /api/v1/saanei/panels",s.createSaaneiPanel)
 mux.HandleFunc("PATCH /api/v1/saanei/panels/{id}",s.updateSaaneiPanel)
 mux.HandleFunc("POST /api/v1/saanei/panels/{id}/test",s.testSaaneiPanel)
 mux.HandleFunc("GET /api/v1/saanei/panels/{id}/inbounds",s.listSaaneiInbounds)
 mux.HandleFunc("GET /api/v1/saanei/panels/{id}/inbound-policies",s.listInboundPolicies)
 mux.HandleFunc("PUT /api/v1/saanei/panels/{id}/inbounds/{inboundID}/policy",s.upsertInboundPolicy)
 mux.HandleFunc("DELETE /api/v1/saanei/panels/{id}/inbounds/{inboundID}/policy",s.deleteInboundPolicy)
 mux.HandleFunc("POST /api/v1/saanei/panels/{id}/inbounds/{inboundID}/policy/apply",s.applyInboundPolicy)
 mux.HandleFunc("POST /api/v1/saanei/panels/{id}/inbounds",s.addSaaneiInbound)
 mux.HandleFunc("POST /api/v1/saanei/panels/{id}/inbounds/reality",s.createSaaneiRealityInbound)
 mux.HandleFunc("POST /api/v1/saanei/panels/{id}/reality/scan",s.scanSaaneiRealityTargets)
 mux.HandleFunc("PATCH /api/v1/saanei/panels/{id}/inbounds/{inboundID}",s.updateSaaneiInbound)
 mux.HandleFunc("GET /api/v1/saanei/panels/{id}/inbounds/{inboundID}/config",s.getSaaneiInboundConfig)
 mux.HandleFunc("POST /api/v1/saanei/panels/{id}/inbounds/{inboundID}/enable",s.enableSaaneiInbound)
 mux.HandleFunc("POST /api/v1/saanei/panels/{id}/inbounds/{inboundID}/disable",s.disableSaaneiInbound)
 mux.HandleFunc("DELETE /api/v1/saanei/panels/{id}/inbounds/{inboundID}",s.deleteSaaneiInbound)
 mux.HandleFunc("POST /api/v1/saanei/panels/{id}/clients",s.addSaaneiClient)
 mux.HandleFunc("PATCH /api/v1/saanei/panels/{id}/clients/{email}",s.updateSaaneiClient)
 mux.HandleFunc("POST /api/v1/saanei/panels/{id}/clients/{email}/renew",s.renewSaaneiClient)
 mux.HandleFunc("POST /api/v1/saanei/panels/{id}/clients/{email}/enable",s.enableSaaneiClient)
 mux.HandleFunc("POST /api/v1/saanei/panels/{id}/clients/{email}/disable",s.disableSaaneiClient)
 mux.HandleFunc("DELETE /api/v1/saanei/panels/{id}/clients/{email}",s.deleteSaaneiClient)
 mux.HandleFunc("GET /api/v1/saanei/panels/{id}/clients/{email}/links",s.getSaaneiClientLinks)
 mux.HandleFunc("GET /api/v1/saanei/panels/{id}/clients/{email}/traffic",s.getSaaneiClientTraffic)
 mux.HandleFunc("POST /api/v1/saanei/panels/{id}/clients/{email}/reset-traffic",s.resetSaaneiClientTraffic)
 mux.HandleFunc("DELETE /api/v1/saanei/panels/{id}",s.deleteSaaneiPanel)
 mux.HandleFunc("GET /api/v1/tunnel-sales/codes",s.listTunnelSaleCodes)
 mux.HandleFunc("POST /api/v1/tunnel-sales/codes",s.createTunnelSaleCode)
 mux.HandleFunc("POST /api/v1/tunnel-sales/redeem",s.redeemTunnelSaleCode)
 mux.HandleFunc("GET /api/v1/cloudflare/connections",s.listCloudflareConnections)
 mux.HandleFunc("POST /api/v1/cloudflare/connections",s.createCloudflareConnection)
 mux.HandleFunc("DELETE /api/v1/cloudflare/connections/{id}",s.deleteCloudflareConnection)
 mux.HandleFunc("POST /api/v1/cloudflare/dns/sync",s.syncCloudflareDNS)
 mux.HandleFunc("POST /api/v1/license/activate",s.activateLicense)
 mux.HandleFunc("GET /api/v1/nodes",s.listNodes)
 mux.HandleFunc("GET /api/v1/nodes/{id}",s.getNodeDetails)
 mux.HandleFunc("POST /api/v1/nodes",s.createNode)
 mux.HandleFunc("PATCH /api/v1/nodes/{id}",s.updateNode)
 mux.HandleFunc("DELETE /api/v1/nodes/{id}",s.deleteNode)
 mux.HandleFunc("POST /api/v1/nodes/{id}/commands",s.createNodeCommand)
 mux.HandleFunc("GET /api/v1/summary",s.summary)
 mux.HandleFunc("GET /api/v1/metrics",s.latestMetrics)
 mux.HandleFunc("GET /api/v1/metrics/history",s.metricsHistory)
 mux.HandleFunc("GET /api/v1/events",s.listEvents)
 mux.HandleFunc("GET /api/v1/tunnels",s.listTunnels)
 mux.HandleFunc("POST /api/v1/tunnels",s.createTunnel)
 mux.HandleFunc("POST /api/v1/tunnels/pair",s.pairTunnel)
 mux.HandleFunc("POST /api/v1/tunnels/pairing",s.createTunnelWithPairCode)
 mux.HandleFunc("PATCH /api/v1/tunnels/{id}",s.updateTunnel)
 mux.HandleFunc("DELETE /api/v1/tunnels/{id}",s.deleteTunnel)
 mux.HandleFunc("GET /api/v1/tunnels/{id}/routes",s.listTunnelRoutes)
 mux.HandleFunc("POST /api/v1/tunnels/{id}/routes",s.createTunnelRoute)
 mux.HandleFunc("DELETE /api/v1/routes/{id}",s.deleteTunnelRoute)
 mux.HandleFunc("POST /api/v1/enrollment-tokens",s.createEnrollmentToken)
 mux.HandleFunc("POST /api/v1/agent/enroll",s.enrollAgent)
 mux.HandleFunc("POST /api/v1/agent/heartbeat",s.heartbeat)
 mux.HandleFunc("GET /api/v1/agent/commands",s.pollAgentCommands)
 mux.HandleFunc("POST /api/v1/agent/commands/{id}/ack",s.ackAgentCommand)
 go s.runInboundPolicyWorker()
 return s.cors(mux)
}
func (s *Server) health(w http.ResponseWriter,r *http.Request) {
 ctx,cancel:=context.WithTimeout(r.Context(),2*time.Second); defer cancel()
 if err:=s.db.PingContext(ctx); err!=nil {writeJSON(w,http.StatusServiceUnavailable,map[string]any{"ok":false,"database":"unavailable"});return}
 writeJSON(w,http.StatusOK,map[string]any{"ok":true,"service":"darkoob-panel-api","database":"connected","version":"0.7.0"})
}
func (s *Server) listNodes(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedRead(r) {writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"});return}
 partnerID:=any(nil);if u,ok:=s.partnerSession(r);ok{partnerID=u.ID}
 rows,err:=s.db.QueryContext(r.Context(),`SELECT id,name,COALESCE(os,''),COALESCE(architecture,''),CASE WHEN status='online' AND last_seen_at<now()-interval '90 seconds' THEN 'offline' ELSE status END,last_seen_at,COALESCE(host(public_address),''),COALESCE(agent_version,'') FROM nodes WHERE status<>'disabled' AND ($1::text IS NULL OR EXISTS(SELECT 1 FROM partner_resource_access a WHERE a.partner_user_id=$1::uuid AND a.resource_type='node' AND a.resource_id=nodes.id)) ORDER BY name`,partnerID)
 if err!=nil {writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not load nodes"});return}; defer rows.Close()
 items:=make([]Node,0)
 for rows.Next(){var n Node;var seen sql.NullTime;if err:=rows.Scan(&n.ID,&n.Name,&n.OS,&n.Arch,&n.Status,&seen,&n.PublicAddress,&n.AgentVersion);err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not read nodes"});return};if seen.Valid{n.LastSeenAt=seen.Time};items=append(items,n)}
 if err:=rows.Err();err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not read nodes"});return}
 writeJSON(w,http.StatusOK,map[string]any{"items":items})
}
func (s *Server) createEnrollmentToken(w http.ResponseWriter,r *http.Request) {
 if !s.authorizedOperator(r){writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"});return}
 var req struct { NodeID string `json:"node_id"` }
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,4096)).Decode(&req);err!=nil{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"node_id is required"});return}
 req.NodeID=strings.TrimSpace(req.NodeID)
 if req.NodeID==""{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"node_id is required"});return}
 var exists bool
 if err:=s.db.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM nodes WHERE id=$1 AND status<>'disabled')`,req.NodeID).Scan(&exists);err!=nil||!exists{writeJSON(w,http.StatusNotFound,map[string]string{"error":"active node not found"});return}
 raw,err:=randomToken();if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not generate token"});return}
 expires:=time.Now().UTC().Add(15*time.Minute)
 _,err=s.db.ExecContext(r.Context(),`INSERT INTO enrollment_tokens(token_hash,node_id,expires_at) VALUES($1,$2,$3)`,hashToken(raw),req.NodeID,expires)
 if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not save enrollment token"});return}
 writeJSON(w,http.StatusCreated,map[string]any{"token":raw,"node_id":req.NodeID,"expires_at":expires,"uses":1,"warning":"This one-time token is scoped to the selected node. Store it securely; it will not be shown again."})
}
func (s *Server) enrollAgent(w http.ResponseWriter,r *http.Request) {
 var req struct{Token string `json:"token"`;ID string `json:"id"`;Name string `json:"name"`;OS string `json:"os"`;Arch string `json:"arch"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,1<<20)).Decode(&req);err!=nil{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid JSON"});return}
 req.ID=strings.TrimSpace(req.ID);req.Name=strings.TrimSpace(req.Name)
 if req.Token==""||req.ID==""||req.Name==""{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"token, id and name are required"});return}
 nodeToken,err:=randomToken();if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not issue node credential"});return}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var tokenID int64
 err=tx.QueryRowContext(r.Context(),`SELECT id FROM enrollment_tokens WHERE token_hash=$1 AND node_id=$2 AND used_at IS NULL AND expires_at>now() FOR UPDATE`,hashToken(req.Token),req.ID).Scan(&tokenID)
 if err==sql.ErrNoRows{writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"invalid, expired, or already-used enrollment token"});return}
 if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not validate enrollment token"});return}
 _,err=tx.ExecContext(r.Context(),`INSERT INTO nodes(id,name,os,architecture,status,last_seen_at) VALUES($1,$2,$3,$4,'online',now()) ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,os=EXCLUDED.os,architecture=EXCLUDED.architecture,status='online',last_seen_at=now()`,req.ID,req.Name,req.OS,req.Arch)
 if err==nil{_,err=tx.ExecContext(r.Context(),`INSERT INTO agent_tokens(node_id,token_hash) VALUES($1,$2)`,req.ID,hashToken(nodeToken))}
 if err==nil{_,err=tx.ExecContext(r.Context(),`UPDATE enrollment_tokens SET used_at=now() WHERE id=$1`,tokenID)}
 if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not complete enrollment"});return}
 if err=tx.Commit();err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not commit enrollment"});return}
 writeJSON(w,http.StatusCreated,map[string]string{"node_token":nodeToken,"status":"enrolled","warning":"Save this credential securely; it cannot be retrieved again."})
}
func (s *Server) heartbeat(w http.ResponseWriter,r *http.Request) {
 token:=strings.TrimPrefix(r.Header.Get("Authorization"),"Bearer ")
 if token==""||token==r.Header.Get("Authorization")||!s.authorizedAgent(r.Context(),token){writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"});return}
 var n struct {
  ID string `json:"id"`; Name string `json:"name"`; OS string `json:"os"`; Arch string `json:"arch"`
  CPUPercent float64 `json:"cpu_percent"`; MemoryTotal uint64 `json:"memory_total_bytes"`; MemoryUsed uint64 `json:"memory_used_bytes"`
  NetworkRX uint64 `json:"network_rx_bytes"`; NetworkTX uint64 `json:"network_tx_bytes"`; AgentVersion string `json:"agent_version"`; PublicAddress string `json:"public_address"`
 }
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,1<<20)).Decode(&n);err!=nil{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid JSON"});return}
 n.ID=strings.TrimSpace(n.ID);n.Name=strings.TrimSpace(n.Name)
 if n.ID==""||n.Name==""||n.CPUPercent<0||n.CPUPercent>100{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid node identity or telemetry values"});return}
 publicIP:=""
 if parsed:=net.ParseIP(strings.TrimSpace(n.PublicAddress));parsed!=nil&&parsed.IsGlobalUnicast()&&!parsed.IsPrivate()&&!parsed.IsLoopback()&&!parsed.IsLinkLocalUnicast()&&!parsed.IsUnspecified(){publicIP=parsed.String()}
 oldPublicIP:=sql.NullString{}
 if publicIP!=""{_ = s.db.QueryRowContext(r.Context(),`SELECT host(public_address) FROM nodes WHERE id=$1`,n.ID).Scan(&oldPublicIP)}
 result,err:=s.db.ExecContext(r.Context(),`UPDATE nodes SET name=$1,os=$2,architecture=$3,agent_version=NULLIF($4,''),status='online',last_seen_at=now() WHERE id=$5 AND EXISTS(SELECT 1 FROM agent_tokens WHERE node_id=$5 AND token_hash=$6 AND revoked_at IS NULL)`,n.Name,n.OS,n.Arch,n.AgentVersion,n.ID,hashToken(token))
 if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not save heartbeat"});return}
 count,_:=result.RowsAffected();if count==0{writeJSON(w,http.StatusForbidden,map[string]string{"error":"credential does not belong to this node"});return}
 if publicIP!=""&&(!oldPublicIP.Valid||oldPublicIP.String!=publicIP){
  if _,ipErr:=s.db.ExecContext(r.Context(),`UPDATE nodes SET public_address=$1::inet WHERE id=$2 AND EXISTS(SELECT 1 FROM agent_tokens WHERE node_id=$2 AND token_hash=$3 AND revoked_at IS NULL)`,publicIP,n.ID,hashToken(token));ipErr==nil{
   go func(nodeID string){ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel();s.syncCloudflareForNode(ctx,nodeID)}(n.ID)
  }
 }
 _,err=s.db.ExecContext(r.Context(),`INSERT INTO node_metrics(node_id,cpu_percent,memory_total_bytes,memory_used_bytes,network_rx_bytes,network_tx_bytes,recorded_at) VALUES($1,$2,$3,$4,$5,$6,now())`,n.ID,n.CPUPercent,n.MemoryTotal,n.MemoryUsed,n.NetworkRX,n.NetworkTX)
 if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not save node telemetry"});return}
 if err=s.expireTunnelCommands(r.Context());err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not reconcile expired Agent commands"});return}
 if err=s.queueDueGREFailoverChecks(r.Context(),n.ID);err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"could not schedule GRE failover check"});return}
 writeJSON(w,http.StatusAccepted,map[string]string{"status":"accepted"})
}
func (s *Server) authorizedAgent(ctx context.Context,token string)bool{var ok bool;err:=s.db.QueryRowContext(ctx,`SELECT EXISTS(SELECT 1 FROM agent_tokens WHERE token_hash=$1 AND revoked_at IS NULL)`,hashToken(token)).Scan(&ok);return err==nil&&ok}
func (s *Server) authorizedAdmin(r *http.Request)bool{
 if r.Header.Get("Authorization")=="Bearer "+s.token{return true}
 user,ok:=s.sessionUser(r);return ok&&(user.Role=="owner"||user.Role=="admin")
}
func (s *Server) authorizedOperator(r *http.Request)bool {
 if r.Header.Get("Authorization")=="Bearer "+s.token{return true}
 user,ok:=s.sessionUser(r);return ok&&(user.Role=="owner"||user.Role=="admin"||user.Role=="operator")
}
func (s *Server) authorizedRead(r *http.Request)bool {
 if r.Header.Get("Authorization")=="Bearer "+s.token{return true}
 _,ok:=s.sessionUser(r);return ok
}
func randomToken()(string,error){b:=make([]byte,32);if _,err:=rand.Read(b);err!=nil{return "",err};return base64.RawURLEncoding.EncodeToString(b),nil}
func hashToken(token string)string{sum:=sha256.Sum256([]byte(token));return hex.EncodeToString(sum[:])}
func (s *Server) cors(next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.Header().Set("Access-Control-Allow-Origin",s.corsOrigin);w.Header().Set("Access-Control-Allow-Headers","Authorization, Content-Type")
 w.Header().Set("Access-Control-Allow-Credentials","true");w.Header().Set("Access-Control-Allow-Methods","GET, POST, PUT, PATCH, DELETE, OPTIONS");if r.Method==http.MethodOptions{w.WriteHeader(http.StatusNoContent);return};next.ServeHTTP(w,r)})}
func writeJSON(w http.ResponseWriter,status int,v any){w.Header().Set("Content-Type","application/json");w.WriteHeader(status);_=json.NewEncoder(w).Encode(v)}
