"use strict";
const $=s=>document.querySelector(s),esc=s=>String(s??"").replace(/[&<>"]/g,c=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;"}[c]));
const PAGES={dash:["Dashboard",'M3 12l9-8 9 8M5 10v10h14V10'],sites:["Sites",'M3 12h18M12 3a9 9 0 100 18 9 9 0 000-18z'],perf:["Performance",'M13 2L4 14h7l-1 8 9-12h-7z'],ssl:["Domain & SSL",'M5 10h14v11H5zM8 10V7a4 4 0 018 0v3'],data:["Data & backups",'M4 5h16v14H4zM4 12h16'],ver:["Version control",'M12 3v12m-4-4l4 4 4-4M4 21h16'],logs:["Logs",'M4 6h16M4 12h16M4 18h10']};
const SITE=location.pathname.slice(1);
let query="",last=null,S={sites:[]},page="dash",tab="over",sel="",hist={req:[],cpu:[],ram:[],conn:[]},acts={},n=0;
function toast(m,bad){const t=document.createElement("div");t.className="toast"+(bad?" bad":"");t.textContent=m;$("#toasts").appendChild(t);setTimeout(()=>t.remove(),bad?7000:3500)}
function modal(h){$("#modalBox").innerHTML=h;$("#modal").classList.add("on")}
const close=()=>$("#modal").classList.remove("on");
async function post(data){const f=data instanceof FormData?data:new URLSearchParams(data);document.body.classList.add("busy");
 try{const r=await fetch("/api",{method:"POST",body:f}),t=await r.text();if(!r.ok)throw Error(t);toast(t||"Done")}catch(e){toast(e.message,true)}
 document.body.classList.remove("busy");await load();draw()}
const btn=(label,fn,cls="")=>{const id="b"+(++n);acts[id]=fn;return `<button class="sm idle ${cls}" data-b="${id}">${label}</button>`};
const act=(label,name,a,cls,ask,extra)=>btn(label,()=>{const go=()=>post({name,act:a,...extra});if(!ask)return go();modal(`<h3>Confirm</h3><p>${ask}</p><div class="bt"><button id="ok">Confirm</button><button class="ghost" id="no">Cancel</button></div>`);$("#no").onclick=close;$("#ok").onclick=()=>{close();go()}},cls);
const card=(t,b)=>`<div class="card"><h3>${t}</h3>${b}</div>`,row=(t,d,b)=>`<div class="row"><div class="tx"><div class="ti">${t}</div><div class="ds">${d}</div></div>${b}</div>`;
const chip=(ok,t)=>`<span class="chip ${ok?"ok":"bad"}">${t}</span>`;
function form(s){const f=(k,l,v,ph="")=>`<label class="f"><span>${l}</span><input class="ltr" name="${k}" value="${esc(v)}" placeholder="${ph}"></label>`,area=(k,l,v)=>`<label class="f"><span>${l}</span><textarea name="${k}" rows="3" class="ltr" style="width:100%">${esc(v)}</textarea></label>`;
 return `<form id="ef">${f("name","Name (a-z, 0-9, -)",s.Name)}${f("domains","Domains",s.Domains,"example.com, www.example.com")}<label class="f"><span>Site type</span><select name="type"><option value="ssl">Has its own SSL</option><option value="http" ${s.Type==="http"?"selected":""}>Plain HTTP Go app (reads PORT)</option></select></label>${f("exe","Executable",s.Exe,"app.exe")}${f("pkg","Build package",s.Pkg,"./cmd/server")}${f("mem","RAM limit (MB)",s.Mem)}${f("http","Local HTTP port",s.HTTP,"automatic")}${f("https","Local HTTPS port",s.HTTPS,"automatic")}${area("env","Environment (KEY=value)",s.Env)}${area("block","Blocked IPs",s.Block)}${area("note","Notes",s.Note)}<label class="f"><span>Daily backup at 03:00 (keeps 7, short restart)</span><select name="auto"><option value="">Off</option><option value="1" ${s.Auto?"selected":""}>On</option></select></label><div class="bt"><button>Save</button></div></form>`}
