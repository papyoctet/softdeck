/* Fausse API pour l'éditeur de la démo : garde les touches en mémoire et prévient la page. */
{
 let deck=DEMO_DECK,got;const first=new Promise(r=>got=r);
 const ok=v=>new Response(JSON.stringify(v),{headers:{'Content-Type':'application/json'}}),no=m=>new Response(JSON.stringify({error:m}),{status:400});
 const apps=['7-Zip','Bloc-notes','Calculatrice','Claude','Discord','Explorateur de fichiers','Firefox','OBS Studio','Opera','Paint','Paramètres','Spotify','Steam','Visual Studio Code'].map(n=>({name:n,id:n}));
 window.fetch=async(u,o)=>{
  const p=u.replace('/api/','');
  if(p==='deck'&&!o.method){await Promise.race([first,new Promise(r=>setTimeout(r,600))]);return ok({deck,auto:{},defaults:DEMO_DECK,windows:true})}
  if(p==='deck'){deck=JSON.parse(o.body);parent.postMessage({sd:'deck',deck},'*');return ok({deck})}
  if(p==='status')return ok({clients:[{name:'Tablette',ip:'',usb:true,bat:82}],pending:[],usb:{state:'ready',detail:'',devices:1},lan:['192.168.1.20'],port:8787,name:'Démo',autostart:true,netOff:false});
  if(p==='apps')return ok({apps,windows:[]});
  if(p==='test')return ok({ok:true});
  return no('Pas disponible dans la démo');
 };
 HTMLAnchorElement.prototype.click=function(){msg("L'export marche seulement dans le vrai programme")};
 addEventListener('message',e=>{if(e.source===parent&&e.data&&e.data.sd==='deck'){deck=e.data.deck;got()}});
 parent.postMessage({sd:'ready'},'*');
}
