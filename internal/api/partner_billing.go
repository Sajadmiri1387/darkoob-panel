package api

import (
 "database/sql"
 "encoding/json"
 "net/http"
 "regexp"
 "strconv"
 "strings"
 "time"
)

var partnerMoneyPattern=regexp.MustCompile(`^(0|[1-9][0-9]{0,11})(\.[0-9]{1,2})?$`)
var partnerRatePattern=regexp.MustCompile(`^(100(\.0{1,2})?|([0-9]{1,2})(\.[0-9]{1,2})?)$`)

type partnerCustomer struct {
 ID string `json:"id"`
 Name string `json:"name"`
 Phone string `json:"phone"`
 Email string `json:"email"`
 Note string `json:"note"`
 CreatedAt time.Time `json:"created_at"`
}

type partnerPrice struct {
 ServiceKey string `json:"service_key"`
 Name string `json:"name"`
 SalePrice string `json:"sale_price"`
 PartnerCost string `json:"partner_cost"`
 CommissionRate string `json:"commission_rate"`
 Enabled bool `json:"enabled"`
}

func validPartnerMoney(v string)bool{return partnerMoneyPattern.MatchString(strings.TrimSpace(v))}
func validPartnerRate(v string)bool{return partnerRatePattern.MatchString(strings.TrimSpace(v))}
func partnerUserForRequest(s *Server,r *http.Request)(string,bool){
 u,ok:=s.partnerSession(r);if !ok{return "",false};return u.ID,true
}

func (s *Server) listPartnerCustomers(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 id,ok:=partnerUserForRequest(s,r);if !ok{writeJSON(w,403,map[string]string{"error":"partner account required"});return}
 rows,err:=s.db.QueryContext(r.Context(),`SELECT id::text,name,phone,email,note,created_at FROM partner_customers WHERE partner_user_id=$1 ORDER BY created_at DESC LIMIT 1000`,id)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not load customers"});return};defer rows.Close()
 items:=make([]partnerCustomer,0)
 for rows.Next(){var c partnerCustomer;if err=rows.Scan(&c.ID,&c.Name,&c.Phone,&c.Email,&c.Note,&c.CreatedAt);err!=nil{writeJSON(w,500,map[string]string{"error":"could not read customers"});return};items=append(items,c)}
 if err=rows.Err();err!=nil{writeJSON(w,500,map[string]string{"error":"could not read customers"});return}
 writeJSON(w,200,map[string]any{"items":items})
}

func (s *Server) createPartnerCustomer(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 id,ok:=partnerUserForRequest(s,r);if !ok{writeJSON(w,403,map[string]string{"error":"partner account required"});return}
 var q struct{Name string `json:"name"`;Phone string `json:"phone"`;Email string `json:"email"`;Note string `json:"note"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16*1024)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 q.Name=strings.TrimSpace(q.Name);q.Phone=strings.TrimSpace(q.Phone);q.Email=strings.TrimSpace(q.Email);q.Note=strings.TrimSpace(q.Note)
 if q.Name==""||len([]rune(q.Name))>120||len(q.Phone)>40||len(q.Email)>254||len(q.Note)>1000{writeJSON(w,400,map[string]string{"error":"invalid customer details"});return}
 var c partnerCustomer
 err:=s.db.QueryRowContext(r.Context(),`INSERT INTO partner_customers(partner_user_id,name,phone,email,note) VALUES($1,$2,$3,$4,$5) RETURNING id::text,name,phone,email,note,created_at`,id,q.Name,q.Phone,q.Email,q.Note).Scan(&c.ID,&c.Name,&c.Phone,&c.Email,&c.Note,&c.CreatedAt)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not create customer"});return}
 writeJSON(w,201,c)
}

func (s *Server) updatePartnerCustomer(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 id,ok:=partnerUserForRequest(s,r);if !ok{writeJSON(w,403,map[string]string{"error":"partner account required"});return}
 var q struct{Name *string `json:"name"`;Phone *string `json:"phone"`;Email *string `json:"email"`;Note *string `json:"note"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16*1024)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 if q.Name==nil&&q.Phone==nil&&q.Email==nil&&q.Note==nil{writeJSON(w,400,map[string]string{"error":"no changes supplied"});return}
 if q.Name!=nil{*q.Name=strings.TrimSpace(*q.Name);if *q.Name==""||len([]rune(*q.Name))>120{writeJSON(w,400,map[string]string{"error":"invalid customer name"});return}}
 if q.Phone!=nil{*q.Phone=strings.TrimSpace(*q.Phone);if len(*q.Phone)>40{writeJSON(w,400,map[string]string{"error":"invalid phone"});return}}
 if q.Email!=nil{*q.Email=strings.TrimSpace(*q.Email);if len(*q.Email)>254{writeJSON(w,400,map[string]string{"error":"invalid email"});return}}
 if q.Note!=nil{*q.Note=strings.TrimSpace(*q.Note);if len(*q.Note)>1000{writeJSON(w,400,map[string]string{"error":"note is too long"});return}}
 var c partnerCustomer
 err:=s.db.QueryRowContext(r.Context(),`UPDATE partner_customers SET name=COALESCE($3,name),phone=COALESCE($4,phone),email=COALESCE($5,email),note=COALESCE($6,note),updated_at=now() WHERE id=$1::uuid AND partner_user_id=$2 RETURNING id::text,name,phone,email,note,created_at`,r.PathValue("customerID"),id,q.Name,q.Phone,q.Email,q.Note).Scan(&c.ID,&c.Name,&c.Phone,&c.Email,&c.Note,&c.CreatedAt)
 if err==sql.ErrNoRows{writeJSON(w,404,map[string]string{"error":"customer not found"});return};if err!=nil{writeJSON(w,500,map[string]string{"error":"could not update customer"});return}
 writeJSON(w,200,c)
}

