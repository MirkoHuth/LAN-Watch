// Erzeugt oui.txt.gz aus dem npm-Paket "oui-data" (IEEE-Verzeichnis, BSD-2).
// Aufruf: node tools/oui.mjs <Pfad zu index.json>
import fs from 'node:fs';import zlib from 'node:zlib';
const d=JSON.parse(fs.readFileSync(process.argv[2],'utf8'));
const legal=/[\s,.(]+(co\.?,?\s*ltd|co\.?,?\s*limited|corporation|corporate|corp|incorporated|inc|limited|ltd|gmbh(\s*&\s*co\.?\s*kg)?|ag|kg|llc|s\.?a\.?s?|b\.?v|n\.?v|s\.?r\.?l|s\.?p\.?a|oy|ab|a\/s|plc|pte|pty|k\.?k|co|company|international|technologies|technology|electronics|communications?)\.?\)?$/i;
const clean=s=>{s=s.split('\n')[0].replace(/\s+/g,' ').trim();for(let i=0;i<5;i++){const n=s.replace(legal,'').replace(/[\s,.&]+$/,'');if(n.length<2||n===s)break;s=n}
  if(s===s.toUpperCase()&&s.length>5)s=s.toLowerCase().replace(/(^|[\s-])\w/g,c=>c.toUpperCase());return s};
const out=Object.keys(d).sort().map(k=>k+' '+clean(d[k]));
fs.writeFileSync('oui.txt.gz',zlib.gzipSync(out.join('\n'),{level:9}));console.log(out.length,fs.statSync('oui.txt.gz').size);
