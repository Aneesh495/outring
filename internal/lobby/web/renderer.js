const TAU = Math.PI * 2;
const soil = [[.25,.43,.34],[.57,.35,.25],[.32,.38,.43],[.58,.48,.29]];
const detail = {
	tree:[.29,.59,.41], reeds:[.53,.63,.34], rock:[.59,.36,.31],
	pylon:[.58,.41,.29], basalt:[.34,.39,.49], spoke:[.55,.61,.56],
	scrub:[.58,.51,.31], signal:[.40,.75,.67], kiln:[.74,.43,.30],
	monolith:[.43,.55,.67],
};
const mist = [.37,.53,.51];
const color = (c,v=1) => c.map(x=>Math.min(1,x*v));
const add = (a,b) => a.map((x,i)=>x+b[i]);
const mul = (a,n) => a.map(x=>x*n);

class Geometry {
	data=[];
	tri(a,b,c,tint) {
		this.data.push(...a,...tint,...b,...tint,...c,...tint);
	}
	quad(a,b,c,d,tint) { this.tri(a,b,c,tint);this.tri(a,c,d,tint); }
	box(x,y,z,w,h,d,c,heading=0) {
		const s=Math.sin(heading),t=Math.cos(heading);
		const P=(px,py,pz)=>[x+px*t+pz*s,y+py,z+pz*t-px*s];
		const a=P(-w/2,0,-d/2),b=P(w/2,0,-d/2),e=P(-w/2,0,d/2),f=P(w/2,0,d/2);
		const A=add(a,[0,h,0]),B=add(b,[0,h,0]),E=add(e,[0,h,0]),F=add(f,[0,h,0]);
		this.quad(A,E,F,B,color(c,1.15));this.quad(a,A,B,b,color(c,.84));
		this.quad(b,B,F,f,color(c,.70));this.quad(f,F,E,e,color(c,.92));
		this.quad(e,E,A,a,c);
	}
	cone(x,y,z,r,h,c,n=6,top=0,rot=0) {
		for(let i=0;i<n;i++) {
			const a=rot+TAU*i/n,b=rot+TAU*(i+1)/n;
			const low1=[x+r*Math.sin(a),y,z+r*Math.cos(a)],low2=[x+r*Math.sin(b),y,z+r*Math.cos(b)];
			const top1=[x+top*Math.sin(a),y+h,z+top*Math.cos(a)],top2=[x+top*Math.sin(b),y+h,z+top*Math.cos(b)];
			this.quad(low1,top1,top2,low2,color(c,.82+.20*Math.sin(a+.4)));
			if(top) this.tri(top1,[x,y+h,z],top2,color(c,1.14));
		}
	}
}

function shader(gl,type,code) {
	const s=gl.createShader(type);gl.shaderSource(s,code);gl.compileShader(s);
	if(!gl.getShaderParameter(s,gl.COMPILE_STATUS)) throw new Error(gl.getShaderInfoLog(s));
	return s;
}

