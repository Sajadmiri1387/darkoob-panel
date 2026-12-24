import { useEffect, useState } from 'react'
import PartnersPanel from './PartnersPanel'
import PartnerPortal from './PartnerPortal'
import CloudflareManager from './CloudflareManager'
import TunnelSales from './TunnelSales'
import TunnelRedeem from './TunnelRedeem'
import SaaneiInboundBuilder from './SaaneiInboundBuilder'
import { Activity, ArrowDownUp, Bell, Cable, ChevronLeft, Cpu, Globe2, LayoutDashboard, Network, Plus, Pencil, Eye, Server, Settings, ShieldCheck, RefreshCw, Trash2, KeyRound, WandSparkles, UserRound, History, BarChart3, Zap, PanelsTopLeft, Wifi } from 'lucide-react'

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

function NetworkTopology({onAdd}:{onAdd?:()=>void}) {
 const [nodes,setNodes]=useState<any[]>([]); const [tunnels,setTunnels]=useState<any[]>([]); const [loaded,setLoaded]=useState(false); const [error,setError]=useState('');
 useEffect(()=>{let live=true;const load=async()=>{try{const [nr,tr]=await Promise.all([fetch('/api/v1/nodes',{credentials:'include'}),fetch('/api/v1/tunnels',{credentials:'include'})]);if(!nr.ok||!tr.ok)throw new Error(nr.status===401||tr.status===401?'برای مشاهده نقشه شبکه وارد حساب مدیر شوید.':'دریافت اطلاعات شبکه ناموفق بود.');const [nd,td]=await Promise.all([nr.json(),tr.json()]);if(live){setNodes(nd.items||[]);setTunnels(td.items||[]);setError('')}}catch(e){if(live){setNodes([]);setTunnels([]);setError(e instanceof Error?e.message:'ارتباط با API برقرار نشد.')}}finally{if(live)setLoaded(true)}};void load();const timer=window.setInterval(()=>void load(),15000);return()=>{live=false;window.clearInterval(timer)}},[]);
 const online=nodes.filter(n=>n.status==='online').length;
 return <section className="topology-panel"><div className="panel-head"><div><h3>توپولوژی شبکه</h3><span>گره‌ها و تانل‌های ثبت‌شده در همین نصب</span></div><span className="topology-state"><i className={online?'is-online':''}/>{online} از {nodes.length} آنلاین</span></div>
 {!loaded?<div className="network-empty">در حال دریافت اطلاعات شبکه…</div>:error?<div className="network-empty"><b>{error}</b></div>:nodes.length===0?<div className="network-empty"><Server size={28}/><b>هنوز سروری ثبت نشده است</b><span>با افزودن سرور، گره واقعی آن در این نقشه ظاهر می‌شود. هیچ گره نمونه‌ای نمایش داده نمی‌شود.</span>{onAdd&&<button className="primary" type="button" onClick={onAdd}><Plus size={15}/> افزودن اولین سرور</button>}</div>:<div className="topology-canvas dynamic-topology" dir="ltr"><div className="topology-grid"/><div className="dynamic-node-grid">{nodes.map(n=><article className="dynamic-topo-node" key={n.id}><span className="topo-icon"><Server size={20}/></span><div><b>{n.name}</b><small>{n.public_address||n.id}</small><em className={n.status==='online'?'online':''}><i/>{n.status==='online'?'Online':n.status==='offline'?'Offline':'Pending'}</em></div></article>)}</div></div>}
 <div className="topology-legend"><span><i className="legend-blue"/> سرورهای ثبت‌شده</span><span><i className="legend-green"/> آنلاین: {online}</span><span><i className="legend-purple"/> تانل‌های ثبت‌شده: {tunnels.length}</span></div>
 {tunnels.length>0&&<div className="topology-tunnel-list">{tunnels.map(t=><div key={t.id}><Cable size={14}/><b>{t.name}</b><span>{(t.endpoints||[]).map((ep:any)=>ep.node_name).join(' → ')||t.engine}</span><small>{t.status==='draft'?'پیش‌نویس':t.status}</small></div>)}</div>}</section>
}

