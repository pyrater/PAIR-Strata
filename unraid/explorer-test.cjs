// SPDX-License-Identifier: Apache-2.0
const fs=require('node:fs'),assert=require('node:assert/strict');
const html=fs.readFileSync('webui/index.html','utf8'),src=fs.readFileSync('webui/app.js','utf8');
const js=src.slice(src.indexOf('// Request Explorer start'),src.indexOf('// Request Explorer end'));
assert.ok(js.includes('/pair-ui/explorer/api/'));
assert.doesNotMatch(js,/innerHTML|insertAdjacentHTML|localStorage|sessionStorage|setInterval|eval\(/);
for(const [,id] of js.matchAll(/\$\('(ex\w+)'\)/g))assert.ok(html.includes('id='+id),'missing '+id);
assert.match(js,/confirm\(/);assert.match(js,/X-Pair-WebUI/);
console.log('PASS explorer DOM bindings and lazy, text-only rendering contract');