function bind(isNew){const e=$("#ef");if(!e)return;if(!isNew)e.elements.name.readOnly=true;e.onsubmit=async v=>{v.preventDefault();const d=new FormData(e);d.set("act","save");const name=d.get("name");if(isNew&&S.sites.some(x=>x.Name===name))return toast("This name already exists",true);close();await post(new URLSearchParams(d));if(S.sites.some(x=>x.Name===name)){if(!SITE)open_(name)}}}
function add(){modal(`<h3>Add site</h3><div style="max-height:70vh;overflow:auto">${form({})}<button class="ghost" id="no">Cancel</button></div>`);$("#no").onclick=close;bind(true)}
function upload(name){const i=document.createElement("input");i.type="file";i.accept=".zip";i.onchange=()=>{const f=new FormData();f.set("name",name);f.set("act","upload");f.set("zip",i.files[0]);toast("Uploading…");post(f)};i.click()}
const open_=(n,t="over")=>{if(SITE===n){page=t;draw()}else location.href="/"+n+"#"+t};
const controls=s=>[act("Start",s.Name,"start"),act("Restart",s.Name,"start","ghost","Restart this site?"),act("Stop",s.Name,"stop","bad","Stop this site?")].join(" ");
const sec={
 over:s=>card("Status",row(s.Running?"Running":"Stopped",s.Running?"Up "+Math.floor((Date.now()-new Date(s.Stat.Since))/60000)+" minutes":"",controls(s))+row("Requests and connections","Since the panel started",s.Stat.Hits)+row("Process starts","A rising number means crashes",s.Stat.Starts)+row("Maintenance mode","Visitors are turned away, the app keeps running",act(s.Maint?"Turn off":"Turn on",s.Name,"maint","ghost"))+row("Local ports",`HTTP ${esc(s.HTTP)} · HTTPS ${esc(s.HTTPS||"none")}`,"")+row("Remove site","Files stay on disk",act("Remove",s.Name,"delete","bad","Remove from panel?"))),
 set:s=>card("Settings",form(s)),
 ssl:s=>card("Domain & SSL",row(esc(s.Domains)||"No domain","Point an A record of each domain to this server's IP",act("Check DNS & SSL",s.Name,"check"))),
 ver:s=>card("Versions",btn("Upload new version",()=>upload(s.Name))+(s.Versions||[]).map(v=>row(v,v===s.Current?"Live now":"",v===s.Current?chip(true,"Live"):act("Make live",s.Name,"activate","ghost","",{ver:v})+" "+act("Delete",s.Name,"rmver","bad","Delete this version?",{ver:v}))).join("")),
 data:s=>card("Backups",row("Back up data","The site stops briefly",act("Back up now",s.Name,"backup"))+(s.Backups||[]).map(b=>row(b,"",`<a href="/download?name=${s.Name}&file=${encodeURIComponent(b)}"><button class="sm ghost">Download</button></a> `+act("Restore",s.Name,"restore","ghost","Replace current data with this backup?",{ver:b})+" "+act("Delete",s.Name,"rmbackup","bad","Delete this backup?",{ver:b}))).join("")),
 logs:s=>card("Live log",`<input id="q" class="ltr" placeholder="Filter lines" value="${esc(query)}"><div class="console" id="log"></div>`)};
const TABS={over:"Overview",set:"Settings",ssl:"Domains",ver:"Versions",data:"Backups",logs:"Logs"};
function nav(items){$("#nav").innerHTML=Object.entries(items).map(([k,p])=>`<div class="ni ${k===page?"on":""}" data-p="${k}"><svg viewBox="0 0 24 24"><path d="${p[1]}"/></svg>${p[0]}</div>`).join("")+'<div class="grow"></div><div class="ver">GoPanel 1.0</div>';
 document.querySelectorAll(".ni").forEach(e=>e.onclick=()=>{if(e.dataset.p==="home")location.href="/";else{page=e.dataset.p;draw()}})}