function TrafficMonitor() {
 const [metrics,setMetrics]=useState<any[]>([]);const [history,setHistory]=useState<any[]>([]);const [range,setRange]=useState('24h');const [loaded,setLoaded]=useState(false);const [error,setError]=useState('');
 useEffect(()=>{let live=true;const load=async()=>{try{const [mr,hr]=await Promise.all([fetch('/api/v1/metrics',{credentials:'include'}),fetch('/api/v1/metrics/history?range='+range,{credentials:'include'})]);if(!mr.ok||!hr.ok)throw new Error(mr.status===401?'برای مشاهده پایش وارد حساب خود شوید.':'دریافت داده پایش ناموفق بود.');const [md,hd]=await Promise.all([mr.json(),hr.json()]);if(live){setMetrics(md.items||[]);setHistory(hd.items||[]);setError('')}}catch(e){if(live){setMetrics([]);setHistory([]);setError(e instanceof Error?e.message:'خطای ارتباط با API')}}finally{if(live)setLoaded(true)}};void load();const timer=window.setInterval(()=>void load(),20000);return()=>{live=false;window.clearInterval(timer)}},[range]);
 const fmt=(v:number)=>((Number(v)||0)/1024/1024/1024).toFixed(2);
 const mbps=(v:number)=>((Number(v)||0)*8/1000000);
 const max=Math.max(1,...history.map(p=>Math.max(Number(p.rx_bytes_per_second||0),Number(p.tx_bytes_per_second||0))));
 const line=(key:string)=>history.map((p,i)=>{const x=history.length<2?50:i/(history.length-1)*900+50;const y=205-(Number(p[key]||0)/max)*175;return x.toFixed(1)+','+y.toFixed(1)}).join(' ');
 const rx=metrics.reduce((v,m)=>v+Number(m.rx_bytes_per_second||0),0);const tx=metrics.reduce((v,m)=>v+Number(m.tx_bytes_per_second||0),0);
 return <section className="traffic-panel"><div className="panel-head"><div><h3>ترافیک و مانیتورینگ زنده</h3><span>سرعت از اختلاف شمارنده‌های واقعی Agent محاسبه می‌شود</span></div><span className="topology-state"><i className={metrics.length?'is-online':''}/>{metrics.length} سرور گزارش‌دهنده</span></div>
 {!loaded?<div className="network-empty">در حال دریافت داده‌ها…</div>:error?<div className="network-empty">{error}</div>:<>
 <div className="bandwidth-summary"><article><small>دانلود تجمیعی فعلی</small><b>{mbps(rx).toFixed(2)} Mbps</b></article><article><small>آپلود تجمیعی فعلی</small><b>{mbps(tx).toFixed(2)} Mbps</b></article></div>
 <div className="traffic-chart-head"><b>نمودار سرعت عبور ترافیک</b><div className="traffic-ranges">{[['1h','۱ ساعت'],['24h','۲۴ ساعت'],['7d','۷ روز']].map(([v,l])=><button type="button" className={range===v?'selected':''} key={v} onClick={()=>setRange(v)}>{l}</button>)}</div></div>
 {history.length<2?<div className="network-empty"><Activity size={26}/><b>داده تاریخی کافی نیست</b><span>بعد از ثبت حداقل دو نمونه Agent، نمودار سرعت نمایش داده می‌شود. در حال حاضر هیچ مقدار تخمینی ساخته نمی‌شود.</span></div>:<div className="traffic-chart-wrap"><svg className="traffic-chart" viewBox="0 0 1000 230" role="img" aria-label="نمودار سرعت دانلود و آپلود واقعی"><defs><pattern id="trafficGrid" width="50" height="42" patternUnits="userSpaceOnUse"><path d="M 50 0 L 0 0 0 42" fill="none" stroke="currentColor" strokeOpacity=".12" strokeWidth="1"/></pattern></defs><rect x="0" y="0" width="1000" height="210" fill="url(#trafficGrid)"/><polyline points={line('rx_bytes_per_second')} fill="none" stroke="var(--accent)" strokeWidth="3" strokeLinejoin="round" strokeLinecap="round"/><polyline points={line('tx_bytes_per_second')} fill="none" stroke="var(--accent-soft)" strokeWidth="3" strokeLinejoin="round" strokeLinecap="round"/></svg><div className="traffic-chart-legend"><span><i className="rx-dot"/> دانلود</span><span><i className="tx-dot"/> آپلود</span><small>{history.length} بازه اندازه‌گیری · مجموع سرورهای دارای گزارش</small></div></div>}
 <div className="live-metric-list">{metrics.map(m=><article key={m.node_id}><div><b>{m.node_name||m.node_id}</b><small>{m.node_id}</small></div><div className="metric-progress"><span>CPU</span><b>{Number(m.cpu_percent||0).toFixed(1)}%</b><i><em style={{width:Math.max(0,Math.min(100,Number(m.cpu_percent||0)))+'%'}}/></i></div><div><span>RAM مصرفی</span><b>{fmt(m.memory_used_bytes)} / {fmt(m.memory_total_bytes)} GB</b></div><div><span>دانلود / آپلود</span><b>{mbps(m.rx_bytes_per_second).toFixed(2)} / {mbps(m.tx_bytes_per_second).toFixed(2)} Mbps</b></div><div><span>ترافیک تجمعی RX / TX</span><b>{fmt(m.network_rx_bytes)} / {fmt(m.network_tx_bytes)} GB</b></div></article>)}</div>
 </>}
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
 const [items,setItems]=useState<any[]>([]);const [id,setId]=useState('');const [name,setName]=useState('');const [ip,setIp]=useState('');const [msg,setMsg]=useState('');const [issuedToken,setIssuedToken]=useState('');const [copyState,setCopyState]=useState('');const [editing,setEditing]=useState<string|null>(null);const [editName,setEditName]=useState('');const [editIp,setEditIp]=useState('');const [detail,setDetail]=useState<any>(null);const [detailBusy,setDetailBusy]=useState<string|null>(null);const [probeState,setProbeState]=useState<Record<string,string>>({});
 async function load(){try{const r=await fetch('/api/v1/nodes',{credentials:'include'});if(!r.ok)throw new Error('برای مدیریت سرورها ابتدا وارد شوید.');const d=await r.json();setItems(d.items||[])}catch(e){setMsg(e instanceof Error?e.message:'خطای ارتباط با API')}}
 useEffect(()=>{void load();const timer=window.setInterval(()=>void load(),15000);return()=>window.clearInterval(timer)},[]);
 async function add(e:React.FormEvent){e.preventDefault();try{const r=await fetch('/api/v1/nodes',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({id,name,public_address:ip})});const d=await r.json();if(!r.ok)throw new Error(d.error||'ثبت سرور ناموفق بود');const newId=id,newName=name;setId('');setName('');setIp('');setIssuedToken('');setMsg('سرور ثبت شد؛ در حال ساخت توکن اختصاصی Agent…');try{const tr=await fetch('/api/v1/enrollment-tokens',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({node_id:newId})});const td=await tr.json();if(!tr.ok)throw new Error(td.error||'ساخت توکن ناموفق بود');setIssuedToken(td.token);setMsg('سرور '+newName+' ثبت شد. توکن یک‌بارمصرف برای اتصال Agent آماده است.')}catch(err){setMsg('سرور ثبت شد، اما ساخت توکن انجام نشد. از دکمه توکن اختصاصی در ردیف همان سرور دوباره تلاش کن. '+(err instanceof Error?err.message:''))}await load()}catch(e){setMsg(e instanceof Error?e.message:'خطا')}}
 async function issue(nodeId:string){try{const r=await fetch('/api/v1/enrollment-tokens',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({node_id:nodeId})});const d=await r.json();if(!r.ok)throw new Error(d.error||'ساخت توکن ناموفق بود');setIssuedToken(d.token);setCopyState('');setMsg('توکن اختصاصی این سرور ساخته شد؛ اعتبار آن ۱۵ دقیقه و فقط یک‌بار قابل استفاده است.')}catch(e){setMsg(e instanceof Error?e.message:'خطا')}}
 async function probe(nodeId:string){setProbeState(v=>({...v,[nodeId]:'در حال ارسال فرمان…'}));try{const r=await fetch('/api/v1/nodes/'+encodeURIComponent(nodeId)+'/commands',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({type:'health_probe'})});const d=await r.json();if(!r.ok)throw new Error(d.error||'ارسال فرمان ناموفق بود');setProbeState(v=>({...v,[nodeId]:'فرمان بررسی سلامت در صف قرار گرفت؛ Agent در چرخه بعدی پاسخ می‌دهد.'}));}catch(e){setProbeState(v=>({...v,[nodeId]:e instanceof Error?e.message:'خطا در ارسال فرمان'}))}}
 async function showDetails(nodeId:string){if(detail?.id===nodeId){setDetail(null);return}setDetailBusy(nodeId);try{const r=await fetch('/api/v1/nodes/'+encodeURIComponent(nodeId),{credentials:'include'});const d=await r.json();if(!r.ok)throw new Error(d.error||'دریافت جزئیات ناموفق بود');setDetail(d)}catch(e){setMsg(e instanceof Error?e.message:'خطا در دریافت جزئیات')}finally{setDetailBusy(null)}}
 function beginEdit(n:any){setEditing(n.id);setEditName(n.name);setEditIp(n.public_address||'')}
 async function saveEdit(e:React.FormEvent){e.preventDefault();if(!editing)return;try{const r=await fetch('/api/v1/nodes/'+encodeURIComponent(editing),{method:'PATCH',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({name:editName,public_address:editIp})});const d=r.status===204?{}:await r.json();if(!r.ok)throw new Error(d.error||'ویرایش ناموفق بود');setMsg('اطلاعات سرور ویرایش شد.');setEditing(null);await load()}catch(e){setMsg(e instanceof Error?e.message:'خطا در ویرایش')}}
 async function disable(nodeId:string){if(!window.confirm('سرور غیرفعال شود و اعتبار Agent آن باطل گردد؟'))return;const r=await fetch('/api/v1/nodes/'+encodeURIComponent(nodeId),{method:'DELETE',credentials:'include'});if(r.ok)await load();else setMsg('غیرفعال‌سازی ناموفق بود.')}
 return <div className="node-manager"><form className="node-create-form" onSubmit={add}><label>شناسه یکتا<input value={id} onChange={e=>setId(e.target.value)} placeholder="مثلاً edge-01" required/></label><label>نام سرور<input value={name} onChange={e=>setName(e.target.value)} placeholder="مثلاً Frankfurt Node" required/></label><label>IP عمومی<input value={ip} onChange={e=>setIp(e.target.value)} placeholder="اختیاری"/></label><button className="primary" type="submit"><Plus size={15}/> افزودن</button></form>{msg&&<p className="account-message">{msg}</p>}{issuedToken&&<div className="enrollment-token-box"><div><b>توکن یک‌بارمصرف Agent</b><small>این مقدار فقط همین‌جا نمایش داده می‌شود؛ پس از انقضای ۱۵ دقیقه‌ای توکن تازه بساز.</small></div><code dir="ltr">{issuedToken}</code><button className="outline" type="button" onClick={()=>{void navigator.clipboard.writeText(issuedToken).then(()=>setCopyState('کپی شد')).catch(()=>setCopyState('کپی خودکار در دسترس نیست'))}}><span>{copyState||'کپی توکن'}</span></button></div>}<div className="node-manager-head"><b>سرورهای ثبت‌شده ({items.length})</b><div><button className="outline" type="button" onClick={()=>void load()}><RefreshCw size={14}/> بروزرسانی</button> <span className="account-hint">برای هر سرور، توکن اختصاصی از ردیف همان سرور ساخته می‌شود.</span></div></div>{items.length===0?<div className="empty-chart"><b>سروری ثبت نشده است</b><span>پس از ثبت سرور، Agent را با توکن یک‌بارمصرف به پنل متصل کنید.</span></div>:items.map(n=><div className="node-wrap" key={n.id}><div className="node"><div className="node-icon"><Server size={20}/></div><div className="node-info"><b>{n.name}</b><span>{n.id} · {n.os||'OS نامشخص'} · {n.arch||'Arch نامشخص'}</span></div><span className={n.status==='online'?'node-online':'tag'}>{n.status==='online'?'آنلاین':n.status==='offline'?'آفلاین':'در انتظار اتصال'}</span><button className="edit-icon" type="button" onClick={()=>void showDetails(n.id)} title={detailBusy===n.id?"در حال دریافت…":"جزئیات سرور"}><Eye size={15}/></button><button className="edit-icon" type="button" onClick={()=>void issue(n.id)} title="ساخت توکن اختصاصی Agent"><KeyRound size={15}/></button><button className="edit-icon" type="button" onClick={()=>void probe(n.id)} title="ارسال بررسی سلامت به Agent"><Activity size={15}/></button><button className="edit-icon" type="button" onClick={()=>beginEdit(n)} title="ویرایش سرور"><Pencil size={15}/></button><button className="danger-icon" type="button" onClick={()=>void disable(n.id)} title="غیرفعال‌سازی"><Trash2 size={15}/></button></div>{probeState[n.id]&&<p className="account-message">{probeState[n.id]}</p>}{detail?.id===n.id&&<div className="node-detail"><div><span>آدرس عمومی</span><b>{detail.public_address||"ثبت نشده"}</b></div><div><span>نسخه Agent</span><b>{detail.agent_version||"نامشخص"}</b></div><div><span>آخرین ارتباط</span><b>{detail.last_seen_at?new Date(detail.last_seen_at).toLocaleString("fa-IR"):"بدون ارتباط"}</b></div><div><span>مصرف CPU</span><b>{detail.metrics?Number(detail.metrics.cpu_percent).toFixed(1)+"%":"داده موجود نیست"}</b></div><div><span>حافظه مصرفی</span><b>{detail.metrics?(Number(detail.metrics.memory_used_bytes)/1024/1024/1024).toFixed(2)+" GB":"—"}</b></div><div><span>دریافت / ارسال</span><b>{detail.metrics?((Number(detail.metrics.network_rx_bytes)/1024/1024/1024).toFixed(2)+" / "+(Number(detail.metrics.network_tx_bytes)/1024/1024/1024).toFixed(2)+" GB"):"—"}</b></div></div>}{editing===n.id&&<form className="node-edit-form" onSubmit={saveEdit}><label>نام سرور<input value={editName} onChange={e=>setEditName(e.target.value)} required/></label><label>IP عمومی<input value={editIp} onChange={e=>setEditIp(e.target.value)} placeholder="خالی برای بدون تغییر"/></label><div><button className="primary" type="submit">ذخیره تغییرات</button><button className="outline" type="button" onClick={()=>setEditing(null)}>انصراف</button></div></form>}</div>)}</div>
}
function TunnelManager(){
 const [items,setItems]=useState<any[]>([]);const [nodes,setNodes]=useState<any[]>([]);const [routesByTunnel,setRoutesByTunnel]=useState<Record<string,any[]>>({});const [routeCIDR,setRouteCIDR]=useState('192.168.10.0/24');const [backupTunnelIDs,setBackupTunnelIDs]=useState<string[]>([]);
 const [mode,setMode]=useState<'create'|'pair'>('create');const [name,setName]=useState('');const [engine,setEngine]=useState('gre');const [iranNode,setIranNode]=useState('');const [outsideNode,setOutsideNode]=useState('');const [port,setPort]=useState('51820');
 const [wgAddress,setWgAddress]=useState('10.77.0.1/24');const [wgAllowed,setWgAllowed]=useState('10.77.0.2/32');const [frpMode,setFrpMode]=useState('tcp');const [backhaulTransport,setBackhaulTransport]=useState('tcp');const [greLocal,setGreLocal]=useState('10.77.0.1');const [greRemote,setGreRemote]=useState('10.77.0.2');const [tcpTargetPort,setTcpTargetPort]=useState('443');
 const [pairCode,setPairCode]=useState('');const [issuedCode,setIssuedCode]=useState('');const [msg,setMsg]=useState('');const [editing,setEditing]=useState<string|null>(null);const [editName,setEditName]=useState('');const [editConfig,setEditConfig]=useState('{}');const [busy,setBusy]=useState(false);
 async function load(){try{const [tr,nr]=await Promise.all([fetch('/api/v1/tunnels',{credentials:'include'}),fetch('/api/v1/nodes',{credentials:'include'})]);if(!tr.ok||!nr.ok)throw new Error('برای مدیریت تانل‌ها وارد حساب مدیر شوید.');const [td,nd]=await Promise.all([tr.json(),nr.json()]);const tunnelItems=td.items||[];setItems(tunnelItems);setNodes(nd.items||[]);if(!iranNode&&nd.items?.length)setIranNode(nd.items[0].id);const routeEntries=await Promise.all(tunnelItems.filter((t:any)=>t.engine==='gre'&&t.endpoints?.length===2).map(async(t:any)=>{try{const rr=await fetch('/api/v1/tunnels/'+encodeURIComponent(t.id)+'/routes',{credentials:'include'});const rd=rr.ok?await rr.json():{items:[]};return [t.id,rd.items||[]] as const}catch{return [t.id,[]] as const}}));setRoutesByTunnel(Object.fromEntries(routeEntries))}catch(e){setMsg(e instanceof Error?e.message:'خطا در دریافت اطلاعات')}}
 useEffect(()=>{void load()},[]);
 function buildConfig(){if(engine==='wireguard')return {interface_address:wgAddress,peer_allowed_ips:wgAllowed,listen_port:Number(port)};if(engine==='frp')return {mode:frpMode,bind_port:Number(port)};if(engine==='backhaul')return {transport:backhaulTransport,listen_port:Number(port)};if(engine==='gre')return {local_tunnel_ip:greLocal,remote_tunnel_ip:greRemote};return {target_port:Number(tcpTargetPort)}}
 async function create(e:React.FormEvent){e.preventDefault();setBusy(true);setIssuedCode('');try{const r=await fetch('/api/v1/tunnels/pairing',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({name,engine,iran_node_id:iranNode,port:engine==='gre'?0:Number(port||0),config:buildConfig()})});const d=await r.json();if(!r.ok)throw new Error(d.error||'ساخت کد اتصال ناموفق بود');setIssuedCode(d.pairing_code||'');setMsg('کد اتصال ساخته شد؛ آن را فقط در سرور خارج وارد کن. این کد ۱۵ دقیقه اعتبار دارد.');setName('');await load()}catch(e){setMsg(e instanceof Error?e.message:'خطا')}finally{setBusy(false)}}
 async function pair(e:React.FormEvent){e.preventDefault();setBusy(true);try{const r=await fetch('/api/v1/tunnels/pair',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({code:pairCode.trim(),outside_node_id:outsideNode})});const d=await r.json();if(!r.ok)throw new Error(d.error||'جفت‌سازی سرورها ناموفق بود');setMsg(d.status==='applying'?(d.engine==='wireguard'?'سرورها جفت شدند؛ تولید کلید و راه‌اندازی WireGuard روی هر دو سرور در حال انجام است. کلید خصوصی روی همان سرور باقی می‌ماند.':d.engine==='tcp-forward'?'فرمان ساخت TCP Forward روی سرور ایران ارسال شد؛ پس از بازشدن پورت و تأیید Agent فعال می‌شود.':'سرورها متصل شدند؛ ساخت GRE روی هر دو سرور در حال اجراست. وضعیت پس از تأیید Agentها به‌روزرسانی می‌شود.'):'دو سرور با موفقیت جفت شدند.');setPairCode('');await load()}catch(e){setMsg(e instanceof Error?e.message:'خطا')}finally{setBusy(false)}}
 async function createRoute(e:React.FormEvent,tunnelID:string){e.preventDefault();setBusy(true);try{const r=await fetch('/api/v1/tunnels/'+encodeURIComponent(tunnelID)+'/routes',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({destination_cidr:routeCIDR,backup_tunnel_ids:backupTunnelIDs})});const d=await r.json();if(!r.ok)throw new Error(d.error||'ثبت Route ناموفق بود');setMsg('درخواست Route ارسال شد؛ پس از تأیید Agent وضعیت فعال می‌شود.');setBackupTunnelIDs([]);await load()}catch(e){setMsg(e instanceof Error?e.message:'خطا در ثبت Route')}finally{setBusy(false)}}
 async function removeRoute(routeID:string){if(!window.confirm('این مسیر از جدول Route سرور حذف شود؟'))return;setBusy(true);try{const r=await fetch('/api/v1/routes/'+encodeURIComponent(routeID),{method:'DELETE',credentials:'include'});const d=r.status===202?{}:await r.json();if(!r.ok)throw new Error(d.error||'حذف Route ناموفق بود');setMsg('فرمان حذف Route ارسال شد.');await load()}catch(e){setMsg(e instanceof Error?e.message:'خطا در حذف Route')}finally{setBusy(false)}}
 function beginEdit(t:any){setEditing(t.id);setEditName(t.name);setEditConfig(JSON.stringify(t.config||{},null,2))}
 async function saveDraft(e:React.FormEvent){e.preventDefault();if(!editing)return;setBusy(true);try{const config=JSON.parse(editConfig);const r=await fetch('/api/v1/tunnels/'+encodeURIComponent(editing),{method:'PATCH',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({name:editName,config})});const d=await r.json();if(!r.ok)throw new Error(d.error||'ویرایش ناموفق بود');setMsg('پیکربندی ذخیره شد.');setEditing(null);await load()}catch(e){setMsg(e instanceof Error?e.message:'JSON کانفیگ معتبر نیست.')}finally{setBusy(false)}}
 async function removeDraft(id:string){if(!window.confirm('این رکورد تانل حذف شود؟'))return;try{const r=await fetch('/api/v1/tunnels/'+encodeURIComponent(id),{method:'DELETE',credentials:'include'});if(!r.ok){const d=await r.json();throw new Error(d.error||'حذف ناموفق بود')}if(editing===id)setEditing(null);setMsg(r.status===202?'درخواست توقف TCP Forward ارسال شد؛ حذف نهایی پس از تأیید Agent انجام می‌شود.':'رکورد تانل حذف شد.');await load()}catch(e){setMsg(e instanceof Error?e.message:'خطا در حذف')}}
 const engines=[['gre','GRE · Premium · فعال',true],['wireguard','WireGuard · Premium · فعال',true],['tcp-forward','TCP Forward · Standard · فعال',true],['backhaul','Backhaul · Premium · به‌زودی',false],['frp','FRP · Premium · به‌زودی',false]] as const;
 return <section className="panel tunnel-manager"><div className="panel-head"><div><h3>ساخت و اتصال تانل</h3><span>ابتدا سرور ایران را تنظیم کن؛ سپس سرور خارج را با کد یک‌بارمصرف متصل کن.</span><small className="engine-notice">موتورهای GRE، WireGuard و TCP Forward آداپتور اجرایی دارند؛ فعال‌شدن نهایی هر تانل پس از تأیید Agent انجام می‌شود.</small></div></div>
 <div className="tunnel-flow-tabs"><button type="button" className={mode==='create'?'selected':''} onClick={()=>setMode('create')}>۱. ساخت تانل در ایران</button><button type="button" className={mode==='pair'?'selected':''} onClick={()=>setMode('pair')}>۲. اتصال سرور خارج</button></div>
 {mode==='create'?<form className="tunnel-create-form tunnel-flow-form" onSubmit={create}>
 <label>نام تانل<input value={name} onChange={e=>setName(e.target.value)} placeholder="مثلاً ایران به هلند" required/></label>
 <label>سرور ایران<select value={iranNode} onChange={e=>setIranNode(e.target.value)} required><option value="">انتخاب سرور ایران</option>{nodes.map(n=><option key={n.id} value={n.id}>{n.name} · {n.id}</option>)}</select></label>
 <label>نوع تانل<select value={engine} onChange={e=>{setEngine(e.target.value);setPort(e.target.value==='wireguard'?'51820':e.target.value==='frp'?'7000':e.target.value==='backhaul'?'3080':e.target.value==='tcp-forward'?'8443':'443')}}>{engines.map(([v,l,ready])=><option key={v} value={v} disabled={!ready}>{l}</option>)}</select></label>
 {engine!=='gre'&&<label>{engine==='tcp-forward'?'پورت ورودی':engine==='wireguard'?'پورت WireGuard':engine==='frp'?'پورت سرور FRP':'پورت ارتباطی'}<input type="number" min={engine==='tcp-forward'?1024:1} max="65535" value={port} onChange={e=>setPort(e.target.value)} required/></label>}
 {engine==='wireguard'&&<><label>آدرس شبکه WireGuard<input value={wgAddress} onChange={e=>setWgAddress(e.target.value)} placeholder="10.77.0.1/24" required/></label><label>Allowed IP سرور خارج<input value={wgAllowed} onChange={e=>setWgAllowed(e.target.value)} placeholder="10.77.0.2/32" required/><small>در این نسخه فقط یک آدرس IPv4 از نوع /32 مجاز است و باید در subnet آدرس ایران باشد.</small></label></>}
 {engine==='frp'&&<label>حالت FRP<select value={frpMode} onChange={e=>setFrpMode(e.target.value)}><option value="tcp">TCP</option><option value="udp">UDP</option></select></label>}
 {engine==='backhaul'&&<label>انتقال Backhaul<select value={backhaulTransport} onChange={e=>setBackhaulTransport(e.target.value)}><option value="tcp">TCP</option><option value="ws">WebSocket</option><option value="wss">WebSocket TLS</option><option value="tcpmux">TCP Mux</option></select></label>}
 {engine==='gre'&&<><label>IP داخلی سمت ایران<input value={greLocal} onChange={e=>setGreLocal(e.target.value)} required/></label><label>IP داخلی سمت خارج<input value={greRemote} onChange={e=>setGreRemote(e.target.value)} required/></label></>}
 {engine==='tcp-forward'&&<label>پورت سرویس مقصد روی سرور خارج<input type="number" min="1" max="65535" value={tcpTargetPort} onChange={e=>setTcpTargetPort(e.target.value)} placeholder="443" required/><small>درخواست‌های ورودی به پورت ایران به همین پورت روی سرور خارج منتقل می‌شوند.</small></label>}
 <button className="primary" type="submit" disabled={busy||!iranNode||!name||(engine!=='gre'&&!port)}>{busy?'در حال ساخت…':<><KeyRound size={15}/> ساخت کد اتصال</>}</button>
 </form>:<form className="tunnel-create-form tunnel-flow-form" onSubmit={pair}>
 <label>سرور خارج<select value={outsideNode} onChange={e=>setOutsideNode(e.target.value)} required><option value="">انتخاب سرور خارج</option>{nodes.filter(n=>n.id!==iranNode).map(n=><option key={n.id} value={n.id}>{n.name} · {n.id}</option>)}</select></label>
 <label>کد اتصال ایران<input value={pairCode} onChange={e=>setPairCode(e.target.value.toUpperCase())} placeholder="XXXX-XXXX-XXXX-..." dir="ltr" autoComplete="off" required/></label>
 <button className="primary" type="submit" disabled={busy||!outsideNode||!pairCode.trim()}>{busy?'در حال اتصال…':<><Cable size={15}/> اتصال سرور خارج</>}</button>
 </form>}
 {issuedCode&&<div className="pair-code-card"><b>کد یک‌بارمصرف اتصال</b><code dir="ltr">{issuedCode}</code><button className="outline" type="button" onClick={()=>{void navigator.clipboard?.writeText(issuedCode);setMsg('کد اتصال کپی شد.')}}>کپی کد</button><small>۱۵ دقیقه اعتبار دارد؛ پس از اتصال یا انقضا دیگر قابل استفاده نیست. این کد را محرمانه نگه دار.</small></div>}
 {msg&&<p className="account-message">{msg}</p>}
 <div className="node-manager-head"><b>تانل‌های ثبت‌شده ({items.length})</b><button className="outline" type="button" onClick={()=>void load()}><RefreshCw size={14}/> بروزرسانی</button></div>
 {items.length===0?<div className="empty-chart"><b>هنوز تانلی تعریف نشده است</b><span>بعد از ساخت تانل در سرور ایران، رکورد آن اینجا نمایش داده می‌شود.</span></div>:items.map(t=><div className="tunnel-item" key={t.id}><div className="node"><div className="node-icon"><Cable size={20}/></div><div className="node-info"><b>{t.name}</b><span>{t.engine} · {t.id}</span><small>{(t.endpoints||[]).map((ep:any)=>ep.node_name+' · '+(ep.side==='local'?'ایران':'خارج')+(ep.port?' · '+ep.port:'')).join('  ←  ')}</small></div><span className="tag">{t.status==='awaiting_pair'?'در انتظار اتصال خارج':t.status==='paired'?'دو سرور متصل':t.status==='applying'?'در حال پیکربندی':t.status==='verifying'?'در حال تست ارتباط دوطرفه':t.status==='active'?t.engine.toUpperCase()+' فعال':t.status==='rolling_back'?'در حال بازگردانی':t.status==='failed'?'ساخت ناموفق':t.status==='degraded'?'بازگردانی ناقص':t.status==='removing'?'در حال توقف':t.status==='draft'?'پیش‌نویس':t.status}</span>{t.status==='draft'&&<button className="edit-icon" type="button" title="ویرایش" onClick={()=>beginEdit(t)}><Pencil size={15}/></button>}{(t.status==='draft'||(t.engine==='tcp-forward'&&['active','failed','degraded'].includes(t.status)))&&<button className="danger-icon" type="button" title={t.engine==='tcp-forward'?'توقف و حذف TCP Forward':'حذف پیش‌نویس'} onClick={()=>void removeDraft(t.id)}><Trash2 size={15}/></button>}</div>{t.engine==='gre'&&t.status==='active'&&<div className="tunnel-routes"><b>مسیرهای شبکه (Route)</b><form className="route-create-form" onSubmit={e=>void createRoute(e,t.id)}><label>شبکه مقصد (IPv4 CIDR)<input value={routeCIDR} onChange={e=>setRouteCIDR(e.target.value)} placeholder="192.168.10.0/24" dir="ltr" required/></label><fieldset className="route-backup-picker"><legend>تونل‌های پشتیبان به ترتیب اولویت (اختیاری)</legend><small>ترتیب انتخاب، اولویت Failover را مشخص می‌کند؛ حداکثر ۵ مسیر.</small>{items.filter((candidate:any)=>candidate.id!==t.id&&candidate.engine==='gre'&&candidate.status==='active'&&candidate.endpoints?.some((ep:any)=>ep.side==='local'&&ep.node_id===t.endpoints?.find((ep:any)=>ep.side==='local')?.node_id)).map((candidate:any)=><label key={candidate.id}><input type="checkbox" checked={backupTunnelIDs.includes(candidate.id)} onChange={e=>setBackupTunnelIDs(current=>e.target.checked?(current.length<5?[...current,candidate.id]:current):current.filter(id=>id!==candidate.id))}/><span>{candidate.name}</span>{backupTunnelIDs.includes(candidate.id)&&<small>اولویت {backupTunnelIDs.indexOf(candidate.id)+1}</small>}</label>)}</fieldset><button className="primary" type="submit" disabled={busy||!routeCIDR.trim()}>افزودن مسیر</button></form>{(routesByTunnel[t.id]||[]).length===0?<small>هنوز مسیری برای این تونل ثبت نشده است.</small>:(routesByTunnel[t.id]||[]).map((route:any)=><div className="route-row" key={route.id}><code dir="ltr">{route.destination_cidr}</code>{(route.backup_tunnels||[]).length>0&&<small>پشتیبان‌ها: {(route.backup_tunnels||[]).map((b:any,index:number)=>`${index+1}. ${items.find((candidate:any)=>candidate.id===b.tunnel_id)?.name||b.tunnel_id}`).join(' ← ')}</small>}{route.active_tunnel_id&&<small>مسیر انتخاب‌شده: {items.find((candidate:any)=>candidate.id===route.active_tunnel_id)?.name||route.active_tunnel_id}</small>}<span className="tag">{route.status==='applying'?'در حال اعمال':route.status==='active'?'فعال':route.status==='removing'?'در حال حذف':route.status==='degraded'?'نیازمند بررسی':'ناموفق'}</span>{route.backup_tunnel_id&&<span className="tag">{route.failover_state==='primary'?'مسیر اصلی':route.failover_state==='backup'?'مسیر پشتیبان':route.failover_state==='both_down'?'هر دو مسیر قطع':route.failover_state==='degraded'?'بررسی Failover ناموفق':'Failover'}</span>}{route.backup_tunnel_id&&<div className="route-health"><span className={route.primary_reachable===true?'healthy':route.primary_reachable===false?'unhealthy':''}>اصلی: {route.primary_reachable===true?'پاسخ‌گو':route.primary_reachable===false?'قطع':'در انتظار بررسی'}</span><span className={route.backup_reachable===true?'healthy':route.backup_reachable===false?'unhealthy':''}>پشتیبان: {route.backup_reachable===true?'پاسخ‌گو':route.backup_reachable===false?'قطع':'در انتظار بررسی'}</span><small>آخرین بررسی: {route.last_check_at?new Date(route.last_check_at).toLocaleTimeString('fa-IR'):'هنوز انجام نشده'}</small></div>}{route.status!=='removing'&&<button className="danger-icon" type="button" title="حذف مسیر" disabled={busy} onClick={()=>void removeRoute(route.id)}><Trash2 size={14}/></button>}</div>)}</div>}{editing===t.id&&<form className="tunnel-edit-form" onSubmit={saveDraft}><label>نام تانل<input value={editName} onChange={e=>setEditName(e.target.value)} required/></label><label>تنظیمات JSON<textarea value={editConfig} onChange={e=>setEditConfig(e.target.value)} rows={7} spellCheck={false}/></label><div><button className="primary" type="submit" disabled={busy}>ذخیره</button><button className="outline" type="button" onClick={()=>setEditing(null)}>انصراف</button></div></form>}</div>)}
 <p className="account-hint">جفت‌سازی سرورها فعال است. موتور GRE رابط شبکه را روی هر دو Agent ایجاد می‌کند، سپس دسترسی دوطرفه با ICMP بررسی می‌شود و فقط پس از موفقیت هر دو تست «فعال» می‌شود. سایر موتورهای WireGuard، Backhaul، FRP و TCP Forward فعلاً در مرحله اتصال و آماده‌سازی هستند.</p></section>
}

