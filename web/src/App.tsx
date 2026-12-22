import { useEffect, useState } from 'react'
import { Activity, ArrowDownUp, Bell, Cable, CheckCircle2, ChevronLeft, CircleHelp, Cpu, Globe2, LayoutDashboard, Menu, Network, Plus, Pencil, Eye, Server, Settings, ShieldCheck, X, RefreshCw, Trash2, History } from 'lucide-react'

type PlanState = { tier: 'standard' | 'premium'; license_status: string; installation_id: string; expires_at?: string; features: string[] }

function PlanSection() {
 const [plan, setPlan] = useState<PlanState | null>(null)
 const [failed, setFailed] = useState(false)
 useEffect(() => {
  let alive = true
  fetch('/api/v1/plan').then(r => { if (!r.ok) throw new Error('plan unavailable'); return r.json() })
   .then(data => { if (alive) setPlan(data as PlanState) })
   .catch(() => { if (alive) { if (import.meta.env.VITE_STATIC_PREVIEW === 'true') setPlan({ tier: 'standard', license_status: 'preview', installation_id: 'preview-only', features: [] }); else setFailed(true) } })
  return () => { alive = false }
 }, [])
 const premium = plan?.tier === 'premium' && plan.license_status === 'active'
 return <section className="plans">
  <div className="plans-heading"><div><h3>نسخه و اشتراک</h3><span>یک نصب، دو سطح دسترسی؛ ارتقا بدون نصب مجدد</span></div><span className={premium ? 'plan-state premium-state' : 'plan-state'}>{plan ? (plan.license_status === 'preview' ? 'STATIC PREVIEW' : premium ? 'PREMIUM ACTIVE' : 'STANDARD ACTIVE') : (failed ? 'وضعیت نامشخص' : 'در حال بررسی')}</span></div>
  <div className="plan-cards">
   <article className={premium ? 'plan-card' : 'plan-card selected'}><div className="plan-card-top"><div><b>Standard</b><small>نسخه معمولی</small></div><span className="plan-price">رایگان</span></div><p>داشبورد و امکانات پایه مدیریت سرورها و تانل‌ها.</p><div className="plan-foot">{!premium && <span className="plan-check">✓ نسخه فعال فعلی</span>}<span>بدون نیاز به لایسنس</span></div></article>
   <article className={premium ? 'plan-card premium-card selected' : 'plan-card premium-card'}><div className="plan-card-top"><div><b>Premium</b><small>نسخه حرفه‌ای</small></div><span className="plan-price">با لایسنس</span></div><p>قابلیت‌های پیشرفته مانند چندمسیره، Failover، انتقال پورت و مانیتورینگ حرفه‌ای.</p><div className="plan-foot">{premium ? <span className="plan-check">✓ لایسنس فعال</span> : <span className="locked-label">🔒 نیازمند لایسنس</span>}<span>{premium && plan?.expires_at ? 'اعتبار تا ' + new Date(plan.expires_at).toLocaleDateString('fa-IR') : 'فعال‌سازی از پنل مالک پس از تکمیل ورود امن'}</span></div></article>
  </div>
  {plan && plan.license_status !== 'preview' && <div className="install-id">شناسه نصب: <code>{plan.installation_id}</code></div>}{plan?.license_status === 'preview' && <div className="install-id">این فقط پیش‌نمایش ظاهری است؛ به سرور و دیتابیس واقعی متصل نیست.</div>}
 </section>
}


type SessionUser = { email: string; role: string }

