// Fabrique web/icons.js : tracés Lucide (ISC) et logos Simple Icons (CC0).
import fs from 'fs';
const [L, S] = process.argv.slice(2);
const lucide = `volume volume-1 volume-2 volume-x mic mic-off headphones speaker play pause skip-back skip-forward square repeat shuffle music disc-3 radio video video-off camera
scissors scissors-line-dashed copy clipboard-paste undo-2 redo-2 text-select search save printer trash-2 pencil file file-text file-plus folder folder-open download upload share-2 link external-link
monitor layout-grid panel-left-close panel-right-close activity lock unlock plane power moon sun wifi wifi-off bluetooth battery cpu hard-drive usb keyboard mouse terminal code bug git-branch database server cloud settings sliders-horizontal wrench
gamepad-2 joystick trophy swords rocket zap flame star heart smile ghost skull crown bell bell-off message-circle messages-square mail phone phone-off user users calendar clock timer alarm-clock map map-pin globe house building-2 shopping-cart credit-card euro calculator
bookmark tag flag eye eye-off image film tv mic-vocal podcast screen-share circle circle-dot plus minus check x arrow-left arrow-right arrow-up arrow-down chevron-left chevron-right maximize minimize app-window layers grid-3x3 list book book-open graduation-cap briefcase coffee pizza car bike leaf paw-print lightbulb thermometer key shield languages type hash at-sign palette brush wand-sparkles sparkles bot cctv log-out refresh-cw rewind fast-forward`.split(/\s+/);
const brands = 'discord spotify opera operagx steam claude obsstudio twitch youtube netflix firefox googlechrome github whatsapp telegram gmail epicgames rockstargames'.split(' ');
const o = {};
for (const n of lucide) {
  const p = `${L}/icons/${n}.svg`;
  if (!fs.existsSync(p)) { console.error('absente :', n); continue; }
  o[n] = fs.readFileSync(p, 'utf8').replace(/<!--.*?-->/gs, '').replace(/^[\s\S]*?<svg[\s\S]*?>/, '').replace('</svg>', '').replace(/\s+/g, ' ').replace(/> </g, '><').trim();
}
const b = {};
for (const n of brands) b[n] = fs.readFileSync(`${S}/icons/${n}.svg`, 'utf8').match(/ d="([^"]+)"/)[1];
fs.writeFileSync(new URL('../web/icons.js', import.meta.url), `/* Lucide (ISC, lucide.dev) + Simple Icons (CC0, simpleicons.org) */
var ICONS=${JSON.stringify(o)};
var BRANDS=${JSON.stringify(b)};
function iconSVG(n){
 if(n&&n.indexOf('si:')===0&&BRANDS[n.slice(3)])return '<svg viewBox="0 0 24 24" fill="currentColor"><path d="'+BRANDS[n.slice(3)]+'"/></svg>';
 return '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">'+(ICONS[n]||ICONS['app-window'])+'</svg>';
}
`);