export class Renderer {
	constructor(canvas) {
		this.canvas=canvas;
		this.gl=canvas.getContext("webgl2",{alpha:false,antialias:false,depth:true});
		if(!this.gl) throw new Error("WebGL 2 is unavailable. Use a hardware-accelerated browser.");
		const gl=this.gl;
		this.meshes=new Map();
		this.program=gl.createProgram();
		const shaders=[
			shader(gl,gl.VERTEX_SHADER,"#version 300 es\nprecision highp float;\nlayout(location=0) in vec3 position;layout(location=1) in vec3 tint;uniform vec3 eye, right, up, forward;uniform float aspect;out vec3 ink;out float fog;void main(){vec3 d=position-eye;float z=dot(d,forward);gl_Position=vec4(dot(d,right)*1.34/aspect,dot(d,up)*1.34,z*1.001-.27,z);ink=tint;fog=smoothstep(57.,360.,z);}"),
			shader(gl,gl.FRAGMENT_SHADER,"#version 300 es\nprecision mediump float;\nin vec3 ink;in float fog;uniform float opacity;uniform vec3 mist;out vec4 pixel;void main(){pixel=vec4(mix(ink,mist,fog),opacity);}"),
		];
		for(const s of shaders) gl.attachShader(this.program,s);
		gl.linkProgram(this.program);
		for(const s of shaders) gl.deleteShader(s);
		if(!gl.getProgramParameter(this.program,gl.LINK_STATUS)) throw new Error(gl.getProgramInfoLog(this.program));
		gl.useProgram(this.program);
		this.uniform={};
		for(const key of ["eye","right","up","forward","aspect","opacity","mist"])
			this.uniform[key]=gl.getUniformLocation(this.program,key);
		this.live=this.mesh();
		this.hand=this.mesh();
		this.transparent=this.mesh();
		this.water=this.mesh();
		const sea=new Geometry();sea.quad([-85,-.65,-85],[600,-.65,-85],[600,-.65,600],[-85,-.65,600],[.23,.42,.44]);
		this.upload(this.water,sea);
		gl.enable(gl.DEPTH_TEST);gl.blendFunc(gl.SRC_ALPHA,gl.ONE_MINUS_SRC_ALPHA);
		this.sky=gl.createProgram();
		const skyParts=[
			shader(gl,gl.VERTEX_SHADER,"#version 300 es\nout vec2 uv;void main(){vec2 p=vec2(float((gl_VertexID<<1)&2),float(gl_VertexID&2));uv=p;gl_Position=vec4(p*2.-1.,.999,1.);}"),
			shader(gl,gl.FRAGMENT_SHADER,"#version 300 es\nprecision mediump float;in vec2 uv;uniform vec2 sun;uniform float aspect;out vec4 pixel;void main(){vec2 d=(uv-sun)*vec2(aspect,1.);float r=length(d);float light=exp(-r*7.)*.24+(.013-smoothstep(.013,.017,r)*.013)*25.;vec3 sky=mix(vec3(.42,.57,.52),vec3(.19,.33,.38),smoothstep(.31,1.,uv.y));sky+=vec3(1.,.83,.51)*light;pixel=vec4(sky,1.);}"),
		];
		for(const s of skyParts)gl.attachShader(this.sky,s);
		gl.linkProgram(this.sky);
		for(const s of skyParts)gl.deleteShader(s);
		if(!gl.getProgramParameter(this.sky,gl.LINK_STATUS)) throw new Error(gl.getProgramInfoLog(this.sky));
		this.skySun=gl.getUniformLocation(this.sky,"sun");
		this.skyAspect=gl.getUniformLocation(this.sky,"aspect");
	}

	mesh() {
		const gl=this.gl,b=gl.createBuffer(),vao=gl.createVertexArray();
		gl.bindVertexArray(vao);gl.bindBuffer(gl.ARRAY_BUFFER,b);
		gl.enableVertexAttribArray(0);gl.vertexAttribPointer(0,3,gl.FLOAT,false,24,0);
		gl.enableVertexAttribArray(1);gl.vertexAttribPointer(1,3,gl.FLOAT,false,24,12);
		return {b,vao,n:0,chunk:null};
	}

	upload(mesh,g,dynamic=false) {
		const gl=this.gl;
		gl.bindBuffer(gl.ARRAY_BUFFER,mesh.b);
		gl.bufferData(gl.ARRAY_BUFFER,new Float32Array(g.data),dynamic ? gl.DYNAMIC_DRAW : gl.STATIC_DRAW);
		mesh.n=g.data.length/6;
	}

	reset() { this.chunks([]); }

	chunks(chunks) {
		const desired=new Set(chunks.map(c=>c.x+":"+c.z));
		for(const [key,mesh] of this.meshes) if(!desired.has(key)) {
			this.gl.deleteVertexArray(mesh.vao);this.gl.deleteBuffer(mesh.b);this.meshes.delete(key);
		}
		for(const c of chunks) {
			const key=c.x+":"+c.z;
			if(this.meshes.has(key)) continue;
			const geo=new Geometry(),mesh=this.mesh(),x=c.x*32,z=c.z*32;
			const P=(i,j)=>[x+i*4,c.heights[j*9+i],z+j*4];
			for(let j=0;j<8;j++) for(let i=0;i<8;i++) {
				const a=P(i,j),b=P(i+1,j),d=P(i,j+1),e=P(i+1,j+1);
				const tint=y=>y<.35 ? [.38,.49,.34] : color(soil[c.biome],.94+.065*Math.sin((x+i)*(z+j)));
				const s=1+(a[1]-b[1])*0.035+(a[1]-d[1])*0.025;
				geo.tri(a,d,b,color(tint((a[1]+b[1]+d[1])/3),s));
				geo.tri(b,d,e,color(tint((b[1]+d[1]+e[1])/3),s-.024));
			}
			mesh.chunk=c;this.meshes.set(key,mesh);
			for(const o of c.objects) {
				const {x,z}=o.at, height=this.height(x,z),h=o.H,w=o.W,d=o.D;
				const tint=detail[o.style] || detail.rock;
				switch(o.style) {
				case "tree":
					geo.box(x,height,z,w*.48,h*.86,d*.48,[.27,.33,.25]);
					for(let n=0;n<3;n++) geo.cone(x,height+h*(.25+n*.15),z,h*(.42-.06*n),h*.40,color(tint,1+n*.11),5,0,n*.3);
					break;
				case "scrub":case "reeds":
					for(let i=-1;i<=1;i++) geo.cone(x+i*.38,height,z+(i%2)*.5,.29,h*(1-.13*i),tint,4,.01);
					break;
				case "kiln":
					geo.cone(x,height,z,w*.71,h,tint,7,w*.46,.3);geo.box(x,height+h,z,w*1.25,.35,d*1.25,[.37,.34,.26]);
					break;
				case "spoke":case "signal":case "pylon":
					geo.box(x,height,z,w,h,d,tint,.3);
					geo.box(x,height+h*.88,z,w*1.8,.22,d*.45,[.70,.83,.65],.72);
					break;
				default: geo.cone(x,height,z,w*.77,h,tint,5,w*.3,x*.12);
				}
			}
			this.upload(mesh,geo);
		}
	}

