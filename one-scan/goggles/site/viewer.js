// SPDX-License-Identifier: MIT
'use strict';
(() => {
 const $=id=>document.getElementById(id);
 const video=$('video'), stage=$('stage'), direct=location.origin+location.pathname;
 const url=new URL(location.href);
 const fromPortal=url.searchParams.has('welcome');
 const id=Math.random().toString(36).slice(2,13);
 const nativeHLS=Boolean(video.canPlayType('application/vnd.apple.mpegurl'));
 const now=()=>performance.now();
 const shortURL=location.hostname==='192.168.4.1'?'http://192.168.4.1':direct;
 const text=(node,s)=>{if(node.textContent!==s)node.textContent=s;};
 let run=null, info=null, online=false, skipped=0, paused=false, blocked=false;
 let clock=0, polling=false, since=now(), nextTry=0, lastPaint=0;
 let failed=0, compatibility=false, statusMessage='', unsupported=false;
 let nativeWide=false;
 const hidden=()=>document.hidden&&!nativeWide;
 const samples=[];
 let polledAt=null;
 // Compare a presented frame to a sampled server edge only inside the
 // current continuous mapping. HTTP polling makes this a lower bound.
 function displayed(r){
   if(!r||r.hls||r.fresh||!r.last||r.gen!==info?.generation||
      r.mediaTime==null||!info?.fastReady||polledAt==null||now()-polledAt>1000)return null;
   const pts=(r.mediaTime-r.sb.timestampOffset)*90000;
   if(!Number.isFinite(pts)||pts<r.mapStart||pts>r.last)return null;
   return Math.round(Math.max(0,(info.edgeEnd-pts)/90));
 }
 let lastSample=-Infinity,peak=0,resets=0,reason='Start',jumps=0;
 function sample(t,mode){
   if(t-lastSample<1000)return;
   lastSample=t;
   const ms=n=>n==null?null:Math.round(n);
   const queue=lead(),r=run;
   const age=polledAt==null?null:ms(t-polledAt);
   const live=age!=null&&age<2500?info:null;
   const row={engine:r?(r.hls?'HLS':r.ms?.constructor?.name||'MSE'):'Waiting',
     statusAgeMs:age,cast:live?.cast??null,castAgeMs:live?.castAgeMS??null,
     arrivalDriftMs:live?.driftMS??null,keyIntervalMs:live?.keyMS??null,
     displayedGapMs:displayed(r),writeMs:live?.writeMS??null,peakWriteMs:live?.peakWriteMS??null,
     serverCuts:live?.cuts??null,sec:Math.round(t/1000),mode,generation:info?.generation,
     fps:ms(info?.fps),mbps:Math.round((info?.mbps||0)*10)/10,
     bufferMs:queue==null?null:ms(queue*1000),deliveryMs:ms(r?.transport),
     pictureAgeMs:r?.advanced?ms(t-r.advanced):null,firstPicture,recoveries,jumps,resets,reason};
   peak=Math.max(peak,row.bufferMs||0);
   samples.push(row);
   while(samples[0].sec<row.sec-120||samples.length>121)samples.shift();
   renderStats();
 }
 function renderStats(){
   const row=samples[samples.length-1];
   if(!row)return;
   const mode=row.mode;
   const box=$('telemetry');
   if(!box.open)return;
   const c=row.cast,fmt=v=>v??'—';
   const bridge=c?('Bridge queue '+c.Queue+' · Drops '+c.Dropped+'/'+c.Input+
     '\nBridge mean '+(c.MeanUS/1000).toFixed(1)+' ms · Max write '+(c.MaxWriteUS/1000).toFixed(1)+' ms'):'Bridge report unavailable';
   text($('metrics'),bridge+'\nInput drift '+fmt(row.arrivalDriftMs)+' ms · Key '+fmt(row.keyIntervalMs)+' ms'+
     '\nPhone write '+fmt(row.writeMs)+' ms · Cuts '+fmt(row.serverCuts)+
     '\nDisplayed gap ≥ '+fmt(row.displayedGapMs)+' ms · Poll age '+fmt(row.statusAgeMs)+' ms\n'+mode+' · '+row.sec+' s · '+row.mbps+' Mbps input\nBuffer '+(row.bufferMs??'—')+' ms · Peak '+peak+' ms\nDelivery gap '+(row.deliveryMs??'—')+' ms · Picture age '+(row.pictureAgeMs??'—')+' ms\nRejoins '+recoveries+' · Seeks '+jumps+' · Resets '+resets+'\nLast event: '+reason);
   $('saveStats').href='data:application/json;charset=utf-8,'+encodeURIComponent(JSON.stringify({version:'0.3.7',samples}));
 }
 $('telemetry').addEventListener('toggle',renderStats);
 const diagnostics=url.searchParams.has('stats');
 let recoveries=0, firstPicture=null;
 function observe(s){
   if(!video.requestVideoFrameCallback)return;
   const frame=(_,meta)=>{
     if(!current(s))return;
     if(!video.paused&&!video.seeking&&meta.mediaTime!==s.mediaTime){
       s.mediaTime=meta.mediaTime;progress(s);
     }
     s.frameId=video.requestVideoFrameCallback(frame);
   };
   s.frameId=video.requestVideoFrameCallback(frame);
 }
 function progress(s){
   const t=now();
   if(firstPicture===null)firstPicture=Math.round(t);
   s.advanced=t;s.previous=video.currentTime;
   if(t-s.started>14000)failed=0;
   paint();
 }
 // A captive sheet and Safari may have completely separate storage. The
 // server owns the single playback slot for this phone, including handoff.
 let claim=fromPortal?'welcome':'direct', moved=false, rev=0, needsRetry=false;
 
 const requested=url.searchParams.get('mode');
 let preference=requested==='stable'||requested==='fast'?requested:'auto';
 function resetMode(){
   compatibility=nativeHLS&&preference==='stable';
 }
 resetMode();
 function stableNow(){
   return nativeHLS && (run?run.hls:compatibility|| (!!info?.codec && !modeFor(info.codec)));
 }
 function updateMode(){
   const choice=$('modes');
   choice.hidden=!nativeHLS||!info?.codec||!modeFor(info.codec);
   const stable=stableNow();
   $('stable').setAttribute('aria-pressed',String(stable));
   $('fast').setAttribute('aria-pressed',String(!stable));
 }
 function phase(){
   if(blocked)return 'tap';
   if(unsupported||needsRetry)return 'error';
   if(!run)return stableNow()?'wait':'join';
   if(!run.advanced)return 'start';
   if(video.paused||now()-run.advanced>1900)return 'buffer';
   return run.hls?'stable':'fast';
 }
 video.muted=true;
 video.disableRemotePlayback=true;

 function modeFor(codec) {
   if(!codec) return null;
   const mime='video/mp4; codecs="'+codec+'"';
   for(const type of [window.MediaSource,window.ManagedMediaSource]) {
     try{ if(type && type.isTypeSupported(mime))return {type,mime}; }catch(_){}
   }
   return null;
 }
 function lead(){
   try{
     const b=video.buffered;
     if(b.length && run && !video.seeking)return Math.max(0,b.end(b.length-1)-video.currentTime);
   }catch(_){}
   return null;
 }
 function show(state,desc,overlay='',action='',progress=0) {
   text($('state'),state);text($('desc'),desc);
   $('shade').hidden=!(overlay||action);
   $('spinner').hidden=!progress;
   $('progress').hidden=!progress;
   if(progress)$('progress').dataset.step=String(progress);
   $('explain').hidden=!overlay;
   text($('explain'),overlay);
   $('bigPlay').hidden=!action;
   if(action)text($('bigPlay').querySelector('span'),action);
   const play=paused||blocked||!run;
   $('toggle').disabled=!run&&!paused&&!unsupported;
   $('toggle').setAttribute('aria-label',play?'Play video':'Pause video');
   $('toggleIcon').setAttribute('href',play?'#i-play':'#i-pause');
 }
 function paint(force=false) {
   const t=now();
   if(!force && t-lastPaint<210)return;
   lastPaint=t;
   const demo=!!info && info.source!=='camera';
   const moving=!!(run && online && !paused && !blocked && !video.paused && !video.ended &&
     video.readyState>=2 && run.advanced && t-run.advanced<1600);
   updateMode();
   const title=stableNow()?'Stable':'Low delay';sample(t,title);
   const dims=info?.width&&info?.height ? info.width+' × '+info.height:'';
   const stamp=window.innerWidth<360?title:dims+(dims?' · ':'')+title;
   const elapsed=Math.floor((t-since)/1000);
   const wait=elapsed>0?' · '+elapsed+'s':'';
   const badge=$('badge');
   badge.hidden=!moving;
   badge.dataset.tone=demo?'demo':'live';
   text(badge,demo?'Demo':run?.hls?'HLS':'Live');
   text($('heading'),demo?'HD and analog practice':'Goggles feed');
   const hint=demo?'The test alternates between wide and 4:3 video. Look for the moving bar.':
     !online&&skipped?'Stay connected to the goggles’ Wi-Fi. Open '+shortURL+' to try again.':
     !moving&&!paused&&!blocked?'The picture will appear here. Keep this page open and stay on the goggles’ Wi-Fi.':
     run?.hls?($('modes').hidden?'Turn your phone sideways for a wider view.':'Stable may run several seconds behind. Try Low delay for a more recent picture.'):
     'Turn your phone sideways for a wider view. Tap the circular arrow to jump to the latest picture.';
   if(diagnostics){
     const r=run;
     const ms=n=>n==null?'—':Math.round(n)+' ms';
     // Local measurements only. Neither queue measures optical delay.
     const stats={mode:title,generation:info?.generation,firstPicture,recoveries,
       transport:r?.transport,append:r?.appendMs,queue:lead(),pictureAge:r?.advanced?t-r.advanced:null};
     window.fpvStats=stats;
     text($('hint'),title+' · First picture '+ms(firstPicture)+' · Delivery gap '+ms(stats.transport)+
       ' · Append '+ms(stats.append)+' · Last picture '+ms(stats.pictureAge)+' · Rejoins '+recoveries);
   }else text($('hint'),hint);
   text($('rate'),online&&info?.fps?Math.round(info.fps)+' fps':'— fps');
   text($('viewers'),online&&info?info.viewers+' viewing':'— viewing');
   const ahead=lead();
   $('buffer').hidden=!moving||ahead===null;
   if(moving&&ahead!==null)text($('buffer'),ahead.toFixed(1)+' s buffered');
   if(moved)show('Playback moved','One stream per phone','Video has moved to the other window.','Watch here');
   else if(needsRetry)show('Playback stopped','Tap to reconnect',!stableNow()&&nativeHLS?'Retry Low delay or select Stable below.':'Check the goggles’ Wi-Fi and retry.','Retry');
   else if(paused)show('Paused','Ready to resume','Resume at the latest picture.','Resume');
   else if(blocked)show('Ready to play',title,'','Play video');
   else if(!online && skipped)show('Reconnecting','Check the Wi-Fi','Stay on the goggles’ Wi-Fi.','Retry');
   else if(unsupported)show('Video unavailable','Try Safari or Chrome','Open '+shortURL+' in your browser.','Retry');
   else if(moving)show(demo?'Test playing':run.hls?'Video playing':'Live video',stamp);
   else if(run?.advanced && online)show('Buffering',stamp);
   else if(!online)show('Wi-Fi connected','Opening viewer'+wait,'Connecting to the goggles…','',1);
   else if(info?.note?.includes('Three screens'))show('Viewer limit','Waiting for an opening','Three viewers are watching. Retrying…','',1);
   else {
     const stable=stableNow();
     const ready=run||(stable?info?.hlsReady:info?.fastReady);
     const loading=stable&&!run&&info?.fastReady;
     const steps=Math.min(6,info?.segments||0);
     const message=loading?'Preparing video · '+steps+' of 6':
       run?.hls?'Starting playback…':
       run?(run.rescue||failed?'Recovering live video…':run.lastData?'Starting playback…':'Waiting for video data…'):
       elapsed>12&&!info?.fastReady?'Waiting for video from the goggles…':
       statusMessage||(!ready?'Starting video on the goggles…':'Preparing playback…');
     show(ready?'Starting video':'Wi-Fi connected',(stable?'Stable':ready?'Preparing picture':'Starting stream')+wait,message,'',ready?3:2);
   }
 }
 function clear() {
   const old=run;
   run=null;
   if(!old)return;
   if(old.frameId!=null)video.cancelVideoFrameCallback?.(old.frameId);
   old.abort.abort();
   video.pause();
   video.removeAttribute('src');
   video.load();
   if(old.object)URL.revokeObjectURL(old.object);
   video.playbackRate=1;
 }
 function current(s){return run===s && !s.abort.signal.aborted && !paused;}
 function waitFor(target,name,s,timeout=4200) {
   return new Promise((resolve,reject)=>{
     const done=(ok)=>{clearTimeout(timer);target.removeEventListener(name,yes);target.removeEventListener('error',no);s.abort.signal.removeEventListener('abort',no);ok?resolve():reject(Error('Player reset'));};
     const yes=()=>done(true),no=()=>done(false);
     const timer=setTimeout(no,timeout);
     target.addEventListener(name,yes,{once:true});
     target.addEventListener('error',no,{once:true});
     s.abort.signal.addEventListener('abort',no,{once:true});
     if(!current(s))no();
   });
 }
 const later=ms=>new Promise(resolve=>setTimeout(resolve,ms));
 async function get(path,s,json=false) {
   const req=new AbortController();
   const abort=()=>req.abort();
   if(s && !current(s))throw Error('Session ended');
   s?.abort.signal.addEventListener('abort',abort,{once:true});
   const part=s && path.includes('near.m4s?');
   if(part)s.part=req;
   const timer=setTimeout(abort,json?2400:3300);
   try{
     const res=await fetch(path,{cache:'no-store',referrerPolicy:'no-referrer',signal:req.signal});
     if(!res.ok)throw Error('HTTP '+res.status);
     if(json)return await res.json();
     return {body:await res.arrayBuffer(),headers:res.headers,code:res.status};
   }finally{clearTimeout(timer);if(part)s.part=null;s?.abort.signal.removeEventListener('abort',abort);}
 }
 function resync(s,hard=false) {
   if(!current(s))return;
   resets++;reason=s.hls?'Stable restart':hard?'Decoder or stream reset':'Slow or interrupted delivery';
   if(s.hls) {
     if(++failed>1){
       clear();needsRetry=true;blocked=false;paint(true);return;
     }
   } else {
     failed++;
     // Keep fast playback selected across transient failures.
     if(failed>4){clear();needsRetry=true;blocked=false;paint(true);return;}
   }
   clear();blocked=false;unsupported=false;since=now();nextTry=now()+(s.hls?950:320);
   statusMessage=compatibility?'Preparing stable playback…':'Catching up to the latest picture…';
   paint(true);schedule(s.hls?980:330);
 }
 async function play(s){
   if(!current(s)||blocked||s.playing)return;
   s.playing=true;
   try{video.muted=true;await video.play();}
   catch(err){
     if(!current(s))return;
     if(err.name==='NotAllowedError'){blocked=true;paint(true);}
     else if(err.name!=='AbortError')resync(s,true);
   }finally{s.playing=false;}
 }
 // Play immediately. Neither the sender nor the page waits to fill a
 // playback buffer. Seek only at startup, after a gap or for real drift.
 function follow(s,force=false){
   if(!current(s)||s.hls||blocked||video.seeking)return;
   const b=s.sb?.buffered;
   if(!b?.length)return;
   const j=b.length-1, a=b.start(j), e=b.end(j), dt=e-video.currentTime;
   const t=now(), gap=video.currentTime<a-.04;
   const late=s.advanced && dt>.42 && (!s.lastJump||t-s.lastJump>=(dt>.75?550:1400));
   if(!s.primed||force||gap||late){
     // A time exactly at buffered.end is not playable. Land inside the
     // last few frames to avoid immediately hitting the buffer boundary.
     const to=Math.max(a,e-2.5/Math.max(10,Math.min(120,info?.fps||30)));
     if(gap || (to>video.currentTime+.085 && (force||!s.primed||late))){
       try{video.currentTime=to;if(s.primed){jumps++;reason='Catch up';}s.lastJump=t;}catch(_){}
     }
     s.primed=true;
   }
   // No programmed delay. Gently catch up when small bursts accumulate
   // instead of repeatedly initiating disruptive seeks or reloading.
   if(s.advanced && t-(s.rateChange||0)>650){
     const rate=dt>.155?1.08:dt<.075?1:video.playbackRate;
     if(video.playbackRate!==rate){try{video.playbackRate=rate;s.rateChange=t;}catch(_){}}
   }
   if(video.paused&&!blocked)void play(s);
 }
 async function append(s,body) {
   if(!current(s))return;
   const sb=s.sb;
   if(sb.updating)await waitFor(sb,'updateend',s);
   if(!current(s))return;
   // Managed buffers may already have dropped this range. Never remove
   // the active group or adapt the target delay to the size of history.
   if(video.currentTime>15 && sb.buffered.length && sb.buffered.start(0)<video.currentTime-12){
     try{sb.remove(0,video.currentTime-6);await waitFor(sb,'updateend',s);}
     catch(err){if(!current(s)||sb.updating||video.error)throw err;}
   }
   if(!current(s))return;
   sb.appendBuffer(body);
   await waitFor(sb,'updateend',s);
 }
 function carry(s){
   const b=s.sb.buffered;
   return b.length?b.end(b.length-1):0;
 }
 async function putFrames(s,body,start,end,cursor){
   if(!current(s))return;
   if(!Number.isSafeInteger(start)||!Number.isSafeInteger(end)||!Number.isSafeInteger(cursor)||
     cursor<=s.next||end<=start||(s.last!==null&&start!==s.last))throw Error('Timeline changed');
   if(!s.next){
     // A fresh independent frame can continue in the SAME decoder after a
     // stalled connection. Keep the decode timeline contiguous for WebKit.
     const offset=Math.max(carry(s),Number.isFinite(video.currentTime)?video.currentTime:0);
     s.mapStart=start;s.mediaTime=null;
     s.sb.timestampOffset=offset+(start===0?0:(1-start)/90000);
   }
   const received=now();
   await append(s,body);
   s.appendMs=now()-received;
   if(!current(s))return;
   const join=!s.next;
   s.next=cursor;s.last=end;s.lastData=now();
   follow(s,join);
 }
 // A packet can cross any number of network chunks. Only complete MP4
 // fragments go to the decoder. No packet is queued behind another append.
 async function readFrames(s) {
   const req=new AbortController();
   s.pipe=req;
   const abort=()=>req.abort();
   s.abort.signal.addEventListener('abort',abort,{once:true});
   let reader=null, timer;
   const arm=()=>{clearTimeout(timer);timer=setTimeout(abort,1950);};
   try {
     arm();
     const res=await fetch(s.path+'frames.bin'+(s.next?'?n='+s.next:''),{cache:'no-store',referrerPolicy:'no-referrer',signal:req.signal});
     if(res.status===409&&s.next){s.fresh=true;return;}
     if(!res.ok||!res.body?.getReader){s.shortOnly=true;return;}
     reader=res.body.getReader();
     const head=new Uint8Array(20),meta=new DataView(head.buffer);
     let used=0, body=null, offset=0, start=0, end=0, cursor=0;
     while(current(s)&&!blocked&&!s.fresh){
       arm();
       const part=await reader.read();
       clearTimeout(timer);
       if(part.done)break;
       const bytes=part.value;
       let i=0;
       while(i<bytes.length&&current(s)&&!blocked&&!s.fresh) {
         if(used<head.length){
           const n=Math.min(head.length-used,bytes.length-i);
           head.set(bytes.subarray(i,i+n),used);used+=n;i+=n;
           if(used<head.length)continue;
           const length=meta.getUint32(0);
           if(!length||length>9*1024*1024)throw Error('Frame size');
           cursor=meta.getUint32(4);
           start=meta.getUint32(8)*4294967296+meta.getUint32(12);
           end=start+meta.getUint32(16);
           // Usually a whole picture arrived in one network read.
           if(length<=bytes.length-i){
             await putFrames(s,bytes.subarray(i,i+length),start,end,cursor);
             i+=length;used=0;continue;
           }
           body=new Uint8Array(length);offset=0;
         }
         const n=Math.min(body.length-offset,bytes.length-i);
         body.set(bytes.subarray(i,i+n),offset);offset+=n;i+=n;
         if(offset===body.length){
           await putFrames(s,body,start,end,cursor);
           used=0;body=null;
         }
       }
     }
   }finally{
     clearTimeout(timer);s.abort.signal.removeEventListener('abort',abort);
     req.abort();s.pipe=null;
     if(reader){try{reader.releaseLock();}catch(_){}}
   }
 }
 // The phone can be playing an old response even when video.buffered is
 // nearly empty. Rejoin on a newer keyframe without replacing the decoder.
 function renew(s){
   if(!current(s)||s.hls||s.fresh||!s.next)return;
   recoveries++;reason='Rejoin at keyframe';s.fresh=true;s.renewed=now();s.slow=0;
   s.pipe?.abort();s.part?.abort();
 }
 function watchEdge(s,i){
   s.transport=s.last&&i.fastReady?Math.max(0,(i.edgeEnd-s.last)/90):null;
   if(!s.last||!i.fastReady||i.edgeEnd<=s.last||s.fresh){s.slow=0;return;}
   const lag=(i.edgeEnd-s.last)/90000;
   s.slow=lag>.5?(s.slow||0)+1:0;
   if((lag>.75||s.slow>=2)&&i.edgeKey>=s.last&&(!s.renewed||now()-s.renewed>1500))renew(s);
 }
 async function pump(s,engine){
   const ms=s.ms=new engine.type();
   const opened=waitFor(ms,'sourceopen',s,4000);
   s.object=URL.createObjectURL(ms);
   video.disableRemotePlayback=true;
   video.src=s.object;video.load();
   await opened;
   if(!current(s))return;
   s.sb=ms.addSourceBuffer(engine.mime);
   const init=await get(s.path+'init.mp4',s);
   await append(s,init.body);
   // Resume the same decoder on the next unsent frame. On a stale
   // cursor, skip the backlog and continue with a new keyframe.
   let tries=0, stream=!!window.ReadableStream, probeAfter=0;
   while(current(s)){
     if(blocked){await later(110);continue;}
     if(s.fresh){
       s.next=0;s.last=null;s.fresh=false;s.slow=0;
       stream=!!window.ReadableStream&&!s.shortOnly;
       tries=0;
     }
     if(stream){
       const start=now(),previous=s.next;
       try{await readFrames(s);}catch(err){
         if(!current(s))return;
         if(video.error||s.sb.updating||ms.readyState!=='open')throw err;
       }
       if(!current(s))return;
       if(s.fresh||blocked)continue;
       if(s.next!==previous&&now()-start>1600)tries=0;
       if(!s.shortOnly&&s.next&&++tries<=2)continue;
       if(!s.next&&now()-start>1400)s.shortOnly=true;
       stream=false;probeAfter=now()+4800;
     }
     let chunk;
     try{chunk=await get(s.path+'near.m4s?n='+s.next,s);}
     catch(err){
       if(!current(s))return;
       // A cursor that has expired needs a new IDR, not a new player.
       if(s.fresh)continue;
       if(err.message==='HTTP 409'){s.fresh=true;continue;}
       if(now()-(s.lastData||s.started)>8200)throw err;
       await later(130);
       continue;
     }
     if(!current(s))return;
     if(s.fresh||chunk.code===204)continue;
     await putFrames(s,chunk.body,Number(chunk.headers.get('X-Fpv-Start')),Number(chunk.headers.get('X-Fpv-End')),Number(chunk.headers.get('X-Fpv-Next')));
     if(window.ReadableStream&&!s.shortOnly&&now()>=probeAfter){stream=true;tries=0;}
   }
 }
 function start(i){
   if(run||paused||needsRetry||!online||document.hidden||now()<nextTry)return;
   const engine=compatibility?null:modeFor(i.codec);
   if(!engine&&!nativeHLS){unsupported=true;return;}
   if(engine?!i.fastReady:!i.hlsReady){
     if(!engine)statusMessage='Preparing stable playback…';
     return;
   }
   const s=run={gen:i.generation,abort:new AbortController(),hls:!engine,started:now(),advanced:0,
     path:'v/'+i.generation+'/'+id+'/',primed:false,playing:false,next:0,last:null,lastData:0,previous:-1};
   statusMessage='';blocked=false;unsupported=false;
   video.muted=true;
   observe(s);
   if(!engine){
     video.src=s.path+'live.m3u8';video.load();void play(s);
   }else{
     pump(s,engine).catch(e=>{
       if(!current(s))return;
       const network=e.name==='AbortError'||e.message.startsWith('HTTP ')||e.name==='TypeError'&&/fetch|load failed/i.test(e.message);
       resync(s,!network);
     });
   }
   paint(true);
 }
 function schedule(ms) {
   clearTimeout(clock);
   clock=setTimeout(tick,ms);
 }
 async function tick(){
   if(polling)return;
   if(paused||hidden())return;
   polling=true;
   try {
     const generation=rev;
     const i=await get('status.json?v='+id+'&role='+claim+'&phase='+phase(),null,true);
     if(generation!==rev||hidden()||paused)return;
     claim='keep';
     if(i.elsewhere){transfer();return;}
     online=true;skipped=0;
     if(info?.generation!==i.generation){
       if(run){clear();since=now();}
       failed=0;unsupported=false;nextTry=0;statusMessage='';
     }
     info=i;polledAt=now();
     const ready=i.fastReady||i.ready;
     // A transient gap does not require destroying a working decoder.
     if(ready&&!run&&!unsupported&&!needsRetry)start(i);
     if(run&&!blocked){
       const s=run;
       const delay=now()-(s.advanced||s.started);
       if(!s.hls){
         s.readySince=i.fastReady?(s.readySince||now()):0;
         if(i.cuts!=null){
           if(s.serverCuts!=null&&i.cuts>s.serverCuts&&s.next&&!s.fresh&&
              (!s.renewed||now()-s.renewed>1000)){
             renew(s);reason='Slow connection: fresh keyframe';
           }
           s.serverCuts=i.cuts;
         }
         watchEdge(s,i);
         if(i.fastReady&&s.advanced&&!s.sb?.updating){
           const stale=lead()>1.5||s.transport>1500;
           s.behind=stale?(s.behind||0)+1:0;
           if(s.behind>=4&&!s.fresh&&(!s.renewed||now()-s.renewed>1400)){
             resync(s,false);reason='Persistent backlog';return;
           }
           if(!video.seeking&&lead()>.75)follow(s);
         }
       }
       if(s.hls){
         // HLS normally sits several seconds back. Only correct sustained excess.
         const b=video.seekable;
         if(s.advanced&&b.length&&!video.seeking&&b.end(b.length-1)-video.currentTime>6){
           s.behind=(s.behind||0)+1;
           if(s.behind>=2&&(!s.jumpAt||now()-s.jumpAt>8000)){
             s.jumpAt=now();s.behind=0;
             try{video.currentTime=Math.max(b.start(b.length-1),b.end(b.length-1)-2);jumps++;reason='Stable catch up';}catch(_){}
           }
         }else s.behind=0;
         if(delay>22000)resync(s,true);
       } else if(delay>4200 && i.fastReady){
         // Retry the low-delay decoder without switching engines.
         if(s.readySince && now()-s.readySince>4000)resync(s,false);
       } else if(delay>1250&&i.fastReady&&s.sb&&!s.sb.updating&&(!s.rescue||now()-s.rescue>1700)){
         s.rescue=now();
         // Preserve the last displayed frame as the same decoder catches up.
         if(s.next && now()-(s.lastData||s.started)>1150)renew(s);
         else if(s.pipe && now()-(s.lastData||s.started)>1400)s.pipe.abort();
         follow(s,true);
         if(video.paused&&!s.playing)void play(s);
       }
     }
   }catch(_){
     skipped++;
     const progressing=run?.advanced&&now()-run.advanced<1800;
     if(!run||(skipped>=3&&!progressing)){online=false;if(skipped>=5)clear();blocked=false;unsupported=false;nextTry=0;}
   }finally{
     polling=false;paint(true);
     if(!paused&&!hidden()&&!needsRetry){
       const age=now()-since;
       schedule(claim!=='keep'?50:!online?820:run?(run.hls?950:350):age<2000?80:age<5500?210:620);
     }
   }
 }
 function transfer(){
   rev++;paused=true;moved=true;needsRetry=false;
   clearTimeout(clock);clear();paint(true);
 }
 function restart(user=false){
   if(moved&&!user)return;
   rev++;if(user)claim='take';
   clear();skipped=0;paused=false;moved=false;blocked=false;unsupported=false;needsRetry=false;
   statusMessage='';failed=0;nextTry=0;since=now();
   paint(true);schedule(0);
 }
 function choose(mode){
   if(!paused&&!needsRetry&&stableNow()===(mode==='stable'))return;
   preference=mode;resetMode();restart(true);
 }
 $('stable').onclick=()=>choose('stable');
 $('fast').onclick=()=>choose('fast');
 function toggle(){
   if(paused||!run){restart(true);return;}
   const s=run;
   if(blocked){
     blocked=false;s.started=now();s.advanced=0;
     follow(s,true);void play(s);paint(true);return;
   }
   paused=true;clearTimeout(clock);clear();paint(true);
 }
 video.addEventListener('timeupdate',()=>{
   const s=run;
   if(s&&s.frameId==null&&video.currentTime>0&&!video.paused&&!video.seeking&&Math.abs(video.currentTime-s.previous)>.004){
     progress(s);
   }
 });
 video.addEventListener('waiting',()=>{if(run&&!run.hls)paint();});
 video.addEventListener('playing',()=>paint(true));
 video.addEventListener('error',()=>{if(run&&video.error)resync(run,true);});
 video.addEventListener('ended',()=>{if(run)resync(run,true);});
 $('toggle').onclick=toggle;
 $('bigPlay').onclick=toggle;
 $('refresh').onclick=()=>{
   reason='Return to live';
   if(run?.hls&&modeFor(info?.codec)){choose('fast');return;}
   if(run&&!run.hls&&run.next&&!blocked&&!paused&&online){
     follow(run,true);renew(run);return;
   }
   restart(true);
 };
 function wide(on){
   stage.classList.toggle('wide',on);
   document.body.classList.toggle('watching',on);
   $('closeWide').hidden=!on;
   $('turn').hidden=!on;
   if(!on)stage.classList.remove('turned');
 }
 function leaveWide(){
   if(document.fullscreenElement&&document.exitFullscreen)document.exitFullscreen().catch(()=>{});
   else if(document.webkitFullscreenElement&&document.webkitExitFullscreen)document.webkitExitFullscreen();
   wide(false);
 }
 $('expand').onclick=async()=>{
   if(stage.classList.contains('wide')){leaveWide();return;}
   try{
     if(stage.requestFullscreen&&document.fullscreenEnabled!==false){
       await stage.requestFullscreen();wide(true);return;
     }
     if(stage.webkitRequestFullscreen&&document.webkitFullscreenEnabled){
       stage.webkitRequestFullscreen();wide(true);return;
     }
     if(run && video.webkitEnterFullscreen && video.readyState>=2 && video.webkitSupportsFullscreen!==false){
       video.webkitEnterFullscreen();return;
     }
   }catch(_){}
   wide(true);
 };
 $('closeWide').onclick=leaveWide;
 $('turn').onclick=()=>stage.classList.toggle('turned');
 document.addEventListener('fullscreenchange',()=>wide(document.fullscreenElement===stage));
 document.addEventListener('webkitfullscreenchange',()=>wide(document.webkitFullscreenElement===stage));
 document.addEventListener('keydown',e=>{if(e.key==='Escape'&&stage.classList.contains('wide'))leaveWide();});
 video.addEventListener('webkitbeginfullscreen',()=>{nativeWide=true;});
 video.addEventListener('webkitendfullscreen',()=>{nativeWide=false;if(run&&!paused){follow(run,true);void play(run);}});
 window.addEventListener('orientationchange',()=>stage.classList.remove('turned'));
 // Browser handoff must be initiated by the spectator. Captive windows may
 // keep target=_blank inside the same sheet, so copying works offline too.
 $('handoff').hidden=!fromPortal;
 // The welcome sheet can reject new tabs and app links. Keep playing
 // until a new browser actually requests this phone's slot. The server
 // revokes the old media immediately on takeover. Hidden pages stop too.
 const apple=/iP(hone|ad|od)/i.test(window.navigator?.userAgent||'')||
   (window.navigator?.platform==='MacIntel'&&window.navigator?.maxTouchPoints>1);
 const iosHelp='Stay on this Wi-Fi. If asked, choose Without Internet. Paste this address in Chrome or Safari.';
 const linkHelp=apple?iosHelp:'Stay connected to this Wi-Fi and paste this address in your browser.';
 const help=$('browserHelp');
 function explainOpen(){
   $('address').hidden=false;text($('address'),direct);
   text(help,linkHelp);
 }
 $('external').href=direct;
 $('external').onclick=explainOpen;
 if(fromPortal&&apple&&location.protocol==='http:'){
   text($('external'),'Browser ↗');
   $('chrome').hidden=false;
   $('chrome').href='googlechrome://'+location.host+location.pathname;
   $('chrome').onclick=explainOpen;
   $('handoffRow').classList.toggle('iphone',true);
   text(help,'Keep watching here or open another app. Choose Without Internet if asked to stay on Wi-Fi.');
 }
 async function copyLink(field) {
   try{await navigator.clipboard.writeText(direct);return true;}catch(_){}
   const temporary=!field;
   if(temporary){
     field=document.createElement('input');
     field.readOnly=true;
     field.className='copyHelper';
     document.body.appendChild(field);
   }
   field.value=direct;
   let ok=false;
   try{field.focus({preventScroll:true});field.select();field.setSelectionRange(0,direct.length);ok=document.execCommand('copy');}catch(_){}
   if(temporary)field.remove();
   return ok;
 }
 $('copyBrowser').onclick=async()=>{
   const copied=await copyLink();
   explainOpen();
   text(help,copied?'Link copied. '+linkHelp:'Select the address below to copy it. '+linkHelp);
 };
 const dialog=$('sharing');
 let qrLoaded=false;
 $('share').onclick=()=>{
   if(!qrLoaded){
     qrLoaded=true;
     const js=document.createElement('script');
     js.src='qr.js';js.onload=()=>{$('sharing').querySelector('canvas').hidden=false;};
     js.onerror=()=>{qrLoaded=false;};
     document.head.appendChild(js);
   }
   $('url').value=direct;
   text($('copied'),'Only share with people you trust. This address works while sharing is on.');
   if(dialog.showModal)dialog.showModal();else dialog.setAttribute('open','');
 };
 $('closeShare').onclick=()=>dialog.close?dialog.close():dialog.removeAttribute('open');
 dialog.addEventListener('click',e=>{
   if(e.target!==dialog)return;
   const q=dialog.getBoundingClientRect();
   if(e.clientX<q.left||e.clientX>q.right||e.clientY<q.top||e.clientY>q.bottom)$('closeShare').click();
 });
 $('copy').onclick=async()=>{
   const copied=await copyLink($('url'));
   text($('copied'),copied?'Viewing link copied.':'Select and copy the address above.');
 };
 window.addEventListener('online',()=>{if(!paused&&!run)restart();});
 window.addEventListener('pageshow',e=>{if(e.persisted&&!paused&&!nativeWide)restart();});
 window.addEventListener('pagehide',()=>{clearTimeout(clock);clear();});
 document.addEventListener('visibilitychange',()=>{
   if(document.hidden&&!nativeWide){clearTimeout(clock);clear();return;}
   if(!document.hidden&&!paused&&!needsRetry){
     // A pending poll may have expired while iOS kept native playback alive.
     if(run)schedule(0);
     else if(!nativeWide)restart();
   }
 });
 void tick();
})();
