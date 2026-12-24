import { useState } from 'react'
import { CheckCircle2, KeyRound, ShieldCheck } from 'lucide-react'

export default function TunnelRedeem(){
 const [code,setCode]=useState(''),[name,setName]=useState(''),[busy,setBusy]=useState(false),[message,setMessage]=useState('')
 const [result,setResult]=useState<any>(null)
 async function redeem(e:React.FormEvent){
  e.preventDefault();setBusy(true);setMessage('');setResult(null)
  try{const r=await fetch('/api/v1/tunnel-sales/redeem',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({code,customer_name:name})});const d=await r.json();if(!r.ok)throw new Error(d.error||'فعال‌سازی ناموفق بود');setResult(d);setMessage('سرویس با موفقیت فعال شد. اطلاعات اتصال را ذخیره کن.')}catch(e){setMessage(e instanceof Error?e.message:'خطا')}finally{setBusy(false)}
 }
 return <div className="tunnel-redeem"><section className="dk-surface"><div className="panel-head"><div><h3>فعال‌سازی کد تانل</h3><span>کد دریافتی را وارد کن تا سرویس روی سرور فعال شود.</span></div><KeyRound size={22}/></div>
  <div className="partner-provisioning-note"><ShieldCheck size={17}/> هر کد فقط یک‌بار قابل استفاده است و پس از فعال‌سازی به نام شما ثبت می‌شود.</div>
  <form className="tunnel-redeem-form" onSubmit={redeem}><label>کد فعال‌سازی<input value={code} onChange={e=>setCode(e.target.value.toUpperCase())} required placeholder="DK-..." autoCapitalize="characters"/></label><label>نام مشتری<input value={name} onChange={e=>setName(e.target.value)} required maxLength={120} placeholder="نام و نام خانوادگی"/></label><button className="primary" disabled={busy}>{busy?'در حال فعال‌سازی…':'فعال‌سازی سرویس'}</button></form>
  {message&&<p className="account-message">{message}</p>}
  {result&&<div className="tunnel-redeem-result"><h4><CheckCircle2 size={18}/> سرویس فعال شد</h4><p>مشتری: {result.customer_name}</p><p>شناسه: <code>{result.client_email}</code></p><p>حجم: {result.total_gb} GB</p><p>انقضا: {new Date(result.expires_at).toLocaleString('fa-IR')}</p>{result.links?<pre>{JSON.stringify(result.links,null,2)}</pre>:<p>پنل متصل لینک اشتراک ارائه نکرد؛ شناسه مشتری را نگه دار.</p>}</div>}
 </section></div>
}