func (s *Server) deletePartnerCustomer(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 id,ok:=partnerUserForRequest(s,r);if !ok{writeJSON(w,403,map[string]string{"error":"partner account required"});return}
 res,err:=s.db.ExecContext(r.Context(),`DELETE FROM partner_customers WHERE id=$1::uuid AND partner_user_id=$2`,r.PathValue("customerID"),id)
 if err!=nil{writeJSON(w,409,map[string]string{"error":"customer has sales history and cannot be deleted"});return};n,_:=res.RowsAffected();if n==0{writeJSON(w,404,map[string]string{"error":"customer not found"});return};w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listPartnerPrices(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 id,ok:=partnerUserForRequest(s,r);if !ok{writeJSON(w,403,map[string]string{"error":"partner account required"});return}
 s.writePartnerPrices(w,r,id)
}
func (s *Server) listAdminPartnerPrices(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 id:=r.PathValue("id");var exists bool
 if err:=s.db.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM partner_profiles WHERE user_id=$1)`,id).Scan(&exists);err!=nil||!exists{writeJSON(w,404,map[string]string{"error":"partner not found"});return}
 s.writePartnerPrices(w,r,id)
}
func (s *Server) writePartnerPrices(w http.ResponseWriter,r *http.Request,id string){
 rows,err:=s.db.QueryContext(r.Context(),`SELECT service_key,service_name,sale_price::text,partner_cost::text,commission_rate::text,enabled FROM partner_price_list WHERE partner_user_id=$1 ORDER BY service_name`,id)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not load price list"});return};defer rows.Close()
 items:=make([]partnerPrice,0)
 for rows.Next(){var p partnerPrice;if err=rows.Scan(&p.ServiceKey,&p.Name,&p.SalePrice,&p.PartnerCost,&p.CommissionRate,&p.Enabled);err!=nil{writeJSON(w,500,map[string]string{"error":"could not read price list"});return};items=append(items,p)}
 if err=rows.Err();err!=nil{writeJSON(w,500,map[string]string{"error":"could not read price list"});return}
 writeJSON(w,200,map[string]any{"items":items})
}

func (s *Server) replacePartnerPrices(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 id:=r.PathValue("id")
 var q struct{Items []partnerPrice `json:"items"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,128*1024)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 if len(q.Items)>200{writeJSON(w,400,map[string]string{"error":"too many price entries"});return}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var exists bool;if err=tx.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM partner_profiles WHERE user_id=$1)`,id).Scan(&exists);err!=nil||!exists{writeJSON(w,404,map[string]string{"error":"partner not found"});return}
 if _,err=tx.ExecContext(r.Context(),`DELETE FROM partner_price_list WHERE partner_user_id=$1`,id);err!=nil{writeJSON(w,500,map[string]string{"error":"could not replace price list"});return}
 seen:=map[string]bool{}
 for _,p:=range q.Items{
  p.ServiceKey=strings.TrimSpace(p.ServiceKey);p.Name=strings.TrimSpace(p.Name);p.SalePrice=strings.TrimSpace(p.SalePrice);p.PartnerCost=strings.TrimSpace(p.PartnerCost);p.CommissionRate=strings.TrimSpace(p.CommissionRate)
  rate:=0.0;if validPartnerRate(p.CommissionRate){rate,_=strconv.ParseFloat(p.CommissionRate,64)}
  if p.ServiceKey==""||len(p.ServiceKey)>64||seen[p.ServiceKey]||p.Name==""||len([]rune(p.Name))>120||!validPartnerMoney(p.SalePrice)||!validPartnerMoney(p.PartnerCost)||!validPartnerRate(p.CommissionRate)||rate>100{writeJSON(w,400,map[string]string{"error":"invalid or duplicate price item"});return}
  seen[p.ServiceKey]=true
  var ok bool
  err=tx.QueryRowContext(r.Context(),`SELECT $1::numeric >= $2::numeric`,p.SalePrice,p.PartnerCost).Scan(&ok);if err!=nil||!ok{writeJSON(w,400,map[string]string{"error":"sale price must be greater than or equal to partner cost"});return}
  if _,err=tx.ExecContext(r.Context(),`INSERT INTO partner_price_list(partner_user_id,service_key,service_name,sale_price,partner_cost,commission_rate,enabled) VALUES($1,$2,$3,$4::numeric,$5::numeric,$6::numeric,$7)`,id,p.ServiceKey,p.Name,p.SalePrice,p.PartnerCost,p.CommissionRate,p.Enabled);err!=nil{writeJSON(w,400,map[string]string{"error":"could not save price item"});return}
 }
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not commit price list"});return}
 writeJSON(w,200,map[string]any{"status":"updated","items":len(q.Items)})
}

func (s *Server) createPartnerSale(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 id,ok:=partnerUserForRequest(s,r);if !ok{writeJSON(w,403,map[string]string{"error":"partner account required"});return}
 var q struct{CustomerID string `json:"customer_id"`;ServiceKey string `json:"service_key"`;Quantity int `json:"quantity"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16*1024)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 q.ServiceKey=strings.TrimSpace(q.ServiceKey);if q.CustomerID==""||q.ServiceKey==""||q.Quantity<1||q.Quantity>10000{writeJSON(w,400,map[string]string{"error":"customer, service and a valid quantity are required"});return}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var enabled bool;var wallet string
 if err=tx.QueryRowContext(r.Context(),`SELECT enabled,credit_balance::text FROM partner_profiles WHERE user_id=$1 FOR UPDATE`,id).Scan(&enabled,&wallet);err!=nil||!enabled{writeJSON(w,403,map[string]string{"error":"partner account is disabled"});return}
 var customerName string
 if err=tx.QueryRowContext(r.Context(),`SELECT name FROM partner_customers WHERE id=$1::uuid AND partner_user_id=$2`,q.CustomerID,id).Scan(&customerName);err!=nil{writeJSON(w,404,map[string]string{"error":"customer not found"});return}
 var priceName,salePrice,costPrice,rate string
 if err=tx.QueryRowContext(r.Context(),`SELECT service_name,sale_price::text,partner_cost::text,commission_rate::text FROM partner_price_list WHERE partner_user_id=$1 AND service_key=$2 AND enabled=true`,id,q.ServiceKey).Scan(&priceName,&salePrice,&costPrice,&rate);err!=nil{writeJSON(w,404,map[string]string{"error":"service is not available in your price list"});return}
 var total,cost,commission string
 err=tx.QueryRowContext(r.Context(),`SELECT round($1::numeric*$4,2)::text,round($2::numeric*$4,2)::text,round(($1::numeric-$2::numeric)*$4*$3::numeric/100,2)::text`,salePrice,costPrice,rate,q.Quantity).Scan(&total,&cost,&commission)
 if err!=nil{writeJSON(w,400,map[string]string{"error":"could not calculate sale totals"});return}
 var walletAfter,commissionAfter string
 err=tx.QueryRowContext(r.Context(),`UPDATE partner_profiles SET credit_balance=credit_balance-$2::numeric,commission_balance=commission_balance+$3::numeric,updated_at=now() WHERE user_id=$1 AND credit_balance >= $2::numeric RETURNING credit_balance::text,commission_balance::text`,id,cost,commission).Scan(&walletAfter,&commissionAfter)
 if err==sql.ErrNoRows{writeJSON(w,402,map[string]string{"error":"insufficient partner credit balance"});return};if err!=nil{writeJSON(w,500,map[string]string{"error":"could not update partner balance"});return}
 var saleID string
 err=tx.QueryRowContext(r.Context(),`INSERT INTO partner_sales(partner_user_id,customer_id,service_key,service_name,quantity,sale_price,partner_cost,total_amount,cost_amount,commission_rate,commission_amount) VALUES($1,$2::uuid,$3,$4,$5,$6::numeric,$7::numeric,$8::numeric,$9::numeric,$10::numeric,$11::numeric) RETURNING id::text`,id,q.CustomerID,q.ServiceKey,priceName,q.Quantity,salePrice,costPrice,total,cost,rate,commission).Scan(&saleID)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not record sale"});return}
 _,err=tx.ExecContext(r.Context(),`INSERT INTO partner_ledger(partner_user_id,entry_type,wallet_delta,commission_delta,wallet_balance_after,commission_balance_after,description,reference_id) VALUES($1,'sale',$2::numeric*-1,$3::numeric,$4::numeric,$5::numeric,$6,$7::uuid)`,id,cost,commission,walletAfter,commissionAfter,"فروش "+priceName+" · مشتری "+customerName,saleID)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not record sale ledger"});return}
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not commit sale"});return}
 writeJSON(w,201,map[string]any{"sale_id":saleID,"customer":customerName,"service":priceName,"quantity":q.Quantity,"total_amount":total,"cost_amount":cost,"commission_amount":commission,"wallet_balance":walletAfter,"commission_balance":commissionAfter})
}

