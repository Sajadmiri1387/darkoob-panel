import { useEffect, useState } from 'react'
import { Copy, KeyRound, Plus, RefreshCw, TicketCheck } from 'lucide-react'

export default function TunnelSales(){
 const [panels,setPanels]=useState<any[]>([]),[inbounds,setInbounds]=useState<any[]>([]),[codes,setCodes]=useState<any[]>([])
 const [panelID,setPanelID]=useState(''),[inboundID,setInboundID]=useState('')
 const [gb,setGb]=useState('10'),[days,setDays]=useState('30'),[limitIP,setLimitIP]=useState('1'),[flow,setFlow]=useState('')
 const [issued,setIssued]=useState(''),[busy,setBusy]=useState(false),[message,setMessage]=useState('')
 async function load(){
  const [p,c]=await Promise.all([fetch('/api/v1/saanei/panels',{credentials:'include'}),fetch('/api/v1/tunnel-sales/codes',{credentials:'include'})])
  const pd=await p.json(),cd=await c.json();if(!p.ok||!c.ok)throw new Error(pd.error||cd.error||'دریافت اطلاعات ناموفق بود')
  setPanels(pd.items||[]);setCodes(cd.items||[]);if(!panelID&&(pd.items||[]).length)setPanelID(pd.items[0].id)
 }
 async function loadInbounds(id:string){
  setInbounds([]);setInboundID('');if(!id)return
  const r=await fetch('/api/v1/saanei/panels/'+id+'/inbounds',{credentials:'include'});const d=await r.json()
  if(!r.ok)throw new Error(d.error||'دریافت اینباندها ناموفق بود')
  const rows=(d.items||[]).filter((x:any)=>x.enable!==false);setInbounds(rows);if(rows.length)setInboundID(String(rows[0].id))
 }
 useEffect(()=>{load().catch(e=>setMessage(e.message))},[])
 useEffect(()=>{if(panelID)loadInbounds(panelID).catch(e=>setMessage(e.message))},[panelID])
 async function create(e:React.FormEvent){
  e.preventDefault();setBusy(true);setMessage('');setIssued('')
  try{const r=await fetch('/api/v1/tunnel-sales/codes',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({panel_id:panelID,inbound_id:Number(inboundID),total_gb:Number(gb),days:Number(days),limit_ip:Number(limitIP),flow})});const d=await r.json();if(!r.ok)throw new Error(d.error||'ساخت کد ناموفق بود');setIssued(d.code);setMessage('کد فعال‌سازی ساخته شد؛ این کد فقط یک‌بار نمایش داده می‌شود.');await load()}catch(e){setMessage(e instanceof Error?e.message:'خطا')}finally{setBusy(false)}
 }
 async function copy(){if(issued){await navigator.clipboard?.writeText(issued);setMessage('کد فعال‌سازی کپی شد.')}}
 const statusLabel=(s:string)=>s==='issued'?'منتظر فعال‌سازی':s==='redeeming'?'در حال فعال‌سازی':s==='redeemed'?'فعال‌شده':'ناموفق'
 return <div className="tunnel-sales">
  <section className="dk-surface"><div className="panel-head"><div><h3>صدور کد فروش تانل</h3><span>برای مشتری کد یک‌بارمصرف بساز؛ مشتری با واردکردن آن سرویس را فعال می‌کند.</span></div><TicketCheck size={22}/></div>
   <form className="tunnel-sale-form" onSubmit={create}>
    <label>پنل سنایی<select value={panelID} onChange={e=>setPanelID(e.target.value)} required><option value="">انتخاب پنل</option>{panels.map(p=><option key={p.id} value={p.id}>{p.name}</option>)}</select></label>
    <label>اینباند<select value={inboundID} onChange={e=>setInboundID(e.target.value)} required><option value="">انتخاب اینباند</option>{inbounds.map(i=><option key={i.id} value={i.id}>{i.remark||('Inbound '+i.id)} · {i.protocol} · {i.port}</option>)}</select></label>
    <label>حجم (GB)<input type="number" min="0.1" max="100000" step="0.1" value={gb} onChange={e=>setGb(e.target.value)}/></label>
    <label>اعتبار (روز)<input type="number" min="1" max="3650" value={days} onChange={e=>setDays(e.target.value)}/></label>
    <label>محدودیت دستگاه<input type="number" min="0" max="10000" value={limitIP} onChange={e=>setLimitIP(e.target.value)}/></label>
    <label>Flow<input value={flow} onChange={e=>setFlow(e.target.value)} placeholder="اختیاری"/></label>
    <button className="primary" disabled={busy||!panelID||!inboundID}><Plus size={16}/> ساخت کد فعال‌سازی</button>
   </form>
   {issued&&<div className="tunnel-issued-code"><div><small>کد فعال‌سازی مشتری · اعتبار کد ۷ روز</small><strong>{issued}</strong></div><button className="outline" onClick={()=>void copy()}><Copy size={15}/> کپی کد</button><small>لینک فعال‌سازی مشتری: <code>/#/redeem</code></small></div>}
   {message&&<p className="account-message">{message}</p>}
   {!panels.length&&<p className="account-message">ابتدا از بخش پنل سنایی یک پنل فعال اضافه کن.</p>}
  </section>
  <section className="dk-surface"><div className="panel-head"><div><h3>کدهای صادرشده</h3><span>{codes.length} کد اخیر</span></div><button className="outline" onClick={()=>void load()}><RefreshCw size={15}/> بروزرسانی</button></div>
   <div className="tunnel-code-list">{codes.map(c=><article key={c.id}><div><b>{c.customer_name||'هنوز فعال نشده'}</b><small>{c.total_gb} GB · {c.days} روز · {c.client_email||'بدون مشتری'}</small></div><span className={'tunnel-code-status '+c.status}>{statusLabel(c.status)}</span><small>{new Date(c.created_at).toLocaleString('fa-IR')}</small></article>)}{!codes.length&&<p className="account-message">هنوز کدی صادر نشده است.</p>}</div>
  </section>
 </div>
}
