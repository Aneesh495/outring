import {Renderer} from "/renderer.js";

const $=id=>document.getElementById(id);
const front=$("front"),hud=$("hud"),waiting=$("waiting"),recap=$("recap");
const form=$("new"),join=$("join"),screen=$("world"),status=$("status");
const biomeNames=["Glass Fen","Cinder Bluffs","Basalt Garden","Sunspoke Dunes"];
const gear={burst:"Burst",arc:"Arc",mend:"Mend",guard:"Guard",skip:"Skip"};
const keys=new Set();
let renderer,room=null,info=null,view=null,latestChunk="",chunkBusy=false,sessionEpoch=0;
let yaw=0,pitch=-.13,lookReady=false,seq=0,inputBusy=false,viewBusy=false,aim=false;
let selection=0,pending={},profile=0,muted=false,audio=null,lastSound="",follow=0;
let cam=null,profiles=["Auto","Low 30","High"],lastFrame=0,lastPaint=0,lastInfo=0;
let snapshotTime=0,lastEstimate=null;
let statusTimer, visiblePack="", gamepadState=[];
const show=(node,visible)=>node.hidden=!visible;
let phase="front";

function alert(text) {
	status.textContent=text;show(status,true);
	clearTimeout(statusTimer);statusTimer=setTimeout(()=>show(status,false),4900);
}

try {
	renderer=new Renderer(screen);
	fetch("/api/preview").then(x=>x.ok?x.json():[]).then(chunks=>{
		if(!view&&renderer) renderer.chunks(chunks);
	}).catch(()=>{});
} catch(e) { alert(e.message); }

async function request(path, method="GET", body, credential=room?.token) {
	const headers={};
	if(credential) headers.Authorization="Bearer "+credential;
	if(body!==undefined) headers["Content-Type"]="application/json";
	const resp=await fetch(path,{method,headers,body:body===undefined?undefined:JSON.stringify(body),cache:"no-store",signal:AbortSignal.timeout(3300)});
	const data=await resp.json();
	if(!resp.ok) throw Object.assign(new Error(data.error || "Request failed"),{code:resp.status});
	return data;
}
const api=(action,method,body)=>request("/api/rooms/"+room.code+"/"+action,method,body);

function modes() {
	const group=Number(new FormData(form).get("group")),size=$("size");
	size.replaceChildren();
	for(const count of [4,6,8,12,16,20,24,32,48,60,64].filter(n=>n>=group*2&&n%group===0)){
		size.add(new Option(count+" participants",count,false,count===12));
	}
}
form.addEventListener("change",e=>{ if(e.target.name==="group") modes(); });
modes();

function stage(next) {
	phase=next;
	show(front,next==="front");show(waiting,next==="waiting");
	show(hud,next==="playing"||next==="recap");show(recap,next==="recap");
	document.body.classList.toggle("playing",next==="playing"||next==="recap");
}

function saveRoom(entry) {
	sessionEpoch++;
	room=entry;view=null;cam=null;info=null;seq=0;lookReady=false;
	snapshotTime=0;lastEstimate=null;
	latestChunk="";follow=0;selection=0;pending={};
	sessionStorage.setItem("outring-room",JSON.stringify(room));
	$("invite").textContent=room.code.toUpperCase();
	stage("waiting");
}

function exitRoom() {
	if(document.pointerLockElement) document.exitPointerLock();
	sessionEpoch++;
	room=null;view=null;cam=null;latestChunk="";pending={};aim=false;
	snapshotTime=0;lastEstimate=null;
	sessionStorage.removeItem("outring-room");
	fetch("/api/preview").then(r=>r.json()).then(c=>{if(!room) renderer?.chunks(c);}).catch(()=>{});
	stage("front");
}

async function submit(event,run) {
	event.preventDefault();
	const buttons=[...event.currentTarget.querySelectorAll("button")];
	for(const b of buttons) b.disabled=true;
	try { await run(); }
	catch(e) { alert(e.message); }
	finally { for(const b of buttons) b.disabled=false; }
}
form.addEventListener("submit",e=>submit(e,async()=>{
	if(!renderer) throw new Error("A WebGL 2 renderer is required to deploy.");
	const d=new FormData(form);
	const cfg={version:1,group:Number(d.get("group")),size:Number(d.get("size")),preset:d.get("preset"),
		mapSeed:Number(d.get("mapSeed")),botStyle:d.get("botStyle")};
	const entry=await request("/api/rooms","POST",{name:d.get("name"),config:cfg},null);
	saveRoom(entry);
	if(e.submitter?.value==="play") await api("start","POST",{});
	await refreshInfo();
}));
join.addEventListener("submit",e=>submit(e,async()=>{
	if(!renderer) throw new Error("A WebGL 2 renderer is required to deploy.");
	const d=new FormData(join);
	const entry=await request("/api/rooms/"+String(d.get("code")).toLowerCase()+"/join","POST",{name:d.get("name")},null);
	saveRoom(entry);await refreshInfo();
}));

