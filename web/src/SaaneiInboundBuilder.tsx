import { useEffect, useState } from 'react'
import { Copy, Fingerprint, Plus, ShieldCheck, WandSparkles } from 'lucide-react'

type Panel={id:string;name:string;last_status:string}
type Created={inbound_id:number;port:number;server_name:string;dest:string;public_key:string;short_id:string;flow:string}
export default function SaaneiInboundBuilder(){
 const [panels,setPanels]=useState<Panel[]>([]),[panelID,setPanelID]=useState('')
 const [remark,setRemark]=useState('Direct · VLESS Reality'),[port,setPort]=useState('443'),[dest,setDest]=useState('www.microsoft.com:443'),[sni,setSni]=useState('www.microsoft.com')
 const [busy,setBusy]=useState(false),[message,setMessage]=useState(''),[created,setCreated]=useState<Created|null>(null)
 useEffect(()=>{fetch('/api/v1/saanei/panels',{credentials:'include'}).then(async r=>{const d=await r.json();if(!r.ok)throw new Error(d.error||'دریافت پنل‌ها ناموفق بود');setPanels(d.items||[]);if(d.items?.length)setPanelID(d.items[0].id)}).catch(e=>setMessage(e.message))},[])
 async function create(e:React.FormEvent){e.preventDefault();setBusy(true);setMessage('');setCreated(null)
  try{const r=await fetch('/api/v1/saanei/panels/'+panelID+'/inbounds/reality',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({remark,port:Number(port),dest,server_name:sni})});const d=await r.json();if(!r.ok)throw new Error(d.error||'ساخت اینباند ناموفق بود');setCreated(d);setMessage('اینباند VLESS Reality ساخته شد. کلید خصوصی داخل پنل سنایی باقی مانده است.')}
  catch(e){setMessage(e instanceof Error?e.message:'خطای نامشخص')}
  finally{setBusy(false)}
 }
 const copy=(v:string)=>{void navigator.clipboard?.writeText(v).then(()=>setMessage('کپی شد.'))}
 return <div className="saanei-inbound-builder">
  <section className="dk-surface"><div className="panel-head"><div><h3>سازنده هوشمند اینباند مستقیم</h3><span>ساخت VLESS + REALITY با کلید اختصاصی و تنظیمات امن پیش‌فرض</span></div><WandSparkles size={22}/></div>
   <div className="partner-provisioning-note"><ShieldCheck size={17}/> دارکوب کلید X25519 را از خود پنل می‌گیرد؛ کلید خصوصی به مرورگر ارسال نمی‌شود. قبل از ساخت، پورت آزاد بررسی می‌شود.</div>
   <form className="saanei-reality-form" onSubmit={create}>
    <label>پنل سنایی<select value={panelID} onChange={e=>setPanelID(e.target.value)} required><option value="">انتخاب پنل</option>{panels.map(p=><option key={p.id} value={p.id}>{p.name} · {p.last_status}</option>)}</select></label>
    <label>نام اینباند<input value={remark} onChange={e=>setRemark(e.target.value)} maxLength={120} required/></label>
    <label>پورت ورودی<input type="number" min="1" max="65535" value={port} onChange={e=>setPort(e.target.value)} required/></label>
    <label>REALITY Destination<input value={dest} onChange={e=>setDest(e.target.value)} required placeholder="www.microsoft.com:443"/></label>
    <label>SNI / Server Name<input value={sni} onChange={e=>setSni(e.target.value)} required placeholder="www.microsoft.com"/></label>
    <div className="saanei-reality-summary"><span>پروتکل <b>VLESS</b></span><span>امنیت <b>REALITY</b></span><span>Network <b>TCP</b></span><span>Flow <b>xtls-rprx-vision</b></span><span>Fingerprint <b>Chrome</b></span></div>
    <button className="primary" disabled={busy||!panelID}><Plus size={16}/>{busy?'در حال ساخت و بررسی…':'ساخت اینباند مستقیم'}</button>
   </form>
   {message&&<p className="account-message">{message}</p>}
   {!panels.length&&<p className="account-message">ابتدا یک پنل سنایی متصل کن.</p>}
  </section>
  {created&&<section className="dk-surface saanei-reality-result"><div className="panel-head"><div><h3>اینباند ساخته شد</h3><span>شناسه اینباند: {created.inbound_id||'برای دریافت، صفحه پنل سنایی را تازه‌سازی کن'}</span></div><Fingerprint size={22}/></div>
   <div className="saanei-reality-keys"><div><small>REALITY Public Key</small><code>{created.public_key}</code><button className="outline" type="button" onClick={()=>copy(created.public_key)}><Copy size={14}/> کپی</button></div><div><small>Short ID</small><code>{created.short_id}</code><button className="outline" type="button" onClick={()=>copy(created.short_id)}><Copy size={14}/> کپی</button></div></div>
   <div className="partner-provisioning-note">کلید خصوصی روی پنل سنایی ذخیره شده است. برای ساخت کانفیگ مشتری، از صفحه پنل سنایی یا پنل همکاری استفاده کن. Destination باید از شبکه سرور و کاربران قابل دسترس باشد.</div>
  </section>}
 </div>
}
