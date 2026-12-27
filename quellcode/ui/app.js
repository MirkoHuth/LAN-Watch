'use strict';
const $=(s,r=document)=>r.querySelector(s),$$=(s,r=document)=>[...r.querySelectorAll(s)];
// Alles, was von außen kommt (Gerätenamen, Seitentitel), läuft durch esc().
const esc=s=>String(s??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));

/* ---------- Verbindung zum Kern ---------- */
const pend={};let seq=0;
window.__reply=(id,r)=>{const p=pend[id];delete pend[id];if(p)r.e?p[1](new Error(r.e)):p[0](r.v)};
const native=()=>typeof window.lwCall==='function';
function api(m,p={}){
  if(native())return new Promise((a,b)=>{const id=++seq;pend[id]=[a,b];window.lwCall(id,m,JSON.stringify(p))});
  return fetch('/call?m='+m,{method:'POST',body:JSON.stringify(p)}).then(r=>r.json()).then(r=>{if(r.e)throw new Error(r.e);return r.v});
}
async function run(m,p,ok){try{const v=await api(m,p);if(ok)toast(ok);return v===undefined||v===null?true:v}catch(e){toast(e.message,'err');return null}}


/* ---------- Formate ---------- */
const nf=(n,d=0)=>n.toLocaleString('en-GB',{maximumFractionDigits:d,minimumFractionDigits:d});
const span=s=>s<60?s+' s':s<3600?Math.floor(s/60)+' min':s<86400?Math.floor(s/3600)+' h':plural(Math.floor(s/86400),'day','days');
const ago=t=>span(Math.max(0,S.t-t));
const clock=t=>new Date(t*1000).toLocaleString('en-GB',{day:'2-digit',month:'2-digit',hour:'2-digit',minute:'2-digit'});
const hm=t=>new Date(t*1000).toLocaleTimeString('en-GB',{hour:'2-digit',minute:'2-digit'});
const plural=(n,a,b)=>nf(n)+' '+(n===1?a:b);
const ms=u=>u<=0?'no answer':u<1000?'< 1 ms':u<10000?nf(u/1000,1)+' ms':nf(u/1000)+' ms';
const speed=b=>b>=1e9?nf(b/1e9,b%1e9?1:0)+' Gbit/s':nf(b/1e6)+' Mbit/s';
const ZONES=[['comp','Computers and storage'],['mobile','Phones and tablets'],['media','TV, audio and games'],['home','Smart home and printers'],['other','Network and unknown devices']];

/* Strichsymbole der Gerätearten */
const G={router:'M4 14h16v5H4zM8 14V6M16 14V6M7 16.500h.01M10 16.500h.01',net:'M3 9h18v6H3zM7 12h.01M11 12h.01M15 12h.01M12 15v4M8 19h8',pc:'M3 4h18v12H3zM9 20h6M12 16v4',laptop:'M5 5h14v10H5zM2 19h20',server:'M4 4h16v7H4zM4 13h16v7H4zM8 7.500h.01M8 16.500h.01',nas:'M6 3h12v18H6zM9 7h6M9 11h6M12 17h.01',phone:'M7 2.500h10v19H7zM11 18.500h2',tablet:'M4 3h16v18H4zM11 18h2',watch:'M7 7h10v10H7zM9 7l.7-4h4.600L15 7M9 17l.7 4h4.600l.7-4M12 10v2l1.500 1',tv:'M2.500 5h19v12h-19zM8 20.500h8',speaker:'M6 2.500h12v19H6zM12 7h.01M12 18a3.500 3.500 0 1 0 0-7 3.500 3.500 0 0 0 0 7',console:'M7 8h10a5 5 0 0 1 4.500 7.500c-.8 1.700-2.700 1.700-3.800.2L16 14H8l-1.700 1.700c-1.100 1.500-3 1.500-3.800-.2A5 5 0 0 1 7 8M8 10.200v2.400M6.800 11.400h2.400M16.500 11.400h.01',camera:'M3 6h11v8H3zM14 9l6-3v8l-6-3M8 14v4M5 18h6',smart:'M9 17.500h6M10 20.500h4M8.500 14.500a5.800 5.800 0 1 1 7 0c-.6.5-.9 1.200-.9 2H9.400c0-.8-.3-1.500-.9-2',printer:'M7 8V3h10v5M4 8h16v8H4zM7 13h10v8H7z',board:'M6 6h12v12H6zM9 2.500V6M15 2.500V6M9 18v3.500M15 18v3.500M2.500 9H6M2.500 15H6M18 9h3.500M18 15h3.500M10 10h4v4h-4z',voip:'M7 3h3l1.500 5-2 1.500a11 11 0 0 0 5 5l1.500-2 5 1.500v3c0 2-1.500 3-3 3C10 20 4 14 4 6c0-1.500 1-3 3-3',unknown:'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18M9.500 9.500a2.500 2.500 0 1 1 3.500 2.300c-.7.3-1 .8-1 1.700M12 16.500h.01',globe:'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18M3 12h18M12 3c3 3 3.500 6 3.500 9s-.5 6-3.500 9c-3-3-3.500-6-3.500-9S9 6 12 3'};
const gi=k=>`<svg class="gi" viewBox="0 0 24 24" aria-hidden="true"><path d="${G[k]||G.unknown}"/></svg>`;

/* ---------- Zustand ---------- */
const S={t:0,view:'live',devs:[],tick:{},info:{},set:{},series:[],alerts:[],paused:false,f:{text:'',group:'zone',show:'on',sort:'name'},sec:null,sev:-1,hrs:24,hist:null,drawer:null,det:null,mode:'standard',acc:false};
const dev=m=>S.devs.find(d=>d.mac===m);
const kind=k=>S.info.kinds?.find(x=>x.Key===k)||{Key:k,Name:'Unknown device',Zone:'other'};
const maker=d=>d.maker||(d.priv?'Random hardware address':'Unknown manufacturer');
const ipn=s=>s.split('.').reduce((a,b)=>a*256+ +b,0)||0;

/* Zeilen nur dort austauschen, wo sich etwas geändert hat: Klicks und Fokus bleiben erhalten */
function sync(box,items,tag='div'){
  const old=new Map([...box.children].map(e=>[e.dataset.k,e]));let at=box.firstElementChild;
  for(const it of items){let e=old.get(it.k);
    if(!e){e=document.createElement(tag);e.dataset.k=it.k}else old.delete(it.k);
    if(e._h!==it.h){e.innerHTML=it.h;e._h=it.h}
    if(e.className!==(it.c||''))e.className=it.c||'';
    if(it.a&&e._a!==JSON.stringify(it.a)){e._a=JSON.stringify(it.a);for(const k in it.a)e.setAttribute(k,it.a[k])}
    if(e!==at)box.insertBefore(e,at);else at=at.nextElementSibling}
  old.forEach(e=>e.remove());
}
const put=(e,h)=>{if(e&&e._h!==h){e.innerHTML=h;e._h=h}};


/* ---------- Navigation ---------- */
const NAV=[['live','Live'],['devices','Devices'],['web','Web pages'],['security','Security'],['alerts','Alerts'],['history','History'],['settings','Settings']];
function nav(){
  const t=S.tick,nw=S.devs.filter(d=>!d.known).length;
  put($('#navlist'),NAV.map(([k,n],i)=>`<button class="nav" data-go="${k}" data-tip="Key ${i+1}" ${S.view===k?'aria-current="page"':''}>${n}${k==='alerts'&&t.unread?`<b class="w${t.worst}">${t.unread}</b>`:k==='devices'&&nw?`<b class="w2" data-tip="Not confirmed yet">${nw}</b>`:''}</button>`).join(''));
  const st=!t.t?['na','Connecting']:!t.netOK?['off','No network']:!t.gwOK?['off','Router does not answer']:t.inetCheck&&!t.inOK?['off','Internet not reachable']:['',(t.net.wifi?'Wi-Fi, ':'')+t.net.ip+'/'+t.net.bits];
  put($('#fwstate'),`<i class="dot ${st[0]}"></i><span class="el">${esc(st[1])}</span>`);
  const b=$('#search'),on=t.sweep?.on;b.disabled=!!on||!t.netOK;put(b,on?(t.sweep.done<t.sweep.total?`Searching, ${Math.round(100*t.sweep.done/t.sweep.total)} %`:esc(t.sweep.step)):'Search now');
}
function go(v){if(!NAV.some(n=>n[0]===v))return;S.view=v;$$('.view').forEach(e=>e.hidden=e.id!=='v-'+v);nav();$('#main').scrollTop=0;open[v]&&open[v]();draw()}
window.__goto=go;