$("start").onclick=async()=>{ try { await api("start","POST",{});await refreshInfo(); } catch(e){alert(e.message);} };
$("lobby-exit").onclick=async()=>{
	try { await api("leave","POST",{}); }
	catch(e){ if(e.code!==401) alert(e.message); }
	exitRoom();
};
$("again").onclick=exitRoom;
$("invite").onclick=async()=> {
	try { await navigator.clipboard.writeText(room.code);alert("Invite copied"); }
	catch { alert("Invite "+room.code.toUpperCase()); }
};

async function refreshInfo() {
	if(!room) return;
	const epoch=sessionEpoch;
	const state=await api("info");
	if(epoch!==sessionEpoch) return;
	info=state;
	if(phase==="waiting") {
		if(state.status==="assembling") {
			$("crew").replaceChildren(...state.names.map(n=>Object.assign(document.createElement("li"),{textContent:n})));
			show($("start"),state.host);
		} else {
			stage("playing");renderer?.reset();latestChunk="";lastPaint=0;
			lookReady=false;alert("Click the view to aim. Press Space to leave the carrier.");
		}
	}
	if(phase==="recap") {
		$("download").disabled=state.archive!=="ready";
		$("recap-note").textContent=state.archive==="ready"?"Replay ready":state.archive;
	}
}

$("download").onclick=async()=>{
	try {
		const result=await fetch("/api/rooms/"+room.code+"/archive",{headers:{Authorization:"Bearer "+room.token}});
		if(!result.ok) throw new Error("Replay unavailable.");
		const link=document.createElement("a");
		link.href=URL.createObjectURL(await result.blob());
		link.download="outring-"+room.code+".replay.json";
		link.click();
		setTimeout(()=>URL.revokeObjectURL(link.href),1000);
	} catch(e) { alert(e.message); }
};

async function pullChunks() {
	if(chunkBusy||!view?.focus||!room) return;
	const epoch=sessionEpoch,p=view.focus.at,key=Math.floor(p.x/32)+":"+Math.floor(p.z/32);
	if(key===latestChunk) return;
	chunkBusy=true;
	try {
		const chunks=await api("chunks?follow="+follow);
		if(epoch===sessionEpoch) { renderer?.chunks(chunks);latestChunk=key; }
	} catch(e) { if(epoch===sessionEpoch) alert(e.message); }
	finally { chunkBusy=false; }
}

async function pullView() {
	if(viewBusy||!room||phase!=="playing") return;
	viewBusy=true;
	const epoch=sessionEpoch;
	try {
		const snap=await api("view?follow="+follow);
		if(epoch!==sessionEpoch||snap.tick<(view?.tick ?? 0)) return;
		if(!view||snap.tick>view.tick) {
			snapshotTime=performance.now();
			if(lastEstimate&&lastEstimate.tick===view?.tick&&snap.focus?.id===lastEstimate.id&&snap.self.status===lastEstimate.status) {
				const {x,z}=snap.focus.at;
				screen.dispatchEvent(new CustomEvent("outring:correction",{detail:{tick:snap.tick,
					tickGap:snap.tick-view.tick,moving:lastEstimate.moving,distance:Math.hypot(lastEstimate.x-x,lastEstimate.z-z)}}));
			}
		}
		view=snap;
		seq=Math.max(seq,snap.self.seq);
		if(snap.focus&&!lookReady) { yaw=snap.focus.yaw;lookReady=true; }
		updateHUD();
		pullChunks();
		if(snap.result) {
			if(document.pointerLockElement) document.exitPointerLock();
			stage("recap");showReceipt(snap);
		}
	} catch(e) { if(epoch===sessionEpoch) { if(e.code===401) exitRoom(); alert(e.message); } }
	finally { viewBusy=false; }
}

function showReceipt(snap) {
	const r=snap.result,p=snap.self;
	$("result").textContent=r.team===0?"Match drawn":r.team===p.team?"Your crew held the ring":"Crew "+r.team+" held the ring";
	const parts=[
		["Knockouts",p.tags],["Revives",p.revives],["Items secured",p.looted],
		["Storm exposure",(p.outside/20).toFixed(1)+" s"],["Duration",(r.tick/20).toFixed(1)+" s"],["Receipt",r.reason+" · tick "+r.tick],
	];
	$("recap-details").replaceChildren(...parts.map(([label,value])=>Object.assign(document.createElement("span"),{textContent:label+" / "+value})));
	$("download").disabled=true;
	refreshInfo().catch(e=>alert(e.message));
}

