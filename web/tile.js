/* Dessin d'une touche, partagé par la tablette et l'éditeur. ES2015 seulement. */
function rgb(h){var m=/^#?([0-9a-f]{6})$/i.exec(h||'');var n=parseInt(m?m[1]:'8fa3c4',16);return[n>>16,n>>8&255,n&255]}
function tint(el,h){
 var c=rgb(h),a=function(o){return'rgba('+c.join(',')+','+o+')'};
 el.style.setProperty('--c','rgb('+c.join(',')+')');
 el.style.setProperty('--c2',a(.3));el.style.setProperty('--c4',a(.75));
 el.style.setProperty('--cd','rgb('+c.map(function(x){return Math.round(x*.58)}).join(',')+')');
}
function setIcon(el,name,k,deck,auto){
 var src=null,ic=name||'app-window';
 if(ic.indexOf('img:')===0)src=deck.imgs&&deck.imgs[ic.slice(4)];
 else if(ic==='app')src=auto&&auto[k.id];
 if(el._n===ic+(src||''))return;
 el._n=ic+(src||'');
 el.textContent='';
 if(src&&/^data:image\//.test(src)){var i=new Image();i.src=src;i.alt='';i.draggable=false;el.appendChild(i)}
 else el.innerHTML=iconSVG(ic==='app'||ic.indexOf('img:')===0?'app-window':ic);
}
var RING=2*Math.PI*20;
/* Place les touches ; une grande touche rétrécit plutôt que d'en recouvrir une autre. */
function place(keys,cols,rows){
 var n=cols*rows,busy=[],out=[],i;
 for(i=0;i<n;i++)busy[i]=!!keys[i];
 var free=function(at,w,h){for(var y=0;y<h;y++)for(var x=0;x<w;x++)if((x||y)&&busy[at+y*cols+x])return false;return true};
 for(i=0;i<n;i++){
  var k=keys[i];if(!k)continue;
  var c=i%cols,w=Math.min(k.w||1,cols-c),h=Math.min(k.h||1,rows-(i-c)/cols);
  while(w*h>1&&!free(i,w,h)){if(w>=h)w--;else h--}
  for(var y=0;y<h;y++)for(var x=0;x<w;x++)busy[i+y*cols+x]=true;
  out.push({i:i,k:k,w:w,h:h});
 }
 for(i=0;i<n;i++)if(!busy[i])out.push({i:i,k:null,w:1,h:1});
 return out;
}
function put(d,p,cols){
 d.style.gridColumn=(p.i%cols+1)+' / span '+p.w;d.style.gridRow=(Math.floor(p.i/cols)+1)+' / span '+p.h;
 if(d._k&&d._k.action.type==='music'){d.classList.toggle('row',p.w>p.h);d.style.setProperty('--mw',100*p.h/p.w+'%');d.classList.toggle('one',p.w<2);d.classList.toggle('big',p.h>1)}
 if(d._k&&d._k.action.type==='stat'){d.classList.toggle('flat',p.h<2);d.classList.toggle('tiny',p.h<2&&p.w<2);d.classList.toggle('slim',p.w<2)}
}
function isSlider(k){return k.action.type==='mix'||k.action.type==='level'}
function makeStat(d,k){
 d.className='k stat';
 var g=k.action.value==='disk'?'<div class="dk"></div>':'<svg class="gr" viewBox="0 0 39 100" preserveAspectRatio="none"><path class="a"/><path class="l"/></svg>';
 // Ce qui bouge a son propre calque : le fond, coûteux à dessiner, ne l'est qu'une fois.
 d.innerHTML=k.action.value==='disk'?'<div class="f"><div class="sl"></div><div class="sv"></div><div class="ss"></div>'+g+'</div>':'<div class="f"><div class="sl"></div></div><div class="dy"><div class="sv"></div><div class="ss"></div>'+g+'</div>';
 d._k=k;tint(d,k.color);d.querySelector('.sl').textContent=k.label;
 d._sv=d.querySelector('.sv');d._ss=d.querySelector('.ss');d._a=d.querySelector('.a');d._l=d.querySelector('.l');d._dk=d.querySelector('.dk');if(d._dk)d.className+=' disks';
 return d;
}
function makeSlider(d,k){
 var mix=k.action.type==='mix';
 d.className='k slide '+(mix?'mix':'level');
 d.innerHTML='<div class="f"><div class="lb"></div><div class="end g">'+iconSVG(mix?'si:discord':'volume-2')+'</div>'+(mix?'<div class="end d">'+iconSVG('gamepad-2')+'</div>':'')+
  '<div class="tr"><div class="rail">'+(mix?'<i class="neg"></i><i class="pos"></i>':'<i class="pos"></i>')+'</div>'+(mix?'<div class="mid"></div>':'')+'<div class="th"><i></i></div></div></div>';
 d._k=k;d._lb=d.querySelector('.lb');d._tr=d.querySelector('.tr');d._th=d.querySelector('.th');d._p=d.querySelector('.pos');d._m=d.querySelector('.neg');
 tint(d,k.color);return d;
}
/* v : -100…100 pour le mixage, 0…100 pour un volume */
function paintSlider(d,v){
 var mix=!!d._m,pct=mix?(v+100)/2:v;
 d._th.style.transform='translateX('+pct+'%)';
 if(mix){d._m.style.transform='scaleX('+Math.max(0,-v)/100+')';d._p.style.transform='scaleX('+Math.max(0,v)/100+')'}
 else d._p.style.transform='scaleX('+v/100+')';
 var t=mix?(v===0?'Équilibré':'Discord '+(v>0?100-v:100)+' %   ·   Jeux '+(v<0?100+v:100)+' %'):(d._k.label||'Volume')+' '+v+' %';
 if(d._lb.textContent!==t)d._lb.textContent=t;
}
/* Position du doigt → valeur, avec un cran au centre du mixage */
function slideValue(d,x){
 var r=d._tr.getBoundingClientRect(),p=Math.max(0,Math.min(1,(x-r.left)/r.width));
 if(!d._m)return Math.round(p*100);
 var v=Math.round(p*200-100);return Math.abs(v)<8?0:v;
}
/* Historique des mesures : une valeur toutes les 1,5 s, 40 gardées */
var samples={cpu:[],gpu:[],ram:[],net:[]};
function sample(st){
 var h=st.hw||{},v={cpu:st.cpu||0,gpu:h.gpu>0?h.gpu:0,ram:st.ram||0,net:(h.down||0)+(h.up||0)};
 for(var n in samples){samples[n].push(v[n]);if(samples[n].length>40)samples[n].shift()}
}
function fr(n,d){return(d?n.toFixed(d):String(Math.round(n))).replace('.',',')}
function speed(b){return b>=1e6?fr(b/1e6,b<1e7?1:0)+' Mo/s':fr(b/1e3)+' Ko/s'}
function size(g){return g>=1000?fr(g/1000,g<10000?1:0)+' To':fr(g)+' Go'}
/* Tous les disques du poste, sur une ou deux colonnes selon leur nombre */
function paintDisks(d,l){
 var sig=JSON.stringify(l);if(d._sig===sig)return;d._sig=sig;
 var box=d._dk,per=d.classList.contains('flat')?3:7,cols=l.length>per&&!d.classList.contains('slim')?2:1,rows=Math.max(1,Math.ceil(l.length/cols));
 box.textContent='';
 if(!l.length){box.textContent='—';return}
 l.forEach(function(x){
  var r=document.createElement('div'),n=document.createElement('b'),b=document.createElement('span'),i=document.createElement('i'),t=document.createElement('em');
  r.className='dr'+(x.f/x.t<.05?' low':'');r.style.width=100/cols+'%';r.style.height=Math.min(100/rows,rows<3&&per>3?20:34)+'%';
  if(rows>per)r.style.fontSize=Math.max(.5,per/rows)+'em';
  n.textContent=x.n;i.style.transform='scaleX('+(1-x.f/x.t)+')';t.textContent=size(x.f);
  b.appendChild(i);r.appendChild(n);r.appendChild(b);r.appendChild(t);box.appendChild(r);
 });
}
function paintStat(d,st){
 var h=st.hw||{},t=d._k.action.value,v='—',s='',hot=false,join=function(a){return a.filter(Boolean).join(' · ')};
 if(t==='cpu'){v=(st.cpu||0)+' %';s=h.cpuT>0?h.cpuT+' °C':'';hot=st.cpu>=95||h.cpuT>=90}
 else if(t==='gpu'){if(h.gpu>=0){v=h.gpu+' %';s=join([h.gpuT>0&&h.gpuT+' °C',h.vt>0&&fr(h.vu,1)+' / '+fr(h.vt)+' Go'])}else s='non détecté';hot=h.gpuT>=87}
 else if(t==='ram'){v=(st.ram||0)+' %';s=h.rt?fr(h.ru,1)+' / '+fr(h.rt)+' Go':'';hot=st.ram>=93}
 else if(t==='net'){v=speed(h.down||0);s='envoi '+speed(h.up||0)}
 else if(t==='disk'){paintDisks(d,h.disks||[]);return}
 if(d._sv.textContent!==v)d._sv.textContent=v;if(d._ss.textContent!==s)d._ss.textContent=s;
 d.classList.toggle('alert',!!hot);
 var a=samples[t];if(!d._l||!a||a.length<2)return;
 var top=t==='net'?Math.max.apply(0,a.concat(1e5))*1.15:100,p='';
 for(var i=0;i<a.length;i++)p+=(i?'L':'M')+(40-a.length+i)+' '+(97-a[i]/top*92).toFixed(1);
 d._l.setAttribute('d',p);d._a.setAttribute('d',p+'V100H'+(40-a.length)+'Z');
}
/* Musique : pochette, titre et trois boutons */
function makeMusic(d,k){
 var b=function(a,ic,t){return'<div class="mb '+a+'" data-a="'+a+'" title="'+t+'">'+iconSVG(ic)+'</div>'};
 d.className='k music';
 d.innerHTML='<div class="f"><div class="cv"><div class="ph">'+iconSVG(k.icon||'si:spotify')+'</div><img alt="" draggable="false"></div><div class="mi"><div class="mt"></div><div class="ma"></div><div class="mp"><span class="t1"></span><div class="pb"><i></i></div><span class="t2"></span></div><div class="mc">'+b('prev','skip-back','Précédent')+b('play','play','Lecture ou pause')+b('next','skip-forward','Suivant')+'</div></div></div>';
 d._k=k;tint(d,k.color);d._img=d.querySelector('img');d._mt=d.querySelector('.mt');d._ma=d.querySelector('.ma');d._pl=d.querySelector('.play');d._pb=d.querySelector('.pb i');d._t1=d.querySelector('.t1');d._t2=d.querySelector('.t2');
 d._img.onload=function(){d.classList.add('art')};
 return d;
}
function mmss(ms){var s=Math.floor(ms/1000),h=Math.floor(s/3600),m=Math.floor(s/60)%60,z=function(n){return(n<10?'0':'')+n};return(h?h+':'+z(m):m)+':'+z(s%60)}
/* Avancement : le PC donne un repère, la tablette compte entre deux. */
function paintProgress(d,st){
 var g=st.prog||{},has=g.d>0,p=g.p||0;
 d.classList.toggle('noprog',!has);if(!has)return;
 if(st.music&&st.music.playing&&g.at)p+=Date.now()+(st.shift||0)-g.at;
 p=Math.max(0,Math.min(g.d,p));
 var a=mmss(p),b=mmss(g.d);
 if(d._t1.textContent===a&&d._t2.textContent===b)return; // une fois par seconde suffit
 d._t1.textContent=a;d._t2.textContent=b;
 d._pb.style.transform='scaleX('+(p/g.d).toFixed(4)+')';
}
function paintMusic(d,st){
 paintProgress(d,st);
 var m=st.music||{},open=!!m.app,a=st.art||'',t=m.title||d._k.label||'Spotify',s=m.title?m.artist||'':open?'En pause':'Appuie pour ouvrir';
 if(d._mt.textContent!==t)d._mt.textContent=t;if(d._ma.textContent!==s)d._ma.textContent=s;
 d.classList.toggle('shut',!open);
 var ic=m.playing?'pause':'play';if(d._ic1!==ic){d._ic1=ic;d._pl.innerHTML=iconSVG(ic)}
 if(!/^data:image\//.test(a))a='';
 if(d._art!==a){d._art=a;if(a)d._img.src=a;else{d.classList.remove('art');d._img.removeAttribute('src')}}
}
function makeTile(k,deck,auto){
 var d=document.createElement('div');
 if(!k){d.className='k none';return d}
 if(k.action.type==='music')return makeMusic(d,k);
 if(k.action.type==='stat')return makeStat(d,k);
 if(isSlider(k))return makeSlider(d,k);
 d.className='k'+(k.label?'':' nolab')+(k.action.type==='mute'?' has-ring':'');
 var ring=k.action.type==='mute'?'<div class="ring"><svg viewBox="0 0 48 48"><circle cx="24" cy="24" r="20"/><circle class="v" cx="24" cy="24" r="20" stroke-dasharray="'+RING+'" stroke-dashoffset="'+RING+'"/></svg></div>':'';
 d.innerHTML='<div class="f">'+ring+'<div class="ic"></div><div class="lb"></div><div class="led"></div><div class="hit"></div></div>';
 d._k=k;d._ic=d.querySelector('.ic');d._lb=d.querySelector('.lb');d._v=d.querySelector('.v');
 tint(d,k.color);d._lb.textContent=k.label;
 setIcon(d._ic,k.icon,k,deck,auto);
 return d;
}
/* Met la touche en accord avec l'état réel du PC. */
function paint(d,st,deck,auto){
 var k=d._k;if(!k)return;
 if(k.action.type==='stat'){paintStat(d,st);return}
 if(k.action.type==='music'){paintMusic(d,st);return}
 if(isSlider(k)){if(!d._hold)paintSlider(d,k.action.type==='mix'?st.mix||0:Math.max(0,Math.min(100,st.vol||0)));return}
 var t=k.action.type,alert=false,off=false,icon=k.icon,label=k.label;
 if(t==='mute'){
  var v=st.vol>=0?st.vol:0;
  d._v.style.strokeDashoffset=RING*(1-v/100);d._v.style.opacity=v?1:0;
  alert=!!st.muted;if(alert)icon='volume-x';
  if(st.vol>=0&&label)label=alert?'Son coupé':label+' '+v+' %';
 }else if(t==='mic'){
  off=st.hasMic===false;alert=!off&&!!st.micMuted;
  if(alert){icon='mic-off';if(label)label='Micro coupé'}
 }else if(t==='airplane'){alert=!!st.netOff}
 else if(t==='media'&&k.action.value==='play'&&st.media&&st.media.playing){if(icon==='play')icon='pause';if(label==='Lecture')label='Pause'}
 d.classList.toggle('alert',alert);d.classList.toggle('off',off);
 d.classList.toggle('run',!!(st.run&&st.run[k.id]));
 if(d._lb.textContent!==label)d._lb.textContent=label;
 setIcon(d._ic,icon,k,deck,auto);
}
/* Dimensionne grille, arrondis et texte selon la place réelle. */
function sizeGrid(g,cols,rows,w,h){
 var gap=Math.max(6,Math.round(Math.min(w/cols,h/rows)*.075)),cell=Math.min((w-gap*(cols-1))/cols,(h-gap*(rows-1))/rows);
 g.style.gridTemplateColumns='repeat('+cols+',minmax(0,1fr))';g.style.gridTemplateRows='repeat('+rows+',minmax(0,1fr))';
 g.style.gridGap=gap+'px';
 g.style.setProperty('--r',Math.round(cell*.17)+'px');
 g.style.setProperty('--cell',Math.round(cell)+'px');
 g.style.setProperty('--fs',Math.max(11,Math.round(cell*.125*10)/10)+'px');
 return gap;
}
