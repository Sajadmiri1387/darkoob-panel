import { useEffect, useState } from 'react'
import { Cloud, Globe2, RefreshCw, ShieldCheck, Trash2 } from 'lucide-react'

export default function CloudflareManager(){
 const [items,setItems]=useState<any[]>([]),[nodes,setNodes]=useState<any[]>([])
 const [form,setForm]=useState({name:'',zone_id:'',domain:'',record_type:'A',proxied:false,token:''})
 const [nodeByConnection,setNodeByConnection]=useState<Record<string,string>>({})
 const [busy,setBusy]=useState(false),[message,setMessage]=useState('')
 async function load(){
  const [a,b]=await Promise.all([fetch('/api/v1/cloudflare/connections',{credentials:'include'}),fetch('/api/v1/nodes',{credentials:'include'})])
  const ad=await a.json(),bd=await b.json()
  if(!a.ok)throw new Error(ad.error||'دریافت اتصال‌های Cloudflare ناموفق بود')
  setItems(ad.items||[]);setNodes(bd.items||[])
 }
 useEffect(()=>{load().catch(e=>setMessage(e.message))},[])
 async function add(e:React.FormEvent){
  e.preventDefault();setBusy(true);setMessage('')
  try{const r=await fetch('/api/v1/cloudflare/connections',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify(form)});const d=await r.json();if(!r.ok)throw new Error(d.error||'ثبت اتصال ناموفق بود');setForm({name:'',zone_id:'',domain:'',record_type:'A',proxied:false,token:''});setMessage('اتصال Cloudflare با موفقیت اعتبارسنجی و ذخیره شد.');await load()}catch(e){setMessage(e instanceof Error?e.message:'خطا')}finally{setBusy(false)}
 }
 async function sync(id:string){
  const node_id=nodeByConnection[id];if(!node_id){setMessage('ابتدا سرور مقصد را انتخاب کن.');return}
  setBusy(true);setMessage('')
  try{const r=await fetch('/api/v1/cloudflare/dns/sync',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({connection_id:id,node_id})});const d=await r.json();if(!r.ok)throw new Error(d.error||'بروزرسانی DNS ناموفق بود');setMessage('DNS بروزرسانی شد: '+d.domain+' ← '+d.ip);await load()}catch(e){setMessage(e instanceof Error?e.message:'خطا')}finally{setBusy(false)}
 }
 async function remove(id:string){if(!window.confirm('اتصال Cloudflare حذف شود؟'))return;setBusy(true);try{const r=await fetch('/api/v1/cloudflare/connections/'+id,{method:'DELETE',credentials:'include'});if(!r.ok)throw new Error('حذف اتصال ناموفق بود');await load()}catch(e){setMessage(e instanceof Error?e.message:'خطا')}finally{setBusy(false)}}
 return <div className="cloudflare-manager">
  <section className="dk-surface"><div className="panel-head"><div><h3>اتصال Cloudflare</h3><span>مدیریت DNS دامنه‌ها و همگام‌سازی IP سرورها</span></div><Cloud size={22}/></div>
   <div className="partner-provisioning-note"><ShieldCheck size={17}/> توکن فقط در سرور نگهداری و با کلید نصب رمزنگاری می‌شود. دسترسی لازم: Zone Read و DNS Edit.</div>
   <form className="cloudflare-form" onSubmit={add}>
    <label>نام اتصال<input value={form.name} onChange={e=>setForm({...form,name:e.target.value})} required placeholder="دامنه اصلی"/></label>
    <label>Zone ID<input value={form.zone_id} onChange={e=>setForm({...form,zone_id:e.target.value})} required/></label>
    <label>دامنه رکورد<input value={form.domain} onChange={e=>setForm({...form,domain:e.target.value})} required placeholder="edge.example.com"/></label>
    <label>نوع رکورد<select value={form.record_type} onChange={e=>setForm({...form,record_type:e.target.value})}><option value="A">A · IPv4</option><option value="AAAA">AAAA · IPv6</option></select></label>
    <label>API Token<input type="password" value={form.token} onChange={e=>setForm({...form,token:e.target.value})} required autoComplete="new-password"/></label>
    <label className="cloudflare-check"><input type="checkbox" checked={form.proxied} onChange={e=>setForm({...form,proxied:e.target.checked})}/> فعال‌سازی Proxy ابری</label>
    <button className="primary" disabled={busy}><ShieldCheck size={16}/> تست و ذخیره اتصال</button>
   </form>
  </section>
  <section className="dk-surface"><div className="panel-head"><div><h3>دامنه‌های متصل</h3><span>انتخاب سرور و بروزرسانی خودکار رکورد DNS</span></div><button className="outline" onClick={()=>void load()}><RefreshCw size={15}/> بروزرسانی</button></div>
   <div className="cloudflare-list">{items.map(x=><article key={x.id}><div className="cloudflare-domain"><Globe2/><div><b>{x.domain}</b><small>{x.name} · {x.record_type} · {x.proxied?'Proxy روشن':'DNS only'}</small></div></div><div className="cloudflare-actions"><select value={nodeByConnection[x.id]||x.node_id||''} onChange={e=>setNodeByConnection({...nodeByConnection,[x.id]:e.target.value})}><option value="">انتخاب سرور مقصد</option>{nodes.map(n=><option key={n.id} value={n.id}>{n.name} · {n.public_address||n.status}</option>)}</select><button className="primary" disabled={busy} onClick={()=>void sync(x.id)}><RefreshCw size={14}/> همگام‌سازی IP</button><button className="danger" disabled={busy} onClick={()=>void remove(x.id)}><Trash2 size={14}/></button></div></article>)}{!items.length&&<p className="account-message">هنوز اتصال Cloudflare ثبت نشده است.</p>}</div>
  </section>
  {message&&<p className="account-message">{message}</p>}
 </div>
}
