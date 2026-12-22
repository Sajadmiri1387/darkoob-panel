import { Activity, ArrowDownUp, Bell, Boxes, Cable, ChevronLeft, CircleHelp, Cpu, Gauge, Globe2, LayoutDashboard, Network, Plus, Server, Settings, ShieldCheck, Signal, Wifi } from 'lucide-react'

const nodes = [
  { name: 'Iran · Edge Node', location: 'Tehran', status: 'در انتظار اتصال' },
  { name: 'Netherlands · Exit Node', location: 'Amsterdam', status: 'در انتظار اتصال' },
]
const menu = [[LayoutDashboard,'داشبورد'],[Network,'توپولوژی شبکه'],[Server,'سرورها'],[Cable,'مدیریت تانل'],[ArrowDownUp,'انتقال پورت'],[Gauge,'تست مسیر'],[Activity,'مانیتورینگ'],[Boxes,'کلاستر'],[Settings,'تنظیمات']] as const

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
   <section className="welcome"><div><span className="eyebrow">NETWORK OPERATIONS CENTER</span><h2>کنترل هوشمند، <em>ارتباط پایدار.</em></h2><p>سرورها را متصل کنید، مسیرها را بسازید و سلامت شبکه را از یک نقطه مدیریت کنید.</p><button className="primary"><Plus size={17}/> افزودن سرور جدید</button></div><div className="orb"><div className="orb-ring r1"/><div className="orb-ring r2"/><div className="orb-core"><Network size={34}/></div><span className="orb-node n1"><Server size={16}/></span><span className="orb-node n2"><Globe2 size={16}/></span><span className="orb-node n3"><Wifi size={16}/></span></div></section>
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