function UsersPanel(){
 const [items,setItems]=useState<any[]>([]);
 const [email,setEmail]=useState('');
 const [password,setPassword]=useState('');
 const [role,setRole]=useState('operator');
 const [msg,setMsg]=useState('');
 const [busy,setBusy]=useState(false);
 const [editRole,setEditRole]=useState<Record<string,string>>({});
 async function load(){
  try{
   const r=await fetch('/api/v1/users',{credentials:'include'});
   const d=await r.json();
   if(!r.ok)throw new Error(d.error||'فقط مالک پنل اجازه مدیریت کاربران را دارد.');
   setItems(d.items||[]);setMsg('');
  }catch(e){setMsg(e instanceof Error?e.message:'خطا در دریافت کاربران')}
 }
 useEffect(()=>{void load()},[]);
 async function create(e:React.FormEvent){
  e.preventDefault();setBusy(true);
  try{
   const r=await fetch('/api/v1/users',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({email,password,role})});
   const d=await r.json();if(!r.ok)throw new Error(d.error||'ساخت کاربر ناموفق بود');
   setEmail('');setPassword('');setMsg('کاربر جدید ساخته شد.');await load();
  }catch(e){setMsg(e instanceof Error?e.message:'خطا')}finally{setBusy(false)}
 }
 async function saveRole(id:string){
  const next=editRole[id];if(!next)return;setBusy(true);
  try{
   const r=await fetch('/api/v1/users/'+encodeURIComponent(id),{method:'PATCH',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({role:next})});
   const d=r.status===204?{}:await r.json();if(!r.ok)throw new Error(d.error||'تغییر نقش ناموفق بود');
   setMsg('نقش کاربر به‌روزرسانی شد.');await load();
  }catch(e){setMsg(e instanceof Error?e.message:'خطا')}finally{setBusy(false)}
 }
 async function remove(id:string,userEmail:string){
  if(!window.confirm('دسترسی '+userEmail+' حذف و نشست‌های او باطل شود؟'))return;
  try{
   const r=await fetch('/api/v1/users/'+encodeURIComponent(id),{method:'DELETE',credentials:'include'});
   if(!r.ok){const d=await r.json();throw new Error(d.error||'حذف کاربر ناموفق بود')}
   setMsg('کاربر حذف شد و نشست‌هایش باطل شدند.');await load();
  }catch(e){setMsg(e instanceof Error?e.message:'خطا')}
 }
 return <section className="panel users-panel">
  <div className="panel-head"><div><h3>مدیریت کاربران و نقش‌ها</h3><span>ایجاد حساب‌های مدیریتی با سطح دسترسی مشخص</span></div><button className="outline" type="button" onClick={()=>void load()}><RefreshCw size={14}/> بروزرسانی</button></div>
  <form className="node-create-form users-create-form" onSubmit={create}>
   <label>ایمیل کاربر<input type="email" value={email} onChange={e=>setEmail(e.target.value)} placeholder="admin@example.com" required/></label>
   <label>رمز عبور اولیه<input type="password" value={password} onChange={e=>setPassword(e.target.value)} minLength={14} placeholder="حداقل ۱۴ نویسه" required/></label>
   <label>نقش<select value={role} onChange={e=>setRole(e.target.value)}><option value="admin">مدیر · دسترسی کامل</option><option value="operator">اپراتور · مدیریت سرورها و تانل‌ها</option><option value="viewer">مشاهده‌گر · فقط خواندن</option></select></label>
   <button className="primary" type="submit" disabled={busy||password.length<14}><Plus size={15}/> ایجاد کاربر</button>
  </form>
  {msg&&<p className="account-message">{msg}</p>}
  <div className="node-manager-head"><b>حساب‌های ثبت‌شده ({items.length})</b></div>
  {items.length===0?<div className="empty-chart"><b>کاربری برای نمایش وجود ندارد</b><span>در صورت داشتن نقش مالک، اولین حساب مدیریتی را ایجاد کن.</span></div>:items.map(u=><div className="user-row" key={u.id}>
   <div className="user-row-icon"><UserRound size={18}/></div>
   <div className="user-row-main"><b>{u.email}</b><small>{u.role==='owner'?'مالک اصلی':u.role==='admin'?'مدیر':u.role==='operator'?'اپراتور':'مشاهده‌گر'} · {new Date(u.created_at).toLocaleDateString('fa-IR')}</small></div>
   {u.role==='owner'?<span className="tag">مالک</span>:<>
    <select aria-label={'نقش '+u.email} value={editRole[u.id]||u.role} onChange={e=>setEditRole(v=>({...v,[u.id]:e.target.value}))}><option value="admin">مدیر</option><option value="operator">اپراتور</option><option value="viewer">مشاهده‌گر</option></select>
    <button className="outline" type="button" disabled={busy||!editRole[u.id]||editRole[u.id]===u.role} onClick={()=>void saveRole(u.id)}>ذخیره نقش</button>
    <button className="danger-icon" type="button" title="حذف کاربر" onClick={()=>void remove(u.id,u.email)}><Trash2 size={15}/></button>
   </>}
  </div>)}
 </section>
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