/* ---------- Banner ---------- */
function banner(){
  const b=[],i=S.info,t=S.tick,nw=S.devs.filter(d=>!d.known&&d.on);
  if(i.demo)b.push('<div class="info"><span>Demo mode: this network is made up, and nothing is scanned.</span></div>');
  if(t.t&&!t.netOK)b.push('<div class="crit"><span>This PC is not connected to a home network. As soon as there is a connection, the search starts by itself.</span></div>');
  if(nw.length&&S.view!=='alerts')b.push(`<div><span>${nw.length===1?`New in your network: ${esc(nw[0].name)}${nw[0].maker?`, by ${esc(nw[0].maker)}`:''}.`:`${nw.length} new devices are in your network.`}</span>${nw.length===1?`<button class="btn sm" data-dev="${nw[0].mac}">Take a look</button>`:'<button class="btn sm" data-do="shownew">Show</button>'}</div>`);
  if(t.scan?.on&&S.view!=='security')b.push(`<div class="info"><span>A security scan is running, ${t.scan.done} of ${t.scan.total} devices done.</span><button class="btn sm" data-go="security">Show</button></div>`);
  if(!S.hideWarn)(i.warnings||[]).forEach(w=>b.push(`<div><span>${esc(w)}</span><button class="btn sm" data-do="hidewarn">Dismiss</button></div>`));
  if(S.paused)b.push('<div class="info"><span>Display paused. Watching continues in the background.</span><button class="btn sm" data-do="pause">Resume</button></div>');
  put($('#banner'),b.join(''));
}

/* ---------- Live ---------- */
const open={},views={};
open.live=()=>{
  if($('#flow'))return;
  $('#v-live').innerHTML=`<div class="livehead"><div><h1 id="say"></h1><p class="soft" id="say2"></p></div>
  <div class="rate" data-tip="Response time of a server on the Internet (1.1.1.1)"><div class="big num" id="rin"></div><span class="key"><i class="u"></i>Internet</span></div><div class="rate" data-tip="Response time of your router"><div class="big num" id="rgw"></div><span class="key"><i></i>Router</span></div><div class="rate"><div class="big num" id="rn"></div><span class="key">Devices online</span></div></div>
  <div id="flow"><div class="in"><div class="left"><div class="a"><div class="lbl">Internet</div><button class="big-node" id="nin" data-do="mynet"></button></div><div class="b"><div class="lbl">This PC</div><button class="big-node" id="npc"></button></div></div><button id="wall"><span></span></button><div id="zones"></div><canvas></canvas></div></div>
  <div class="livefoot"><div><h2>Response time, last ten minutes <span class="key"><i class="u"></i>Internet</span><span class="key"><i></i>Router</span></h2><canvas id="chart"></canvas></div><div><h2>Latest events</h2><div id="lastev"></div></div></div>`;
  F.init();chartInit();loadLast();
};
function sentence(){
  const t=S.tick,on=S.devs.filter(d=>d.on),z=k=>on.filter(d=>kind(d.kind).Zone===k).length,crit=S.devs.filter(d=>d.sev>=3).length;
  if(!t.t)return['Looking at your network.',''];
  if(!t.netOK)return['No network connection.','LAN Watch waits for a connection.'];
  let h;
  if(!t.gwOK)h='Your router does not answer.';
  else if(t.inetCheck&&!t.inOK)h='The Internet is not reachable right now.';
  else if(t.unread&&t.worst>=2)h=t.unread===1?'One alert is waiting for you.':'You have unread alerts.';
  else if(!t.swept)h='Searching your network for the first time.';
  else if(crit)h=plural(crit,'device has','devices have')+' a serious weakness.';
  else h=plural(on.length,'device is','devices are')+' in your network.';
  const p=ZONES.map(([k,n])=>[z(k),n.toLowerCase()]).filter(x=>x[0]);
  const away=S.devs.length-on.length;
  return[h,t.swept?`${plural(on.length,'device','devices')} online, ${away} known but not here right now. Last full search ${ago(t.swept)} ago.`:'Every address is being asked. Names and web pages follow after that.',p];
}
views.live=()=>{
  const t=S.tick,[a,b]=sentence();put($('#say'),esc(a));put($('#say2'),esc(b));
  const on=S.devs.filter(d=>d.on);
  put($('#rin'),t.inetCheck?(t.inMs>0?ms(t.inMs):'–'):'Off');put($('#rgw'),t.gwMs>0?ms(t.gwMs):'–');put($('#rn'),nf(on.length));
  F.data();chart();
};
async function loadLast(){const r=await run('history',{hours:72});if(r&&r!==true&&$('#lastev'))put($('#lastev'),r.events.slice(0,4).map(evMini).join('')||'<p class="soft">Nothing has happened yet. Devices that come or go appear here.</p>')}
const evText=x=>({new:`New: ${x.name||'device'}`,join:`${x.name||'A device'} joined`,leave:`${x.name||'A device'} left`})[x.kind]||(x.kind==='port'?`${x.name}: ${x.text}`:x.text);
const evMini=x=>`<button class="mini" ${x.mac?`data-dev="${esc(x.mac)}"`:'data-go="history"'}>${evDot(x)}<span class="el">${esc(evText(x))}</span><time>${ago(x.t)}</time></button>`;
const evDot=x=>`<i class="dot" style="align-self:center;background:var(${{new:'--up',join:'--good',leave:'--idle',inet:'--crit',net:'--dn',scan:'--dn',port:'--up'}[x.kind]||'--idle'})"></i>`;