function AccountLicenseSection() {
 const [user,setUser] = useState<SessionUser | null>(null)
 const [email,setEmail] = useState('')
 const [password,setPassword] = useState('')
 const [license,setLicense] = useState('')
 const [message,setMessage] = useState('')
 const [busy,setBusy] = useState(false)
 useEffect(() => {
  fetch('/api/v1/auth/me',{credentials:'include'}).then(async r => { if(!r.ok) return null; return r.json() })
   .then(data => { if(data?.user) setUser(data.user as SessionUser) }).catch(() => {})
 },[])
 async function login(e: React.FormEvent) {
  e.preventDefault(); setBusy(true); setMessage('')
  try {
   const r=await fetch('/api/v1/auth/login',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({email,password})})
   const data=await r.json()
   if(!r.ok) throw new Error(data.error || 'ورود ناموفق بود')
   setUser(data.user); setPassword(''); setMessage('ورود با موفقیت انجام شد.')
  } catch(err) { setMessage(err instanceof Error ? err.message : 'خطا در ورود') }
  finally { setBusy(false) }
 }
 async function activate(e: React.FormEvent) {
  e.preventDefault(); setBusy(true); setMessage('')
  try {
   const r=await fetch('/api/v1/license/activate',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({license})})
   const data=await r.json()
   if(!r.ok) throw new Error(data.error || 'فعال‌سازی ناموفق بود')
   setMessage('لایسنس پریمیوم فعال شد. صفحه را تازه‌سازی کن.')
   setLicense('')
  } catch(err) { setMessage(err instanceof Error ? err.message : 'خطا در فعال‌سازی') }
  finally { setBusy(false) }
 }
 async function logout() {
  await fetch('/api/v1/auth/logout',{method:'POST',credentials:'include'})
  setUser(null); setMessage('از حساب خارج شدی.')
 }
 return <section className="account-panel">
  <div className="plans-heading"><div><h3>مدیریت حساب و لایسنس</h3><span>ورود مالک پنل و فعال‌سازی Premium</span></div>{user && <span className="plan-state premium-state">وارد شده</span>}</div>
  {!user ? <form className="account-form" onSubmit={login}>
   <label>ایمیل مالک<input type="email" autoComplete="username" value={email} onChange={e=>setEmail(e.target.value)} placeholder="owner@example.com" required /></label>
   <label>رمز عبور<input type="password" autoComplete="current-password" value={password} onChange={e=>setPassword(e.target.value)} placeholder="رمز عبور مالک" required /></label>
   <button className="primary" type="submit" disabled={busy}>{busy ? 'در حال بررسی…' : 'ورود مدیر'}</button>
  </form> : <div className="account-form">
   <div className="account-user"><b>{user.email}</b><span>{user.role}</span><button className="outline" type="button" onClick={logout}>خروج</button></div>
   <form onSubmit={activate}><label>کد لایسنس پریمیوم<input value={license} onChange={e=>setLicense(e.target.value)} placeholder="payload.signature" required /></label><button className="primary" type="submit" disabled={busy || !license.trim()}>{busy ? 'در حال فعال‌سازی…' : 'فعال‌سازی Premium'}</button></form>
  </div>}
  {message && <p className="account-message">{message}</p>}
  <small className="account-hint">برای ساخت حساب مالک، متغیرهای OWNER_EMAIL و OWNER_PASSWORD را هنگام اولین اجرای API تنظیم کن. رمز عبور حداقل ۱۴ کاراکتر باشد.</small>
 </section>
}

function NetworkTopology() {
 return <section className="topology-panel">
  <div className="panel-head"><div><h3>توپولوژی ارتباطات</h3><span>نمای مفهومی مسیر ورودی تا خروجی شبکه</span></div><span className="topology-state"><i/> بدون اتصال زنده</span></div>
  <div className="topology-canvas" dir="ltr">
   <div className="topology-grid"/>
   <svg className="topology-lines" viewBox="0 0 900 250" preserveAspectRatio="none" aria-hidden="true"><defs><linearGradient id="routeGlow"><stop offset="0%" stopColor="#54b8ff"/><stop offset="50%" stopColor="#9b83ff"/><stop offset="100%" stopColor="#55d6b0"/></linearGradient></defs><path className="route-halo" d="M170 125 C330 10 565 240 730 125"/><path className="route-line" d="M170 125 C330 10 565 240 730 125"/><path className="route-dash" d="M170 125 C330 10 565 240 730 125"/></svg>
   <div className="topo-node iran-node"><div className="topo-icon"><Server size={22}/></div><div><b>Iran · Edge</b><span>Tehran / ورودی کاربران</span><small><i/> در انتظار Agent</small></div></div>
   <div className="topo-node nl-node"><div className="topo-icon exit-icon"><Globe2 size={22}/></div><div><b>Netherlands · Exit</b><span>Amsterdam / خروج اینترنت</span><small><i/> در انتظار Agent</small></div></div>
   <div className="route-chip"><ArrowDownUp size={14}/> مسیر پیشنهادی <span>IR → NL</span></div>
  </div>
  <div className="topology-legend"><span><i className="legend-blue"/> سرور ورودی</span><span><i className="legend-purple"/> مسیر ارتباطی مفهومی</span><span><i className="legend-green"/> سرور خروجی</span><small>این دیاگرام نمایشی است و وضعیت واقعی شبکه را گزارش نمی‌کند.</small></div>
 </section>
}

function TrafficMonitor() {
 return <section className="traffic-panel">
  <div className="panel-head"><div><h3>مانیتورینگ ترافیک</h3><span>پهنای باند ورودی و خروجی</span></div><span className="topology-state"><i/> منتظر داده Agent</span></div>
  <div className="traffic-empty"><div className="traffic-bars"><span/><span/><span/><span/><span/><span/><span/><span/><span/><span/><span/><span/></div><div className="traffic-empty-copy"><Activity size={20}/><b>هنوز داده‌ای ثبت نشده است</b><span>پس از اتصال Agentها، نمودار زنده ترافیک در این قسمت نمایش داده می‌شود.</span></div></div>
  <div className="traffic-summary"><div><span>دانلود</span><b>— <small>Mbps</small></b></div><div><span>آپلود</span><b>— <small>Mbps</small></b></div><div><span>Latency</span><b>— <small>ms</small></b></div><div><span>Packet Loss</span><b>— <small>%</small></b></div></div>
 </section>
}