function DashboardNetworkHero({go}:{go:(id:string)=>void}){
 const [nodes,setNodes]=useState<any[]>([]);const [tunnels,setTunnels]=useState<any[]>([]);const [loaded,setLoaded]=useState(false);const [error,setError]=useState('');
 useEffect(()=>{let live=true;const load=async()=>{try{const [nr,tr]=await Promise.all([fetch('/api/v1/nodes',{credentials:'include'}),fetch('/api/v1/tunnels',{credentials:'include'})]);if(!nr.ok||!tr.ok)throw new Error('برای مشاهده زیرساخت، ابتدا وارد حساب مدیر شوید.');const [nd,td]=await Promise.all([nr.json(),tr.json()]);if(live){setNodes(nd.items||[]);setTunnels(td.items||[]);setError('')}}catch(e){if(live){setNodes([]);setTunnels([]);setError(e instanceof Error?e.message:'ارتباط با API برقرار نشد.')}}finally{if(live)setLoaded(true)}};void load();const timer=window.setInterval(()=>void load(),15000);return()=>{live=false;window.clearInterval(timer)}},[]);
 const online=nodes.filter(n=>n.status==='online').length;
 return <section className="ref-hero tunnel-hero data-hero"><div className="tunnel-hero-head"><div className="tunnel-status"><span className="tunnel-status-dot"/><span>مرکز کنترل زیرساخت</span><strong>{loaded?(nodes.length?online+' سرور آنلاین از '+nodes.length:'هنوز سروری ثبت نشده'):'در حال دریافت اطلاعات'}</strong><small>{error||'اطلاعات فقط از سرورها و تانل‌های ثبت‌شده خوانده می‌شود.'}</small></div><div className="tunnel-latency"><span>تانل‌های ثبت‌شده</span><b>{loaded?tunnels.length:'—'}</b><em>{tunnels.filter(t=>t.status==='active').length} فعال · داده واقعی</em></div></div>
 <div className="data-hero-nodes">{!loaded?<div className="data-hero-empty">در حال بارگذاری گره‌ها…</div>:error?<div className="data-hero-empty">{error}</div>:nodes.length===0?<div className="data-hero-empty"><Server size={30}/><b>فضای شبکه هنوز خالی است</b><span>اولین سرور را ثبت کن تا در همین بخش نمایش داده شود.</span><button className="ref-primary" type="button" onClick={()=>go('servers')}><Plus size={15}/> افزودن اولین سرور</button></div>:nodes.map(n=><article className="data-hero-node" key={n.id}><span className="endpoint-icon"><Server size={20}/></span><div><b>{n.name}</b><small>{n.public_address||n.id}</small><em className={n.status==='online'?'online':''}><i/>{n.status==='online'?'آنلاین':n.status==='offline'?'آفلاین':'در انتظار اتصال'}</em></div></article>)}</div>
 <div className="tunnel-landscape" aria-hidden="true"><span className="snow-hill hill-a"/><span className="snow-hill hill-b"/><span className="pine pine-a"/><span className="pine pine-b"/><span className="pine pine-c"/><span className="pine pine-d"/></div>
 <div className="tunnel-hero-actions"><span><i/> هیچ سرور نمونه یا مسیر فرضی نمایش داده نمی‌شود</span><button className="ref-primary" type="button" onClick={()=>go('servers')}>مدیریت سرورها <ChevronLeft size={16}/></button></div></section>
}
function DashboardNodeList({go}:{go:(id:string)=>void}){
 const [nodes,setNodes]=useState<any[]>([]);const [loaded,setLoaded]=useState(false);const [error,setError]=useState('');
 useEffect(()=>{let live=true;const load=async()=>{try{const r=await fetch('/api/v1/nodes',{credentials:'include'});if(!r.ok)throw new Error(r.status===401?'برای مشاهده سرورها وارد حساب مدیر شوید.':'دریافت فهرست سرورها ناموفق بود.');const d=await r.json();if(live){setNodes(d.items||[]);setError('')}}catch(e){if(live){setNodes([]);setError(e instanceof Error?e.message:'ارتباط با API برقرار نشد.')}}finally{if(live)setLoaded(true)}};void load();const timer=window.setInterval(()=>void load(),15000);return()=>{live=false;window.clearInterval(timer)}},[]);
 return <section className="ref-card ref-servers"><div className="ref-card-title"><b>سرورهای ثبت‌شده</b><button className="mini-action" onClick={()=>go('servers')} type="button">مدیریت <ChevronLeft size={14}/></button></div>{!loaded?<div className="network-empty">در حال دریافت فهرست سرورها…</div>:error?<div className="network-empty">{error}</div>:nodes.length===0?<div className="network-empty"><Server size={24}/><b>هنوز سروری اضافه نشده</b><span>سرور جدید پس از ثبت در این قسمت قرار می‌گیرد.</span><button className="primary" type="button" onClick={()=>go('servers')}><Plus size={14}/> افزودن سرور</button></div>:<div className="dashboard-node-list">{nodes.slice(0,5).map(n=><div key={n.id}><span className="node-icon"><Server size={16}/></span><span><b>{n.name}</b><small>{n.public_address||n.id}</small></span><em className={n.status==='online'?'online':''}>{n.status==='online'?'آنلاین':n.status==='offline'?'آفلاین':'در انتظار'}</em></div>)}</div>}</section>
}
function OverviewDashboard({go}:{go:(id:string)=>void}){
 return <div className="dk-dashboard ref-dashboard"><DashboardNetworkHero go={go}/><LiveStats/><div className="ref-middle"><DashboardNodeList go={go}/><section className="ref-card ref-map"><div className="ref-card-title"><b>نقشه شبکه</b><Globe2 size={20}/></div><NetworkTopology onAdd={()=>go('servers')}/></section><section className="ref-card ref-chart"><div className="ref-card-title"><b>مانیتورینگ منابع</b><Activity size={20}/></div><TrafficMonitor/></section></div><div className="ref-bottom"><section className="ref-card"><div className="ref-card-title"><b>آخرین فعالیت‌ها</b><Activity size={21}/></div><EventLog/></section><section className="ref-card ref-system"><div className="ref-card-title"><b>خلاصه زیرساخت</b><BarChart3 size={21}/></div><div className="ref-system-content"><div className="ref-ring"><strong>—</strong><small>سلامت</small></div><div className="ref-checks"><span>وضعیت سرورها <i/></span><span>وضعیت تانل‌ها <i/></span><span>داده Agent <i/></span><span>اتصال API <i/></span></div></div></section><section className="ref-card ref-info"><div className="ref-card-title"><b>اطلاعات سریع</b><Zap size={21}/></div><div className="ref-info-row"><span>نسخه پنل</span><b>v0.5.0</b></div><div className="ref-info-row"><span>آخرین بروزرسانی</span><b>—</b></div><div className="ref-info-row"><span>زمان سرور</span><b>{new Date().toLocaleTimeString('fa-IR')}</b></div></section></div></div>
}