/* Leitungsplan: Internet und dieser PC links, der Router als Wand, rechts hängt jede Gerätegruppe an ihren Adernpaaren */
const F={hot:{},
  init(){this.box=$('#flow');this.in=$('.in',this.box);this.cv=$('canvas',this.box);this.cx=this.cv.getContext('2d');this.calm=matchMedia('(prefers-reduced-motion:reduce)').matches;new ResizeObserver(()=>this.size()).observe(this.in);let last=0;
    const loop=t=>{requestAnimationFrame(loop);if(S.view!=='live'||document.hidden||t-last<30)return;const dt=Math.min(100,t-last);last=t;this.frame(dt)};requestAnimationFrame(loop)},
  size(){const w=this.in.clientWidth,h=this.in.clientHeight,d=devicePixelRatio||1;if(w===this.w&&h===this.h&&this.d===d)return;this.w=w;this.h=h;this.d=d;this.cv.width=w*d;this.cv.height=h*d;this.cv.style.width=w+'px';this.cv.style.height=h+'px';this.cx.setTransform(d,0,0,d,0,0);this.lay()},
  data(){
    const t=S.tick,own=S.devs.find(d=>d.own),gw=S.devs.find(d=>d.gw),r=t.router||{};
    put($('#nin'),`${gi('globe')}<span><b>${!t.inetCheck?'Not checked':t.inOK?'Connected':'Not reachable'}</b><small class="num">${r.ext?esc(r.ext):t.inMs>0?ms(t.inMs):''}</small></span>`);
    put($('#npc'),own?`${gi(own.kind)}<span><b>${esc(own.name)}</b><small class="num">${esc(own.ip)}</small></span>`:'');if(own)$('#npc').dataset.dev=own.mac;
    const w=$('#wall');w.className=t.gwOK!==false&&t.netOK!==false?'':'off';put($('span',w),gw?'Router: '+esc(gw.name):'Router');if(gw)w.dataset.dev=gw.mac;
    const on=S.devs.filter(d=>d.on&&!d.own&&!d.gw),zs=ZONES.map(([k,n])=>[k,n,on.filter(d=>kind(d.kind).Zone===k).sort((a,b)=>ipn(a.ip)-ipn(b.ip))]).filter(z=>z[2].length);
    const Z=$('#zones');
    sync(Z,zs.length?zs.map(([k,n,l])=>({k,c:'lz '+k,h:`<div class="lbl">${n}<span>${l.length}</span></div><div class="chips"></div>`})):[{k:'none',c:'empty',h:t.netOK===false?'<h2>No connection</h2>':t.swept?'<h2>Nobody else here</h2>No other device answers right now.':'<h2>Searching</h2>The first devices appear in a few seconds.'}]);
    // Das Zählen ändert h und leert die Chips, sync füllt sie im selben Zug wieder
    zs.forEach(([k,,l])=>{const c=$('.lz.'+k+' .chips',Z);sync(c,l.map(d=>({k:d.mac,c:'dev'+(d.known?'':' new'),a:{'data-dev':d.mac},h:`${gi(d.kind)}<span><b>${esc(d.name)}</b><small class="num">${esc(d.ip)}${d.rtt?', '+ms(d.rtt):''}</small></span>${d.sev>=2?`<i class="m s${d.sev}" data-tip="${d.sev>2?'Critical':'Warning'}: see details"></i>`:!d.known?'<i class="m" data-tip="New device"></i>':''}`})),'button')});
    this.lay();if(this.calm)this.frame(16)},
  lay(){ // je Zeile von Geräten ein Kabel
    if(!this.in)return;const o=this.in.getBoundingClientRect(),rows=[];
    $$('.chips',this.in).forEach(c=>{const by=new Map();[...c.children].forEach(e=>{const r=e.getBoundingClientRect(),y=Math.round(r.top-o.top+r.height/2);if(!by.has(y))by.set(y,[]);const d=dev(e.dataset.k);by.get(y).push({x1:r.left-o.left,x2:r.right-o.left,rtt:d?d.rtt:0,bad:d&&d.sev>2})});
      by.forEach((l,y)=>rows.push({y,l,n:l.filter(x=>x.rtt).length,ph:y*.7}))});
    const h=this.h||this.in.clientHeight;this.rows=rows;this.pcY=h*.46+(h*.54)/2;this.inY=h*.46/2},
  frame(dt){
    const x=this.cx;if(!x||!this.w)return;const dk=document.documentElement.dataset.dark;if(this.ck!==String(dk)){this.ck=String(dk);this.c={dn:css('--dn'),up:css('--up'),line:css('--idle'),crit:css('--crit')}}
    const C=this.c,t=S.tick;x.clearRect(0,0,this.w,this.h);if(!this.calm)this.run=((this.run||0)+dt/1000*.16)%1;const run=this.run||0;
    const pair=(x1,x2,y,wd,act,ph,bad,mask=[])=>{const n=Math.max(2,Math.round((x2-x1)/3)),amp=act?3.8:2.500,hid=q=>mask.some(m=>q>m.x1-1&&q<m.x2+1);
      const at=(u,sg)=>{const q=x1+(x2-x1)*u;return[q,y+Math.sin((q)/46*Math.PI*2+ph)*amp*sg*Math.min(1,(q-x1)/14)]};x.lineCap='round';
      for(const[sg,c]of[[1,C.dn],[-1,C.up]]){x.beginPath();let pen=false;for(let i=0;i<=n;i++){const[a,b]=at(i/n,sg);if(hid(a)){pen=false;continue}pen?x.lineTo(a,b):x.moveTo(a,b);pen=true}x.lineWidth=act?wd:1.300;x.strokeStyle=bad?C.crit:act?c:C.line;x.stroke()}
      if(act&&!bad&&!this.calm){const k=Math.max(1,Math.round((x2-x1)/320));for(let q=0;q<k;q++)for(const[sg,c,dir]of[[1,C.dn,1],[-1,C.up,-1]]){let u=(run*Math.min(3,900/(x2-x1))+q/k+ph)%1;if(dir<0)u=1-u;const[a,b]=at(u,sg);if(hid(a))continue;x.beginPath();x.arc(a,b,wd/2+1.700,0,7);x.fillStyle=c;x.fill()}}};
    const nx=e=>{const n=$('b',e)?.parentElement;if(!n)return 170;const r=document.createRange();r.selectNodeContents(n);return Math.min(196,r.getBoundingClientRect().right-this.in.getBoundingClientRect().left+8)};
    if(!this.nxA||S.t!==this.nxT){this.nxT=S.t;this.nxA=nx($('#nin'));this.nxB=nx($('#npc'))}
    const inOK=!t.inetCheck||t.inOK;pair(this.nxA,216,this.inY,2.600,inOK&&!!t.inetCheck,0,!inOK);
    pair(this.nxB,216,this.pcY,2.600,t.gwOK&&t.gwMs>0,1,!t.gwOK);
    for(const r of this.rows||[]){const end=r.l[r.l.length-1].x1;pair(250,end,r.y,1.800+Math.min(2.200,r.l.length*.3),true,r.ph%1,false,r.l)}
  }};
const CH={l:58,x:null};
function fit(c){const r=c.getBoundingClientRect(),d=devicePixelRatio||1;if(c.width!==Math.round(r.width*d)||c.height!==Math.round(r.height*d)){c.width=Math.round(r.width*d);c.height=Math.round(r.height*d)}const x=c.getContext('2d');x.setTransform(d,0,0,d,0,0);x.clearRect(0,0,r.width,r.height);return[x,r.width,r.height]}
const css=n=>getComputedStyle(document.documentElement).getPropertyValue(n).trim();
function nice(m){const p=Math.pow(10,Math.floor(Math.log10(m)));return[1,2,5,10].map(k=>k*p).find(v=>v>=m)}

/* Antwortzeiten: Internet nach oben, Router nach unten, jede Hälfte mit eigener Skala */
function chartInit(){const c=$('#chart');c.addEventListener('mousemove',e=>{const r=c.getBoundingClientRect(),i=Math.round((e.clientX-r.left-CH.l)/(r.width-CH.l)*299)-(300-S.series.length),v=S.series[i];CH.x=e.clientX-r.left;chart();
  if(v)tip(`${ago(S.t-2*(S.series.length-1-i))} ago<br>Internet ${S.tick.inetCheck?ms(v[1]):'not checked'}<br>Router ${ms(v[0])}`,e.clientX,e.clientY);else tip()});c.addEventListener('mouseleave',()=>{CH.x=null;tip();chart()})}
function chart(){
  const c=$('#chart');if(!c||!c.offsetWidth)return;const[x,W,H]=fit(c),s=S.series,q=j=>{const l=s.map(v=>v[j]).filter(v=>v>0).sort((a,b)=>a-b);return l.length?l[Math.floor((l.length-1)*.985)]*1.150:0};
  const top=nice(Math.max(q(1),10000)),bot=nice(Math.max(q(0),2000)),L=CH.l,h1=(H-26)*.6,h2=(H-26)*.4,b1=8+h1,X=i=>L+(W-L)*(i+300-s.length)/299,lb=v=>nf(v/1000,v%1000?1:0)+' ms';
  x.font='12px "Segoe UI",sans-serif';x.textAlign='right';x.textBaseline='middle';x.lineWidth=1;
  for(const[t,y]of[[lb(top),b1-h1],[lb(top/2),b1-h1/2],['0',b1],[lb(bot),b1+h2]]){x.strokeStyle=css(t==='0'?'--line':'--hair');x.beginPath();x.moveTo(L,Math.round(y)+.5);x.lineTo(W,Math.round(y)+.5);x.stroke();x.fillStyle=css('--soft');x.fillText(t,L-8,y)}
  for(const[j,sg,cl,k,hh]of[[1,-1,css('--up'),h1/top,h1],[0,1,css('--dn'),h2/bot,h2]]){if(j&&!S.tick.inetCheck)continue;
    let a=[];const flush=()=>{if(a.length>1){x.beginPath();a.forEach(([p,y],i)=>i?x.lineTo(p,y):x.moveTo(p,y));x.strokeStyle=cl;x.lineWidth=2;x.lineJoin='round';x.stroke();x.lineTo(a[a.length-1][0],b1);x.lineTo(a[0][0],b1);x.globalAlpha=.16;x.fillStyle=cl;x.fill();x.globalAlpha=1}a=[]};
    s.forEach((v,i)=>{if(v[j]>0)a.push([X(i),b1+sg*Math.min(hh,v[j]*k)]);else{flush();x.fillStyle=css('--crit');x.globalAlpha=.5;x.fillRect(X(i)-1,sg<0?b1-hh:b1,(W-L)/299+1,hh);x.globalAlpha=1}});flush()}
  x.fillStyle=css('--soft');x.textAlign='left';x.fillText('10 min ago',L,H-7);x.textAlign='right';x.fillText('now',W,H-7);
  if(CH.x>L){x.strokeStyle=css('--ink');x.lineWidth=1;x.beginPath();x.moveTo(CH.x,4);x.lineTo(CH.x,H-16);x.stroke()}
}

