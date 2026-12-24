import { useEffect, useState } from 'react'
import { Copy, Fingerprint, Plus, ShieldCheck, WandSparkles } from 'lucide-react'

type Panel={id:string;name:string;node_id?:string;last_status:string}
type Candidate={target:string;host:string;ip?:string;port:number;latency_ms:number;feasible:boolean;tls_version?:string;h2:boolean;x25519:boolean;cert_valid:boolean;reason?:string;server_names?:string[]}
type Tunnel={id:string;name:string;engine:string;status:string;endpoints?:{node_id:string;side:string}[]}
type Created={inbound_id:number;port:number;server_name:string;dest:string;public_key:string;short_id:string;flow:string;verified?:boolean;probe_latency_ms?:number;probe_tls_version?:string;route_status?:string}
export default function SaaneiInboundBuilder(){
 const [panels,setPanels]=useState<Panel[]>([]),[panelID,setPanelID]=useState('')
 const [buildMode,setBuildMode]=useState<'direct'|'gre'>('direct'),[tunnels,setTunnels]=useState<Tunnel[]>([]),[tunnelID,setTunnelID]=useState(''),[destinationCIDR,setDestinationCIDR]=useState('')
 const selectedPanel=panels.find(p=>p.id===panelID)
 const eligibleTunnels=tunnels.filter(t=>!!selectedPanel?.node_id&&t.endpoints?.some(e=>e.side==='local'&&e.node_id===selectedPanel.node_id))
 useEffect(()=>{if(buildMode==='gre'&&eligibleTunnels.length&&!eligibleTunnels.some(t=>t.id===tunnelID))setTunnelID(eligibleTunnels[0].id)},[buildMode,panelID,tunnels.length])
 const [remark,setRemark]=useState('Direct · VLESS Reality'),[port,setPort]=useState('443'),[dest,setDest]=useState('www.microsoft.com:443'),[sni,setSni]=useState('www.microsoft.com')
 const [busy,setBusy]=useState(false),[scanning,setScanning]=useState(false),[scanResults,setScanResults]=useState<Candidate[]>([]),[message,setMessage]=useState(''),[created,setCreated]=useState<Created|null>(null)
 useEffect(()=>{Promise.all([fetch('/api/v1/saanei/panels',{credentials:'include'}),fetch('/api/v1/tunnels',{credentials:'include'})]).then(async([pr,tr])=>{const [pd,td]=await Promise.all([pr.json(),tr.json()]);if(!pr.ok)throw new Error(pd.error||'دریافت پنل‌ها ناموفق بود');if(!tr.ok)throw new Error(td.error||'دریافت تانل‌ها ناموفق بود');setPanels(pd.items||[]);if(pd.items?.length)setPanelID(pd.items[0].id);const active=(td.items||[]).filter((x:Tunnel)=>x.engine==='gre'&&x.status==='active');setTunnels(active)}).catch(e=>setMessage(e.message))},[])
 async function scanTargets(){
  if(!panelID){setMessage('ابتدا پنل سنایی را انتخاب کن.');return}
  setScanning(true);setMessage('');setScanResults([])
  try{const r=await fetch('/api/v1/saanei/panels/'+panelID+'/reality/scan',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({})});const d=await r.json();if(!r.ok)throw new Error(d.error||'اسکن مقصدها ناموفق بود.');const rows:Candidate[]=d.items||[];setScanResults(rows);const best=rows.find(x=>x.feasible);if(best){setDest(best.target);setSni(best.server_names?.find(Boolean)||best.host);setMessage('بهترین مقصد قابل استفاده با زمان پاسخ '+best.latency_ms+'ms انتخاب شد.')}else setMessage('هیچ مقصد قابل استفاده‌ای پیدا نشد؛ اینباند نساز تا مقصد سالم انتخاب شود.')}
  catch(e){setMessage(e instanceof Error?e.message:'خطای اسکن')}
  finally{setScanning(false)}
 }
 async function create(e:React.FormEvent){e.preventDefault();setBusy(true);setMessage('');setCreated(null)
  try{const r=await fetch('/api/v1/saanei/panels/'+panelID+'/inbounds/reality',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({remark,port:Number(port),dest,server_name:sni})});const d=await r.json();if(!r.ok)throw new Error(d.error||'ساخت اینباند ناموفق بود');let routeStatus='';if(buildMode==='gre'){const rr=await fetch('/api/v1/tunnels/'+encodeURIComponent(tunnelID)+'/routes',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify({destination_cidr:destinationCIDR})});const rd=await rr.json();routeStatus=rr.ok?'درخواست مسیر GRE ثبت شد و پس از تأیید Agent فعال می‌شود.':('اینباند ساخته شد، اما Route ثبت نشد: '+(rd.error||'خطای نامشخص'));}setCreated({...d,route_status:routeStatus});setMessage(buildMode==='gre'?(routeStatus.startsWith('درخواست')?'اینباند ساخته شد؛ مسیر GRE در انتظار تأیید Agent است.':routeStatus):'اینباند VLESS Reality ساخته شد. کلید خصوصی داخل پنل سنایی باقی مانده است.')}
  catch(e){setMessage(e instanceof Error?e.message:'خطای نامشخص')}
  finally{setBusy(false)}
 }
 const copy=(v:string)=>{void navigator.clipboard?.writeText(v).then(()=>setMessage('کپی شد.'))}
 return <div className="saanei-inbound-builder">
  <section className="dk-surface"><div className="panel-head"><div><h3>سازنده هوشمند اینباند مستقیم</h3><span>ساخت VLESS + REALITY با کلید اختصاصی و تنظیمات امن پیش‌فرض</span></div><WandSparkles size={22}/></div>
   <div className="partner-provisioning-note"><ShieldCheck size={17}/> دارکوب کلید X25519 را از خود پنل می‌گیرد؛ کلید خصوصی به مرورگر ارسال نمی‌شود. قبل از ساخت، پورت آزاد بررسی می‌شود.</div>
   <form className="saanei-reality-form" onSubmit={create}>
    <div className="saanei-build-mode"><button type="button" className={buildMode==='direct'?'selected':''} onClick={()=>setBuildMode('direct')}>اینباند مستقیم</button><button type="button" className={buildMode==='gre'?'selected':''} onClick={()=>setBuildMode('gre')}>اینباند با مسیر GRE</button></div>
    {buildMode==='gre'&&<><label>تونل GRE فعال<select value={tunnelID} onChange={e=>setTunnelID(e.target.value)} required><option value="">انتخاب تونل فعال</option>{eligibleTunnels.map(t=><option key={t.id} value={t.id}>{t.name} · {t.id.slice(0,8)}</option>)}</select></label><label>شبکه مقصد از مسیر تونل<input value={destinationCIDR} onChange={e=>setDestinationCIDR(e.target.value)} placeholder="مثلاً 203.0.113.0/24" required/><small>فقط IPv4 با پیشوند /8 تا /32؛ مسیر پیش‌فرض مجاز نیست.</small></label><div className="partner-provisioning-note">این Route در جدول مسیریابی سرور ایران اعمال می‌شود و به یک اینباند خاص محدود نیست؛ تمام ترافیک سرور به این CIDR از GRE عبور می‌کند.</div>{!selectedPanel?.node_id&&<p className="account-message">ابتدا در تنظیمات پنل سنایی، سرور میزبان آن را مشخص کن.</p>}{selectedPanel?.node_id&&!eligibleTunnels.length&&<p className="account-message">برای سرور میزبان این پنل، تونل GRE فعالی پیدا نشد. سرور محلی تونل باید با سرور میزبان پنل یکسان باشد.</p>}</>}
    <label>پنل سنایی<select value={panelID} onChange={e=>setPanelID(e.target.value)} required><option value="">انتخاب پنل</option>{panels.map(p=><option key={p.id} value={p.id}>{p.name} · {p.last_status}</option>)}</select></label>
    <label>نام اینباند<input value={remark} onChange={e=>setRemark(e.target.value)} maxLength={120} required/></label>
    <label>پورت ورودی<input type="number" min="1" max="65535" value={port} onChange={e=>setPort(e.target.value)} required/></label>
    <label>REALITY Destination<input value={dest} onChange={e=>setDest(e.target.value)} required placeholder="www.microsoft.com:443"/></label>
    <div className="saanei-scan-control"><button className="outline" type="button" disabled={scanning||!panelID} onClick={()=>void scanTargets()}><ShieldCheck size={15}/>{scanning?'در حال تست TLS و مقصدها…':'پیدا کردن بهترین مقصدهای سالم'}</button><small>تست واقعی TLS 1.3، HTTP/2، X25519 و گواهی از سمت سرور سنایی</small></div>
    <label>SNI / Server Name<input value={sni} onChange={e=>setSni(e.target.value)} required placeholder="www.microsoft.com"/></label>
    <div className="saanei-reality-summary"><span>پروتکل <b>VLESS</b></span><span>امنیت <b>REALITY</b></span><span>Network <b>TCP</b></span><span>Flow <b>xtls-rprx-vision</b></span><span>Fingerprint <b>Chrome</b></span></div>
    <button className="primary" disabled={busy||!panelID}><Plus size={16}/>{busy?'در حال ساخت و بررسی…':'ساخت اینباند مستقیم'}</button>
   </form>
   {scanResults.length>0&&<div className="saanei-scan-results"><div className="panel-head"><div><h4>نتایج اسکن مقصدها</h4><span>مرتب‌شده بر اساس امکان‌پذیری و کمترین تأخیر</span></div></div>{scanResults.map(x=><button type="button" key={x.target} className={'saanei-scan-candidate '+(x.feasible?'feasible':'not-feasible')} disabled={!x.feasible} onClick={()=>{setDest(x.target);setSni(x.server_names?.find(Boolean)||x.host);setMessage('مقصد انتخاب شد.')}}><span><b>{x.host}</b><small>{x.target} · {x.tls_version||'TLS نامشخص'} · {x.h2?'HTTP/2':'بدون h2'} · {x.x25519?'X25519':'بدون X25519'}</small></span><strong>{x.feasible?x.latency_ms+' ms':(x.reason||'نامعتبر')}</strong></button>)}</div>}
   {message&&<p className="account-message">{message}</p>}
   {!panels.length&&<p className="account-message">ابتدا یک پنل سنایی متصل کن.</p>}
  </section>
  {created&&<section className="dk-surface saanei-reality-result"><div className="panel-head"><div><h3>اینباند ساخته شد</h3><span>شناسه اینباند: {created.inbound_id||'برای دریافت، صفحه پنل سنایی را تازه‌سازی کن'} · تست مقصد: {created.probe_latency_ms??0} ms</span></div><Fingerprint size={22}/></div>
   <div className="saanei-reality-keys"><div><small>REALITY Public Key</small><code>{created.public_key}</code><button className="outline" type="button" onClick={()=>copy(created.public_key)}><Copy size={14}/> کپی</button></div><div><small>Short ID</small><code>{created.short_id}</code><button className="outline" type="button" onClick={()=>copy(created.short_id)}><Copy size={14}/> کپی</button></div></div>
   <div className="partner-provisioning-note">کلید خصوصی روی پنل سنایی ذخیره شده است. برای ساخت کانفیگ مشتری، از صفحه پنل سنایی یا پنل همکاری استفاده کن. Destination باید از شبکه سرور و کاربران قابل دسترس باشد.</div>{created.route_status&&<div className="partner-provisioning-note">وضعیت مسیر GRE: {created.route_status}</div>}
  </section>}
 </div>
}