	height(x,z) {
		const cx=Math.max(0,Math.min(15,Math.floor(x/32))),cz=Math.max(0,Math.min(15,Math.floor(z/32)));
		const h=this.meshes.get(cx+":"+cz)?.chunk.heights;
		if(!h) return 0;
		const rx=Math.max(0,Math.min(8,(x-cx*32)/4)),rz=Math.max(0,Math.min(8,(z-cz*32)/4));
		const i=Math.min(7,Math.floor(rx)),j=Math.min(7,Math.floor(rz)),u=rx-i,v=rz-j;
		const a=h[j*9+i],b=h[j*9+i+1],d=h[(j+1)*9+i],e=h[(j+1)*9+i+1];
		return u+v<=1 ? a+(b-a)*u+(d-a)*v : e+(d-e)*(1-u)+(b-e)*(1-v);
	}

	actor(g,p,team,t) {
		const {x,z}=p.at,tint=p.team===team ? [.77,.88,.49] : [.91,.52,.34], yaw=p.yaw;
		const drift=(p.status==="carrier"||p.status==="gliding") ? 0 : Math.sin(t*.009+p.id)*.075;
		const base=p.y+drift;
		if(p.status==="down") {
			g.box(x,base,z,.69,.36,1.44,tint,yaw);return;
		}
		for(const side of [-1,1]) {
			const sx=Math.cos(yaw)*side*.22,sz=-Math.sin(yaw)*side*.22;
			g.box(x+sx,base+side*drift,z+sz,.16,.63,.2,[.16,.23,.19],yaw);
			g.box(x+sx*1.84,base+.75,z+sz*1.84,.155,.58,.19,color(tint,.81),yaw);
		}
		g.box(x,base+.59,z,.56,.70,.39,tint,yaw);
		g.cone(x,base+1.23,z,.24,.40,[.68,.76,.70],7,.18,yaw);
		g.box(x+Math.sin(yaw)*.19,base+1.38,z-Math.cos(yaw)*.19,.32,.115,.089,[.13,.24,.22],yaw);
		if(p.status==="gliding") {
			g.cone(x,base+3.1,z,2.2,.45,tint,7,.42,yaw);
			g.box(x,base+1.58,z,.08,1.5,.08,tint);
		}
	}