const SNAV={over:PAGES.dash,set:["Settings",'M4 7h16M4 17h16M9 4v6M15 14v6'],ssl:PAGES.ssl,ver:PAGES.ver,data:PAGES.data,logs:PAGES.logs,home:["All sites",'M15 5l-7 7 7 7']};
function drawSite(){const s=S.sites.find(x=>x.Name===SITE);if(!s){location.href="/";return}sel=SITE;document.title=SITE+" panel";$(".t").textContent=SITE+" panel";
 let h=`<h1>${SNAV[page][0]}</h1><div class="sub">${esc(s.Domains)||"No domain yet"}</div>`;
 if(page==="over")h+=`<div class="card"><div class="hero"><div class="dot ${s.Running?"ok":""}"></div><div class="tt">${s.Running?"Site is running":"Site is stopped"}</div><div class="acts">${controls(s)}</div></div></div><div class="grid g4">${[["req","Requests (last 4 s)",hist.req.at(-1)??0],["","Total requests",s.Stat.Hits],["","Process starts",s.Stat.Starts],["","RAM used (MB)",s.MB]].map(([k,t,v])=>`<div class="card tile"><div class="k">${t}</div><div class="v">${v}</div>${k?`<canvas id="c_${k}"></canvas>`:""}</div>`).join("")}</div>`;
 h+=sec[page](s);
 $("#page").innerHTML=h;document.querySelectorAll("[data-b]").forEach(b=>b.onclick=acts[b.dataset.b]);if(page==="set")bind();nav(SNAV);charts();log()}
function tips(L){const t=[];if(S.total&&S.ram/S.total>.85)t.push(["Server RAM is above 85%. Apply the low-memory preset.","perf"]);
 for(const s of L){if(!s.Current)t.push([`${s.Name}: no version uploaded yet`,"ver",s]);else if(!s.Running)t.push([`${s.Name} is stopped`,"over",s]);if(s.Stat.Starts>3)t.push([`${s.Name} restarted ${s.Stat.Starts} times, check its log`,"logs",s]);if(s.Current&&!(s.Backups||[]).length)t.push([`${s.Name} has no backup`,"data",s])}
 return `<div class="tips">${t.map(([m,p,s])=>`<div class="tip warn"><div class="tx">${esc(m)}</div>${btn("Open",()=>{if(s)open_(s.Name,p);else{page=p;draw()}})}</div>`).join("")}</div>`}
function password(){modal('<h3>New admin password</h3><input id="pw" type="password" class="ltr"><div class="bt"><button id="ok">Save</button><button class="ghost" id="no">Cancel</button></div>');$("#no").onclick=close;$("#ok").onclick=()=>{const ver=$("#pw").value;close();post({act:"password",ver})}}
function draw(){acts={};if(SITE)return drawSite();const L=S.sites,up=L.filter(s=>s.Running).length,s=L.find(x=>x.Name===sel)||L[0];if(s)sel=s.Name;
 let h=`<h1>${page==="profile"&&s?esc(s.Name):PAGES[page]?.[0]||"Dashboard"}</h1><div class="sub">${up} of ${L.length} sites running</div>`;
 const pick=`<div class="card">${L.map(x=>btn(esc(x.Name),()=>{sel=x.Name;draw()},x.Name===sel?"":"ghost")).join(" ")}</div>`;
 const list=L.map(x=>card(`${esc(x.Name)} ${chip(x.Running,x.Running?"Running":"Stopped")} ${x.Maint?chip(false,"Maintenance"):""}`,row(esc(x.Domains)||"No domain","Version "+(x.Current||"none: upload one in Versions"),btn("Open panel",()=>open_(x.Name))+" "+controls(x)))).join("")||card("No sites yet","Add your first site, then upload its zip in Versions.");
 if(page==="dash")h+=`<div class="card"><div class="hero">${btn("Add site",add)}<div class="acts">${act("Start all","","startall","ghost")}${act("Stop all","","stopall","bad","Stop all sites?")}</div></div></div><div class="grid g3">${[["cpu","CPU","%"],["ram","RAM used","MB"],["conn","Active connections",""]].map(([k,t,u])=>`<div class="card tile"><div class="k">${t}</div><div class="v">${hist[k].at(-1)??0}<small>${u}</small></div><canvas id="c_${k}"></canvas></div>`).join("")}</div>`+tips(L)+list+card("Activity",`<div class="console">${esc((S.events||[]).join("\n"))}</div>`)+card("Admin password",btn("Change password",password,"ghost"));
 else if(page==="sites")h+=btn("Add site",add)+list;
 else if(page==="perf")h+=card("Tune for this server",row("Low-memory preset","Shares about half the RAM between sites",act("Apply","","tune","","Apply and restart sites?")))+L.map(x=>card(esc(x.Name),row("RAM limit",x.Mem?x.Mem+" MB":"No limit",btn("Change",()=>open_(x.Name,"set"),"ghost")))).join("");
 else if(!s)h+=list;
 else if(page==="profile")h+=`<div class="card">${Object.entries(TABS).map(([k,t])=>btn(t,()=>open_(s.Name,k),k===tab?"":"ghost")).join(" ")}</div>`+sec[tab](s);
 else h+=pick+sec[page](s);
 $("#page").innerHTML=h;document.querySelectorAll("[data-b]").forEach(b=>b.onclick=acts[b.dataset.b]);if(page==="profile"&&tab==="set")bind();
 nav(PAGES);charts();log()}