type partnerSaleRecord struct{ID string `json:"id"`;CustomerID string `json:"customer_id"`;CustomerName string `json:"customer_name"`;ServiceName string `json:"service_name"`;Quantity int `json:"quantity"`;TotalAmount string `json:"total_amount"`;CostAmount string `json:"cost_amount"`;CommissionAmount string `json:"commission_amount"`;CreatedAt time.Time `json:"created_at"`}
func (s *Server) listPartnerSales(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 id,ok:=partnerUserForRequest(s,r);if !ok{writeJSON(w,403,map[string]string{"error":"partner account required"});return};s.writePartnerSales(w,r,id)
}
func (s *Server) listAdminPartnerSales(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return};id:=r.PathValue("id");var exists bool
 if err:=s.db.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM partner_profiles WHERE user_id=$1)`,id).Scan(&exists);err!=nil||!exists{writeJSON(w,404,map[string]string{"error":"partner not found"});return};s.writePartnerSales(w,r,id)
}
func (s *Server) writePartnerSales(w http.ResponseWriter,r *http.Request,id string){
 rows,err:=s.db.QueryContext(r.Context(),`SELECT s.id::text,s.customer_id::text,c.name,s.service_name,s.quantity,s.total_amount::text,s.cost_amount::text,s.commission_amount::text,s.created_at FROM partner_sales s JOIN partner_customers c ON c.id=s.customer_id WHERE s.partner_user_id=$1 AND ($2='' OR s.customer_id::text=$2) ORDER BY s.created_at DESC LIMIT 2000`,id,r.URL.Query().Get("customer_id"))
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not load sales"});return};defer rows.Close()
 items:=make([]partnerSaleRecord,0)
 for rows.Next(){var v partnerSaleRecord;if err=rows.Scan(&v.ID,&v.CustomerID,&v.CustomerName,&v.ServiceName,&v.Quantity,&v.TotalAmount,&v.CostAmount,&v.CommissionAmount,&v.CreatedAt);err!=nil{writeJSON(w,500,map[string]string{"error":"could not read sales"});return};items=append(items,v)}
 if err=rows.Err();err!=nil{writeJSON(w,500,map[string]string{"error":"could not read sales"});return};writeJSON(w,200,map[string]any{"items":items})
}

func (s *Server) partnerLedger(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 id,ok:=partnerUserForRequest(s,r);if !ok{writeJSON(w,403,map[string]string{"error":"partner account required"});return};s.writePartnerLedger(w,r,id)
}
func (s *Server) adminPartnerLedger(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return};id:=r.PathValue("id");var exists bool
 if err:=s.db.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM partner_profiles WHERE user_id=$1)`,id).Scan(&exists);err!=nil||!exists{writeJSON(w,404,map[string]string{"error":"partner not found"});return};s.writePartnerLedger(w,r,id)
}
func (s *Server) writePartnerLedger(w http.ResponseWriter,r *http.Request,id string){
 rows,err:=s.db.QueryContext(r.Context(),`SELECT id,entry_type,wallet_delta::text,commission_delta::text,wallet_balance_after::text,commission_balance_after::text,description,created_at FROM partner_ledger WHERE partner_user_id=$1 ORDER BY created_at DESC,id DESC LIMIT 2000`,id)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not load account ledger"});return};defer rows.Close()
 items:=make([]map[string]any,0)
 for rows.Next(){var n int64;var typ,wd,cd,wb,cb,desc string;var at time.Time;if err=rows.Scan(&n,&typ,&wd,&cd,&wb,&cb,&desc,&at);err!=nil{writeJSON(w,500,map[string]string{"error":"could not read account ledger"});return};items=append(items,map[string]any{"id":n,"type":typ,"wallet_delta":wd,"commission_delta":cd,"wallet_balance":wb,"commission_balance":cb,"description":desc,"created_at":at})}
 if err=rows.Err();err!=nil{writeJSON(w,500,map[string]string{"error":"could not read account ledger"});return}
 var wallet,commission string
 if err=s.db.QueryRowContext(r.Context(),`SELECT credit_balance::text,commission_balance::text FROM partner_profiles WHERE user_id=$1`,id).Scan(&wallet,&commission);err!=nil{writeJSON(w,404,map[string]string{"error":"partner not found"});return}
 writeJSON(w,200,map[string]any{"items":items,"wallet_balance":wallet,"commission_balance":commission})
}

