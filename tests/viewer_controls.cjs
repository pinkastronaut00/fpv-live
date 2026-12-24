// SPDX-License-Identifier: MIT
// Run with node tests/viewer_controls.cjs. This is a controller unit test.
// Hand-written event doubles are not physical devices, decoders or browsers.
'use strict';
const {readFileSync} = require('node:fs');
const {join} = require('node:path');
const vm = require('node:vm');
const assert = require('node:assert/strict');
const site = join(__dirname, '../one-scan/goggles/site');
const js = readFileSync(join(site, 'viewer.js'), 'utf8');
const html = readFileSync(join(site, 'index.html'), 'utf8');
const settle = () => new Promise(resolve => setImmediate(resolve));
function element() {
  const present = new Set();
  const node = new EventTarget();
  node.emit = name => node.dispatchEvent(new Event(name));
  node.querySelector = () => node.child ||= element();
  node.setAttribute = (name, value) => { node[name] = value; };
  node.removeAttribute = name => { delete node[name]; };
  node.classList = {
    contains: key => present.has(key),
    remove: key => present.delete(key),
    toggle(key, on = !present.has(key)) {
      if (on) present.add(key); else present.delete(key);
      return on;
    }
  };
  node.dataset = {};
  return node;
}
async function setup(type, rejectPlay = false, manualStable = true) {
  const elements = Object.fromEntries([...html.matchAll(/\bid="([^"]+)"/g)].map(([_, id]) => [id, element()]));
  const {video, stage} = elements;
  const document = element(), window = element();
  let nativeCount = 0, plays = 0, resets = 0;
  document.getElementById = key => {assert.ok(elements[key], 'Unknown UI id ' + key); return elements[key];};
  document.body = element();
  document.hidden = false;
  window.innerWidth = 390;
  window.navigator = {userAgent:'iPhone'};
  // Stable remains available even when a device supports Managed Media Source.
  let mediaAttempts=0;
  window.ManagedMediaSource = class {
    static isTypeSupported(){return true;}
    constructor(){mediaAttempts++;throw Error("Simulated unavailable decoder");}
  };
  const location = new URL('http://192.168.4.1:8787/?welcome=1'+(manualStable?'&mode=stable':''));
  const empty = {length:0};
  Object.assign(video, {
    muted:false, readyState:4, paused:true, currentTime:1, seekable:empty, buffered:empty,
    canPlayType() {return 'maybe';},
    load() {if (!this.src) resets++;},
    pause() {this.paused = true;},
    async play() {
      plays++;
      if (rejectPlay && plays === 1) throw Object.assign(new Error('Gesture needed'), {name:'NotAllowedError'});
      this.paused = false;
    }
  });
  if (type === 'webkit') {
    video.webkitSupportsFullscreen = true;
    video.webkitEnterFullscreen = () => {nativeCount++; video.emit('webkitbeginfullscreen');};
  } else if (type === 'reject') {
    stage.requestFullscreen = async () => {throw new Error('Embedded viewer');};
  } else if (type === 'prefix') {
    document.webkitFullscreenEnabled = true;
    stage.webkitRequestFullscreen = () => {document.webkitFullscreenElement = stage; document.emit('webkitfullscreenchange');};
    document.webkitExitFullscreen = () => {document.webkitFullscreenElement = null; document.emit('webkitfullscreenchange');};
  }
  const data = {generation:1, ready:true, fastReady:true, hlsReady:true, source:'camera',
    fps:30, viewers:1, codec:'avc1.640029', width:1920, height:1080};
  const timers = new Set(), history=[];
  video.seekable = {length:1,start:()=>0,end:()=>8};
  let elapsed=1000;
  const fetch = async path => {
    assert.ok(path.startsWith('status.json?v='));
    history.push(path);
    return {ok:true,json:async()=>data};
  };
  vm.runInNewContext(js, {
    URL, AbortController, document, window, location, fetch, performance: {now:()=>elapsed},
    setTimeout: fn => {timers.add(fn);return fn;}, clearTimeout: fn => timers.delete(fn)
  }, {filename:'viewer.js'});
  await settle();
  if(!manualStable) {
    assert.equal(mediaAttempts,1);
    const startNext=[...timers][0];timers.delete(startNext);elapsed+=500;startNext();await settle();
    assert.equal(mediaAttempts,2);
    for(let i=0;i<3;i++)await pulse(500);
    assert.equal(mediaAttempts,5);
    assert.equal(elements.state.textContent,'Playback stopped');
    assert.ok(!String(video.src).includes('m3u8'));
    elements.stable.onclick();await pulse(500);
  }else assert.equal(mediaAttempts,0);
  assert.match(video.src, /^v\/1\/[a-z0-9]{6,20}\/live\.m3u8$/);
  assert.equal(video.disableRemotePlayback, true);
  assert.equal(elements.external.href,'http://192.168.4.1:8787/');
  if (rejectPlay) {
    assert.equal(elements.bigPlay.hidden, false);
    assert.equal(elements.bigPlay.child.textContent, 'Play video');
    elements.bigPlay.onclick();
    await settle();
    assert.equal(plays,2);
  }
  assert.equal(video.paused, false);
  video.emit('timeupdate');video.emit('playing');
  assert.equal(elements.state.textContent,'Video playing');
  assert.match(elements.desc.textContent, /Stable/);
  async function pulse(ms){
    elapsed+=ms;
    const fn=[...timers][0];assert.ok(fn);timers.delete(fn);fn();await settle();
  }
  assert.match(history[0],manualStable?/&role=welcome&phase=wait$/:/&role=welcome&phase=join$/);
  return {elements,document,window,history,pulse,timers,data,stats:()=>({nativeCount,plays,resets})};
}
async function main() {
  await setup('webkit',false,false);
  console.log('Five decoder failures stayed in Low delay until explicit Stable');
  {
    const x=await setup('webkit');
    const e=x.elements;
    const first=e.video.currentTime;
    await x.pulse(12000);
    assert.equal(e.video.currentTime,first,'no repeated live seeking');
    assert.equal(x.stats().resets,0,'native buffer survives an initial stall');
    assert.equal(e.state.textContent,'Buffering');
    e.video.currentTime+=.5; e.video.emit('timeupdate');await x.pulse(300);
    assert.equal(e.state.textContent,'Video playing');
    assert.match(x.history.at(-1),/role=keep&phase=stable/);
    assert.equal(e.chrome.href,'googlechrome://192.168.4.1:8787/');
    assert.equal(e.chrome.hidden,false);
    e.external.onclick();e.chrome.onclick();
    assert.equal(e.video.paused,false,'failed app launch must keep the first player working');
    assert.match(e.address.textContent,/192\.168\.4\.1:8787/);
    await x.pulse(1000);
    assert.equal(x.stats().resets,0);
    x.data.elsewhere=true;
    await x.pulse(1000);
    assert.equal(e.video.paused,true);
    assert.equal(e.video.src,undefined);
    assert.equal(e.state.textContent,'Playback moved');
    assert.equal(x.timers.size,0);
    x.document.hidden=true;x.document.emit('visibilitychange');
    x.document.hidden=false;x.document.emit('visibilitychange');
    assert.equal(x.timers.size,0,'passive sheet cannot restart');
    x.data.elsewhere=false;
    e.bigPlay.onclick();await x.pulse(250);
    assert.match(x.history.at(-1),/role=take&phase=wait/);
    assert.equal(e.video.paused,false);
    console.log('iPhone welcome, no seek loop, rejected launch, confirmed handoff, idle sheet and explicit Watch here passed');
  }
  {
    const x=await setup('webkit'),v=x.elements.video;
    let edge=v.currentTime+11;
    v.seekable={length:1,start:()=>0,end:()=>edge};
    x.elements.telemetry.open=true;
    for(let n=0;n<40;n++){edge+=1;v.currentTime+=1;v.emit('timeupdate');await x.pulse(1000);}
    assert.ok(edge-v.currentTime<=2.1);
    const rows=JSON.parse(decodeURIComponent(x.elements.saveStats.href.split(',')[1])).samples;
    assert.equal(rows.at(-1).jumps,1);
    console.log('Moving HLS recovered from 11 seconds to',edge-v.currentTime,'seconds behind seekable edge; export passed');
  }
  for(const type of ['css','reject','prefix']) {
    const {elements:e,window,document,stats}=await setup(type);
    await e.expand.onclick();
    assert.equal(e.stage.classList.contains('wide'),true);
    assert.equal(e.closeWide.hidden,false);
    e.turn.onclick();
    assert.equal(e.stage.classList.contains('turned'),true);
    window.emit('orientationchange');
    assert.equal(e.stage.classList.contains('turned'),false);
    e.turn.onclick();
    e.closeWide.onclick();
    assert.equal(e.stage.classList.contains('turned'),false);
    assert.equal(e.closeWide.hidden,true);
    assert.equal(document.body.classList.contains('watching'),false);
    assert.equal(e.video.paused,false);
    assert.equal(stats().resets,0);
    console.log(type, 'expanded, rotated and returned without a media reset');
  }
  for(const visibleFirst of [true,false]){
    const x=await setup('webkit',true);
    await x.elements.expand.onclick();
    const before=x.history.length;
    x.document.hidden=true;x.document.emit('visibilitychange');
    await x.pulse(1000);
    assert.ok(x.history.length>before,"keep polling during hidden native fullscreen");
    const show=()=>{x.document.hidden=false;x.document.emit('visibilitychange');};
    const exit=()=>x.elements.video.emit('webkitendfullscreen');
    if(visibleFirst){show();exit();}else{exit();show();}
    await settle();
    assert.equal(x.timers.size,1,'resume a single status poll after hidden fullscreen');
    await x.pulse(100);
    assert.ok(x.history.length>before);
    assert.equal(x.stats().resets,0);
  }
  const {elements:e,document,stats}=await setup('webkit',true);
  await e.expand.onclick();
  assert.equal(stats().nativeCount,1);
  document.hidden=true;document.emit('visibilitychange');
  document.hidden=false;document.emit('visibilitychange');
  assert.equal(stats().resets,0);
  e.video.pause();
  e.video.emit('webkitendfullscreen');
  await settle();
  assert.equal(e.video.paused,false);
  assert.equal(stats().plays,3);
  assert.equal(stats().resets,0);
  document.hidden=true;document.emit('visibilitychange');
  assert.equal(stats().resets,1);
  assert.equal(e.video.paused,true);
  console.log('native video path, autoplay gesture, native exit, resume and background cleanup passed');
}
main().catch(err=>{console.error(err);process.exitCode=1;});
