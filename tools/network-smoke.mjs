import assert from "node:assert/strict";
import { mkdir, writeFile } from "node:fs/promises";
import { cpus } from "node:os";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

const base=new URL(process.env.OUTRING_URL||"http://127.0.0.1:8080");
assert.ok(["127.0.0.1","localhost","[::1]"].includes(base.hostname),"This load harness runs against a local test server.");
const out=process.env.OUTRING_LOAD_OUTPUT||"run/network";
const profile=process.env.OUTRING_LOAD_PROFILE||"loopback";
assert.ok(["loopback","impaired"].includes(profile),"Choose loopback or impaired.");
const impaired=profile==="impaired";
const cfg={version:1,group:4,size:64,preset:"rapid",mapSeed:172403,botStyle:"mixed"};
const reporting={
	profile, source:null, operatingSystem:process.platform, architecture:process.arch, cpu:cpus()[0]?.model,
	node:process.version, participants:cfg.size, cadenceTargetMs:100, viewRequests:0,
	inputRequests:0, inputsAccepted:0, throttled:0, conflictedAtEnd:0, inputSkips:0,
	applicationDelayMs:impaired?[24,119]:[0,0], pausedSeat:64, pauseMs:6400,
	acknowledgedSeats:0, unexpectedCount:0, unexpected:[], terminal:null,
};
const samples=[];
const ack=new Set();
const lastSent=new Map();
let stopped=false;

function unexpected(message) {
	reporting.unexpectedCount++;
	if(reporting.unexpected.length<20) reporting.unexpected.push(message);
}

function schedule(player,round,salt) {
	let x=Math.imul(player,0x9e3779b1)^Math.imul(round+1,0x85ebca6b)^salt;
	x=Math.imul(x^(x>>>16),0x7feb352d);
	x=Math.imul(x^(x>>>15),0x846ca68b);
	return (x^(x>>>16))>>>0;
}

async function request(path, {token,method="GET",body}={}) {
	const headers={};
	if(token) headers.Authorization="Bearer "+token;
	if(body!==undefined) headers["Content-Type"]="application/json";
	return fetch(new URL(path,base),{method,headers,body:body===undefined?undefined:JSON.stringify(body),signal:AbortSignal.timeout(4500)});
}

async function expect(path,options,status) {
	const response=await request(path,options);
	if(response.status!==status) throw new Error(methodName(options)+" "+path+" returned "+response.status+": "+await response.text());
	return response.json();
}

function methodName(options) { return options?.method||"GET"; }

function command(v,player,seq) {
	const {x,z}=v.self.at;
	const circle=v.storm.next?.center||v.storm.center;
	let gx=circle.x+((player-1)%8)*2-7,gz=circle.z+Math.floor((player-1)/8)*2-7;
	let yaw=0,pulse=false,revive=0;
	const distance=p=>Math.hypot(p.at.x-x,p.at.z-z);
	if(v.storm.phase>=4) {
		const closest=v.nearby.filter(p=>p.team!==v.self.team&&p.status!=="out").sort((a,b)=>distance(a)-distance(b))[0];
		const ally=v.nearby.find(p=>p.team===v.self.team&&p.status==="down"&&distance(p)<3.5);
		if(ally) revive=ally.id;
		else if(closest) {
			yaw=Math.atan2(closest.at.x-x,z-closest.at.z);
			pulse=distance(closest)<26;
			if(pulse) { gx=x;gz=z; }
		}
	}
	const norm=Math.max(1,Math.hypot(gx-x,gz-z));
	const clamp=n=>Math.max(-1,Math.min(1,n));
	return {player,seq,yaw,x:clamp((gx-x)/norm),z:clamp((gz-z)/norm),
		jump:norm<67,pulse,revive,ping:v.tick%123===player,
		pick:v.loot.find(item=>distance(item)<3.8)?.id||0};
}

