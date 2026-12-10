// TC-SEC-01 / SEC-04: pindai hasil build frontend untuk secret, token, URL internal, dan source map.
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";

const roots = [".next/static", ".next/standalone/.next/static"].filter((p) => { try { return statSync(p).isDirectory(); } catch { return false; } });
if (roots.length === 0) { console.error("Folder build tidak ditemukan. Jalankan `npm run build` dulu."); process.exit(2); }

const PATTERNS = [
  ["AWS access key", /AKIA[0-9A-Z]{16}/],
  ["private key", /-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----/],
  ["bearer/JWT", /eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}/],
  ["password/secret literal", /(?:password|passwd|secret|api[_-]?key|token)["']?\s*[:=]\s*["'][A-Za-z0-9+\/_\-]{16,}["']/i],
  ["URL internal", /https?:\/\/(?:localhost|127\.0\.0\.1|10\.\d+\.\d+\.\d+|192\.168\.\d+\.\d+|db:5432|api:8080)/],
  ["Cloudflare/Meta token", /(?:EAA[A-Za-z0-9]{40,}|cf-[A-Za-z0-9]{30,})/],
];
let findings = 0, files = 0;
(function walk(dir) {
  for (const n of readdirSync(dir)) {
    const p = join(dir, n), s = statSync(p);
    if (s.isDirectory()) { walk(p); continue; }
    files++;
    if (n.endsWith(".map")) { console.error(`SOURCE MAP ditemukan: ${p}`); findings++; continue; }
    if (!/\.(js|css|html|json|txt)$/.test(n)) continue;
    const txt = readFileSync(p, "utf8");
    for (const [name, re] of PATTERNS) if (re.test(txt)) { console.error(`TEMUAN [${name}] di ${p}`); findings++; }
  }
})(roots[0]);
console.log(`dipindai ${files} file; temuan: ${findings}`);
process.exit(findings ? 1 : 0);