function planar(a,b) { return Math.hypot(a.x-b.x,a.z-b.z); }
function nearby() {
	if(!view) return {};
	const self=view.self;
	const closeLoot=view.loot.filter(x=>planar(x.at,self.at)<=4.1).sort((x,y)=>planar(x.at,self.at)-planar(y.at,self.at))[0];
	const partner=view.nearby.find(p=>p.team===self.team&&p.status==="down"&&planar(p.at,self.at)<3.8);
	return {closeLoot,partner};
}
function updateHUD() {
	const p=view.self,s=view.storm;
	const stageName={carrier:"CARRIER",gliding:"GLIDING",active:"ON ISLAND",down:"KNOCKED",out:"SPECTATING"};
	const {closeLoot,partner}=nearby();
	$("phase").textContent=stageName[p.status];
	$("survival").textContent=view.alive+" alive / "+view.teams+" crews";
	$("clock").textContent=s.next
		? (view.tick<s.next.shrink?"Storm in ":"Storm closes ") + Math.max(0,Math.ceil(((view.tick<s.next.shrink?s.next.shrink:s.next.finish)-view.tick)/20))+"s"
		: "Ring "+s.phase;
	$("callsign").textContent=p.name+" · Crew "+p.team;
	$("energy").style.width=p.energy+"%";$("shield").style.width=(p.shield*2)+"%";
	const outside=planar(p.at,s.center)>s.radius;
	const message=p.status==="carrier"?"SPACE · Drop from carrier":p.status==="out"
		?(view.focus?"F · Follow teammate":"Crew eliminated. Waiting for the result.")
		: partner ?"HOLD E · Revive "+partner.name : outside&&p.status==="active"?"STORM · Move toward the ring" :
			closeLoot ? "E · "+(closeLoot.cached?"Open ":"Pick up ")+gear[closeLoot.kind] : "";
	$("notice").textContent=message;
	const html=JSON.stringify([view.pack.map(i=>[i.id,i.kind,i.rarity]),selection,p.equipped]);
	if(visiblePack!==html) {
		visiblePack=html;
		const nodes=[];
		for(let i=0;i<4;i++){
			const it=view.pack[i],b=document.createElement("button"),key=document.createElement("b"),label=document.createElement("span");
			key.textContent=String(i+1);label.textContent=it?gear[it.kind]:"·";
			b.append(key,label);b.disabled=!it;b.classList.toggle("selected",selection===i);
			if(it) b.dataset.rarity=it.rarity;
			b.onclick=()=>choose(i);
			nodes.push(b);
		}
		$("pack").replaceChildren(...nodes);
	}
	if(view.focus) {
		const {x,z}=view.focus.at;
		$("biome").textContent=biomeNames[(x>=256?1:0)+(z>=256?2:0)];
	}
	drawMap();
	const last=view.events.filter(x=>["pickup","revive","contact","knock","land"].includes(x.kind)||
		(x.kind==="pulse"&&x.actor===view.self.id)).at(-1);
	if(last) {
		const sig=[last.tick,last.kind,last.actor,last.target].join(":");
		if(sig!==lastSound) { lastSound=sig;cue(last.kind); }
	}
}

function drawMap() {
	const c=$("map"),g=c.getContext("2d"),w=c.width,sc=w/512;
	g.fillStyle="#132c2b";g.fillRect(0,0,w,w);
	g.save();g.beginPath();g.arc(w/2,w/2,w*.464,0,7);g.clip();
	const shades=["#48655a","#866051","#515c6e","#85754f"];
	for(let i=0;i<4;i++){
		g.fillStyle=shades[i];g.fillRect(i%2*w/2,Math.floor(i/2)*w/2,w/2,w/2);
	}
	g.strokeStyle="#959f8b31";g.lineWidth=1;
	for(let i=0;i<w;i+=22) {g.beginPath();g.moveTo(i,0);g.lineTo(i,w);g.moveTo(0,i);g.lineTo(w,i);g.stroke();}
	g.restore();
	const drawRing=(r,stroke)=>{g.beginPath();g.arc(r.center.x*sc,r.center.z*sc,r.radius*sc,0,7);g.strokeStyle=stroke;g.lineWidth=2;g.stroke();};
	drawRing(view.storm,"#afd8fb");
	if(view.storm.next){g.setLineDash([3,4]);drawRing(view.storm.next,"#eff6bc");g.setLineDash([]);}
	for(const q of view.nearby) if(q.team===view.self.team) {
		g.fillStyle="#aad8a3";g.beginPath();g.arc(q.at.x*sc,q.at.z*sc,2.6,0,7);g.fill();
	}
	if(view.ping) {
		g.fillStyle="#ddf780";g.fillRect(view.ping.at.x*sc-2,view.ping.at.z*sc-2,4,4);
	}
	if(view.focus) {
		const pos=view.focus.at;
		g.save();g.translate(pos.x*sc,pos.z*sc);g.rotate(yaw);
		g.fillStyle="#fff9d9";g.beginPath();g.moveTo(0,-7);g.lineTo(4,4);g.lineTo(0,2);g.lineTo(-4,4);g.closePath();g.fill();g.restore();
	}
}