/* ---------- Geräte ---------- */
const SEV=[['Info',''],['Notice',''],['Warning','warn'],['Critical','crit']];
const sevTag=n=>n?`<span class="tag ${SEV[n][1]}">${SEV[n][0]}</span>`:'';
open.devices=()=>{const f=S.f;if(!$('#dq')){$('#v-devices').innerHTML=`<h1>Devices</h1><p class="soft" id="dsub"></p><div class="bar"><input id="dq" class="field grow" type="search" placeholder="Search name, address, manufacturer or note"><span class="seg" id="dshow"></span><select id="dgroup" class="field" aria-label="Group"><option value="zone">By type</option><option value="maker">By manufacturer</option><option value="">No grouping</option></select><button class="btn" data-do="export-devices">Save as CSV</button></div><div class="grid" style="--c:minmax(200px,1.6fr) 132px minmax(130px,1fr) 84px 96px minmax(150px,1fr)"><div class="ghead" id="dhead"></div><div id="drows"></div></div>`;
  $('#dq').oninput=e=>{f.text=e.target.value;views.devices()};$('#dgroup').onchange=e=>{f.group=e.target.value;views.devices()}}$('#dq').value=f.text;$('#dgroup').value=f.group};
const seenTxt=d=>d.on?'Online':ago(d.last)+' ago';
views.devices=()=>{
  const f=S.f,q=f.text.toLowerCase().trim(),A=S.devs,n={on:A.filter(d=>d.on).length,all:A.length,new:A.filter(d=>!d.known).length};
  put($('#dsub'),`${n.on} of ${plural(n.all,'known device','known devices')} online${S.tick.learning?'. Devices found in the first 15 minutes count as known':''}.`);
  put($('#dshow'),[['on','Online'],['all','All'],['new','New'+(n.new?` (${n.new})`:'')]].map(([k,t])=>`<button data-show="${k}" aria-pressed="${f.show===k}">${t}</button>`).join(''));
  put($('#dhead'),[['name','Name'],['ip','Address'],['maker','Manufacturer'],['rtt','Response'],['last','Status'],['','Access']].map(([k,t])=>k?`<button data-sort="${k}" ${f.sort===k?'aria-sort="ascending"':''}>${t}</button>`:`<span>${t}</span>`).join(''));
  let l=A.filter(d=>(f.show==='all'||f.show==='on'&&d.on||f.show==='new'&&!d.known)&&(!q||[d.name,d.ips.join(' '),d.mac,d.maker,d.model,d.note,kind(d.kind).Name].join('\n').toLowerCase().includes(q)));
  const by={name:(a,b)=>a.name.localeCompare(b.name),ip:(a,b)=>ipn(a.ip)-ipn(b.ip),maker:(a,b)=>maker(a).localeCompare(maker(b)),rtt:(a,b)=>(a.rtt||1e9)-(b.rtt||1e9),last:(a,b)=>b.on-a.on||b.last-a.last}[f.sort];l.sort(by);
  const row=d=>({k:d.mac,c:'row'+(d.on?'':' off'),a:{role:'button',tabindex:0,'data-dev':d.mac},h:`<div class="dcell">${gi(d.kind)}<span><span class="el"><b style="font-weight:600">${esc(d.name)}</b></span><span class="el sub">${esc(d.own?'This PC':d.model&&d.model!==d.name?d.model:kind(d.kind).Name)}</span></span></div><div><span class="el num">${esc(d.ip)}</span><span class="el sub num">${esc(d.mac)}</span></div><span class="el">${esc(maker(d))}</span><span class="num">${d.on&&d.rtt?ms(d.rtt):'–'}</span><span class="tagline">${d.known?'':'<span class="tag warn">New</span>'}${d.sev?sevTag(d.sev):''}${d.known&&!d.sev?`<span class="soft">${seenTxt(d)}</span>`:''}</span><span class="links">${d.web.slice(0,1).map(webBtn).join('')}${d.smb&&!d.own?`<button class="btn sm" data-conn="smb" data-m="${d.mac}">Files</button>`:''}</span>`});
  const items=[];
  if(f.group){const g=new Map(),key=d=>f.group==='zone'?kind(d.kind).Zone:maker(d);l.forEach(d=>{const k=key(d);if(!g.has(k))g.set(k,[]);g.get(k).push(d)});
    const ks=f.group==='zone'?ZONES.map(z=>z[0]).filter(k=>g.has(k)):[...g.keys()].sort((a,b)=>a.localeCompare(b));
    for(const k of ks){items.push({k:'g'+k,c:'group',h:`${esc(f.group==='zone'?ZONES.find(z=>z[0]===k)[1]:k)} <span class="soft">${g.get(k).length}</span>`});g.get(k).forEach(d=>items.push(row(d)))}}
  else l.forEach(d=>items.push(row(d)));
  if(!l.length)items.push({k:'none',c:'empty',h:q?'<h2>No matches</h2>Change the search or the filter.':f.show==='new'?'<h2>No new devices</h2>You know every device in your network.':'<h2>No devices yet</h2>The search is running.'});
  sync($('#drows'),items)};
const webBtn=w=>`<button class="btn sm" data-web="${esc(w.url)}" data-tip="${esc(w.url)}">Open web page</button>`;

