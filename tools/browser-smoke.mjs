import { pathToFileURL } from "node:url";
import { resolve, join } from "node:path";
import { mkdir, readFile, writeFile } from "node:fs/promises";
const dependency=process.env.PLAYWRIGHT_ENTRY;
if(!dependency) throw new Error("Set PLAYWRIGHT_ENTRY to playwright-core/index.mjs.");
const {chromium}=await import(pathToFileURL(resolve(dependency)));
import assert from "node:assert/strict";

const base=process.env.OUTRING_URL||"http://127.0.0.1:8080";
const output=resolve(process.env.OUTRING_BROWSER_OUTPUT||"run/browser");
await mkdir(output,{recursive:true});
const screenshots=process.env.OUTRING_SCREENSHOTS==="1";
const screenshot=(page,name)=>screenshots?page.screenshot({path:join(output,name)}):Promise.resolve();
const metal=process.platform==="darwin"&&process.env.OUTRING_CHROMIUM_RENDERER==="metal";
const browser=await chromium.launch({
	executablePath:process.env.CHROME_BIN||undefined,
	args:metal?["--use-angle=metal","--enable-gpu","--ignore-gpu-blocklist"]:
		["--use-angle=swiftshader","--enable-unsafe-swiftshader","--ignore-gpu-blocklist"],
});
const report={browser:browser.version(),architecture:process.arch,platform:process.platform,rendering:metal?"Metal requested":"SwiftShader software WebGL 2",browserErrors:[],transcript:[]};
try {
	async function client(controllerFixture=false) {
		const context=await browser.newContext({viewport:{width:1280,height:800},acceptDownloads:true});
		const p=await context.newPage();
		p.on("pageerror",e=>report.browserErrors.push(e.message));
		await p.addInitScript(fixture=>{
			const gl=WebGL2RenderingContext.prototype,clear=gl.clear;
			gl.clear=function(...args){window.outringDraws=(window.outringDraws||0)+1;return clear.apply(this,args);};
			const originalFetch=window.fetch.bind(window);
			window.outringDelayedViews=0;
			window.fetch=async (resource,options)=>{
				const res=await originalFetch(resource,options);
				if(window.outringDelayViews&&typeof resource==="string"&&/\/view\?follow=0$/.test(resource)) {
					const delay=++window.outringDelayedViews%4===0?130:25;
					await new Promise(resolve=>setTimeout(resolve,delay));
				}
				return res;
			};
			window.outringCorrections=[];
			document.addEventListener("DOMContentLoaded",()=>document.getElementById("world").addEventListener("outring:correction",(e)=>{
				if(window.outringCorrections.length<1500) window.outringCorrections.push(e.detail);
			}));
			if(fixture) {
				const pad={connected:true,mapping:"standard",axes:[0,0,0,0],buttons:Array.from({length:17},()=>({pressed:false}))};
				Object.defineProperty(navigator,"getGamepads",{value:()=>[pad]});
				window.outringTestPad=pad;
			}
		},controllerFixture);
		return p;
	}
	const host=await client(),guest=await client(true);
	await host.goto(base);
	await host.waitForFunction(()=>window.outringDraws>10);
	report.gpu=await host.evaluate(()=>{
		const gl=document.getElementById("world").getContext("webgl2"),debug=gl.getExtension("WEBGL_debug_renderer_info");
		return gl.getParameter(debug?.UNMASKED_RENDERER_WEBGL||gl.RENDERER);
	});
	if(metal) assert.match(report.gpu,/Metal/);
	await screenshot(host,"browser-menu.png");
	await host.locator("#new input[name=name]").fill("Tern");
	await host.locator("#new input[value='2']").check();
	await host.locator("#new select[name=size]").selectOption("4");
	await host.locator("#new select[name=preset]").selectOption("rapid");
	await host.getByText("Match options",{exact:true}).click();
	await host.getByLabel("Map seed").fill("172404");
	await host.getByLabel("Bot tactics").selectOption("adaptive");
	await host.getByRole("button",{name:"Host LAN"}).click();
	await host.getByRole("heading",{name:"Rally your crew"}).waitFor();
	const code=await host.locator("#invite").textContent();
	assert.match(code,/^[0-9A-F]{14}$/);
	await guest.goto(base);
	await guest.locator("#join input[name=name]").fill("Lark");
	await guest.locator("#join input[name=code]").fill(code);
	await guest.getByRole("button",{name:"Join private match"}).click();
	await guest.getByText("Lark",{exact:true}).waitFor();
	report.transcript.push("Host created duo room and a second independent Chrome context joined.");
	await host.getByRole("button",{name:"Deploy with bot fill"}).click();
	await host.getByText("CARRIER",{exact:true}).waitFor();
	await guest.getByText("CARRIER",{exact:true}).waitFor();
	await host.bringToFront();
	await host.keyboard.press("Space");
	await host.getByText("GLIDING",{exact:true}).waitFor();
	await guest.bringToFront();
	await guest.evaluate(()=>{window.outringTestPad.buttons[0].pressed=true;window.outringTestPad.axes[0]=.8;});
	await guest.getByText("GLIDING",{exact:true}).waitFor();
	const view=async p=>p.evaluate(async()=>{
		const e=JSON.parse(sessionStorage.getItem("outring-room"));
		const r=await fetch("/api/rooms/"+e.code+"/view",{headers:{Authorization:"Bearer "+e.token}});
		return r.json();
	});
	const before=await view(host);
	await host.bringToFront();
	await host.keyboard.down("KeyD");await host.waitForTimeout(580);await host.keyboard.up("KeyD");
	await guest.evaluate(()=>{window.outringTestPad.buttons[0].pressed=false;window.outringTestPad.axes[0]=0;});
	const after=await view(host);
	assert.ok(after.self.seq>before.self.seq);
	assert.ok(Math.hypot(after.self.at.x-before.self.at.x,after.self.at.z-before.self.at.z)>4);
	report.transcript.push("Both real clients deployed. Host movement advanced the server's acknowledged input sequence and position.");
	await host.getByText("ON ISLAND",{exact:true}).waitFor({timeout:17000});
	await host.evaluate(()=>{window.outringDelayViews=true;});
	for(const key of ["KeyW","KeyD","KeyA"]) {
		await host.keyboard.down(key);await host.waitForTimeout(800);await host.keyboard.up(key);
	}
	const delayedViews=await host.evaluate(()=>{
		window.outringDelayViews=false;
		return window.outringDelayedViews;
	});
	await screenshot(host,"browser-match.png");
	const save=await guest.evaluate(()=>sessionStorage.getItem("outring-room"));
	await guest.context().setOffline(true);
	await host.waitForTimeout(5300);
	await guest.context().setOffline(false);
	await guest.reload();
	await guest.waitForFunction(save=>sessionStorage.getItem("outring-room")===save,save);
	await guest.waitForFunction(async()=>{
		const e=JSON.parse(sessionStorage.getItem("outring-room"));
		if(!e) return false;
		const r=await fetch("/api/rooms/"+e.code+"/view",{headers:{Authorization:"Bearer "+e.token}});
		return r.ok&&(await r.json()).self.connected;
	});
	report.transcript.push("Guest connection timed out and its saved session rejoined after reload.");
	await host.bringToFront();
	const perf=async label=>{
		const n=await host.evaluate(()=>window.outringDraws||0);
		const then=performance.now();
		await host.waitForTimeout(950);
		const end=await host.evaluate(()=>window.outringDraws||0);
		report[label]=Math.round((end-n)*1000/(performance.now()-then));
	};
	await perf("autoDrawsPerSecond");
	await host.getByRole("button",{name:"Quality: Auto"}).click();
	await perf("lowDrawsPerSecond");
	await host.getByRole("button",{name:/Quality: Low/}).click();
	await perf("highDrawsPerSecond");
	await host.getByText("MATCH RECEIPT",{exact:true}).waitFor({timeout:75000});
	const download=host.getByRole("button",{name:"Download replay"});
	await host.waitForFunction(()=>!document.getElementById("download").disabled,{},{timeout:4500});
	const [file]=await Promise.all([host.waitForEvent("download"),download.click()]);
	const replayPath=join(output,"browser-full.replay.json");
	await file.saveAs(replayPath);
	const replay=JSON.parse(await readFile(replayPath,"utf8")).replay;
	assert.equal(replay.config.mapSeed,172404);
	assert.equal(replay.config.botStyle,"adaptive");
	const controllerFrames=replay.frames.flatMap(f=>(f.commands||[]).filter(c=>c.player===2));
	assert.ok(controllerFrames.some(c=>c.jump),"Injected A button was not acknowledged.");
	assert.ok(controllerFrames.some(c=>Math.hypot(c.x,c.z)>.7),"Injected left stick was not acknowledged.");
	report.transcript.push("Standard Gamepad API fixture deployed and steered the guest. Host seed and bot tactics reached the match config.");
	assert.ok(replay.events.some(x=>x.kind==="disconnect"&&x.actor===2));
	assert.ok(replay.events.some(x=>x.kind==="reconnect"&&x.actor===2));
	assert.equal(replay.roster.filter(x=>!x.bot).length,2);
	report.transcript.push("Settled match recorded both human clients, the guest disconnect/reconnect and a downloadable winner receipt.");
	report.result=replay.result;
	report.source=replay.source;
	const samples=await host.evaluate(()=>window.outringCorrections);
	assert.ok(samples.length>4&&samples.some(s=>s.distance>0));
	const metrics=values=>{
		const distances=values.map(s=>s.distance).sort((a,b)=>a-b);
		return {sampleCount:distances.length,p95:distances[Math.ceil(distances.length*.95)-1],max:distances.at(-1)};
	};
	const moving=samples.filter(s=>s.moving);
	assert.ok(delayedViews>3&&moving.length>2);
	report.horizontalCorrection={unit:"world units",delayedViews,delayScheduleMs:[25,25,25,130],
		all:metrics(samples),moving:metrics(moving)};
	await writeFile(join(output,"browser-corrections.json"),JSON.stringify(samples)+"\n");
	await screenshot(host,"browser-recap.png");
	assert.deepEqual(report.browserErrors,[]);
} finally {
	await writeFile(join(output,"browser-smoke.json"),JSON.stringify(report,null,2)+"\n");
	console.log(report);
	await browser.close();
}
