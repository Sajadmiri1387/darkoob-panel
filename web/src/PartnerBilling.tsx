import { useEffect, useMemo, useState } from 'react'
import { BadgeDollarSign, BookOpen, Plus, ReceiptText, Users } from 'lucide-react'

type Customer={id:string;name:string;phone:string;email:string;note:string}
type Price={service_key:string;name:string;sale_price:string;partner_cost:string;commission_rate:string;enabled:boolean}
type Sale={id:string;customer_id:string;customer_name:string;service_name:string;quantity:number;total_amount:string;cost_amount:string;commission_amount:string;created_at:string}
type Ledger={id:number;type:string;wallet_delta:string;commission_delta:string;wallet_balance:string;commission_balance:string;description:string;created_at:string}

export default function PartnerBilling(){
 const [customers,setCustomers]=useState<Customer[]>([]),[prices,setPrices]=useState<Price[]>([]),[sales,setSales]=useState<Sale[]>([]),[ledger,setLedger]=useState<Ledger[]>([])
 const [wallet,setWallet]=useState('0'),[commission,setCommission]=useState('0'),[name,setName]=useState(''),[phone,setPhone]=useState(''),[email,setEmail]=useState('')
 const [customerID,setCustomerID]=useState(''),[serviceKey,setServiceKey]=useState(''),[quantity,setQuantity]=useState('1'),[filter,setFilter]=useState('')
 const [busy,setBusy]=useState(false),[message,setMessage]=useState('')
 async function load(){
  const urls=['/api/v1/partner/customers','/api/v1/partner/prices','/api/v1/partner/sales','/api/v1/partner/ledger']
  const rs=await Promise.all(urls.map(u=>fetch(u,{credentials:'include'})))
  const ds=await Promise.all(rs.map(async r=>{const d=await r.json();if(!r.ok)throw new Error(d.error||'بارگذاری اطلاعات مالی ناموفق بود');return d}))
  setCustomers(ds[0].items||[]);setPrices(ds[1].items||[]);setSales(ds[2].items||[]);setLedger(ds[3].items||[])
  setWallet(ds[3].wallet_balance||'0');setCommission(ds[3].commission_balance||'0')
  if(!customerID&&ds[0].items?.length)setCustomerID(ds[0].items[0].id)
  if(!serviceKey&&ds[1].items?.length)setServiceKey(ds[1].items[0].service_key)
 }
 useEffect(()=>{load().catch(e=>setMessage(e.message))},[])
 async function addCustomer(e:React.FormEvent){
  e.preventDefault();setBusy(true);try{const r=await fetch('/api/v1/partner/customers',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({name,phone,email})});const d=await r.json();if(!r.ok)throw new Error(d.error||'ثبت مشتری ناموفق بود');setName('');setPhone('');setEmail('');setCustomerID(d.id);setMessage('مشتری ثبت شد.');await load()}catch(e){setMessage(e instanceof Error?e.message:'خطا')}finally{setBusy(false)}
 }
 async function editCustomer(customer:Customer){
  const nextName=window.prompt('نام مشتری',customer.name);if(nextName===null)return
  const nextPhone=window.prompt('شماره تماس',customer.phone||'');if(nextPhone===null)return
  const nextEmail=window.prompt('ایمیل',customer.email||'');if(nextEmail===null)return
  const nextNote=window.prompt('یادداشت',customer.note||'');if(nextNote===null)return
  setBusy(true);try{const r=await fetch('/api/v1/partner/customers/'+customer.id,{method:'PATCH',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({name:nextName,phone:nextPhone,email:nextEmail,note:nextNote})});const d=await r.json();if(!r.ok)throw new Error(d.error||'ویرایش مشتری ناموفق بود');setMessage('اطلاعات مشتری بروزرسانی شد.');await load()}catch(e){setMessage(e instanceof Error?e.message:'خطا')}finally{setBusy(false)}
 }
 async function deleteCustomer(customer:Customer){
  if(!window.confirm('مشتری '+customer.name+' حذف شود؟ در صورت داشتن سابقه فروش حذف امکان‌پذیر نیست.'))return
  setBusy(true);try{const r=await fetch('/api/v1/partner/customers/'+customer.id,{method:'DELETE',credentials:'include'});if(!r.ok){const d=await r.json().catch(()=>({}));throw new Error(d.error||'حذف مشتری ناموفق بود')}setMessage('مشتری حذف شد.');if(customerID===customer.id)setCustomerID('');await load()}catch(e){setMessage(e instanceof Error?e.message:'خطا')}finally{setBusy(false)}
 }
 async function createSale(e:React.FormEvent){
  e.preventDefault();if(!customerID||!serviceKey)return;setBusy(true);try{const r=await fetch('/api/v1/partner/sales',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({customer_id:customerID,service_key:serviceKey,quantity:Number(quantity)})});const d=await r.json();if(!r.ok)throw new Error(d.error||'ثبت فروش ناموفق بود');setMessage('فروش ثبت شد · مبلغ '+d.total_amount+' · پورسانت '+d.commission_amount);await load()}catch(e){setMessage(e instanceof Error?e.message:'خطا')}finally{setBusy(false)}
 }
 const filteredSales=useMemo(()=>filter?sales.filter(s=>s.customer_id===filter):sales,[sales,filter])
 const selectedPrice=prices.find(p=>p.service_key===serviceKey)
 return <div className="partner-billing">
  <section className="partner-billing-stats">
   <article><BadgeDollarSign/><small>اعتبار قابل استفاده</small><b>{wallet}</b></article>
   <article><ReceiptText/><small>پورسانت ثبت‌شده</small><b>{commission}</b></article>
   <article><Users/><small>مشتریان</small><b>{customers.length}</b></article>
   <article><BookOpen/><small>تعداد فروش</small><b>{sales.length}</b></article>
  </section>
  <div className="partner-billing-grid">
   <section className="dk-surface"><div className="panel-head"><div><h3>ثبت مشتری جدید</h3><span>دفتر مشتریان اختصاصی این همکار</span></div></div>
    <form className="partner-create" onSubmit={addCustomer}><label>نام مشتری<input value={name} onChange={e=>setName(e.target.value)} required maxLength={120}/></label><label>شماره تماس<input value={phone} onChange={e=>setPhone(e.target.value)} maxLength={40}/></label><label>ایمیل<input type="email" value={email} onChange={e=>setEmail(e.target.value)}/></label><button className="primary" disabled={busy||!name.trim()}><Plus size={15}/> ثبت مشتری</button></form>
    <div className="partner-billing-list">{customers.map(c=><article key={c.id}><div><b>{c.name}</b><small>{c.phone||c.email||'بدون اطلاعات تماس'}</small><small>{sales.filter(s=>s.customer_id===c.id).length} فروش</small></div><div className="partner-customer-actions"><button type="button" className="outline" disabled={busy} onClick={()=>void editCustomer(c)}>ویرایش</button><button type="button" className="danger" disabled={busy} onClick={()=>void deleteCustomer(c)}>حذف</button></div></article>)}{!customers.length&&<p className="account-message">هنوز مشتری ثبت نشده است.</p>}</div>
   </section>
   <section className="dk-surface"><div className="panel-head"><div><h3>ثبت فروش</h3><span>مبلغ و پورسانت از تعرفه اختصاصی محاسبه می‌شود</span></div></div>
    <form className="partner-create" onSubmit={createSale}><label>مشتری<select value={customerID} onChange={e=>setCustomerID(e.target.value)} required><option value="">انتخاب مشتری</option>{customers.map(c=><option key={c.id} value={c.id}>{c.name}</option>)}</select></label><label>خدمت / محصول<select value={serviceKey} onChange={e=>setServiceKey(e.target.value)} required><option value="">انتخاب تعرفه</option>{prices.filter(p=>p.enabled).map(p=><option key={p.service_key} value={p.service_key}>{p.name} · {p.sale_price}</option>)}</select></label><label>تعداد<input type="number" min="1" max="10000" value={quantity} onChange={e=>setQuantity(e.target.value)}/></label>
     {selectedPrice&&<div className="partner-sale-preview"><span>قیمت فروش: {selectedPrice.sale_price}</span><span>هزینه همکار: {selectedPrice.partner_cost}</span><span>سهم پورسانت: {selectedPrice.commission_rate}% از اختلاف قیمت</span></div>}
     <button className="primary" disabled={busy||!customerID||!selectedPrice}>ثبت فروش و محاسبه حساب</button>
    </form>
    {!prices.some(p=>p.enabled)&&<p className="account-message">هنوز تعرفه فعالی برای این حساب تعریف نشده؛ مدیر باید ابتدا لیست قیمت اختصاصی را تنظیم کند.</p>}
   </section>
  </div>
  <section className="dk-surface"><div className="panel-head"><div><h3>گزارش فروش مشتریان</h3><span>فروش‌ها همراه با هزینه و پورسانت هر ردیف</span></div><select value={filter} onChange={e=>setFilter(e.target.value)}><option value="">همه مشتریان</option>{customers.map(c=><option key={c.id} value={c.id}>{c.name}</option>)}</select></div>
   <div className="partner-sales-table"><div className="partner-sales-head"><span>مشتری / خدمت</span><span>تعداد</span><span>مبلغ فروش</span><span>هزینه</span><span>پورسانت</span><span>تاریخ</span></div>
    {filteredSales.map(s=><div className="partner-sales-row" key={s.id}><span><b>{s.customer_name}</b><small>{s.service_name}</small></span><span>{s.quantity}</span><span>{s.total_amount}</span><span>{s.cost_amount}</span><strong>{s.commission_amount}</strong><span>{new Date(s.created_at).toLocaleDateString('fa-IR')}</span></div>)}
    {!filteredSales.length&&<p className="account-message">فروشی برای این فیلتر ثبت نشده است.</p>}
   </div>
  </section>
  <section className="dk-surface"><div className="panel-head"><div><h3>دفتر گردش حساب</h3><span>ثبت افزایش/کاهش اعتبار و فروش‌ها</span></div></div>
   <div className="partner-ledger-list">{ledger.map(x=><article key={x.id}><div><b>{x.description}</b><small>{new Date(x.created_at).toLocaleString('fa-IR')}</small></div><span className={Number(x.wallet_delta)<0?'negative':''}>اعتبار: {x.wallet_delta}</span><span>پورسانت: {x.commission_delta}</span><small>مانده: {x.wallet_balance} · پورسانت: {x.commission_balance}</small></article>)}{!ledger.length&&<p className="account-message">گردش حسابی ثبت نشده است.</p>}</div>
  </section>
  {message&&<p className="account-message">{message}</p>}
 </div>
}