/* ---------- Webseiten ---------- */
open.web=()=>{if(!$('#wq')){$('#v-web').innerHTML='<h1>Web pages</h1><p class="soft">Every device that offers a page for viewing or settings. It opens in your normal browser.</p><div class="bar"><input id="wq" class="field grow" type="search" placeholder="Search device or page"></div><div class="pages" id="wlist"></div>';$('#wq').oninput=()=>views.web()}};
const host=u=>u.replace(/^https?:\/\//,'').replace(/\/$/,'');
views.web=()=>{const q=$('#wq').value.toLowerCase().trim(),l=S.devs.filter(d=>d.web.length&&(!q||(d.name+' '+d.web.map(w=>w.title+w.url).join(' ')).toLowerCase().includes(q))).sort((a,b)=>b.on-a.on||b.gw-a.gw||a.name.localeCompare(b.name));
  sync($('#wlist'),l.length?l.map(d=>({k:d.mac,c:'page'+(d.on?'':' off'),h:`<header>${gi(d.kind)}<span><b class="el" style="font-weight:600">${esc(d.name)}</b><span class="el sub">${esc(d.web[0].title||kind(d.kind).Name)}${d.on?'':', offline'}</span></span></header><div class="acts">${d.web.map((w,i)=>`<button class="btn${i?' sm':' pri'}" data-web="${esc(w.url)}" data-tip="${esc((w.title?w.title+', ':'')+w.url)}">${esc(i?(w.url.startsWith('https')?'https://':'')+host(w.url):'Open '+host(w.url))}</button>`).join('')}<button class="btn" data-dev="${d.mac}">Details</button></div>`})):[{k:'none',c:'empty',h:q?'<h2>No matches</h2>':'<h2>No web pages yet</h2>They appear here as soon as the devices have been checked. That takes a few minutes after the first start.'}])};

/* ---------- Sicherheit ---------- */
async function loadSec(){const r=await run('security');if(r&&r!==true){S.sec=r;if(S.view==='security')views.security()}}
open.security=()=>{if(!$('#sbody'))$('#v-security').innerHTML='<h1>Security</h1><div id="sbody"></div>';loadSec()};
views.security=()=>{
  const s=S.sec,b=$('#sbody'),t=S.tick,sc=t.scan||{};if(!s||!b)return;
  const live=s.finds.filter(f=>!f.accepted),acc=s.finds.filter(f=>f.accepted),worst=live.reduce((m,f)=>Math.max(m,f.sev),0),n=k=>live.filter(f=>f.sev===k).length;
  const parts=Object.entries(sc.part||{}),p=sc.on?(sc.done+parts.reduce((a,x)=>a+x[1],0))/Math.max(1,sc.total):0;
  let h;
  if(sc.on)h=`<div class="verdict s0"><div style="flex:1"><h2>Scanning ${sc.total===1?esc(dev(parts[0]?.[0])?.name||'device'):`${sc.total} devices`}</h2><div class="prog"><i style="width:${(p*100).toFixed(1)}%"></i></div><p class="soft">${sc.done} of ${sc.total} done${parts.length?', now: '+parts.map(x=>esc(dev(x[0])?.name||x[0])).join(', '):''}</p></div><div class="acts"><button class="btn" data-do="stopscan">Stop</button></div></div>`;
  else{const title=!s.scanned?'Not scanned yet':worst===3?`${plural(n(3),'critical weakness','critical weaknesses')} found`:worst===2?`${plural(n(2),'warning','warnings')}`:'No serious weaknesses found';
    h=`<div class="verdict ${!s.scanned?'s0':worst>1?'s'+worst:''}"><div><h2>${title}</h2><p>${!s.scanned?'The scan looks for open services, missing passwords and outdated encryption on every device in your network. It changes nothing and tries no passwords.':`${plural(s.scanned,'device','devices')} scanned, last ${ago(s.last)} ago.${s.unseen?` ${plural(s.unseen,'online device has','online devices have')} never been scanned.`:''}`}</p></div>
    <div class="acts"><select id="smode" class="field" aria-label="Depth"><option value="standard">Important ports</option><option value="full">All 65,535 ports</option></select><button class="btn pri" data-do="scanall">Scan all devices</button></div></div>`}
  // Gleiche Befunde mehrerer Geräte zusammenfassen
  const group=l=>{const m=new Map();l.forEach(f=>{const k=f.id+f.sev;if(!m.has(k))m.set(k,[]);m.get(k).push(f)});return[...m.values()]};
  const card=(l,ok)=>{const f=l[0];return`<div class="find s${f.sev}${ok?' ok':''}"><h3>${sevTag(f.sev)}<span>${esc(f.title)}</span></h3><p>${esc(f.text)}</p><p class="soft">${esc(f.advice)}</p><div class="who">${l.map(x=>{const d=dev(x.mac);return`<button class="btn sm" data-dev="${esc(x.mac)}">${esc(d?d.name:x.mac)}, port ${x.port}</button>`}).join('')}${l.length===1?`<button class="btn sm" data-accept="${esc(f.key)}" data-m="${esc(f.mac)}" data-on="${ok?'':1}">${ok?'Report again':'Accept risk'}</button>`:''}</div></div>`};
  if(s.scanned)h+=`<div class="bar" style="margin:22px 0 10px"><h2>Findings</h2><span class="grow"></span><button class="btn" data-do="export-report">Save report</button></div>${group(live).map(l=>card(l)).join('')||'<p class="soft">Nothing found that needs your attention.</p>'}`;
  if(acc.length)h+=`<button class="btn sm" data-do="acc">${S.acc?'Hide':'Show'} accepted risks (${acc.length})</button>${S.acc?'<div style="margin-top:12px">'+group(acc).map(l=>l.map(x=>card([x],1)).join('')).join('')+'</div>':''}`;
  const r=s.router;
  h+=`<h2 class="sec">Reachable from the Internet</h2>`;
  if(!r.at)h+='<p class="soft">The router has not been asked yet.</p>';
  else if(!r.ok)h+='<p style="max-width:860px">Your router does not disclose its port forwardings, because UPnP status messages are switched off. That is fine. Look in the router itself for port forwardings that you no longer need.</p>';
  else if(!s.maps.length)h+=`<p>The router reports no port forwardings. ${r.ext?`Your public address is <span class="sel num">${esc(r.ext)}</span>.`:''}</p>`;
  else h+=`<p style="max-width:860px">Your router lets connections from the Internet through to these devices.${r.ext?` Your public address is <span class="sel num">${esc(r.ext)}</span>.`:''}</p><div class="grid" style="--c:130px minmax(160px,1fr) 90px minmax(140px,1fr) 100px;max-width:900px;margin-top:8px"><div class="ghead"><span>Internet port</span><span>Leads to</span><span>Port</span><span>Label in the router</span><span></span></div>${s.maps.map(m=>{const d=dev(m.mac);return`<div class="row${m.on?'':' x'}"><span class="num">${esc(m.proto)} ${m.ext}</span>${d?`<button class="btn sm" style="justify-self:start" data-dev="${esc(m.mac)}">${esc(d.name)}</button>`:`<span class="num">${esc(m.client)}</span>`}<span class="num">${m.int}</span><span class="el">${esc(m.desc)}</span>${m.risky?`<span class="tag crit" style="justify-self:start" data-tip="Usually ${esc(m.risky)}">Risky</span>`:m.on?'<span></span>':'<span class="soft">Off</span>'}</div>`}).join('')}</div>`;
  h+='<div class="note">This PC is not scanned, because from the inside its ports always look open. Net Watch shows which programs on this PC accept connections. Scan only networks that belong to you or that you are responsible for.</div>';
  const sel=$('#smode'),foc=document.activeElement===sel;if(foc)return;put(b,h);if($('#smode'))$('#smode').value=S.mode};

/* ---------- Warnungen ---------- */
async function loadAlerts(){const r=await run('alerts');if(r&&r!==true){S.alerts=r;if(S.view==='alerts')views.alerts()}}
open.alerts=()=>{if(!$('#alist'))$('#v-alerts').innerHTML='<h1>Alerts</h1><div class="bar"><span class="seg" id="asev"></span><span class="grow"></span><button class="btn" data-do="readall">Mark all as read</button><button class="btn" data-do="clearalerts">Clear list</button></div><div id="alist"></div>'};
views.alerts=()=>{
  put($('#asev'),[[-1,'All'],[2,'Warning and up']].map(([k,n])=>`<button data-sev="${k}" aria-pressed="${S.sev===k}">${n}</button>`).join(''));
  const l=S.alerts.filter(a=>a.sev>=S.sev);
  sync($('#alist'),l.length?l.map(a=>{const d=dev(a.mac);return{k:a.id,c:'alert s'+a.sev,h:`<header>${sevTag(a.sev)||'<span class="tag">Info</span>'}<h2 class="${a.read?'read':''}">${esc(a.title)}</h2><time>${clock(a.last)}${a.count>1?`, ${nf(a.count)} times`:''}</time></header><p>${esc(a.text)}</p><p class="soft">${esc(a.advice)}</p><div class="acts">
   ${d&&a.kind==='new'&&!d.known?`<button class="btn sm pri" data-known="${a.mac}">I know this device</button>`:''}${d?`<button class="btn sm" data-dev="${a.mac}">Show device</button>`:''}${d&&d.on&&!d.own&&(a.kind==='new'||a.kind==='port')?`<button class="btn sm" data-scan="${a.mac}">Scan device</button>`:''}${a.kind==='find'||a.kind==='fwd'?'<button class="btn sm" data-go="security">Open Security</button>':''}${a.kind==='inet'?'<button class="btn sm" data-go="history">Open History</button>':''}${a.read?'':`<button class="btn sm" data-read="${a.id}">Mark as read</button>`}</div>`}}):[{k:'none',c:'empty',h:'<h2>Nothing unusual</h2>LAN Watch reports new devices, a changed router, weaknesses, new port forwardings, and devices you watch here.'}])};

/* ---------- Verlauf ---------- */
const dayName=t=>{const d=new Date(t*1000),n=new Date(S.t*1000),y=new Date(n);y.setDate(n.getDate()-1);return d.toDateString()===n.toDateString()?'Today':d.toDateString()===y.toDateString()?'Yesterday':d.toLocaleDateString('en-GB',{weekday:'long',day:'numeric',month:'long'})};

open.history=()=>{if(!$('#lanes')){$('#v-history').innerHTML='<h1>History</h1><p class="soft" id="hsub"></p><div class="bar"><span class="seg" id="hrange"></span><span class="grow"></span><button class="btn" data-do="export-events">Save as CSV</button></div><canvas id="lanes"></canvas><h2 class="sec">Events</h2><div id="hrows"></div>';
  const c=$('#lanes'),hit=e=>{const r=c.getBoundingClientRect(),x=e.clientX-r.left,y=e.clientY-r.top;return{row:LN.find(l=>y>=l.y&&y<l.y+l.h),t:LN.t0+(x-LN.L)/(LN.W-LN.L)*(LN.t1-LN.t0),x}};
  c.onmousemove=e=>{const h=hit(e);if(!h.row)return tip();const s=h.x>LN.L&&h.row.spans.find(s=>h.t>=s[0]-LN.px*3&&h.t<=s[1]+LN.px*3);tip(`${esc(h.row.name)}${s?`<br>${clock(s[0])} to ${s[1]>=S.t-60?'now':clock(s[1])}, ${span(s[1]-s[0])}`:h.x>LN.L?'<br>'+(h.row.mac?'Not in the network':'No interruption')+', '+clock(h.t):''}`,e.clientX,e.clientY)};c.onmouseleave=()=>tip();c.onclick=e=>{const h=hit(e);if(h.row?.mac)openDrawer(h.row.mac)}}
  loadHist()};
async function loadHist(){put($('#hrange'),[[24,'24 hours'],[168,'7 days'],[720,'30 days']].map(([k,n])=>`<button data-range="${k}" aria-pressed="${S.hrs===k}">${n}</button>`).join(''));
  const r=await run('history',{hours:S.hrs});if(!r||r===true||!$('#lanes'))return;S.hist=r;S.hat=S.t;
  put($('#hsub'),`When which device was in your network. ${r.outages.length?`The Internet was interrupted ${r.outages.length===1?'once':r.outages.length+' times'}, ${span(r.outages.reduce((s,o)=>s+o[1]-o[0],0))} in total.`:'No Internet interruptions recorded.'} Grey areas: LAN Watch was not running.`);
  let day='';const items=[];
  r.events.forEach((x,i)=>{const k=dayName(x.t);if(k!==day){day=k;items.push({k:'d'+k,c:'group',h:esc(k)})}items.push({k:x.t+x.kind+x.mac+i,c:'row',a:x.mac?{role:'button',tabindex:0,'data-dev':x.mac}:{},h:`<span class="num soft">${hm(x.t)}</span>${evDot(x)}<span class="el">${esc(evText(x))}</span>`})});
  if(!items.length)items.push({k:'none',c:'empty',h:'<h2>Nothing yet</h2>Devices that come or go, interruptions and scans appear here.'});
  const h=$('#hrows');h.style.setProperty('--c','52px 12px 1fr');sync(h,items);lanes()}
let LN=[];
function lanes(){const c=$('#lanes'),d=S.hist;if(!c||!d)return;const rows=[...(S.tick.inetCheck||d.outages.length?[{name:'Internet',mac:'',spans:d.outages,out:1}]:[]),...d.rows],rh=22;c.style.height=rows.length*rh+26+'px';if(!c.offsetWidth)return;
  const[x,W,H]=fit(c),L=190,t0=d.from,t1=d.to,X=t=>L+(W-L)*Math.min(1,Math.max(0,(t-t0)/(t1-t0))),gh=rows.length*rh;LN=[];Object.assign(LN,{t0,t1,L,W,px:(t1-t0)/(W-L)});
  // Zeiten, in denen LAN Watch nicht lief
  x.fillStyle=css('--hair');let at=t0;for(const w of[...d.watched,[t1,t1]]){if(X(w[0])-X(at)>1.500)x.fillRect(X(at),0,X(w[0])-X(at),gh);at=Math.max(at,w[1])}
  x.font='12px "Segoe UI",sans-serif';x.textAlign='center';x.textBaseline='middle';
  const days=S.hrs/24,step=days===1?4*3600:days===7?86400:5*86400,m=new Date(t1*1000);days===1?m.setMinutes(0,0,0):m.setHours(0,0,0,0);
  for(let t=m.getTime()/1000;t>t0;t-=step){const p=X(t);if(p>W-24||p<L+14)continue;x.strokeStyle=css('--line');x.lineWidth=1;x.beginPath();x.moveTo(Math.round(p)+.5,0);x.lineTo(Math.round(p)+.5,gh);x.stroke();x.fillStyle=css('--soft');const q=new Date(t*1000);x.fillText(days===1?q.getHours()+':00':q.toLocaleDateString('en-GB',{day:'numeric',month:'short'}),p,H-9)}
  rows.forEach((r,i)=>{const y=i*rh;LN.push({y,h:rh,...r});x.fillStyle=css(r.out||r.on?'--ink':'--soft');x.textAlign='left';x.font='13px "Segoe UI",sans-serif';let n=r.name;while(x.measureText(n).width>L-16&&n.length>4)n=n.slice(0,-2);x.fillText(n===r.name?n:n+'…',0,y+rh/2);
    if(r.out){x.fillStyle=css('--good');for(const w of d.watched){x.globalAlpha=.55;x.fillRect(X(w[0]),y+7,Math.max(1,X(w[1])-X(w[0])),rh-14)}x.globalAlpha=1}
    x.fillStyle=css(r.out?'--crit':'--dn');for(const s of r.spans)x.fillRect(X(s[0]),y+(r.out?4:6),Math.max(2,X(s[1])-X(s[0])),rh-(r.out?8:12))})}
views.history=()=>{if(S.t-(S.hat||0)>=20)loadHist()};

/* ---------- Einstellungen ---------- */
open.settings=async()=>{
  const s=S.set,i=S.info,st=await run('about')||{},ad=await run('adapters')||[];
  const sw=(k,t,d,on=s[k])=>`<label class="set"><b>${t}</b><input type="checkbox" class="switch" data-set="${k}" ${on?'checked':''}><span class="soft">${d}</span></label>`;
  const se=(k,t,d,o)=>`<label class="set"><b>${t}</b><select class="field" style="max-width:300px" data-set="${k}">${o.map(([v,n])=>`<option value="${esc(v)}" ${String(s[k])===String(v)?'selected':''}>${esc(n)}</option>`).join('')}</select><span class="soft">${d}</span></label>`;
  const al=ad.map(a=>[a.adapter,`${a.adapter} (${a.ip})`]);if(s.adapter&&!al.some(a=>a[0]===s.adapter))al.push([s.adapter,s.adapter+' (not connected)']);
  $('#v-settings').innerHTML=`<h1>Settings</h1><h2>General</h2>
  ${se('theme','Appearance','Automatic follows the Windows setting.',[['auto','Automatic'],['hell','Light'],['dunkel','Dark']])}
  ${sw('autostart','Start with Windows','Starts in the notification area at sign-in.',st.autostart)}
  ${sw('tray','Keep watching when closed','The window disappears, and LAN Watch stays active next to the clock.')}
  <h2>Network</h2>
  ${se('adapter','Connection','Automatic uses the connection to your router.',[['','Automatic'],...al])}
  ${se('sweepMin','Search the whole network every','Known devices are checked every 25 seconds in between.',[[2,'2 minutes'],[5,'5 minutes'],[15,'15 minutes'],[60,'Hour']])}
  ${sw('ask','Ask devices for names and web pages','Uses the usual discovery messages and looks at about 50 typical ports once a day.')}
  ${sw('inetCheck','Watch the Internet connection','Sends a tiny test message to 1.1.1.1 every two seconds (9.9.9.9 if there is no answer). It is the only thing LAN Watch sends to the Internet.')}
  <h2>Alerts</h2>
  ${se('notify','Windows notifications','The list always shows every alert.',[['wichtig','Warnings and critical only'],['alles','Everything'],['aus','None']])}
  ${sw('newWarn','Report new devices','As soon as a device appears that was never here before.')}
  ${sw('portWarn','Report new services','When a scanned device opens a port that was closed before.')}
  <div class="set"><b>Trust all current devices</b><button class="btn" data-do="allknown">Trust all</button><span class="soft">Marks every device in the list as known.</span></div>
  <h2>Data</h2>
  ${se('keepDays','Keep history for','Presence, interruptions and events. Everything stays on this PC.',[[7,'7 days'],[30,'30 days'],[90,'90 days'],[365,'One year']])}
  <div class="set"><b>Data folder</b><button class="btn" data-open="">Open</button><span class="soft sel">${esc(i.dataDir)}</span></div>
  <div class="set"><b>Delete history</b><button class="btn red" data-do="wipe">Delete</button><span class="soft">Devices, names and scan results stay.</span></div>
  <p class="soft" style="margin-top:20px">LAN Watch ${esc(i.version)}. Keys: 1 to 7 switch sections, Space pauses the display, Ctrl+F searches.</p>`;
};
function theme(){const t=S.set.theme,d=t==='dunkel'||t!=='hell'&&matchMedia('(prefers-color-scheme:dark)').matches;if(d)document.documentElement.dataset.dark='1';else delete document.documentElement.dataset.dark;if(native())window.lwCall(0,'ui.dark',String(d))}
matchMedia('(prefers-color-scheme:dark)').addEventListener('change',()=>{theme();draw()});


/* ---------- Einzelheiten ---------- */
function closeDrawer(){S.drawer=S.det=null;$('#drawer').hidden=true}
async function openDrawer(m){S.drawer=m;$('#drawer')._h=null;await feed(1);$('#drawer').scrollTop=0}
async function feed(force){const m=S.drawer;if(!m)return;const b=$('#drawer');
  if(m==='#net')return netDrawer();
  if(!force&&b.contains(document.activeElement)&&/INPUT|SELECT/.test(document.activeElement.tagName)&&document.activeElement.type!=='checkbox')return; // nicht beim Tippen stören
  const r=await run('device',{mac:m});if(S.drawer!==m)return;if(!r)return closeDrawer();S.det=r;drawer()}
const SRC={mdns:'Bonjour',ssdp:'UPnP',netbios:'NetBIOS',dns:'Router',host:'Host name',wsd:'Windows discovery',http:'Web page',snmp:'SNMP'};
function paint(h){const b=$('#drawer');b.hidden=false;if(b._h!==h){const y=b.scrollTop;b.innerHTML=h;b._h=h;b.scrollTop=y}}
const sw=(k,t,on)=>`<label class="sw"><span>${t}</span><input type="checkbox" class="switch" data-devset="${k}" ${on?'checked':''}></label>`;
function netDrawer(){const t=S.tick,n=t.net||{},r=t.router||{},gw=S.devs.find(d=>d.gw);
  paint(`<header>${gi('globe')}<h2>Your network</h2><button class="btn sm" data-do="close">Close</button></header>${t.netOK?`<dl><dt>Connection</dt><dd>${esc(n.adapter)}${n.wifi?', Wi-Fi':', cable'}${n.speed?', '+speed(n.speed):''}</dd><dt>Adapter</dt><dd>${esc(n.desc)}</dd><dt>This PC</dt><dd class="num">${esc(n.ip)}/${n.bits}<br>${esc(n.mac)}</dd><dt>Router</dt><dd>${gw?esc(gw.name)+', ':''}<span class="num">${esc(n.gw||'none')}</span></dd><dt>DNS server</dt><dd class="num">${(n.dns||[]).map(esc).join('<br>')||'none'}</dd>${n.domain?`<dt>Domain</dt><dd>${esc(n.domain)}</dd>`:''}${r.ext?`<dt>Public address</dt><dd class="num">${esc(r.ext)}</dd>`:''}${r.since?`<dt>Online since</dt><dd>${clock(r.since)}</dd>`:''}<dt>Response</dt><dd class="num">Router ${ms(t.gwMs)}${t.inetCheck?`, Internet ${ms(t.inMs)}`:''}</dd></dl><div class="acts">${gw?`<button class="btn" data-dev="${gw.mac}">Show router</button>${gw.web.slice(0,1).map(w=>`<button class="btn" data-web="${esc(w.url)}">Open web page of the router</button>`).join('')}`:''}${r.ext?`<button class="btn" data-copy="${esc(r.ext)}">Copy public address</button>`:''}</div>`:'<p>No connection.</p>'}`)}
function drawer(){
  const r=S.det,d=r.out,names=Object.entries(r.names).filter(([k,v])=>SRC[k]&&v!==d.name&&!(d.own&&k==='mdns')),sc=S.tick.scan||{},mine=sc.on&&sc.part&&d.mac in sc.part;
  paint(`<header>${gi(d.kind)}<h2>${esc(d.name)}</h2><button class="btn sm" data-do="close">Close</button></header>
  <div class="tagline"><span class="tag ${d.on?'good':''}">${d.on?'Online':'Offline'}</span>${d.own?'<span class="tag">This PC</span>':''}${d.gw?'<span class="tag">Router</span>':''}${d.known?'':'<span class="tag warn">New</span>'}${d.sev?sevTag(d.sev):''}</div>
  ${d.known?'':`<div class="acts"><button class="btn pri" data-known="${d.mac}">I know this device</button></div>`}
  <div class="acts">${d.web.map(w=>`<button class="btn" data-web="${esc(w.url)}">Open web page <span class="soft">${esc(host(w.url))}${w.title?', '+esc(w.title):''}</span></button>`).join('')}${d.smb&&!d.own?`<button class="btn" data-conn="smb" data-m="${d.mac}">Open shared files</button>`:''}${d.rdp&&!d.own?`<button class="btn" data-conn="rdp" data-m="${d.mac}">Connect with Remote Desktop</button>`:''}${d.ssh&&!d.own?`<button class="btn" data-copy="ssh ${esc(d.ip)}">Copy SSH command</button>`:''}${!d.on&&!d.priv?`<button class="btn" data-wake="${d.mac}">Wake up (Wake-on-LAN)</button>`:''}</div>
  <dl><dt>Type</dt><dd>${esc(kind(d.kind).Name)}</dd>${d.model?`<dt>Model</dt><dd>${esc(d.model)}</dd>`:''}<dt>Manufacturer</dt><dd>${esc(maker(d))}</dd><dt>IPv4 address</dt><dd class="num">${d.ips.map(esc).join('<br>')||'–'}</dd>${d.ip6.length?`<dt>IPv6 address</dt><dd class="num">${d.ip6.map(esc).join('<br>')}</dd>`:''}<dt>Hardware</dt><dd class="num">${esc(d.mac)}</dd>${names.length?`<dt>Other names</dt><dd>${names.map(([k,v])=>`${esc(v)} <span class="soft">(${SRC[k]})</span>`).join('<br>')}</dd>`:''}<dt>First seen</dt><dd>${clock(d.first)}</dd><dt>Last seen</dt><dd>${d.on?'now':clock(d.last)}</dd></dl>
  ${d.on&&d.spark.length>1?`<p class="soft">Response time, last checks: ${ms(d.rtt)}</p>${spark(d.spark,364,40)}`:d.on&&!d.own?'<p class="soft">Does not answer pings. That is normal for many phones and Windows PCs.</p>':''}
  <h3>Your details</h3><label>Name<input class="field" data-devset="name" maxlength="80" value="${esc(r.userName)}" placeholder="${esc(d.named?'Automatic':d.name)}"></label>
  <label>Type<select class="field" data-devset="kind"><option value="">Automatic (${esc(kind(r.guess).Name)})</option>${S.info.kinds.map(k=>`<option value="${k.Key}" ${r.userKind===k.Key?'selected':''}>${esc(k.Name)}</option>`).join('')}</select></label>
  <label>Note<input class="field" data-devset="note" maxlength="90" value="${esc(r.note)}" placeholder="Room, purpose, serial number"></label>
  <div style="margin-top:12px">${sw('known','Known device',d.known)}${d.own?'':sw('watch','Tell me when it goes offline',d.watch)}</div>
  ${d.own?'<h3>Security</h3><p class="soft">This PC is not scanned. Net Watch shows which programs accept connections.</p>':`<h3>Security</h3>${r.open.map(f=>`<div class="find s${f.sev}"><h3>${esc(f.title)}</h3><p>${esc(f.text)}</p><p class="soft">${esc(f.advice)}</p><div class="who"><button class="btn sm" data-accept="${esc(f.id+':'+f.port)}" data-m="${d.mac}" data-on="1">Accept risk</button></div></div>`).join('')||`<p class="soft">${d.scanAt?'Nothing found that needs your attention.':'Not scanned yet.'}</p>`}
  <p class="soft">${d.scanAt?`Last scan ${ago(d.scanAt)} ago${r.scanMode==='full'?', all ports':''}.`:''}</p><div class="acts">${mine?`<div class="prog"><i style="width:${(sc.part[d.mac]*100).toFixed(0)}%"></i></div>`:`<button class="btn pri" data-scan="${d.mac}" ${d.on&&!sc.on?'':'disabled'}>Scan this device</button><button class="btn" data-scan="${d.mac}" data-mode="full" ${d.on&&!sc.on?'':'disabled'}>Scan all 65,535 ports (takes minutes)</button>`}</div>
  <h3>${plural((r.ports||[]).length,'open port','open ports')}${d.scanAt?'':' so far'}</h3>${(r.ports||[]).map(p=>`<div class="prt"><span class="num">${p.port}</span><span>${esc(p.name)}${p.info||p.title?`<br><span class="sub">${esc([p.title,p.info].filter(Boolean).join(', '))}</span>`:''}</span>${p.web?`<button class="btn sm" data-web="${esc(p.web)}">Open</button>`:'<span></span>'}</div>`).join('')}`}
  <div class="acts"><button class="btn" data-copy="${esc(d.ip)}">Copy IP address</button><button class="btn" data-copy="${esc(d.mac)}">Copy hardware address</button>${d.on?'':`<button class="btn red" data-forget="${d.mac}">Remove from list</button>`}</div>`)}
function spark(v,w=110,h=26){const m=Math.max(...v,1),n=v.length;return`<svg width="${w}" height="${h}" aria-hidden="true"><polyline fill="none" stroke="var(--dn)" stroke-width="1.8" points="${v.map((y,i)=>((i+60-n)*w/59).toFixed(1)+','+(h-2-y/m*(h-4)).toFixed(1)).join(' ')}"/></svg>`}

/* ---------- Hinweise ---------- */
function toast(t,c='',act){const e=document.createElement('div');e.className='toast '+c;e.innerHTML=`<span>${esc(t)}</span>${act?`<button>${esc(act[0])}</button>`:''}`;if(act)$('button',e).onclick=()=>{e.remove();act[1]()};$('#toasts').append(e);setTimeout(()=>e.remove(),c==='err'?9000:6500)}
function tip(h,x,y){const t=$('#tip');if(!h){t.hidden=true;return}t.innerHTML=h;t.hidden=false;const r=t.getBoundingClientRect();t.style.left=Math.min(innerWidth-r.width-8,x+14)+'px';t.style.top=Math.min(innerHeight-r.height-8,y+16)+'px'}
function ask(title,text,ok,cls='pri'){return new Promise(res=>{const d=$('#dialog');d.innerHTML=`<h2>${esc(title)}</h2><p>${esc(text)}</p><div class="acts"><button class="btn" value="">Cancel</button><button class="btn ${cls}" value="1">${esc(ok)}</button></div>`;d.onclose=()=>res(d.returnValue==='1');d.returnValue='';$$('button',d).forEach(b=>b.onclick=()=>d.close(b.value));d.showModal()})}


/* ---------- Aktionen ---------- */
const saved=f=>f&&toast('Saved: '+f,'',['Show',()=>run('open',{path:f})]);
async function scan(macs,mode){if(await run('scan',{macs,mode})!==null){toast(macs.length===1?'Scan started. The result appears here in a moment.':'Scan started. You can keep using LAN Watch meanwhile.')}}
const DO={pause(){S.paused=!S.paused;banner();draw()},hidewarn(){S.hideWarn=true;banner()},close:closeDrawer,sweep(){run('sweep',{},'Searching the whole network.')},mynet(){openDrawer('#net')},shownew(){S.f.show='new';S.f.text='';go('devices')},
  scanall(){S.mode=$('#smode').value;scan([],S.mode)},stopscan(){run('scan.stop')},acc(){S.acc=!S.acc;views.security()},
  async 'export-devices'(){saved(await run('export',{kind:'devices'}))},async 'export-events'(){saved(await run('export',{kind:'events'}))},async 'export-report'(){saved(await run('export',{kind:'report'}))},
  readall(){run('alerts.read',{})},async clearalerts(){if(await ask('Clear the list?','All alerts will be deleted.','Clear','red'))run('alerts.clear')},allknown(){run('allknown',{},'All devices are marked as known.')},
  async wipe(){if(await ask('Delete history?','Presence, interruptions and events will be deleted. This cannot be undone.','Delete','red'))await run('wipe',{},'History deleted.')}};
document.addEventListener('click',async e=>{
  const t=e.target.closest('button,[role=button]');if(!t||t.closest('dialog')||t.closest('.toast'))return;const d=t.dataset;
  if(d.do)return DO[d.do]&&DO[d.do]();
  if(d.go){closeDrawer();return go(d.go)}
  if(d.web)return run('web',{url:d.web},'Opening in your browser.');
  if(d.conn)return run('connect',{mac:d.m,kind:d.conn});
  if(d.wake)return run('wake',{mac:d.wake},'Wake-up signal sent. The device must support Wake-on-LAN and have it switched on.');
  if(d.scan)return scan([d.scan],d.mode||'standard');
  if(d.accept){await run('device.accept',{mac:d.m,key:d.accept,on:!!d.on},d.on?'Accepted. It no longer counts as a weakness.':'It is reported again.');loadSec();return feed(1)}
  if(d.known){await run('device.known',{mac:d.known,on:true},'Marked as known.');return feed(1)}
  if(d.forget){if(await ask('Remove this device?','Its name, note and history will be deleted. If it comes back, it counts as new.','Remove','red')&&await run('device.forget',{mac:d.forget})!==null)closeDrawer();return}
  if(d.copy){navigator.clipboard?navigator.clipboard.writeText(d.copy).then(()=>toast('Copied.'),()=>copyOld(d.copy)):copyOld(d.copy);return}
  if('open'in d)return run('open',{path:d.open});
  if(d.read)return run('alerts.read',{id:+d.read});
  if(d.sev){S.sev=+d.sev;return views.alerts()}
  if(d.show){S.f.show=d.show;return views.devices()}
  if(d.sort){S.f.sort=d.sort;return views.devices()}
  if(d.range){S.hrs=+d.range;return loadHist()}
  if(d.dev)return openDrawer(d.dev);
});
function copyOld(t){const a=document.createElement('textarea');a.value=t;document.body.append(a);a.select();const ok=document.execCommand('copy');a.remove();toast(ok?'Copied.':'Copying is not possible.',ok?'':'err')}
document.addEventListener('change',async e=>{const t=e.target,ds=t.dataset,v=t.type==='checkbox'?t.checked:t.value;
  if(ds.devset){const k=ds.devset;await run('device.'+k,{mac:S.drawer,text:String(v),kind:k==='kind'?v:'',on:v===true});return feed(1)}
  if(t.id==='smode'){S.mode=v;t.blur();return}
  const k=ds.set;if(!k)return;
  if(k==='autostart'){if(await run('autostart',{on:v},v?'LAN Watch will start with Windows.':'Autostart removed.')===null)t.checked=!v;return}
  const r=await run('settings',{settings:{[k]:['sweepMin','keepDays'].includes(k)?+v:v}});if(r&&r!==true){S.set=r;theme()}else if(t.type==='checkbox')t.checked=!v});
document.addEventListener('keydown',e=>{const f=/INPUT|SELECT|TEXTAREA/.test(e.target.tagName);
  if(e.key==='Escape')return closeDrawer();
  if(e.key==='Enter'&&e.target.dataset.devset)return e.target.blur();
  if((e.ctrlKey||e.metaKey)&&e.key==='f'){e.preventDefault();closeDrawer();const q=$('#v-'+S.view+' input[type=search]');if(q)q.focus();else{go('devices');$('#dq').focus()}return}
  if((e.key==='Enter'||e.key===' ')&&e.target.getAttribute('role')==='button'){e.preventDefault();return e.target.click()}
  if(f||e.ctrlKey||e.altKey||$('#dialog').open)return;
  if(e.key>='1'&&e.key<='7')return go(NAV[e.key-1][0]);
  if(e.key===' '&&e.target.tagName!=='BUTTON'){e.preventDefault();DO.pause()}});
document.addEventListener('mouseover',e=>{const t=e.target.closest('[data-tip]');if(t&&t.dataset.tip)tip(esc(t.dataset.tip),e.clientX,e.clientY);else if(!e.target.closest('canvas'))tip()});

/* ---------- Takt ---------- */
function draw(){if(S.view!=='history'&&views[S.view])views[S.view]();else if(S.view==='history')views.history();if(S.drawer)feed()}
let aRev=-1,eRev=-1,dRev=-1,wasScan=false,lastT=0;
window.__tick=t=>{
  const al=t.alertRev!==aRev,ev=t.evRev!==eRev,dv=t.devRev!==dRev,fin=wasScan&&!t.scan.on;aRev=t.alertRev;eRev=t.evRev;dRev=t.devRev;wasScan=t.scan.on;S.t=t.t;
  if(t.n){if(t.t-lastT>=2){S.series.push([t.gwMs,t.inMs]);if(S.series.length>300)S.series.shift();lastT=t.t}}else S.series=[];
  const l=t.devs;delete t.devs;S.tick=t;if(!S.paused||!S.devs.length)S.devs=l;
  nav();banner();
  if(al)loadAlerts();if(ev){loadLast();if(S.view==='history')loadHist()}if((dv||al)&&S.view==='security')loadSec();
  if(fin){loadSec();if(S.view!=='security')toast('The security scan is finished.','',['Show',()=>go('security')])}
  if(t.t%30===0&&S.view==='live')loadLast();
  if(!S.paused)draw();
};
window.addEventListener('resize',()=>{if(S.view==='live')chart();if(S.view==='history')lanes()});
(async()=>{
  const i=await run('init')||{};S.info=i===true?{}:i;S.set=S.info.settings||{};S.series=S.info.series||[];S.t=Math.floor(Date.now()/1000);theme();go('live');
  if(!native()){const p=async()=>{try{const r=await fetch('/tick');const t=await r.json();if(t.t!==S.t)window.__tick(t)}catch{}};setInterval(p,1000);p()}
})();
