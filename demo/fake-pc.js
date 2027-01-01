/* Faux PC pour la démo : répond à la tablette comme le vrai programme, sans rien piloter. */
var SoftDeckNative={battery:function(){return'{"level":82,"charging":true}'},save:function(){},dim:function(){},lost:function(){}};
(function(){
 var deck=DEMO_DECK,socks=[],n=0,playing=true,run={};
 var st={vol:46,muted:false,hasMic:true,micMuted:false,mix:0,netOff:false,cpu:23,ram:58};
 var songs=[['Marée haute',0],['Dernier été',1]],song=1,len=[225000,198000],pos=83000,at=0;
 var say=function(m){parent.postMessage({sd:'log',m:m},'*')};
 var all=function(m){var s=JSON.stringify(m);socks.forEach(function(w){if(w.onmessage)w.onmessage({data:s})})};
 var clock=function(){return Date.now()-new Date().getTimezoneOffset()*60000};at=clock();
 /* fige la position avant un changement */
 function hold(p){var t=clock();pos=p>=0?p:playing?pos+t-at:pos;at=t}
 function state(){
  if(playing&&pos+clock()-at>=len[song]){song=1-song;hold(0)}
  n++;var w=function(a,b,k){return Math.max(1,Math.round(a+b*Math.sin(n/3+k)+b*.6*Math.sin(n*1.7+k)))};
  return Object.assign({t:'st'},st,{cpu:w(26,10,0),ram:58+n/14%3|0,run:run,media:{title:songs[song][0],artist:'Les Exemples',playing:playing,app:'spotify'},music:{title:songs[song][0],artist:'Les Exemples',playing:playing,app:'spotify'},prog:{p:pos,d:len[song],at:at},art:DEMO_COVERS[songs[song][1]],
   hw:{gpu:w(42,15,2),gpuT:w(61,2,1),cpuT:-1,vu:3.2,vt:8,ru:9.3,rt:16,down:w(2e6,9e5,1),up:180000,disks:[{n:'C:',f:412,t:931},{n:'D:',f:1240,t:1863},{n:'E:',f:88,t:465}]}});
 }
 function find(id){var r=null;deck.pages.forEach(function(p){p.keys.forEach(function(k){if(k&&k.id===id)r=k})});return r}
 function press(k,b){
  if(k.action.type==='music'){if(!b){say('Spotify s\'ouvre, ou revient devant');return}k={action:{type:'media',value:b}}}
  if(k.action.type==='media'&&(k.action.value==='next'||k.action.value==='prev')){song=1-song;hold(0)}
  var a=k.action,l=k.label||'cette touche';
  if(a.type==='volume'){st.vol=Math.max(0,Math.min(100,st.vol+(a.amount||4)));if(a.amount>0)st.muted=false;say('Volume à '+st.vol+' %')}
  else if(a.type==='mute'){st.muted=!st.muted;say(st.muted?'Le son est coupé':'Le son est remis')}
  else if(a.type==='mic'){st.micMuted=!st.micMuted;say(st.micMuted?'Le micro est coupé':'Le micro est remis')}
  else if(a.type==='media'){if(a.value==='play'){hold();playing=!playing}say(a.value==='play'?(playing?'La musique reprend':'La musique se met en pause'):a.value==='next'?'Piste suivante':'Piste précédente')}
  else if(a.type==='app'){run[k.id]=true;say(l+' s\'ouvre, ou revient devant')}
  else if(a.type==='airplane'){st.netOff=!st.netOff;say(st.netOff?'Le réseau du PC est coupé':'Le réseau du PC revient')}
  else if(a.type==='lock')say('Le PC se verrouille');
  else if(a.type==='sleep')say('Le PC se met en veille');
  else if(a.type==='keys')say(l+' : le PC reçoit '+a.value);
  else if(a.type==='url')say('Le navigateur ouvre '+a.value);
  else if(a.type==='text')say('Le PC écrit « '+a.value+' »');
  else say(l);
 }
 window.WebSocket=function(){
  var w=this;w.readyState=0;
  setTimeout(function(){w.readyState=1;socks.push(w);if(w.onopen)w.onopen();
   var t=new Date();w.onmessage({data:JSON.stringify({t:'hello',id:'demo',name:'Démo',build:'demo',port:8787,lan:[],usb:true,now:Date.now()-t.getTimezoneOffset()*60000})});
   w.onmessage({data:JSON.stringify({t:'deck',deck:deck,auto:{}})});w.onmessage({data:JSON.stringify(state())})},60);
  w.close=function(){socks=socks.filter(function(x){return x!==w});w.readyState=3};
  w.send=function(s){var m=JSON.parse(s),k;
   if(m.t==='ping'){setTimeout(function(){if(w.onmessage)w.onmessage({data:JSON.stringify({t:'pong',n:m.n})})},2);return}
   k=m.k&&find(m.k);if(!k)return;
   if(m.t==='press')press(k,m.a);
   if(m.t==='set'){if(k.action.type==='mix'){st.mix=m.v;say(m.v===0?'Discord et les jeux sont équilibrés':m.v<0?'Les jeux baissent à '+(100+m.v)+' %':'Discord baisse à '+(100-m.v)+' %')}else{st.vol=m.v;say('Volume à '+m.v+' %')}}
   setTimeout(function(){all(state())},15)};
 };
 setInterval(function(){all(state())},1500);
 addEventListener('message',function(e){if(e.source===parent&&e.data&&e.data.sd==='deck'){deck=e.data.deck;all({t:'deck',deck:deck,auto:{}})}});
 parent.postMessage({sd:'ready'},'*');
})();