	render(cam,view,t,quality) {
		const gl=this.gl,s=this.canvas;
		const scale=quality==="low" ? .70 : quality==="high" ? Math.min(1.65,devicePixelRatio) : Math.min(1.15,devicePixelRatio);
		const w=Math.max(1,Math.round(s.clientWidth*scale)),h=Math.max(1,Math.round(s.clientHeight*scale));
		if(s.width!==w||s.height!==h) { s.width=w;s.height=h; }
		gl.viewport(0,0,w,h);
		const [y,p]=[cam.yaw,cam.pitch],c=Math.cos(p),sn=Math.sin(y),cs=Math.cos(y),sp=Math.sin(p);
		gl.clearColor(...mist,1);
		gl.clear(gl.COLOR_BUFFER_BIT|gl.DEPTH_BUFFER_BIT);
		gl.useProgram(this.sky);
		gl.uniform2f(this.skySun,.75-.42*Math.sin(y-.5),.69-Math.sin(p)*.62);
		gl.uniform1f(this.skyAspect,w/h);
		gl.depthMask(false);gl.drawArrays(gl.TRIANGLES,0,3);gl.depthMask(true);
		gl.useProgram(this.program);
		gl.uniform3fv(this.uniform.eye,[cam.x,cam.y,cam.z]);
		gl.uniform3fv(this.uniform.right,[cs,0,sn]);
		gl.uniform3fv(this.uniform.up,[-sn*sp,c,cs*sp]);
		gl.uniform3fv(this.uniform.forward,[sn*c,sp,-cs*c]);
		gl.uniform1f(this.uniform.aspect,w/h);
		gl.uniform3fv(this.uniform.mist,mist);
		gl.uniform1f(this.uniform.opacity,1);
		this.draw(this.water);
		for(const mesh of this.meshes.values()) this.draw(mesh);
		if(!view?.focus) return;
		const g=new Geometry(),veil=new Geometry();
		for(const q of view.nearby) this.actor(g,q,view.self.team,t);
		const p0=view.focus;
		if(p0.status==="gliding") this.actor(g,p0,view.self.team,t);
		if(p0.status==="carrier") {
			const phase=Math.sin(t/500)*.7;
			g.box(cam.x,79,cam.z+3,15,.65,12,[.26,.35,.35],cam.yaw);
			g.box(cam.x+7,78,cam.z+4,1.6,1.05,8,[.48,.62,.46],cam.yaw);
			g.box(cam.x-7,78,cam.z+4,1.6,1.05,8,[.48,.62,.46],cam.yaw+phase*.04);
		}
		for(const it of view.loot) {
			const {x,z}=it.at,h=this.height(x,z),c=it.rarity==="radiant" ? [.91,.74,.29] : it.rarity==="refined" ? [.42,.75,.91] : [.65,.81,.41];
			if(it.cached) {
				g.box(x,h,z,1.04,.54,.73,[.22,.30,.26],.33);
				g.box(x,h+.48,z,1.12,.13,.79,c,.33);
			} else g.cone(x,h+.14+Math.sin(t*.006)*.1,z,.25,.44,c,4,.12,t*.001);
		}
		if(view.ping) {
			const {x,z}=view.ping.at,h=this.height(x,z);
			g.cone(x,h,z,.12,7,[.77,.96,.43],4,.08);
		}
		const circle=view.storm,center=circle.center,rad=circle.radius;
		for(let i=0;i<96&&rad>.25;i++) {
			const a=TAU*i/96,b=TAU*(i+1)/96;
			const ax=center.x+Math.sin(a)*rad,az=center.z+Math.cos(a)*rad,bx=center.x+Math.sin(b)*rad,bz=center.z+Math.cos(b)*rad;
			const ah=this.height(ax,az),bh=this.height(bx,bz);
			const tint=[.63,.77,1];
			veil.quad([ax,ah,az],[ax,ah+15,az],[bx,bh+15,bz],[bx,bh,bz],tint);
		}
		this.upload(this.live,g,true);this.draw(this.live);
		gl.depthMask(false);gl.enable(gl.BLEND);
		gl.uniform1f(this.uniform.opacity,.22);
		this.upload(this.transparent,veil,true);this.draw(this.transparent);
		gl.disable(gl.BLEND);gl.depthMask(true);
		if(view.self.status==="active"&&view.self.id===view.focus.id) {
			const muzzle=view.events.some(e=>e.kind==="pulse"&&e.actor===view.self.id&&view.tick-e.tick<3);
			const hand=new Geometry(),right=[cs,0,sn],forward=[sn*c,sp,-cs*c],up=[-sn*sp,c,cs*sp];
			const origin=[cam.x,cam.y,cam.z];
			const point=(side,down,ahead)=>add(add(add(origin,mul(right,side)),mul(up,-down)),mul(forward,ahead));
			const grip=point(.31,.44,.62),body=point(.30,.35,.81),nozzle=point(.30,.31,1.03);
			hand.box(...grip,.14,.24,.22,[.34,.45,.32],y);
			hand.box(...body,.21,.15,.38,[.29,.37,.35],y);
			hand.box(...point(.30,.31,.87),.085,.05,.28,[.73,.81,.51],y);
			hand.box(...nozzle,.12,.09,.11,muzzle?[1,.86,.50]:[.19,.25,.22],y);
			this.upload(this.hand,hand,true);
			gl.disable(gl.DEPTH_TEST);this.draw(this.hand);gl.enable(gl.DEPTH_TEST);
		}
	}
	draw(m) {
		this.gl.bindVertexArray(m.vao);
		this.gl.drawArrays(this.gl.TRIANGLES,0,m.n);
	}
}