function LiveStats(){
 const [data,setData]=useState<any>(null);const [metrics,setMetrics]=useState<any[]>([]);
 useEffect(()=>{let active=true;const load=async()=>{try{const [sr,mr]=await Promise.all([fetch('/api/v1/summary',{credentials:'include'}),fetch('/api/v1/metrics',{credentials:'include'})]);if(!sr.ok||!mr.ok)throw new Error();const [sd,md]=await Promise.all([sr.json(),mr.json()]);if(active){setData(sd);setMetrics(md.items||[])}}catch{if(active){setData(null);setMetrics([])}}};void load();const timer=window.setInterval(()=>void load(),15000);return()=>{active=false;window.clearInterval(timer)}},[]);
 const bytes=(v:number)=>((v||0)/1024/1024/1024).toFixed(2);
 const cpu=metrics.length?metrics.reduce((v,m)=>v+Number(m.cpu_percent||0),0)/metrics.length:null;
 const rx=metrics.reduce((v,m)=>v+Number(m.network_rx_bytes||0),0);const tx=metrics.reduce((v,m)=>v+Number(m.network_tx_bytes||0),0);
 return <><section className="stats premium-stats">
 <article className="stat"><div className="stat-top"><span>سرورهای ثبت‌شده</span><span className="stat-icon blue"><Server/></span></div><strong>{data?Number(data.nodes_total).toLocaleString('fa-IR'):'—'}</strong><div className="stat-foot"><span className="muted">{data?Number(data.nodes_online).toLocaleString('fa-IR')+' آنلاین':'در انتظار داده API'}</span><div className="mini-bar"/></div></article>
 <article className="stat"><div className="stat-top"><span>تانل‌های فعال</span><span className="stat-icon violet"><Cable/></span></div><strong>{data?Number(data.tunnels_active).toLocaleString('fa-IR'):'—'}</strong><div className="stat-foot"><span className="muted">{data?Number(data.tunnels_total).toLocaleString('fa-IR')+' تانل ثبت‌شده':'وضعیت نامشخص'}</span><div className="mini-bar"/></div></article>
 <article className="stat"><div className="stat-top"><span>ترافیک تجمعی Agentها</span><span className="stat-icon cyan"><ArrowDownUp/></span></div><strong>{metrics.length?(bytes(rx+tx)+' GB'):'—'}</strong><div className="stat-foot"><span className="muted">{metrics.length?'RX '+bytes(rx)+' GB · TX '+bytes(tx)+' GB':'در انتظار اتصال Agent'}</span><div className="mini-bar"/></div></article>
 <article className="stat"><div className="stat-top"><span>میانگین مصرف CPU</span><span className="stat-icon green"><Cpu/></span></div><strong>{cpu===null?'—':cpu.toFixed(1)+'%'}</strong><div className="stat-foot"><span className="muted">{metrics.length+' سرور دارای داده پایش'}</span><div className="mini-bar"/></div></article>
 </section>{metrics.length>0&&<div className="metrics-strip">{metrics.map(m=><div className="metric-chip" key={m.node_id}><b>{m.node_id}</b><span>CPU {Number(m.cpu_percent).toFixed(1)}%</span><span>RAM {bytes(m.memory_used_bytes)} / {bytes(m.memory_total_bytes)} GB</span></div>)}</div>}</>
}
function NodeInventory(){
 const [items,setItems]=useState<any[]>([]);const [id,setId]=useState('');const [name,setName]=useState('');const [ip,setIp]=useState('');const [msg,setMsg]=useState('');const [editing,setEditing]=useState<string|null>(null);const [editName,setEditName]=useState('');const [editIp,setEditIp]=useState('');const [detail,setDetail]=useState<any>(null);const [detailBusy,setDetailBusy]=useState<string|null>(null);
 async function load(){try{const r=await fetch('/api/v1/nodes',{credentials:'include'});if(!r.ok)throw new Error('برای مدیریت سرورها ابتدا وارد شوید.');const d=await r.json();setItems(d.items||[])}catch(e){setMsg(e instanceof Error?e.message:'خطای ارتباط با API')}}
 useEffect(()=>{void load()},[]);
 async function add(e:React.FormEvent){e.preventDefault();try{const r=await fetch('/api/v1/nodes',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({id,name,public_address:ip})});const d=await r.json();if(!r.ok)throw new Error(d.error||'ثبت سرور ناموفق بود');setId('');setName('');setIp('');setMsg('سرور ثبت شد. برای اتصال Agent توکن یک‌بارمصرف بسازید.');await load()}catch(e){setMsg(e instanceof Error?e.message:'خطا')}}
 async function issue(){try{const r=await fetch('/api/v1/enrollment-tokens',{method:'POST',credentials:'include'});const d=await r.json();if(!r.ok)throw new Error(d.error||'ساخت توکن ناموفق بود');setMsg('توکن اتصال (فقط یک بار نمایش داده می‌شود): '+d.token)}catch(e){setMsg(e instanceof Error?e.message:'خطا')}}
 async function showDetails(nodeId:string){if(detail?.id===nodeId){setDetail(null);return}setDetailBusy(nodeId);try{const r=await fetch('/api/v1/nodes/'+encodeURIComponent(nodeId),{credentials:'include'});const d=await r.json();if(!r.ok)throw new Error(d.error||'دریافت جزئیات ناموفق بود');setDetail(d)}catch(e){setMsg(e instanceof Error?e.message:'خطا در دریافت جزئیات')}finally{setDetailBusy(null)}}
 function beginEdit(n:any){setEditing(n.id);setEditName(n.name);setEditIp(n.public_address||'')}
 async function saveEdit(e:React.FormEvent){e.preventDefault();if(!editing)return;try{const r=await fetch('/api/v1/nodes/'+encodeURIComponent(editing),{method:'PATCH',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({name:editName,public_address:editIp})});const d=r.status===204?{}:await r.json();if(!r.ok)throw new Error(d.error||'ویرایش ناموفق بود');setMsg('اطلاعات سرور ویرایش شد.');setEditing(null);await load()}catch(e){setMsg(e instanceof Error?e.message:'خطا در ویرایش')}}
 async function disable(nodeId:string){if(!window.confirm('سرور غیرفعال شود و اعتبار Agent آن باطل گردد؟'))return;const r=await fetch('/api/v1/nodes/'+encodeURIComponent(nodeId),{method:'DELETE',credentials:'include'});if(r.ok)await load();else setMsg('غیرفعال‌سازی ناموفق بود.')}
 return <div className="node-manager"><form className="node-create-form" onSubmit={add}><label>شناسه یکتا<input value={id} onChange={e=>setId(e.target.value)} placeholder="edge-ir-01" required/></label><label>نام سرور<input value={name} onChange={e=>setName(e.target.value)} placeholder="Iran Edge" required/></label><label>IP عمومی<input value={ip} onChange={e=>setIp(e.target.value)} placeholder="اختیاری"/></label><button className="primary" type="submit"><Plus size={15}/> افزودن</button></form>{msg&&<p className="account-message">{msg}</p>}<div className="node-manager-head"><b>سرورهای ثبت‌شده ({items.length})</b><div><button className="outline" type="button" onClick={()=>void load()}><RefreshCw size={14}/> بروزرسانی</button> <button className="outline" type="button" onClick={()=>void issue()}>ساخت توکن Agent</button></div></div>{items.length===0?<div className="empty-chart"><b>سروری ثبت نشده است</b><span>پس از ثبت سرور، Agent را با توکن یک‌بارمصرف به پنل متصل کنید.</span></div>:items.map(n=><div className="node-wrap" key={n.id}><div className="node"><div className="node-icon"><Server size={20}/></div><div className="node-info"><b>{n.name}</b><span>{n.id} · {n.os||'OS نامشخص'} · {n.arch||'Arch نامشخص'}</span></div><span className={n.status==='online'?'node-online':'tag'}>{n.status==='online'?'آنلاین':n.status==='offline'?'آفلاین':'در انتظار اتصال'}</span><button className="edit-icon" type="button" onClick={()=>void showDetails(n.id)} title={detailBusy===n.id?"در حال دریافت…":"جزئیات سرور"}><Eye size={15}/></button><button className="edit-icon" type="button" onClick={()=>beginEdit(n)} title="ویرایش سرور"><Pencil size={15}/></button><button className="danger-icon" type="button" onClick={()=>void disable(n.id)} title="غیرفعال‌سازی"><Trash2 size={15}/></button></div>{detail?.id===n.id&&<div className="node-detail"><div><span>آدرس عمومی</span><b>{detail.public_address||"ثبت نشده"}</b></div><div><span>نسخه Agent</span><b>{detail.agent_version||"نامشخص"}</b></div><div><span>آخرین ارتباط</span><b>{detail.last_seen_at?new Date(detail.last_seen_at).toLocaleString("fa-IR"):"بدون ارتباط"}</b></div><div><span>مصرف CPU</span><b>{detail.metrics?Number(detail.metrics.cpu_percent).toFixed(1)+"%":"داده موجود نیست"}</b></div><div><span>حافظه مصرفی</span><b>{detail.metrics?(Number(detail.metrics.memory_used_bytes)/1024/1024/1024).toFixed(2)+" GB":"—"}</b></div><div><span>دریافت / ارسال</span><b>{detail.metrics?((Number(detail.metrics.network_rx_bytes)/1024/1024/1024).toFixed(2)+" / "+(Number(detail.metrics.network_tx_bytes)/1024/1024/1024).toFixed(2)+" GB"):"—"}</b></div></div>}{editing===n.id&&<form className="node-edit-form" onSubmit={saveEdit}><label>نام سرور<input value={editName} onChange={e=>setEditName(e.target.value)} required/></label><label>IP عمومی<input value={editIp} onChange={e=>setEditIp(e.target.value)} placeholder="خالی برای بدون تغییر"/></label><div><button className="primary" type="submit">ذخیره تغییرات</button><button className="outline" type="button" onClick={()=>setEditing(null)}>انصراف</button></div></form>}</div>)}</div>
}
function TunnelManager(){
 const [items,setItems]=useState<any[]>([]);const [name,setName]=useState('');const [engine,setEngine]=useState('tcp-forward');const [msg,setMsg]=useState('');const [editing,setEditing]=useState<string|null>(null);const [editName,setEditName]=useState('');const [editConfig,setEditConfig]=useState('{}');const [busy,setBusy]=useState(false);
 async function load(){try{const r=await fetch('/api/v1/tunnels',{credentials:'include'});if(!r.ok)throw new Error('برای مدیریت تانل ابتدا وارد شوید.');const d=await r.json();setItems(d.items||[])}catch(e){setMsg(e instanceof Error?e.message:'خطا')}}
 useEffect(()=>{void load()},[]);
 async function create(e:React.FormEvent){e.preventDefault();try{const r=await fetch('/api/v1/tunnels',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({name,engine,config:{}})});const d=await r.json();if(!r.ok)throw new Error(d.error||'ساخت ناموفق بود');setMsg(d.message||'پیش‌نویس ذخیره شد.');setName('');await load()}catch(e){setMsg(e instanceof Error?e.message:'خطا')}}
 function beginEdit(t:any){setEditing(t.id);setEditName(t.name);setEditConfig(JSON.stringify(t.config||{},null,2))}
 async function saveDraft(e:React.FormEvent){e.preventDefault();if(!editing)return;setBusy(true);try{const config=JSON.parse(editConfig);const r=await fetch('/api/v1/tunnels/'+encodeURIComponent(editing),{method:'PATCH',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({name:editName,config})});const d=await r.json();if(!r.ok)throw new Error(d.error||'ویرایش ناموفق بود');setMsg('پیش‌نویس تانل به‌روزرسانی شد.');setEditing(null);await load()}catch(e){setMsg(e instanceof Error?e.message:'JSON کانفیگ معتبر نیست.')}finally{setBusy(false)}}
 async function removeDraft(id:string){if(!window.confirm('این پیش‌نویس تانل حذف شود؟'))return;try{const r=await fetch('/api/v1/tunnels/'+encodeURIComponent(id),{method:'DELETE',credentials:'include'});if(!r.ok){const d=await r.json();throw new Error(d.error||'حذف ناموفق بود')}if(editing===id)setEditing(null);setMsg('پیش‌نویس حذف شد.');await load()}catch(e){setMsg(e instanceof Error?e.message:'خطا در حذف')}}
 return <section className="panel tunnel-manager"><div className="panel-head"><div><h3>مدیریت تانل‌ها</h3><span>ساخت، ویرایش و حذف پیش‌نویس کانفیگ‌ها</span></div></div><form className="tunnel-create-form" onSubmit={create}><label>نام تانل<input value={name} onChange={e=>setName(e.target.value)} placeholder="IR to NL" required/></label><label>موتور<select value={engine} onChange={e=>setEngine(e.target.value)}><option value="tcp-forward">TCP Forward · Standard</option><option value="wireguard">WireGuard · Premium</option><option value="gre">GRE · Premium</option><option value="frp">FRP · Premium</option><option value="backhaul">Backhaul · Premium</option></select></label><button className="primary"><Plus size={15}/> ذخیره پیش‌نویس</button></form>{msg&&<p className="account-message">{msg}</p>}<div className="node-manager-head"><b>تانل‌ها ({items.length})</b><button className="outline" type="button" onClick={()=>void load()}><RefreshCw size={14}/> بروزرسانی</button></div>{items.map(t=><div className="tunnel-item" key={t.id}><div className="node"><div className="node-icon"><Cable size={20}/></div><div className="node-info"><b>{t.name}</b><span>{t.engine} · {t.id}</span></div><span className="tag">{t.status==='draft'?'پیش‌نویس':t.status}</span>{t.status==='draft'&&<><button className="edit-icon" type="button" title="ویرایش پیش‌نویس" onClick={()=>beginEdit(t)}><Pencil size={15}/></button><button className="danger-icon" type="button" title="حذف پیش‌نویس" onClick={()=>void removeDraft(t.id)}><Trash2 size={15}/></button></>}</div>{editing===t.id&&<form className="tunnel-edit-form" onSubmit={saveDraft}><label>نام تانل<input value={editName} onChange={e=>setEditName(e.target.value)} required/></label><label>تنظیمات JSON<textarea value={editConfig} onChange={e=>setEditConfig(e.target.value)} rows={7} spellCheck={false}/></label><div><button className="primary" type="submit" disabled={busy}>{busy?'در حال ذخیره…':'ذخیره پیش‌نویس'}</button><button className="outline" type="button" onClick={()=>setEditing(null)}>انصراف</button></div></form>}</div>)}<p className="account-hint">این بخش چرخه مدیریت پیش‌نویس را انجام می‌دهد؛ اعمال واقعی تنظیمات شبکه تا تکمیل آداپتورهای امن Agent غیرفعال است.</p></section>
}
function EventLog(){
 const [items,setItems]=useState<any[]>([]);const [message,setMessage]=useState('در حال دریافت رویدادها…');const [busy,setBusy]=useState(false);
 async function load(){setBusy(true);try{const r=await fetch('/api/v1/events',{credentials:'include'});if(!r.ok)throw new Error(r.status===401?'برای مشاهده رویدادها وارد حساب مدیر شوید.':'دریافت رویدادها ناموفق بود.');const d=await r.json();setItems(d.items||[]);setMessage((d.items||[]).length?'':'هنوز رویدادی ثبت نشده است.')}catch(e){setMessage(e instanceof Error?e.message:'خطای ارتباط با API')}finally{setBusy(false)}}
 useEffect(()=>{void load();const timer=window.setInterval(()=>void load(),30000);return()=>window.clearInterval(timer)},[]);
 const title=(kind:string)=>({ 'node.created':'سرور جدید ثبت شد','node.updated':'اطلاعات سرور ویرایش شد','node.disabled':'سرور غیرفعال شد','tunnel.draft_created':'پیش‌نویس تانل ساخته شد'} as Record<string,string>)[kind]||kind;
 return <section className="panel event-panel"><div className="panel-head"><div><h3>گزارش رویدادهای سیستم</h3><span>۱۰۰ رویداد اخیر ثبت‌شده در کنترل‌پلین</span></div><button className="outline" type="button" onClick={()=>void load()} disabled={busy}><RefreshCw size={14}/>{busy?'در حال بروزرسانی':'بروزرسانی'}</button></div>{items.length===0?<div className="empty-chart"><History size={22}/><b>{message}</b><span>ثبت سرور، غیرفعال‌سازی و ساخت پیش‌نویس تانل در این گزارش نمایش داده می‌شود.</span></div>:<div className="event-list">{items.map(ev=><article className="event-row" key={ev.id}><span className={'event-mark '+(ev.severity==='warning'?'warning':ev.severity==='error'?'error':'')}/><div className="event-copy"><b>{title(ev.type)}</b><span>{ev.node_id?('سرور: '+ev.node_id):'رویداد کنترل‌پلین'}{ev.payload?.engine?' · موتور '+ev.payload.engine:''}</span></div><time>{ev.created_at?new Date(ev.created_at).toLocaleString('fa-IR'):'—'}</time><small className="event-severity">{ev.severity==='warning'?'هشدار':ev.severity==='error'?'خطا':'اطلاعات'}</small></article>)}</div>}</section>
}
export function SettingsPanel({onSaved}:{onSaved:(name:string)=>void}){
 const [name,setName]=useState('پنل دارکوب');const [message,setMessage]=useState('');const [busy,setBusy]=useState(false);
 useEffect(()=>{fetch('/api/v1/settings',{credentials:'include'}).then(async r=>{if(!r.ok)throw new Error();return r.json()}).then(d=>setName(d.product_name||'پنل دارکوب')).catch(()=>setMessage('برای مشاهده و ویرایش تنظیمات وارد حساب مدیر شوید.'))},[]);
 async function save(e:React.FormEvent){e.preventDefault();setBusy(true);setMessage('');try{const r=await fetch('/api/v1/settings',{method:'PUT',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({product_name:name})});const d=await r.json();if(!r.ok)throw new Error(d.error||'ذخیره تنظیمات ناموفق بود');setName(d.product_name);onSaved(d.product_name);setMessage('نام محصول با موفقیت ذخیره شد.')}catch(err){setMessage(err instanceof Error?err.message:'خطا')}finally{setBusy(false)}}
 return <section className="panel settings-panel"><div className="panel-head"><div><h3>هویت محصول</h3><span>نام قابل ویرایش پنل در همین نصب</span></div><Settings size={20}/></div><form className="account-form" onSubmit={save}><label>نام نمایشی محصول<input maxLength={48} value={name} onChange={e=>setName(e.target.value)} placeholder="پنل دارکوب" required/></label><button className="primary" type="submit" disabled={busy}>{busy?'در حال ذخیره…':'ذخیره نام محصول'}</button></form>{message&&<p className="account-message">{message}</p>}<small className="account-hint">نام مخزن و مسیر نصب مستقل از این مقدار باقی می‌ماند.</small></section>
}