func (s *Server) adjustPartnerWallet(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return};id:=r.PathValue("id")
 var q struct{Amount string `json:"amount"`;Description string `json:"description"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16*1024)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 q.Amount=strings.TrimSpace(q.Amount);q.Description=strings.TrimSpace(q.Description)
 if len(q.Amount)<1||len(q.Amount)>17||len(q.Description)==0||len(q.Description)>500{writeJSON(w,400,map[string]string{"error":"amount and description are required"});return}
 positive:=strings.HasPrefix(q.Amount,"+");negative:=strings.HasPrefix(q.Amount,"-");amount:=strings.TrimPrefix(strings.TrimPrefix(q.Amount,"+"),"-")
 if !validPartnerMoney(amount)||amount=="0"||amount=="0.0"||amount=="0.00"{writeJSON(w,400,map[string]string{"error":"invalid non-zero wallet adjustment"});return}
 if negative{amount="-"+amount}else if positive{amount="+"+amount}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var wallet,commission string
 err=tx.QueryRowContext(r.Context(),`UPDATE partner_profiles SET credit_balance=credit_balance+$2::numeric,updated_at=now() WHERE user_id=$1 AND credit_balance+$2::numeric>=0 RETURNING credit_balance::text,commission_balance::text`,id,amount).Scan(&wallet,&commission)
 if err==sql.ErrNoRows{writeJSON(w,400,map[string]string{"error":"partner not found or adjustment would make balance negative"});return};if err!=nil{writeJSON(w,400,map[string]string{"error":"invalid wallet adjustment"});return}
 if _,err=tx.ExecContext(r.Context(),`INSERT INTO partner_ledger(partner_user_id,entry_type,wallet_delta,commission_delta,wallet_balance_after,commission_balance_after,description) VALUES($1,'adjustment',$2::numeric,0,$3::numeric,$4::numeric,$5)`,id,amount,wallet,commission,q.Description);err!=nil{writeJSON(w,500,map[string]string{"error":"could not record wallet adjustment"});return}
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not commit wallet adjustment"});return};writeJSON(w,200,map[string]any{"wallet_balance":wallet,"commission_balance":commission})
}

func (s *Server) partnerSalesReport(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 id:=r.PathValue("id")
 var summary struct{Sales int `json:"sales"`;Quantity int64 `json:"quantity"`;Revenue string `json:"revenue"`;Cost string `json:"cost"`;Commission string `json:"commission"`}
 err:=s.db.QueryRowContext(r.Context(),`SELECT count(*),COALESCE(sum(quantity),0),COALESCE(sum(total_amount),0)::text,COALESCE(sum(cost_amount),0)::text,COALESCE(sum(commission_amount),0)::text FROM partner_sales WHERE partner_user_id=$1`,id).Scan(&summary.Sales,&summary.Quantity,&summary.Revenue,&summary.Cost,&summary.Commission)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not build sales report"});return}
 rows,err:=s.db.QueryContext(r.Context(),`SELECT c.id::text,c.name,count(s.id),COALESCE(sum(s.total_amount),0)::text,COALESCE(sum(s.commission_amount),0)::text FROM partner_customers c LEFT JOIN partner_sales s ON s.customer_id=c.id WHERE c.partner_user_id=$1 GROUP BY c.id,c.name ORDER BY sum(s.total_amount) DESC NULLS LAST,c.name`,id)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"could not build customer report"});return};defer rows.Close()
 customers:=make([]map[string]any,0)
 for rows.Next(){var cid,name,revenue,commission string;var count int;if err=rows.Scan(&cid,&name,&count,&revenue,&commission);err!=nil{writeJSON(w,500,map[string]string{"error":"could not read customer report"});return};customers=append(customers,map[string]any{"customer_id":cid,"name":name,"sales":count,"revenue":revenue,"commission":commission})}
 if err=rows.Err();err!=nil{writeJSON(w,500,map[string]string{"error":"could not read customer report"});return}
 writeJSON(w,200,map[string]any{"summary":summary,"customers":customers})
}


func (s *Server) payPartnerCommission(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 if !s.authorizedAdmin(r){writeJSON(w,401,map[string]string{"error":"unauthorized"});return}
 id:=r.PathValue("id")
 var q struct{Amount string \`json:"amount"\`;Description string \`json:"description"\`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16*1024)).Decode(&q);err!=nil{writeJSON(w,400,map[string]string{"error":"invalid JSON"});return}
 q.Amount=strings.TrimSpace(q.Amount);q.Description=strings.TrimSpace(q.Description)
 if !validPartnerMoney(q.Amount)||q.Amount=="0"||q.Amount=="0.0"||q.Amount=="0.00"||len(q.Description)==0||len(q.Description)>500{writeJSON(w,400,map[string]string{"error":"a positive payout amount and description are required"});return}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};defer tx.Rollback()
 var wallet,commission string
 err=tx.QueryRowContext(r.Context(),\`UPDATE partner_profiles SET commission_balance=commission_balance-$2::numeric,updated_at=now() WHERE user_id=$1 AND commission_balance >= $2::numeric RETURNING credit_balance::text,commission_balance::text\`,id,q.Amount).Scan(&wallet,&commission)
 if err==sql.ErrNoRows{writeJSON(w,400,map[string]string{"error":"partner not found or commission balance is insufficient"});return};if err!=nil{writeJSON(w,400,map[string]string{"error":"invalid commission payout"});return}
 if _,err=tx.ExecContext(r.Context(),\`INSERT INTO partner_ledger(partner_user_id,entry_type,wallet_delta,commission_delta,wallet_balance_after,commission_balance_after,description) VALUES($1,'payout',0,$2::numeric*-1,$3::numeric,$4::numeric,$5)\`,id,q.Amount,wallet,commission,q.Description);err!=nil{writeJSON(w,500,map[string]string{"error":"could not record commission payout"});return}
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"could not commit commission payout"});return}
 writeJSON(w,200,map[string]any{"wallet_balance":wallet,"commission_balance":commission,"payout_amount":q.Amount})
}