type SaaneiPanel = {id:string;name:string;base_url:string;username:string;auth_mode:'password'|'api_token';node_id?:string;last_status:string;last_checked_at?:string}
function SaaneiManager(){
 const [panels,setPanels]=useState<SaaneiPanel[]>([])
 const [nodes,setNodes]=useState<any[]>([])
 const [selected,setSelected]=useState<string>('')
 const [editId,setEditId]=useState<string>('')
 const [inbounds,setInbounds]=useState<any[]>([])
 const [loading,setLoading]=useState(true)
 const [busy,setBusy]=useState(false)
 const [message,setMessage]=useState('')
 const [encryptionReady,setEncryptionReady]=useState(true)
 const [isPartner,setIsPartner]=useState(false)
 const [clientForm,setClientForm]=useState({email:'',expiry:'',total_gb:'0',limit_ip:'0',flow:''})
 const [clientBusy,setClientBusy]=useState(false)
 const [inboundEditor,setInboundEditor]=useState(false)
 const [inboundEditID,setInboundEditID]=useState<number|null>(null)
 const [inboundJSON,setInboundJSON]=useState(JSON.stringify({remark:'Darkoob VLESS',enable:true,port:8443,protocol:'vless',settings:{clients:[],decryption:'none',fallbacks:[]},streamSettings:{network:'tcp',security:'none',tcpSettings:{acceptProxyProtocol:false,header:{type:'none'}}},sniffing:{enabled:true,destOverride:['http','tls','quic'],routeOnly:false},expiryTime:0,total:0},null,2))
 const [form,setForm]=useState({name:'',base_url:'https://',username:'',password:'',auth_mode:'password' as 'password'|'api_token',node_id:''})
 async function loadPanels(){
  setLoading(true);try{const [r,nr]=await Promise.all([fetch('/api/v1/saanei/panels',{credentials:'include'}),fetch('/api/v1/nodes',{credentials:'include'})]);const [d,nd]=await Promise.all([r.json(),nr.json()]);if(!r.ok)throw new Error(d.error||'دریافت پنل‌ها ناموفق بود');setPanels(d.items||[]);setNodes(nd.items||[]);setEncryptionReady(d.encryption_ready!==false)}catch(e){setMessage(e instanceof Error?e.message:'خطا در دریافت اطلاعات')}finally{setLoading(false)}
 }
 useEffect(()=>{fetch('/api/v1/auth/me',{credentials:'include'}).then(r=>r.ok?r.json():null).then(d=>setIsPartner(d?.user?.role==='partner')).catch(()=>{});void loadPanels()},[])
 async function addPanel(e:React.FormEvent){
  e.preventDefault();setBusy(true);setMessage('')
  try{const r=await fetch(editId?'/api/v1/saanei/panels/'+encodeURIComponent(editId):'/api/v1/saanei/panels',{method:editId?'PATCH':'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify(form)});const d=await r.json();if(!r.ok)throw new Error(d.error||'اتصال پنل ناموفق بود');setForm({name:'',base_url:'https://',username:'',password:'',auth_mode:'password',node_id:''});setEditId('');setSelected(d.id);setMessage(editId?'اتصال سنایی با موفقیت بروزرسانی شد.':'اتصال سنایی با موفقیت تست و ذخیره شد.');await loadPanels();await loadInbounds(d.id)}catch(e){setMessage(e instanceof Error?e.message:'اتصال ناموفق بود')}finally{setBusy(false)}
 }
 async function loadInbounds(id:string){
  setSelected(id);setInbounds([]);setBusy(true);setMessage('')
  try{const r=await fetch('/api/v1/saanei/panels/'+encodeURIComponent(id)+'/inbounds',{credentials:'include'});const d=await r.json();if(!r.ok)throw new Error(d.error||'دریافت اینباندها ناموفق بود');setInbounds(Array.isArray(d.items)?d.items:[])}catch(e){setMessage(e instanceof Error?e.message:'خطا در دریافت اینباندها')}finally{setBusy(false)}
 }
 async function openInboundEditor(item?:any){
  if(!selected)return;setInboundEditID(item?Number(item.id):null);setInboundEditor(true)
  if(item){setClientBusy(true);try{const r=await fetch('/api/v1/saanei/panels/'+encodeURIComponent(selected)+'/inbounds/'+item.id+'/config',{credentials:'include'});const d=await r.json();if(!r.ok)throw new Error(d.error||'دریافت پیکربندی ناموفق بود');setInboundJSON(JSON.stringify(d,null,2))}catch(e){setMessage(e instanceof Error?e.message:'خطا در دریافت تنظیمات')}finally{setClientBusy(false)}}
  else setInboundJSON(JSON.stringify({remark:'Darkoob VLESS',enable:true,port:8443,protocol:'vless',settings:{clients:[],decryption:'none',fallbacks:[]},streamSettings:{network:'tcp',security:'none',tcpSettings:{acceptProxyProtocol:false,header:{type:'none'}}},sniffing:{enabled:true,destOverride:['http','tls','quic'],routeOnly:false},expiryTime:0,total:0},null,2))
 }
 async function saveInboundConfig(e:React.FormEvent){
  e.preventDefault();if(!selected)return;let payload:any;try{payload=JSON.parse(inboundJSON)}catch{setMessage('ساختار JSON معتبر نیست.');return}
  setClientBusy(true);try{const url='/api/v1/saanei/panels/'+encodeURIComponent(selected)+'/inbounds'+(inboundEditID?'/'+inboundEditID:'');const r=await fetch(url,{method:inboundEditID?'PATCH':'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify(payload)});const d=await r.json();if(!r.ok)throw new Error(d.error||'ذخیره اینباند ناموفق بود');setInboundEditor(false);setInboundEditID(null);setMessage(inboundEditID?'پیکربندی اینباند بروزرسانی شد.':'اینباند جدید ساخته شد.');await loadInbounds(selected)}catch(e){setMessage(e instanceof Error?e.message:'خطا در ذخیره اینباند')}finally{setClientBusy(false)}
 }
 async function addSaaneiClient(e:React.FormEvent,inboundId:number){
  e.preventDefault();if(!selected)return;setClientBusy(true);setMessage('')
  try{const r=await fetch('/api/v1/saanei/panels/'+encodeURIComponent(selected)+'/clients',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({inbound_id:inboundId,email:clientForm.email,expiry_time:clientForm.expiry?new Date(clientForm.expiry).getTime():0,total_gb:Number(clientForm.total_gb),limit_ip:Number(clientForm.limit_ip),flow:clientForm.flow})});const d=await r.json();if(!r.ok)throw new Error(d.error||'ساخت کاربر ناموفق بود');setClientForm({email:'',expiry:'',total_gb:'0',limit_ip:'0',flow:''});setMessage('کاربر در پنل سنایی ساخته شد.');await loadInbounds(selected)}catch(e){setMessage(e instanceof Error?e.message:'خطا در ساخت کاربر')}finally{setClientBusy(false)}
 }
 async function editSaaneiClientLimits(client:any){
  if(!selected)return
  const currentGB=Number(client.totalGB||0)>0?String(Math.round(Number(client.totalGB)/1073741824*10)/10):'0'
  const gb=window.prompt('حجم کل مجاز به گیگابایت (۰ = نامحدود)',currentGB);if(gb===null)return
  const currentDays=Number(client.expiryTime||0)>0?String(Math.max(1,Math.ceil((Number(client.expiryTime)-Date.now())/86400000))):'0'
  const days=window.prompt('روز باقی‌مانده از امروز (۰ = بدون انقضا)',currentDays);if(days===null)return
  const limit=window.prompt('حداکثر دستگاه همزمان (۰ = نامحدود)',String(client.limitIp||0));if(limit===null)return
  const totalGB=Number(gb),daysNum=Number(days),limitIP=Number(limit)
  if(!Number.isFinite(totalGB)||totalGB<0||!Number.isFinite(daysNum)||daysNum<0||!Number.isInteger(limitIP)||limitIP<0){setMessage('مقادیر واردشده معتبر نیستند.');return}
  const expiryTime=daysNum===0?0:Date.now()+daysNum*86400000
  setClientBusy(true);try{const r=await fetch('/api/v1/saanei/panels/'+encodeURIComponent(selected)+'/clients/'+encodeURIComponent(client.email),{method:'PATCH',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({total_gb:totalGB,expiry_time:expiryTime,limit_ip:limitIP})});const d=await r.json();if(!r.ok)throw new Error(d.error||'ویرایش محدودیت ناموفق بود');setMessage('محدودیت کاربر بروزرسانی شد.');await loadInbounds(selected)}catch(e){setMessage(e instanceof Error?e.message:'خطا در ویرایش کاربر')}finally{setClientBusy(false)}
 }
 async function showSaaneiClientTraffic(email:string){
  if(!selected)return;setClientBusy(true);try{const r=await fetch('/api/v1/saanei/panels/'+encodeURIComponent(selected)+'/clients/'+encodeURIComponent(email)+'/traffic',{credentials:'include'});const d=await r.json();if(!r.ok)throw new Error(d.error||'دریافت ترافیک ناموفق بود');setMessage('آمار ترافیک '+email+': '+JSON.stringify(d.traffic))}catch(e){setMessage(e instanceof Error?e.message:'خطا در دریافت ترافیک')}finally{setClientBusy(false)}
 }
 async function resetSaaneiClientTraffic(email:string){
  if(!selected||!window.confirm('آمار مصرف این کاربر صفر شود؟'))return;setClientBusy(true);try{const r=await fetch('/api/v1/saanei/panels/'+encodeURIComponent(selected)+'/clients/'+encodeURIComponent(email)+'/reset-traffic',{method:'POST',credentials:'include'});if(!r.ok){const d=await r.json().catch(()=>({}));throw new Error(d.error||'ریست ترافیک ناموفق بود')}setMessage('آمار مصرف کاربر صفر شد.')}catch(e){setMessage(e instanceof Error?e.message:'خطا در ریست ترافیک')}finally{setClientBusy(false)}
 }
 async function copySaaneiClientLinks(email:string){
  if(!selected)return;setClientBusy(true);try{const r=await fetch('/api/v1/saanei/panels/'+encodeURIComponent(selected)+'/clients/'+encodeURIComponent(email)+'/links',{credentials:'include'});const d=await r.json();if(!r.ok)throw new Error(d.error||'دریافت لینک ناموفق بود');const raw=d.links;const links=Array.isArray(raw)?raw.map((v:any)=>typeof v==='string'?v:(v.url||v.link||'')).filter(Boolean):typeof raw==='string'?[raw]:[];if(!links.length)throw new Error('برای این کاربر لینک قابل اشتراک پیدا نشد.');await navigator.clipboard.writeText(links.join('\n'));setMessage(links.length+' لینک اتصال کپی شد. با احتیاط ارسال کن؛ این لینک‌ها محرمانه هستند.')}catch(e){setMessage(e instanceof Error?e.message:'خطا در دریافت لینک')}finally{setClientBusy(false)}
 }
 async function saaneiClientAction(email:string,action:'enable'|'disable'|'delete'|'renew'){
  if(!selected)return;if(action==='delete'&&!window.confirm('این کاربر از پنل سنایی حذف شود؟'))return
  setClientBusy(true);try{const base='/api/v1/saanei/panels/'+encodeURIComponent(selected)+'/clients/'+encodeURIComponent(email);let r:Response
   if(action==='delete')r=await fetch(base,{method:'DELETE',credentials:'include'})
   else if(action==='renew')r=await fetch(base+'/renew',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({expiry_time:Date.now()+30*24*60*60*1000})})
   else r=await fetch(base+'/'+action,{method:'POST',credentials:'include'})
   if(!r.ok){const d=await r.json().catch(()=>({}));throw new Error(d.error||'عملیات کاربر ناموفق بود')}
   setMessage(action==='delete'?'کاربر حذف شد.':action==='renew'?'اعتبار کاربر ۳۰ روز تمدید شد.':action==='enable'?'کاربر فعال شد.':'کاربر غیرفعال شد.')
   await loadInbounds(selected)
  }catch(e){setMessage(e instanceof Error?e.message:'خطا در عملیات کاربر')}finally{setClientBusy(false)}
 }
 async function saaneiInboundAction(inboundId:number,action:'enable'|'disable'|'delete'){
  if(!selected)return;if(action==='delete'&&!window.confirm('این اینباند و تمام کاربران متصل به آن حذف شوند؟'))return
  setClientBusy(true);try{const url='/api/v1/saanei/panels/'+encodeURIComponent(selected)+'/inbounds/'+inboundId;const r=await fetch(action==='delete'?url:url+'/'+action,{method:action==='delete'?'DELETE':'POST',credentials:'include'});if(!r.ok){const d=await r.json().catch(()=>({}));throw new Error(d.error||'عملیات اینباند ناموفق بود')}setMessage(action==='delete'?'اینباند حذف شد.':action==='enable'?'اینباند فعال شد.':'اینباند غیرفعال شد.');await loadInbounds(selected)}catch(e){setMessage(e instanceof Error?e.message:'خطا در عملیات اینباند')}finally{setClientBusy(false)}
 }
 async function testPanel(id:string){
  setBusy(true);setMessage('')
  try{const r=await fetch('/api/v1/saanei/panels/'+encodeURIComponent(id)+'/test',{method:'POST',credentials:'include'});const d=await r.json();if(!r.ok)throw new Error(d.error||'تست اتصال ناموفق بود');setMessage('اتصال برقرار است · '+d.inbounds+' اینباند شناسایی شد.');await loadPanels()}catch(e){setMessage(e instanceof Error?e.message:'تست اتصال ناموفق بود');await loadPanels()}finally{setBusy(false)}
 }
 async function removePanel(id:string){
  if(!window.confirm('این اتصال از دارکوب حذف شود؟'))return
  setBusy(true);try{const r=await fetch('/api/v1/saanei/panels/'+encodeURIComponent(id),{method:'DELETE',credentials:'include'});if(!r.ok){const d=await r.json();throw new Error(d.error||'حذف ناموفق بود')}if(selected===id){setSelected('');setInbounds([])}setMessage('اتصال حذف شد.');await loadPanels()}catch(e){setMessage(e instanceof Error?e.message:'حذف ناموفق بود')}finally{setBusy(false)}
 }
 return <div className="saanei-workspace">
  <section className="panel saanei-intro"><div className="saanei-intro-icon"><PanelsTopLeft size={25}/></div><div><h3>مرکز مدیریت سنایی</h3><p>اتصال چند پنل 3X-UI / Saneei و مشاهده اینباندهای همه سرورها در یک داشبورد مرکزی.</p></div><span className="saanei-count">{panels.length} اتصال</span></section>
  {!encryptionReady&&<div className="saanei-alert">کلید رمزنگاری اطلاعات ورود تنظیم نشده است. اسکریپت به‌روزرسانی جدید دارکوب را اجرا کنید.</div>}
  {!isPartner&&(<section className="panel saanei-add"><div className="panel-head"><div><h3>{editId?'ویرایش اتصال سنایی':'افزودن پنل سنایی'}</h3><span>اتصال از طریق API پنل و تست خودکار پیش از ذخیره</span></div><Plus size={20}/></div>
   <form className="saanei-form" onSubmit={addPanel}>
    <label>نام نمایشی<input required maxLength={80} value={form.name} onChange={e=>setForm({...form,name:e.target.value})} placeholder="مثلاً سنایی ایران"/></label>
    <label>سرور میزبان پنل<select value={form.node_id} onChange={e=>setForm({...form,node_id:e.target.value})}><option value="">اتصال بدون نگاشت سرور</option>{nodes.map(n=><option key={n.id} value={n.id}>{n.name} · {n.public_address||n.id}</option>)}</select><small>برای ساخت اینباند با مسیر GRE، پنل را به Agent همان سرور ایران متصل کن.</small></label>
    <label className="wide">آدرس کامل پنل<input required type="url" value={form.base_url} onChange={e=>setForm({...form,base_url:e.target.value})} placeholder="https://server.example.com:2053/secret-path"/><small>دامنه، پورت و مسیر ورود پنل را کامل وارد کنید؛ مسیر سفارشی پنل نیز پشتیبانی می‌شود.</small></label>
    <label>روش احراز هویت<select value={form.auth_mode} onChange={e=>setForm({...form,auth_mode:e.target.value as 'password'|'api_token',username:''})}><option value="password">نام کاربری و رمز عبور</option><option value="api_token">توکن API (مناسب پنل دارای 2FA)</option></select><small>برای پنل‌هایی که ورود دومرحله‌ای دارند، از مسیر Settings → Security توکن API بسازید و اینجا وارد کنید.</small></label>
    {form.auth_mode==='password'&&<label>نام کاربری<input required autoComplete="username" value={form.username} onChange={e=>setForm({...form,username:e.target.value})} placeholder="نام کاربری پنل"/></label>}
    <label>{form.auth_mode==='api_token'?'توکن API':'رمز عبور'}<input required={!editId} type="password" autoComplete="new-password" value={form.password} onChange={e=>setForm({...form,password:e.target.value})} placeholder={editId?"برای حفظ رمز یا توکن قبلی خالی بگذارید":form.auth_mode==='api_token'?'توکن API پنل سنایی':'رمز عبور پنل'}/></label>
    <div className="saanei-submit"><button className="primary" type="submit" disabled={busy||!encryptionReady}>{busy?'در حال اتصال و بررسی…':editId?'تست و ذخیره تغییرات':'تست اتصال و افزودن پنل'}</button>{editId&&<button className="dk-quiet" type="button" onClick={()=>{setEditId('');setForm({name:'',base_url:'https://',username:'',password:'',auth_mode:'password',node_id:''})}}>لغو ویرایش</button>}<span>در صورت خالی‌گذاشتن رمز، رمز قبلی حفظ می‌شود.</span></div>
   </form>
  </section>
  )}
  <section className="panel saanei-list"><div className="panel-head"><div><h3>پنل‌های متصل</h3><span>وضعیت اتصال و دسترسی به اینباندهای هر پنل</span></div><button className="dk-quiet" onClick={()=>void loadPanels()} disabled={loading}><RefreshCw size={16}/> بروزرسانی</button></div>
   {loading?<div className="saanei-empty">در حال دریافت فهرست پنل‌ها…</div>:panels.length===0?<div className="saanei-empty"><PanelsTopLeft size={28}/><b>هنوز پنلی متصل نشده است</b><span>اولین پنل سنایی خود را از فرم بالا اضافه کنید.</span></div>:<div className="saanei-panel-grid">{panels.map(p=><article className={'saanei-panel-card '+(selected===p.id?'selected':'')} key={p.id}><div className="saanei-panel-card-head"><span className="saanei-panel-icon"><Server size={19}/></span><span className={'saanei-status '+(p.last_status==='online'?'online':'offline')}>{p.last_status==='online'?'متصل':'بررسی نشده / قطع'}</span></div><h4>{p.name}</h4><small className="saanei-url" title={p.base_url}>{p.base_url}</small><small className="saanei-node-association">{p.node_id?`سرور: ${nodes.find(n=>n.id===p.node_id)?.name||p.node_id}`:"بدون نگاشت سرور"}</small><div className="saanei-panel-meta"><span>{p.auth_mode==='api_token'?'احراز هویت با API Token':p.username}</span><span>{p.last_checked_at?new Date(p.last_checked_at).toLocaleString('fa-IR'):'بدون تست'}</span></div><div className="saanei-actions"><button className="primary" onClick={()=>void loadInbounds(p.id)} disabled={busy}>مشاهده اینباندها</button>{!isPartner&&<><button className="dk-quiet" onClick={()=>{setEditId(p.id);setForm({name:p.name,base_url:p.base_url,username:p.username,password:'',auth_mode:p.auth_mode||'password',node_id:p.node_id||''});window.scrollTo({top:0,behavior:'smooth'})}} disabled={busy} title="ویرایش اتصال"><Pencil size={16}/></button><button className="dk-quiet" onClick={()=>void testPanel(p.id)} disabled={busy} title="تست اتصال"><Wifi size={16}/></button><button className="dk-quiet danger" onClick={()=>void removePanel(p.id)} disabled={busy} title="حذف اتصال"><Trash2 size={16}/></button></>}</div></article>)}</div>}
  </section>
  {selected&&<section className="panel saanei-inbounds"><div className="panel-head"><div><h3>اینباندهای پنل انتخاب‌شده</h3><span>داده زنده از API پنل سنایی · {panels.find(p=>p.id===selected)?.name||''}</span></div><div className="saanei-inbound-head-actions">{!isPartner&&<button className="primary" type="button" onClick={()=>void openInboundEditor()} disabled={clientBusy}>اینباند جدید</button>}<button className="dk-quiet" onClick={()=>void loadInbounds(selected)} disabled={busy}><RefreshCw size={16}/> دریافت مجدد</button></div></div>
   {inboundEditor&&<form className="saanei-inbound-editor" onSubmit={saveInboundConfig}><div className="panel-head"><div><h3>{inboundEditID?'ویرایش پیکربندی اینباند':'ساخت اینباند جدید'}</h3><span>پیکربندی کامل 3X-UI به‌صورت JSON؛ پیش‌فرض یک VLESS/TCP بدون TLS است.</span></div><button className="dk-quiet" type="button" onClick={()=>setInboundEditor(false)}>بستن</button></div><textarea rows={18} spellCheck={false} value={inboundJSON} onChange={e=>setInboundJSON(e.target.value)}/><div className="saanei-submit"><button className="primary" type="submit" disabled={clientBusy}>ذخیره پیکربندی</button><small>برای TLS یا REALITY باید مقادیر گواهی و تنظیمات مخصوص سرور را در JSON وارد کنی.</small></div></form>}
   {busy&&inbounds.length===0?<div className="saanei-empty">در حال دریافت اینباندها…</div>:inbounds.length===0?<div className="saanei-empty">اینباندی برای نمایش وجود ندارد یا دریافت آن ناموفق بوده است.</div>:<div className="saanei-inbound-list">{inbounds.map((item:any,index:number)=>{const clients=Array.isArray(item.clients)?item.clients:[];return <article className="saanei-inbound" key={String(item.id??index)}><div className="saanei-inbound-main"><div><b>{item.remark||('Inbound #'+item.id)}</b><span>{String(item.protocol||'—').toUpperCase()} · پورت {item.port??'—'}</span></div><span className={'saanei-status '+(item.enable?'online':'offline')}>{item.enable?'فعال':'غیرفعال'}</span>{!isPartner&&<div className="saanei-inbound-actions"><button type="button" className="dk-quiet" disabled={clientBusy} onClick={()=>void openInboundEditor(item)}>ویرایش JSON</button><button type="button" className="dk-quiet" disabled={clientBusy} onClick={()=>void saaneiInboundAction(Number(item.id),item.enable?'disable':'enable')}>{item.enable?'غیرفعال‌سازی':'فعال‌سازی'}</button><button type="button" className="dk-quiet danger" disabled={clientBusy} onClick={()=>void saaneiInboundAction(Number(item.id),'delete')}>حذف اینباند</button></div>}</div><div className="saanei-inbound-meta"><span><UserRound size={14}/> {clients.length} کاربر ثبت‌شده</span><span><ArrowDownUp size={14}/> {item.up!=null||item.down!=null?'آمار ترافیک موجود':'آمار در دسترس نیست'}</span><span><Globe2 size={14}/> {item.listen||'همه آدرس‌ها'}</span></div><form className="saanei-client-create" onSubmit={e=>void addSaaneiClient(e,Number(item.id))}><input type="email" required placeholder="ایمیل کاربر جدید" value={clientForm.email} onChange={e=>setClientForm({...clientForm,email:e.target.value})}/><input type="date" aria-label="تاریخ انقضا" value={clientForm.expiry} onChange={e=>setClientForm({...clientForm,expiry:e.target.value})}/><input type="number" min="0" step="0.1" aria-label="حجم گیگابایت" placeholder="حجم GB" value={clientForm.total_gb} onChange={e=>setClientForm({...clientForm,total_gb:e.target.value})}/><input type="number" min="0" aria-label="محدودیت دستگاه" placeholder="دستگاه" value={clientForm.limit_ip} onChange={e=>setClientForm({...clientForm,limit_ip:e.target.value})}/><select aria-label="Flow کاربر" value={clientForm.flow} onChange={e=>setClientForm({...clientForm,flow:e.target.value})}><option value="">بدون Flow</option><option value="xtls-rprx-vision">xtls-rprx-vision</option></select><button className="primary" type="submit" disabled={clientBusy}>افزودن کاربر</button></form>
 {clients.length>0&&<div className="saanei-client-manage">{clients.map((client:any,i:number)=><div key={client.email||i}><b>{client.email||'کاربر '+(i+1)}</b><span>{client.enable?'فعال':'غیرفعال'}</span><div><button type="button" className="dk-quiet" disabled={clientBusy} onClick={()=>void saaneiClientAction(client.email,client.enable?'disable':'enable')}>{client.enable?'غیرفعال‌سازی':'فعال‌سازی'}</button><button type="button" className="dk-quiet" disabled={clientBusy} onClick={()=>void editSaaneiClientLimits(client)}>ویرایش محدودیت</button><button type="button" className="dk-quiet" disabled={clientBusy} onClick={()=>void saaneiClientAction(client.email,'renew')}>تمدید ۳۰ روزه</button><button type="button" className="dk-quiet" disabled={clientBusy} onClick={()=>void copySaaneiClientLinks(client.email)}>کپی لینک</button><button type="button" className="dk-quiet" disabled={clientBusy} onClick={()=>void showSaaneiClientTraffic(client.email)}>ترافیک</button><button type="button" className="dk-quiet" disabled={clientBusy} onClick={()=>void resetSaaneiClientTraffic(client.email)}>ریست ترافیک</button><button type="button" className="dk-quiet danger" disabled={clientBusy} onClick={()=>void saaneiClientAction(client.email,'delete')}>حذف</button></div></div>)}</div>}</article>})}</div>}
  </section>}
  {message&&<div className="saanei-message" role="status">{message}</div>}
 </div>
}

export default function App() {
 const [mobileOpen,setMobileOpen]=useState(false)
 const [language,setLanguage]=useState<'fa'|'en'>(()=>localStorage.getItem('darkoob-language')==='en'?'en':'fa')
 useEffect(()=>{localStorage.setItem('darkoob-language',language)},[language])
 const [active,setActive]=useState(()=>window.location.hash.replace('#/','')||'overview')
 const [productName,setProductName]=useState('پنل دارکوب')
 useEffect(()=>{fetch('/api/v1/settings',{credentials:'include'}).then(r=>r.ok?r.json():null).then(d=>{if(d?.product_name)setProductName(d.product_name)}).catch(()=>{})},[])
 useEffect(()=>{const sync=()=>setActive(window.location.hash.replace('#/','')||'overview');window.addEventListener('hashchange',sync);if(!window.location.hash)window.history.replaceState(null,'','#/overview');return()=>window.removeEventListener('hashchange',sync)},[])
 const faItems=[['overview','داشبورد',LayoutDashboard],['users','کاربران',UserRound],['partners','مدیریت همکاران',UserRound],['partner','ورود همکار',UserRound],['saanei','پنل سنایی',PanelsTopLeft],['inbound-builder','سازنده اینباند',WandSparkles],['cloudflare','کلودفلر و DNS',Globe2],['topology','نقشه شبکه',Network],['servers','سرورها',Server],['tunnels','مدیریت تانل',Cable],['tunnel-sales','فروش تانل',KeyRound],['traffic','مانیتورینگ',Activity],['events','رویدادها',History],['plans','پلن و لایسنس',ShieldCheck],['settings','تنظیمات',Settings]] as const
 const enLabels=['Dashboard','Users','Partners','Partner portal','Saanei panels','Inbound builder','Cloudflare DNS','Network map','Servers','Tunnel management','Tunnel sales','Monitoring','Events','Plans & License','Settings']
 const items=faItems.map(([id,label,Icon],i)=>[id,language==='fa'?label:enLabels[i],Icon] as const)
 const page=items.find(x=>x[0]===active)||items[0]
 function go(id:string){window.location.hash='/'+id;setActive(id);setMobileOpen(false);window.scrollTo({top:0,behavior:'smooth'})}
 function PageContent(){
  switch(active){
   case 'users':return <><div className="dk-page-title"><div><span>ACCESS CONTROL / ۰۸</span><h2>مدیریت کاربران</h2><p>ایجاد حساب، تخصیص نقش و لغو دسترسی‌ها</p></div></div><UsersPanel/></>
   case 'partner':return <><div className="dk-page-title"><div><span>PARTNER WORKSPACE / ۱۰</span><h2>پنل همکاری</h2><p>ورود و مدیریت منابع اختصاص‌یافته به حساب همکاری</p></div></div><PartnerPortal go={go}/></>
   case 'partners':return <><div className="dk-page-title"><div><span>PARTNER PORTAL / ۰۹</span><h2>مدیریت همکاران</h2><p>ساخت حساب همکاری، تعیین سهمیه و تخصیص سرور، تانل و پنل سنایی</p></div></div><PartnersPanel/></>
   case 'saanei':return <><div className="dk-page-title"><div><span>VPN CONTROL / ۰۲</span><h2>مدیریت پنل سنایی</h2><p>اتصال و مدیریت متمرکز پنل‌های 3X-UI و Saneei</p></div></div><SaaneiManager/></>
   case 'inbound-builder':return <><div className="dk-page-title"><div><span>INBOUND STUDIO / ۰۳</span><h2>سازنده هوشمند اینباند</h2><p>ساخت خودکار VLESS Reality و آماده‌سازی کلیدهای اتصال</p></div></div><SaaneiInboundBuilder/></>
   case 'cloudflare':return <><div className="dk-page-title"><div><span>DNS AUTOMATION / ۰۳</span><h2>Cloudflare و DNS</h2><p>اتصال امن حساب Cloudflare و همگام‌سازی IP دامنه با سرور مقصد</p></div></div><CloudflareManager/></>
   case 'topology':return <><div className="dk-page-title"><div><span>NETWORK MAP / ۰۱</span><h2>نقشه شبکه</h2><p>نمای مفهومی مسیرهای ورودی و خروجی زیرساخت</p></div><button className="dk-quiet" onClick={()=>go('servers')}>مدیریت گره‌ها <ChevronLeft size={16}/></button></div><NetworkTopology onAdd={()=>go('servers')}/></>
   case 'servers':return <><div className="dk-page-title"><div><span>INFRASTRUCTURE / ۰۲</span><h2>سرورها</h2><p>ثبت گره‌ها، اتصال Agent و مشاهده سلامت منابع</p></div></div><section className="dk-surface"><NodeInventory/></section></>
   case 'tunnels':return <><div className="dk-page-title"><div><span>CONNECTIVITY / ۰۳</span><h2>تانل‌ها</h2><p>مدیریت پیش‌نویس‌ها و پیکربندی ارتباط بین گره‌ها</p></div></div><TunnelManager/></>
   case 'tunnel-sales':return <><div className="dk-page-title"><div><span>RESELL / ۰۴</span><h2>فروش تانل</h2><p>صدور کد یک‌بارمصرف و فعال‌سازی سرویس مشتری</p></div></div><TunnelSales/></>
   case 'redeem':return <><div className="dk-page-title"><div><span>ACTIVATE / CUSTOMER</span><h2>فعال‌سازی سرویس</h2><p>کد خرید خود را برای فعال‌سازی وارد کن</p></div></div><TunnelRedeem/></>
   case 'traffic':return <><div className="dk-page-title"><div><span>OBSERVABILITY / ۰۴</span><h2>مرکز مانیتورینگ</h2><p>منابع ثبت‌شده و شاخص‌های قابل‌اندازه‌گیری Agent</p></div></div><LiveStats/><TrafficMonitor/></>
   case 'events':return <><div className="dk-page-title"><div><span>AUDIT TRAIL / ۰۵</span><h2>رویدادهای سیستم</h2><p>ردیابی فعالیت‌های مهم کنترل‌پلین</p></div></div><EventLog/></>
   case 'plans':return <><div className="dk-page-title"><div><span>SUBSCRIPTION / ۰۶</span><h2>پلن و لایسنس</h2><p>مدیریت سطح دسترسی و ارتقای امکانات</p></div></div><PlanSection/><AccountLicenseSection/></>
   case 'settings':return <><div className="dk-page-title"><div><span>PREFERENCES / ۰۷</span><h2>تنظیمات</h2><p>هویت و ترجیحات محیط مدیریت</p></div></div><SettingsPanel onSaved={setProductName}/><AccountLicenseSection/></>
   default:return <OverviewDashboard go={go}/>;
  }
 }
 return <div className="ops-app" data-theme="dark" dir={language==='fa'?'rtl':'ltr'} lang={language}>
   {mobileOpen&&<button className="ops-scrim" onClick={()=>setMobileOpen(false)} aria-label="بستن منو"/>}
   <header className="ops-header ref-header"><div className="ref-user"><div className="header-title"><b>{page[1]}</b><small>{language==='fa'?'مرکز کنترل زیرساخت دارکوب':'Darkoob infrastructure control center'}</small></div><span className="header-server-pill"><i/> {language==='fa'?'نمای کلی سرورها':'Server overview'}</span></div><div className="ref-top-actions"><button className="ops-icon-button" type="button" aria-label="مشاهده رویدادها" title="مشاهده رویدادها" onClick={()=>go('events')}><Bell size={19}/><i/></button><div className="ref-language" role="group" aria-label="Language"><button type="button" className={language==='fa'?'selected':''} aria-pressed={language==='fa'} onClick={()=>setLanguage('fa')}>فارسی</button><button type="button" className={language==='en'?'selected':''} aria-pressed={language==='en'} onClick={()=>setLanguage('en')}>EN</button></div><div className="ref-search">{language==='fa'?'جستجو در پنل...':'Search dashboard...'} <span>⌕</span></div><button className="ref-menu-glyph" type="button" aria-label="باز کردن منو" aria-expanded={mobileOpen} onClick={()=>setMobileOpen(v=>!v)}>☰</button></div></header>
   <div className="ops-body">
    <aside className={'ops-rail ref-rail '+(mobileOpen?'is-open':'')}><div className="ref-brand"><img src={import.meta.env.BASE_URL+'branding/darkoob-mark.svg'} alt="دارکوب"/><div><b>{productName}</b><small>Darkoob Panel</small></div></div><nav>{items.map(([id,label,Icon])=><button key={id} onClick={()=>go(id)} className={active===id?'active':''} title={label}><Icon size={20}/><span>{label}</span>{active===id&&<i/>}</button>)}</nav><section className="ref-promo"><Zap size={32}/><b>ارتباط پایدار، سرعت بالا</b><p>با دارکوب همیشه آنلاین باشید</p><button onClick={()=>go('plans')}>اطلاعات بیشتر <ChevronLeft size={15}/></button></section></aside>
    <main className="ops-main">
     {active!=="overview"&&<div className="ops-context"><div><span>دارکوب / فضای کاری اصلی</span><b>{page[1]}</b></div><div className="ops-context-right"><span className="ops-context-live"><i/> همگام‌سازی خودکار</span><span className="ops-context-date">NETWORK CONTROL PLANE</span></div></div>}
     <div className="ops-content" key={active}><PageContent/></div>
     <footer className="ops-footer"><span>© DARKOOB PANEL</span><span>زیرساخت، ارتباطات و پایش در یک محیط عملیاتی</span></footer>
    </main>
   </div>
  </div>
}