export default function App() {
 const [mobileOpen,setMobileOpen]=useState(false)
 const [active,setActive]=useState(()=>window.location.hash.replace('#/','')||'overview')
 const [productName,setProductName]=useState('پنل دارکوب')
 useEffect(()=>{fetch('/api/v1/settings',{credentials:'include'}).then(r=>r.ok?r.json():null).then(d=>{if(d?.product_name)setProductName(d.product_name)}).catch(()=>{})},[])
 useEffect(()=>{const sync=()=>setActive(window.location.hash.replace('#/','')||'overview');window.addEventListener('hashchange',sync);if(!window.location.hash)window.history.replaceState(null,'','#/overview');return()=>window.removeEventListener('hashchange',sync)},[])
 const items=[['overview','داشبورد',LayoutDashboard],['topology','نقشه شبکه',Network],['servers','سرورها',Server],['tunnels','تانل‌ها',Cable],['traffic','مانیتورینگ',Activity],['events','رویدادها',History],['plans','پلن و لایسنس',ShieldCheck],['settings','تنظیمات',Settings]] as const
 const page=items.find(x=>x[0]===active)||items[0]
 function go(id:string){window.location.hash='/'+id;setActive(id);setMobileOpen(false);window.scrollTo({top:0,behavior:'smooth'})}
 function PageContent(){
  switch(active){
   case 'topology':return <><div className="dk-page-title"><div><span>NETWORK MAP / ۰۱</span><h2>نقشه شبکه</h2><p>نمای مفهومی مسیرهای ورودی و خروجی زیرساخت</p></div><button className="dk-quiet" onClick={()=>go('servers')}>مدیریت گره‌ها <ChevronLeft size={16}/></button></div><NetworkTopology/></>
   case 'servers':return <><div className="dk-page-title"><div><span>INFRASTRUCTURE / ۰۲</span><h2>سرورها</h2><p>ثبت گره‌ها، اتصال Agent و مشاهده سلامت منابع</p></div></div><section className="dk-surface"><NodeInventory/></section></>
   case 'tunnels':return <><div className="dk-page-title"><div><span>CONNECTIVITY / ۰۳</span><h2>تانل‌ها</h2><p>مدیریت پیش‌نویس‌ها و پیکربندی ارتباط بین گره‌ها</p></div></div><TunnelManager/></>
   case 'traffic':return <><div className="dk-page-title"><div><span>OBSERVABILITY / ۰۴</span><h2>مرکز مانیتورینگ</h2><p>منابع ثبت‌شده و شاخص‌های قابل‌اندازه‌گیری Agent</p></div></div><LiveStats/><TrafficMonitor/></>
   case 'events':return <><div className="dk-page-title"><div><span>AUDIT TRAIL / ۰۵</span><h2>رویدادهای سیستم</h2><p>ردیابی فعالیت‌های مهم کنترل‌پلین</p></div></div><EventLog/></>
   case 'plans':return <><div className="dk-page-title"><div><span>SUBSCRIPTION / ۰۶</span><h2>پلن و لایسنس</h2><p>مدیریت سطح دسترسی و ارتقای امکانات</p></div></div><PlanSection/><AccountLicenseSection/></>
   case 'settings':return <><div className="dk-page-title"><div><span>PREFERENCES / ۰۷</span><h2>تنظیمات</h2><p>هویت و ترجیحات محیط مدیریت</p></div></div><SettingsPanel onSaved={setProductName}/><AccountLicenseSection/></>
   default:return <div className="dk-dashboard">
    <section className="dk-welcome"><div className="dk-welcome-copy"><div className="dk-eyebrow"><i/> DARKOOB CONTROL / NETWORK OPERATIONS</div><h2>زیرساختت را<br/><em>هوشمندانه مدیریت کن.</em></h2><p>یک مرکز فرماندهی برای دیدن سرورها، مدیریت ارتباطات و پایش منابع شبکه؛ ساده، دقیق و یکپارچه.</p><div className="dk-hero-actions"><button className="dk-primary" onClick={()=>go('servers')}><Plus size={17}/> افزودن سرور</button><button className="dk-quiet" onClick={()=>go('topology')}>مشاهده نقشه شبکه <ChevronLeft size={16}/></button></div><div className="dk-proof"><span><ShieldCheck size={15}/> دسترسی کنترل‌شده</span><span><Activity size={15}/> پایش منابع</span><span><Network size={15}/> معماری چندگرهی</span></div></div><div className="dk-art" aria-hidden="true"><div className="dk-art-ring ring-one"/><div className="dk-art-ring ring-two"/><div className="dk-art-core"><img src={import.meta.env.BASE_URL+'darkoob-mark.svg'} alt=""/></div><div className="dk-float dk-float-a"><Server size={17}/><span>EDGE NODE</span></div><div className="dk-float dk-float-b"><Globe2 size={17}/><span>EXIT NODE</span></div><div className="dk-float dk-float-c"><Activity size={16}/><span>TELEMETRY</span></div><div className="dk-art-caption">CONTROL<br/><b>YOUR NETWORK</b></div></div><div className="dk-hero-index">01 <i/> 08</div></section>
    <div className="dk-section-head"><div><span>AT A GLANCE</span><h3>نمای کلی زیرساخت</h3><p>آخرین اطلاعات دریافت‌شده از کنترل‌پلین و Agentها</p></div><button className="dk-refresh" onClick={()=>go('traffic')}><Activity size={15}/> جزئیات مانیتورینگ</button></div>
    <LiveStats/>
    <div className="dk-lower-grid"><section className="dk-workspace"><div className="dk-section-head"><div><span>WORKSPACES</span><h3>فضاهای کاری</h3><p>ابزارهای اصلی مدیریت در دسترس تو</p></div></div><div className="dk-work-grid">{items.slice(1).map(([id,label,Icon],i)=><button key={id} onClick={()=>go(id)} className="dk-work-card"><span className="dk-work-icon"><Icon size={20}/></span><span><b>{label}</b><small>{['نمای مسیرها و گره‌های شبکه','مدیریت و اتصال سرورها','تعریف و نگهداری پیکربندی','شاخص‌های سلامت و مصرف','تاریخچه فعالیت‌های سیستم','سطح دسترسی و اشتراک','شخصی‌سازی پنل'][i]}</small></span><ChevronLeft size={17}/></button>)}</div></section><aside className="dk-side-stack"><div className="dk-side-title"><span>NETWORK SNAPSHOT</span><b>وضعیت ارتباطات</b></div><NetworkTopology/><div className="dk-side-note"><span className="dk-note-mark"><ShieldCheck size={17}/></span><div><b>کنترل متمرکز، دید شفاف</b><p>برای مشاهده اطلاعات زنده، Agent را روی سرورها نصب و متصل کن.</p></div></div></aside></div>
   </div>
  }
 }
 return <div className="dk-app" dir="rtl">
  {mobileOpen&&<button className="dk-scrim" onClick={()=>setMobileOpen(false)} aria-label="بستن منو"/>}
  <aside className={'dk-sidebar '+(mobileOpen?'is-open':'')}><div className="dk-brand"><div className="dk-brand-mark"><img src={import.meta.env.BASE_URL+'darkoob-mark.svg'} alt="دارکوب"/></div><div><b>{productName}</b><small>NETWORK CONTROL CENTER</small></div><button className="dk-mobile-close" onClick={()=>setMobileOpen(false)}><X/></button></div><div className="dk-workspace-switch"><span className="dk-workspace-avatar">D</span><div><b>فضای کاری اصلی</b><small>Personal workspace</small></div><ChevronLeft size={16}/></div><div className="dk-nav-caption">منوی مدیریت</div><nav className="dk-nav">{items.map(([id,label,Icon],i)=><button key={id} onClick={()=>go(id)} className={active===id?'selected':''}><Icon size={18}/><span>{label}</span>{active===id&&<i/>}{id==='events'&&<small>LIVE</small>}</button>)}</nav><div className="dk-sidebar-bottom"><div className="dk-plan-mini"><span><ShieldCheck size={17}/></span><div><b>محیط امن دارکوب</b><small>کنترل دسترسی مدیران</small></div></div><div className="dk-user-mini"><div className="dk-avatar">DK</div><div><b>مدیریت پنل</b><small>Control plane owner</small></div><CircleHelp size={17}/></div></div></aside>
  <main className="dk-main"><header className="dk-topbar"><div className="dk-top-left"><button className="dk-menu-btn" onClick={()=>setMobileOpen(true)}><Menu/></button><div className="dk-breadcrumb">دارکوب <ChevronLeft size={13}/><b>{page[1]}</b></div></div><div className="dk-top-right"><div className="dk-system-state"><i/> سیستم مدیریت</div><button className="dk-notify" aria-label="اعلان‌ها"><Bell size={18}/><i/></button><div className="dk-date">DARKOOB PANEL <span>•</span> v0.5</div></div></header><div className="dk-content" key={active}><PageContent/></div><footer className="dk-footer"><span>© DARKOOB PANEL <i>·</i> NETWORK CONTROL</span><span>طراحی‌شده برای مدیریت یکپارچه زیرساخت</span></footer></main>
 </div>
}
