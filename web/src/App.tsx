import { useEffect, useState } from 'react'
import { Activity, ArrowDownUp, Bell, Boxes, Cable, ChevronLeft, CircleHelp, Cpu, Gauge, Globe2, LayoutDashboard, Network, Plus, Server, Settings, ShieldCheck, Signal, Wifi } from 'lucide-react'

const nodes = [
  { name: 'Iran · Edge Node', location: 'Tehran', status: 'در انتظار اتصال' },
  { name: 'Netherlands · Exit Node', location: 'Amsterdam', status: 'در انتظار اتصال' },
]
const menu = [[LayoutDashboard,'داشبورد'],[Network,'توپولوژی شبکه'],[Server,'سرورها'],[Cable,'مدیریت تانل'],[ArrowDownUp,'انتقال پورت'],[Gauge,'تست مسیر'],[Activity,'مانیتورینگ'],[Boxes,'کلاستر'],[Settings,'تنظیمات']] as const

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
export default function App() {
 return <div className="shell">
  <aside className="sidebar">
   <div className="brand"><div className="brand-mark"><Network size={21}/></div><div><b>MAHDIEH</b><span>PANEL</span></div></div>
   <div className="workspace"><span className="live-dot"/> CONTROL CENTER <ChevronLeft size={14}/></div>
   <div className="nav-label">مدیریت شبکه</div>
   <nav>{menu.map(([Icon,label],i)=><a className={i===0?'active':''} key={label}><Icon size={18}/><span>{label}</span>{i===0&&<i/>}</a>)}</nav>
   <div className="sidebar-bottom"><div className="secure"><ShieldCheck size={17}/><div><b>اتصال امن</b><small>حالت توسعه</small></div></div><div className="profile"><div className="avatar">MP</div><div><b>مدیر سیستم</b><small>Control Plane</small></div><CircleHelp size={17}/></div></div>
  </aside>
  <main className="main">
   <header className="topbar"><div><div className="crumb">مدیریت شبکه <ChevronLeft size={13}/> <b>داشبورد</b></div><h1>داشبورد شبکه</h1><p>نمای کلی زیرساخت و وضعیت ارتباط سرورها</p></div><div className="top-actions"><div className="status-pill"><span className="live-dot"/> سیستم آماده راه‌اندازی</div><button className="icon-btn"><Bell size={18}/></button><div className="avatar">MP</div></div></header>
   <PlanSection />
   <AccountLicenseSection />
   <section className="welcome"><div><span className="eyebrow">NETWORK OPERATIONS CENTER</span><h2>کنترل هوشمند، <em>ارتباط پایدار.</em></h2><p>سرورها را متصل کنید، مسیرها را بسازید و سلامت شبکه را از یک نقطه مدیریت کنید.</p><button className="primary"><Plus size={17}/> افزودن سرور جدید</button></div><div className="orb"><div className="orb-ring r1"/><div className="orb-ring r2"/><div className="orb-core"><Network size={34}/></div><span className="orb-node n1"><Server size={16}/></span><span className="orb-node n2"><Globe2 size={16}/></span><span className="orb-node n3"><Wifi size={16}/></span></div></section>
   <NetworkTopology />
   <TrafficMonitor />
   <div className="section-head"><div><h3>وضعیت زیرساخت</h3><span>نمای لحظه‌ای منابع و ارتباطات</span></div><button className="outline"><Activity size={15}/> بروزرسانی وضعیت</button></div>
   <section className="stats">
    <article className="stat"><div className="stat-top"><span>سرورهای ثبت‌شده</span><Server size={18}/></div><strong>۰ <small>/ ۲</small></strong><div className="stat-foot"><span className="muted">هنوز Node متصل نشده</span><div className="mini-bar"/></div></article>
    <article className="stat"><div className="stat-top"><span>تانل‌های فعال</span><Cable size={18}/></div><strong>۰</strong><div className="stat-foot"><span className="muted">در انتظار راه‌اندازی</span><div className="mini-bar"/></div></article>
    <article className="stat"><div className="stat-top"><span>ترافیک عبوری</span><ArrowDownUp size={18}/></div><strong>۰ <small>Mbps</small></strong><div className="stat-foot"><span className="muted">هنوز داده‌ای دریافت نشده</span><div className="mini-bar"/></div></article>
    <article className="stat"><div className="stat-top"><span>سلامت شبکه</span><ShieldCheck size={18}/></div><strong className="na">—</strong><div className="stat-foot"><span className="muted">نیازمند اتصال Nodeها</span><div className="mini-bar"/></div></article>
   </section>
   <div className="content-grid"><section className="panel"><div className="panel-head"><div><h3>سرورها</h3><span>Nodeهای تعریف‌شده در زیرساخت</span></div><button className="text-btn">مشاهده همه <ChevronLeft size={15}/></button></div>{nodes.map(n=><div className="node" key={n.name}><div className="node-icon"><Server size={19}/></div><div className="node-info"><b>{n.name}</b><span>{n.location} <i/> —</span></div><span className="tag">{n.status}</span><ChevronLeft className="node-arrow" size={17}/></div>)}</section><section className="panel"><div className="panel-head"><div><h3>سلامت ارتباط</h3><span>کیفیت لینک‌های شبکه</span></div><Signal size={18}/></div><div className="empty-chart"><div className="chart-icon"><Activity size={25}/></div><b>داده‌ای برای نمایش وجود ندارد</b><span>پس از اتصال سرورها، کیفیت مسیر در این بخش نمایش داده می‌شود.</span></div></section></div>
   <footer><span> MAHDIEH PANEL <i>·</i> FOUNDATION 0.1.0</span><span><Cpu size={13}/> ساخته‌شده برای مدیریت زیرساخت پایدار</span></footer>
  </main>
 </div>
}
