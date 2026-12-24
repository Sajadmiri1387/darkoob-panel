import { useEffect, useMemo, useState } from 'react'
import { Copy, KeyRound, ShieldCheck, UserPlus } from 'lucide-react'

type Panel = { id: string; name: string; last_status: string }
type Inbound = { id: number; remark?: string; protocol?: string; port?: number; enable?: boolean; clients?: any[] }

export default function PartnerProvisioning() {
 const [panels,setPanels]=useState<Panel[]>([]),[allowance,setAllowance]=useState<any>(null)
 const [panelID,setPanelID]=useState('')
 const [inbounds,setInbounds]=useState<Inbound[]>([])
 const [inboundID,setInboundID]=useState('')
 const [customer,setCustomer]=useState('')
 const [gb,setGb]=useState('10')
 const [days,setDays]=useState('30')
 const [limitIP,setLimitIP]=useState('1')
 const [flow,setFlow]=useState('')
 const [busy,setBusy]=useState(false)
 const [message,setMessage]=useState('')
 const [issued,setIssued]=useState<{email:string;links:any}|null>(null)
 const selectedInbound=useMemo(()=>inbounds.find(x=>String(x.id)===inboundID),[inbounds,inboundID])

 async function loadPanels(){
  const me=await fetch('/api/v1/partner/me',{credentials:'include'});if(me.ok){const md=await me.json();setAllowance(md.partner)}
  const r=await fetch('/api/v1/saanei/panels',{credentials:'include'})
  if(!r.ok)throw new Error('پنل سنایی اختصاص‌یافته در دسترس نیست.')
  const d=await r.json();const rows:Panel[]=d.items||[]
  setPanels(rows)
  if(rows.length&&!panelID)setPanelID(rows[0].id)
 }
 async function loadInbounds(id:string){
  setInbounds([]);setInboundID('')
  if(!id)return
  const r=await fetch('/api/v1/saanei/panels/'+id+'/inbounds',{credentials:'include'})
  if(!r.ok)throw new Error('دریافت اینباندهای پنل ناموفق بود.')
  const d=await r.json();const rows:Inbound[]=(d.items||[]).filter((x:Inbound)=>x.enable!==false)
  setInbounds(rows)
  if(rows.length)setInboundID(String(rows[0].id))
 }
 useEffect(()=>{loadPanels().catch(e=>setMessage(e.message))},[])
 useEffect(()=>{if(panelID)loadInbounds(panelID).catch(e=>setMessage(e.message))},[panelID])

 async function create(e:React.FormEvent){
  e.preventDefault();if(!selectedInbound||!customer.trim())return
  setBusy(true);setMessage('');setIssued(null)
  try{
   const slug=customer.toLowerCase().normalize('NFKD').replace(/[^a-z0-9]+/g,'-').replace(/^-|-$/g,'').slice(0,32)||'customer'
   const email=slug+'-'+Date.now().toString(36)+'@darkoob.local'
   const expiryTime=Date.now()+Number(days)*86400000
   const r=await fetch('/api/v1/saanei/panels/'+panelID+'/clients',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({inbound_id:Number(inboundID),email,comment:customer.trim(),expiry_time:expiryTime,total_gb:Number(gb),limit_ip:Number(limitIP),flow})})
   const d=await r.json();if(!r.ok)throw new Error(d.error||'ساخت کانفیگ ناموفق بود.')
   const lr=await fetch('/api/v1/saanei/panels/'+panelID+'/clients/'+encodeURIComponent(email)+'/links',{credentials:'include'})
   const ld=lr.ok?await lr.json():{links:null}
   setIssued({email,links:ld.links})
   const me=await fetch('/api/v1/partner/me',{credentials:'include'});if(me.ok){const md=await me.json();setAllowance(md.partner)}
   setMessage('کانفیگ ساخته شد. اطلاعات اشتراک را فقط در اختیار مشتری مربوطه قرار بده.')
  }catch(e){setMessage(e instanceof Error?e.message:'خطای نامشخص')}
  finally{setBusy(false)}
 }
 const copy=(value:string)=>{void navigator.clipboard?.writeText(value).then(()=>setMessage('کپی شد.'))}
 const linksText=issued?JSON.stringify(issued.links,null,2):''
 return <section className="dk-surface partner-provisioning">
  <div className="panel-head"><div><h3>صدور کانفیگ مشتری</h3><span>ساخت کاربر روی اینباندهای پنل سنایی اختصاص‌یافته</span></div><KeyRound size={21}/></div>
  <div className="partner-provisioning-note"><ShieldCheck size={17}/> فقط پنل‌هایی نمایش داده می‌شوند که مدیر به حساب همکاری اختصاص داده است.</div>{allowance&&<div className="partner-provisioning-summary"><span>سهمیه حجم باقی‌مانده: <b>{Number(allowance.quota_gb)===0?'نامحدود':Math.max(0,Number(allowance.quota_gb)-Number(allowance.used_gb)).toFixed(1)+' GB'}</b></span><span>تعداد کاربر باقی‌مانده: <b>{Number(allowance.user_quota)===0?'نامحدود':Math.max(0,Number(allowance.user_quota)-Number(allowance.used_users))}</b></span></div>}
  <form className="partner-provisioning-form" onSubmit={create}>
   <label>پنل سنایی<select value={panelID} onChange={e=>setPanelID(e.target.value)} required><option value="">انتخاب پنل</option>{panels.map(p=><option key={p.id} value={p.id}>{p.name} · {p.last_status}</option>)}</select></label>
   <label>نوع اینباند / پروتکل<select value={inboundID} onChange={e=>setInboundID(e.target.value)} required><option value="">انتخاب اینباند</option>{inbounds.map(i=><option key={i.id} value={i.id}>{i.remark||('Inbound '+i.id)} · {(i.protocol||'unknown').toUpperCase()} · {i.port}</option>)}</select></label>
   <label>نام مشتری<input value={customer} onChange={e=>setCustomer(e.target.value)} required maxLength={100} placeholder="نام و نام خانوادگی"/></label>
   <label>حجم کانفیگ (GB)<input type="number" min="0.1" max="100000" step="0.1" value={gb} onChange={e=>setGb(e.target.value)} required/></label>
   <label>مدت اعتبار (روز)<input type="number" min="1" max="3650" value={days} onChange={e=>setDays(e.target.value)} required/></label>
   <label>محدودیت دستگاه<input type="number" min="0" max="10000" value={limitIP} onChange={e=>setLimitIP(e.target.value)} required/></label>
   <label>Flow (در صورت نیاز)<input value={flow} onChange={e=>setFlow(e.target.value)} placeholder="مثلاً xtls-rprx-vision"/></label>
   <div className="partner-provisioning-summary"><span>اینباند انتخابی: <b>{selectedInbound?.remark||selectedInbound?.protocol||'—'}</b></span><span>پورت: <b>{selectedInbound?.port||'—'}</b></span><span>اعتبار: <b>{days} روز</b></span><span>حجم: <b>{gb} گیگابایت</b></span></div>
   <button className="primary" disabled={busy||!panelID||!inboundID||!customer.trim()}><UserPlus size={16}/>{busy?'در حال ساخت کانفیگ…':'ساخت کانفیگ مشتری'}</button>
  </form>
  {message&&<p className="account-message">{message}</p>}
  {issued&&<div className="partner-issued-config"><div className="panel-head"><div><h4>کانفیگ صادرشده</h4><span>شناسه: {issued.email}</span></div><span className="status-pill online">فعال</span></div>{issued.links?<><pre>{linksText}</pre><button className="outline" type="button" onClick={()=>copy(linksText)}><Copy size={15}/> کپی اطلاعات اشتراک</button></>:<p className="account-message">کاربر ساخته شد؛ این نسخه از پنل لینک اشتراک را برنگرداند. شناسه مشتری: {issued.email}</p>}</div>}
  {!panels.length&&<p className="account-message">برای صدور کانفیگ، مدیر باید ابتدا یک پنل سنایی و دسترسی آن را برای این همکار تنظیم کند.</p>}
 </section>
}