function choose(i) {
	selection=i;
	const item=view?.pack[i];
	if(item&&(item.kind==="arc"||item.kind==="burst")) pending.equip=item.id;
}
function use() { if(view?.pack[selection]) pending.use=view.pack[selection].id; }
function release() { if(view?.pack[selection]) pending.release=view.pack[selection].id; }
function nextFollow() {
	if(view?.self.status!=="out"||!info)return;
	const first=(view.self.team-1)*info.config.group+1;
	const current=follow||view.focus?.id||first;
	follow=first+((current-first+1)%info.config.group);
	latestChunk="";
}
function clamp(value,min,max) { return Math.min(max,Math.max(min,value)); }
function normalizeYaw(value) { return Math.atan2(Math.sin(value),Math.cos(value)); }
function controller() { return Array.from(navigator.getGamepads?.()||[]).find(v=>v?.connected); }
function axis(p,index) {
	const v=p?.axes[index]||0;
	return Math.abs(v)<.17?0:v;
}
function movement(p) {
	const lateral=Number(keys.has("KeyD"))-Number(keys.has("KeyA"))+axis(p,0);
	const advance=Number(keys.has("KeyW"))-Number(keys.has("KeyS"))-axis(p,1);
	const a=Math.max(1,Math.hypot(lateral,advance));
	return {x:(advance*Math.sin(yaw)+lateral*Math.cos(yaw))/a,z:(-advance*Math.cos(yaw)+lateral*Math.sin(yaw))/a};
}
function buttons(p) {
	const current=p?.buttons.map(b=>b.pressed)||[];
	const changed=i=>current[i]&&!gamepadState[i];
	if(changed(0)) pending.jump=true;
	if(changed(1)) use();
	if(changed(3)) choose((selection+1)%4);
	if(changed(4)) release();
	if(changed(5)) pending.ping=true;
	if(changed(15)) nextFollow();
	gamepadState=current;
	return current;
}
async function sendInput() {
	if(!view||phase!=="playing") return;
	const pad=controller(),padButtons=buttons(pad);
	if(view.self.status==="out"||inputBusy) return;
	const move=movement(pad);
	const actions=pending;pending={};
	const {closeLoot,partner}=nearby();
	if(keys.has("KeyE")||padButtons[2]) {
		if(partner) actions.revive=partner.id;
		else if(closeLoot) actions.pick=closeLoot.id;
	}
	const {player}=room;
	const epoch=sessionEpoch;
	const input={...move,...actions,player,seq:++seq,yaw,pulse:aim||Boolean(padButtons[7])};
	inputBusy=true;
	try { await api("input","POST",input); }
	catch(e) {
		if(epoch===sessionEpoch&&e.code!==409) {
			for(const k of ["jump","ping","equip","release","use"]) if(actions[k]&&!pending[k]) pending[k]=actions[k];
		}
	}
	finally { inputBusy=false; }
}

