const C=require('/root/a4/app3/ui/codec.js'),fs=require('fs'),assert=require('assert');
const U='/mnt/user-data/uploads/FlydigiSpaceStation/config/';
const rd=f=>JSON.parse(fs.readFileSync(U+f,'utf8').replace(/^\uFEFF/,''));
const img=()=>{const b=new Uint8Array(790).map((_,i)=>i*7&255);b[0]=0;b[1]=3;return b},led=()=>new Uint8Array(500);
for(const o of [rd('share/k2/Main.fdg'),...rd('localConfig/device_k2/FC_63_91_54/my.fdg')]){const b=img(),l=led(),z=b.slice();C.fromFdg(o,b,l);
 const t=C.trig(b,0),a=o.Config.TriggerMapping.LeftTrigger.AutoTrigger;assert.equal(t.mode,a.Mode);assert.deepEqual(t.p,a.MixedParams.slice(0,5));
 const m=C.motor(b),M=o.Config.Basic.Motor;assert.deepEqual([m.min[0],m.max[1],m.scale,m.on],[M.LeftMotor.Min,M.RightMotor.Max,M.RightMotor.Scale,M.MainSwitch]);
 assert.deepEqual(C.key(b,18),{type:'pad',to:15});assert.deepEqual(C.key(b,4),{type:'self'});assert.equal(C.light(l).mode,4);assert.equal(C.light(l).colors.length,1);assert.equal(C.name(b),o.Name.replace(/\uffff/g,''));
 for(const[f,t]of[[0,13],[154,185],[225,230],[768,770],[786,790]])assert.deepEqual(b.slice(f,t),z.slice(f,t),'чужие байты '+f);
 // повторная запись прочитанного ничего не меняет
 const c=b.slice();for(let i=0;i<32;i++)C.setKey(c,i,C.key(c,i));[0,1].forEach(s=>{C.setStick(c,s,C.stick(c,s));C.setStroke(c,s,C.stroke(c,s));C.setTrig(c,s,C.trig(c,s))});C.setMotor(c,C.motor(c));C.setGyro(c,C.gyro(c));C.setMacros(c,C.macros(c));C.setName(c,C.name(c));assert.deepEqual(c,b)}
const b=img(),L=[{key:18,how:1,steps:[{t:100,btn:4,down:0},{t:0,btn:4,down:1}]},{key:19,how:3,steps:Array.from({length:64},(_,i)=>({t:i*50,btn:5,down:i+1&1}))}];
C.setMacros(b,L);assert.deepEqual([...b.slice(230,248)],[2,0,3,0,0,0,18,2,0,1,0,0,4,1,10,0,4,0]);const r=C.macros(b);assert.equal(r[1].steps[63].t,3150);assert.equal(r[0].steps[0].down,1);
assert.throws(()=>C.setMacros(b,[...L,{key:20,how:1,steps:L[1].steps}]),/128/);
const l=led();C.setLight(l,{mode:2,time:15,bright:50,colors:['#ff0000','#00ff00'],lamps:[]});assert.deepEqual([l[4],C.light(l).colors],[3,['#ff0000','#00ff00']]);
C.setLight(l,{mode:5,time:1,bright:9,colors:['#333333'],lamps:['#336699','#330000','#003300','#33cc99']},true);assert.deepEqual(C.light(l).lamps[3],'#33cc99');
C.setLight(l,{mode:4,time:15,bright:6,colors:['#00ccff'],lamps:[]});assert.equal(C.light(l).lamps[1],'#00a3cc');assert.equal(l[22],100);
console.log('codec ok');