async function pilot(prefix,c,endTime) {
	let seq=0,paused=false;
	for(let round=0;!stopped&&performance.now()<endTime;round++) {
		const began=performance.now();
		try {
			if(impaired) await sleep(24+schedule(c.player,round,29)%96);
			if(stopped) break;
			const sent=performance.now();
			const res=await request(prefix+"view",{token:c.token});
			const v=await res.json();
			reporting.viewRequests++;
			samples.push(performance.now()-sent);
			if(!res.ok) { unexpected("view "+res.status);continue; }
			if(v.self.seq>0) ack.add(c.player);
			if(v.result) { reporting.terminal=v.result;stopped=true;break; }
			if(c.player===reporting.pausedSeat&&!paused&&v.tick>145) {
				paused=true;
				await sleep(reporting.pauseMs);
				continue;
			}
			if(v.self.status==="out") continue;
			if(impaired&&schedule(c.player,round,43)%8===0) { reporting.inputSkips++;continue; }
			if(impaired) await sleep(24+schedule(c.player,round,61)%96);
			if(stopped) break;
			const now=performance.now();
			if(now-(lastSent.get(c.player)||0)<35) await sleep(35);
			if(stopped) break;
			lastSent.set(c.player,performance.now());
			seq=Math.max(seq,v.self.seq)+1;
			const input=await request(prefix+"input",{token:c.token,method:"POST",body:command(v,c.player,seq)});
			const reply=await input.text();
			reporting.inputRequests++;
			switch(input.status) {
			case 202:reporting.inputsAccepted++;break;
			case 409:
				if(reply.includes("match inactive")) reporting.conflictedAtEnd++;
				else unexpected("input 409 "+reply.trim());
				break;
			case 429:reporting.throttled++;break;
			default:unexpected("input "+input.status+" "+reply.trim());
			}
		} catch(err) {
			unexpected(String(err));
		} finally {
			const remaining=reporting.cadenceTargetMs-(performance.now()-began);
			if(remaining>0&&!stopped) await sleep(remaining);
		}
	}
}

await mkdir(out,{recursive:true});
const sha=process.env.OUTRING_SOURCE;
try {
	const health=await expect("/api/health",undefined,200);
	reporting.source=health.source;
	if(sha) assert.equal(health.source,sha);
	const host=await expect("/api/rooms",{method:"POST",body:{name:"Pilot 1",config:cfg}},201);
	const prefix="/api/rooms/"+host.code+"/";
	const clients=[host];
	for(let p=2;p<=cfg.size;p++) clients.push(await expect(prefix+"join",{method:"POST",body:{name:"Pilot "+p}},201));
	assert.deepEqual(clients.map(c=>c.player),Array.from({length:cfg.size},(_,i)=>i+1));
	await expect(prefix+"start",{method:"POST",token:host.token,body:{}},200);
	const start=performance.now();
	await Promise.all(clients.map(c=>pilot(prefix,c,start+105000)));
	reporting.elapsedSeconds=(performance.now()-start)/1000;
	assert.ok(reporting.terminal,"Match did not finish.");
	for(let i=0;i<30;i++) {
		const res=await request(prefix+"archive",{token:host.token});
		if(res.ok) {
			const data=await res.text();
			await writeFile(join(out,"network-"+profile+".replay.json"),data);
			const r=JSON.parse(data).replay;
			assert.equal(r.source,reporting.source);
			assert.equal(r.roster.filter(p=>!p.bot).length,cfg.size);
			assert.deepEqual(r.result,reporting.terminal);
			assert.ok(r.events.some(e=>e.kind==="disconnect"&&e.actor===reporting.pausedSeat),"Offline timeout was not recorded.");
			assert.ok(r.events.some(e=>e.kind==="reconnect"&&e.actor===reporting.pausedSeat),"Reconnect was not recorded.");
			reporting.archiveTranscriptMatched=true;
			break;
		}
		await res.text();
		await sleep(160);
	}
	assert.ok(reporting.archiveTranscriptMatched,"Completed archive unavailable.");
	assert.equal(ack.size,cfg.size);
	assert.equal(reporting.unexpectedCount,0);
	if(impaired) assert.ok(reporting.inputSkips>100);
} catch(err) {
	reporting.failure=String(err);
	throw err;
} finally {
	const values=[...samples].sort((a,b)=>a-b);
	reporting.snapshotRtt={unit:"ms",includesApplicationDelay:false,count:values.length,
		p50:values[Math.ceil(values.length*.50)-1],p95:values[Math.ceil(values.length*.95)-1],p99:values[Math.ceil(values.length*.99)-1]};
	reporting.acknowledgedSeats=ack.size;
	const prefix=join(out,"network-"+profile);
	await writeFile(prefix+".json",JSON.stringify(reporting,null,2)+"\n");
	await writeFile(prefix+".rtt.json",JSON.stringify(samples)+"\n");
	console.log(reporting);
}