function cue(kind) {
	if(muted||!audio||audio.state!=="running") return;
	const start=audio.currentTime,gain=audio.createGain(),osc=audio.createOscillator();
	osc.type="triangle";osc.frequency.setValueAtTime(({pickup:610,revive:870,contact:210,land:100,knock:155,pulse:290})[kind]||370,start);
	osc.frequency.exponentialRampToValueAtTime(95,start+.18);
	gain.gain.setValueAtTime(.047,start);gain.gain.exponentialRampToValueAtTime(.001,start+.20);
	osc.connect(gain).connect(audio.destination);osc.start();osc.stop(start+.22);
}
function warmAudio() {
	if(muted) return;
	try { audio??=new AudioContext();audio.resume().catch(()=>{}); } catch {}
}
screen.addEventListener("pointerdown",e=>{
	if(phase!=="playing"||view?.self.status==="out") return;
	warmAudio();
	if(document.pointerLockElement===screen) aim=e.button===0;
	else screen.requestPointerLock?.()?.catch?.(()=>{});
});
document.addEventListener("pointerup",()=>{aim=false;});
document.addEventListener("pointerlockchange",()=>{ if(!document.pointerLockElement)aim=false; });
document.addEventListener("mousemove",e=>{
	if(document.pointerLockElement!==screen) return;
	yaw=normalizeYaw(yaw+e.movementX*.0028);
	pitch=clamp(pitch-e.movementY*.0023,-1.14,.93);
});
window.addEventListener("blur",()=>{ keys.clear();aim=false; });
window.addEventListener("keydown",e=>{
	if(phase!=="playing") return;
	if(["Space","KeyE","KeyW","KeyA","KeyS","KeyD","KeyQ","KeyX","KeyG","KeyF"].includes(e.code)) e.preventDefault();
	keys.add(e.code);
	if(e.repeat)return;
	if(e.code==="Space") { pending.jump=true;warmAudio(); }
	if(e.code==="KeyQ") use();
	if(e.code==="KeyX") release();
	if(e.code==="KeyG") pending.ping=true;
	if(e.code==="KeyF") nextFollow();
	if(/^Digit[1-4]$/.test(e.code)) choose(Number(e.key)-1);
});
window.addEventListener("keyup",e=>keys.delete(e.code));
$("profile").onclick=()=>{profile=(profile+1)%profiles.length;$("profile").textContent="Quality: "+profiles[profile];};
$("mute").onclick=()=>{muted=!muted;$("mute").textContent=muted?"Sound: Off":"Sound: On";warmAudio();};
$("help-toggle").onclick=()=>{let on=$("help").hidden;show($("help"),on);$("help-toggle").setAttribute("aria-expanded",String(on));};

function draw(timestamp) {
	requestAnimationFrame(draw);
	if(!renderer||timestamp-lastPaint<(profile===1?31:profile===2?0:13)) return;
	const dt=clamp((timestamp-lastFrame)/1000,0,.075);
	lastFrame=timestamp;
	const focus=view?.focus;
	let camera={x:187,y:48,z:276,yaw:.64+Math.sin(timestamp/17000)*.15,pitch:-.21};
	if(focus) {
		const p=controller();
		yaw=normalizeYaw(yaw+axis(p,2)*dt*2.3);
		pitch=clamp(pitch-axis(p,3)*dt*1.7,-1.14,.93);
		const gliding=focus.status==="gliding",carrier=focus.status==="carrier";
		const pace=focus.status==="down"?3.8:10.8;
		const move=movement(p),live=view.self.status==="active"||view.self.status==="down";
		const back=gliding?4.7:carrier?2:0;
		const predicting=phase==="playing"&&live&&view.self.id===focus.id;
		const limit=predicting ? clamp((timestamp-snapshotTime)/1000,0,.10):0;
		const tx=focus.at.x-Math.sin(yaw)*back+move.x*pace*limit;
		const tz=focus.at.z+Math.cos(yaw)*back+move.z*pace*limit;
		lastEstimate=predicting ? {tick:view.tick,id:focus.id,status:focus.status,x:tx,z:tz,
			moving:Math.hypot(move.x,move.z)>.05}:null;
		const h=gliding||carrier ? focus.y+(carrier?4:4.4) : focus.y+(focus.status==="down"?.72:1.59);
		if(!cam||Math.hypot(cam.x-tx,cam.z-tz)>13) cam={x:tx,y:h,z:tz};
		const lerp=1-Math.exp(-dt*19);
		cam.x+=(tx-cam.x)*lerp;cam.y+=(h-cam.y)*lerp;cam.z+=(tz-cam.z)*lerp;
		camera={...cam,yaw,pitch:gliding?Math.min(-.24,pitch):pitch};
	}
	lastPaint=timestamp;
	renderer.render(camera,view,timestamp,["auto","low","high"][profile]);
}
requestAnimationFrame(draw);
setInterval(sendInput,50);
setInterval(pullView,100);
setInterval(()=>{
	if(!room||performance.now()-lastInfo<700) return;
	lastInfo=performance.now();
	refreshInfo().catch(e=>{if(e.code===401) exitRoom();alert(e.message);});
},810);

try {
	const saved=JSON.parse(sessionStorage.getItem("outring-room"));
	if(saved&&renderer) { saveRoom(saved);refreshInfo().catch(e=>{exitRoom();alert(e.message);}); }
} catch { sessionStorage.removeItem("outring-room"); }
