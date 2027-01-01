// SPDX-License-Identifier: Apache-2.0
//
// Regression checks for the desktop pre-login overlay (src/electron/prelogin.ts)
// and its contract with the Go worker in windows/prelogin. Run from the windows
// directory: node prelogin-desktop-test.cjs
const fs = require('node:fs')
const vm = require('node:vm')
const os = require('node:os')
const path = require('node:path')
const assert = require('node:assert/strict')

const desktop = path.resolve(__dirname, 'desktop')
const ts = require(desktop + '/node_modules/typescript')
const source = fs.readFileSync(desktop + '/src/electron/prelogin.ts', 'utf8')
const js = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText

const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'pair-prelogin-'))
const mods = {
    electron: { app: { getPath: () => dir } },
    'node:fs': fs,
    'node:path': path,
}
function boot() {
    const api = {}
    vm.runInNewContext(js, { exports: api, setTimeout, require: (k) => mods[k] || require(k) })
    return api
}

// 1. Defaults: nothing on disk means disabled and no owner.
{
    const api = boot()
    assert.equal(api.isOptIn(), false, 'missing config must mean disabled')
    assert.equal(api.readOwner(), null, 'missing owner record must be null')
}

// 2. Opt-in switch round-trips through prelogin.json.
{
    const api = boot()
    api.setOptIn(true, 'test enable')
    const cfg = JSON.parse(fs.readFileSync(path.join(dir, 'prelogin.json'), 'utf8'))
    assert.equal(cfg.enabled, true)
    assert.equal(cfg.note, 'test enable')
    assert.equal(api.isOptIn(), true)
    assert.equal(fs.existsSync(path.join(dir, 'prelogin.json.tmp')), false, 'atomic write must not leave a temp file')
    api.setOptIn(false)
    assert.equal(JSON.parse(fs.readFileSync(path.join(dir, 'prelogin.json'), 'utf8')).enabled, false)
    assert.equal(api.isOptIn(), false)
}

// 3. Handoff request carries requestedAt (unix ms) and reason, matching the
// Go HandoffRequest shape.
{
    const api = boot()
    const before = Date.now()
    api.requestHandoff('desktop-starting')
    const req = JSON.parse(fs.readFileSync(path.join(dir, 'prelogin-handoff.json'), 'utf8'))
    assert.equal(typeof req.requestedAt, 'number')
    assert.ok(req.requestedAt >= before && req.requestedAt <= Date.now(), 'requestedAt must be now in unix ms')
    assert.equal(req.reason, 'desktop-starting')
}

// 4. Owner record parsing: valid record, malformed record, missing file.
{
    const api = boot()
    const now = Date.now()
    fs.writeFileSync(path.join(dir, 'prelogin-owner.json'), JSON.stringify({
        pid: 4242, host: 'test-host', phase: 'serving', startedAt: now - 60000, heartbeatAt: now,
    }))
    const rec = api.readOwner()
    assert.equal(rec.pid, 4242)
    assert.equal(rec.phase, 'serving')
    fs.writeFileSync(path.join(dir, 'prelogin-owner.json'), '{ not json')
    assert.equal(api.readOwner(), null, 'malformed owner record must be null')
    fs.writeFileSync(path.join(dir, 'prelogin-owner.json'), JSON.stringify({ phase: 'serving' }))
    assert.equal(api.readOwner(), null, 'owner record without pid must be null')
}

// 5. Operator command file matches the Go Command shape.
{
    const api = boot()
    api.writeCommand('off')
    const cmd = JSON.parse(fs.readFileSync(path.join(dir, 'prelogin-command.json'), 'utf8'))
    assert.equal(cmd.command, 'off')
    assert.equal(typeof cmd.at, 'number')
}

// 6. File names stay in sync with the Go worker (windows/prelogin/paths.go).
// Find the Go module by walking up from this directory so the test works both
// in a plain checkout (windows/prelogin) and in the CI preview tree
// (work/windows, where prepare.sh does not copy windows/prelogin).
{
    const api = boot()
    let dir = __dirname
    let goPath = ''
    for (let i = 0; i < 4; i++) {
        const cand = path.join(dir, 'windows', 'prelogin', 'paths.go')
        if (fs.existsSync(cand)) { goPath = cand; break }
        dir = path.dirname(dir)
    }
    assert.ok(goPath, 'windows/prelogin/paths.go not found from ' + __dirname)
    const go = fs.readFileSync(goPath, 'utf8')
    const goName = (name) => {
        const m = go.match(new RegExp(name + '\\s*=\\s*"([^"]+)"'))
        assert.ok(m, `paths.go must define ${name}`)
        return m[1]
    }
    assert.equal(api.OWNER_FILE, goName('OwnerFileName'))
    assert.equal(api.CONFIG_FILE, goName('ConfigFileName'))
    assert.equal(api.HANDOFF_FILE, goName('HandoffFileName'))
    assert.equal(api.COMMAND_FILE, goName('CommandFileName'))
    assert.equal(goName('IdleConfigFileName'), 'idle-engines.json', 'idle protections must reuse the desktop config')
}

async function launchTests() {
    const api = boot()
    const owner = path.join(dir, api.OWNER_FILE)
    const request = path.join(dir, api.HANDOFF_FILE)
    let launches = 0
    const supervisor = {
        start() { launches++ }, setLogLevel() {}, setOnBrokerCrash() {}, setOnReady() {},
        async waitUntilReady() {}
    }
    function load(file, extra = '') {
        const source = fs.readFileSync(desktop + '/src/electron/' + file + '.ts', 'utf8')
        const code = ts.transpileModule(source + extra, {
            compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 }
        }).outputText
        const exports = {}
        const stubs = {
            BrowserWindow: { getAllWindows: () => [] }, createStructuredLogger: () => ({info(){}, error(){}}),
            getModularSupervisor: () => supervisor, getModularLogLevel: () => 'info',
            ModularStartupTimeoutError: class extends Error {}, default: String, notifyBrokerStartupFailure() {}
        }
        vm.runInNewContext(code, { exports, process: { platform: 'win32' },
            require: k => k.endsWith('/prelogin') ? api : stubs })
        return exports
    }
    const tray = load('tray', '\nexport { trayManager }').trayManager
    tray.setupContextMenu = () => {}
    for (const checked of [true, false]) {
        tray.preloginMenuItem().click({ checked })
        assert.equal(api.isOptIn(), checked)
    }
    // An opted-out worker can still be draining. Bad JSON isn't clearance.
    fs.unlinkSync(request)
    await assert.rejects(api.awaitWorkerRelease(0), /not released/)
    const connector = load('connector/index')
    const launch = connector.initializeConnector()
    await new Promise(resolve => setTimeout(resolve, 15))
    assert.equal(launches, 0)
    assert.equal(JSON.parse(fs.readFileSync(request)).reason, 'desktop-starting')
    fs.unlinkSync(owner)
    await launch
    assert.equal(launches, 1)
    fs.unlinkSync(request)
    await load('connector/index').initializeConnector()
    assert.equal(launches, 2)
    assert.equal(fs.existsSync(request), false)
}
launchTests().then(() => console.log('prelogin-desktop-test: ok'))
    .finally(() => fs.rmSync(dir, { recursive: true, force: true }))