function charts(){big();for(const k in hist){const c=$("#c_"+k);if(!c)continue;c.width=c.clientWidth;c.height=40;const g=c.getContext("2d"),a=hist[k],m=k==="cpu"?100:Math.max(10,...a);g.strokeStyle="#7dd3fc";g.beginPath();a.forEach((v,i)=>g.lineTo(i*c.width/59,38-v/m*36));g.stroke()}}
async function log(){const e=$("#log");if(!e)return;const r=await fetch("/log?name="+sel);e.textContent=r.ok?(await r.text()).split("\n").filter(l=>l.toLowerCase().includes(query.toLowerCase())).join("\n"):"No log yet";const q=$("#q");q.oninput=()=>{query=q.value;log()};e.scrollTop=e.scrollHeight}
function hits(){const x=S.sites.find(x=>x.Name===SITE);if(!x)return 0;const d=last===null?0:x.Stat.Hits-last;last=x.Stat.Hits;return d}
async function load(){S=await(await fetch("/api/state")).json();S.sites=S.sites||[];for(const[k,v]of[["cpu",S.cpu],["ram",S.ram],["conn",S.conns],["req",hits()]]){hist[k].push(v);if(hist[k].length>60)hist[k].shift()}$("#badge").textContent=S.total+" MB RAM"}
if(SITE)page=location.hash.slice(1)||"over";if(!SNAV[page]&&SITE)page="over";
load().then(draw);setInterval(async()=>{if(document.hidden||$("#modal").classList.contains("on"))return;await load();if(page==="dash"||page==="over")draw();else log()},4000);
let day=[],dayAt=0;
async function big(){if(page!==(SITE?"over":"dash"))return;
 if(Date.now()-dayAt>60000){dayAt=Date.now();day=await(await fetch("/api/history?name="+SITE)).json()}
 const grid=$("#page .grid");if(!grid||$("#day"))return;
 const sets=[["CPU %",1],["RAM MB",2],["Requests per minute",3]].filter(x=>!(SITE&&x[1]===1));
 grid.insertAdjacentHTML("afterend",`<div id="day">${sets.map(([t,i])=>card("Last 24 hours: "+t,`<div class="sub" id="v${i}">Point at the chart for details</div><canvas id="d${i}" style="width:100%;height:110px"></canvas>`)).join("")}</div>`);
 for(const[,i]of sets){const c=$("#d"+i),out=$("#v"+i),g=c.getContext("2d"),W=c.width=c.clientWidth,H=c.height=110;
  if(!day.length){out.textContent="No data yet. The first point appears after one minute.";continue}
  const end=Date.now()/1000,x=t=>(t-end+86400)/86400*W,max=i===1?100:Math.max(1,...day.map(r=>r[i])),y=v=>H-16-v/max*(H-30);
  g.fillStyle="#7c8aa0";g.font="11px sans-serif";g.fillText("max "+max,2,10);
  for(let h=0;h<24;h+=4){const t=end-86400+h*3600;g.fillText(new Date(t*1000).getHours()+":00",x(t),H-2)}
  g.strokeStyle=["#7dd3fc","#a78bfa","#34d399"][i-1];g.lineWidth=1.5;g.beginPath();let prev=0;
  for(const r of day){if(r[0]-prev>150)g.moveTo(x(r[0]),y(r[i]));g.lineTo(x(r[0])+1,y(r[i]));prev=r[0]}g.stroke();
  c.onmousemove=e=>{const t=end-86400+e.offsetX/W*86400,r=day.reduce((a,b)=>Math.abs(b[0]-t)<Math.abs(a[0]-t)?b:a);out.textContent=new Date(r[0]*1000).toLocaleTimeString()+" : "+r[i]}}}
