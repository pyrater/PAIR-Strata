// SPDX-License-Identifier: Apache-2.0
// Local Windows GUI extension. No backend or remote-node policy changes.
import { randomUUID } from 'node:crypto'
import { hostname } from 'node:os'
import { app, ipcMain, powerMonitor, type MenuItemConstructorOptions as Item } from 'electron'
import { execFile, spawn } from 'node:child_process'
import { join } from 'node:path'
import { readFileSync, writeFileSync, renameSync } from 'node:fs'
import { getModularSupervisor } from './service-bridge/modular-supervisor'
import { getModularBridgeState } from './service-bridge/modular-state'
import { EngineManagerNames } from '@/shared/constants/engines'

// Restore persisted companion entries before the controller starts.
const known: string[] = Array.from(new Set([...Object.values(EngineManagerNames), 'basalt']))
const delays = [1, 5, 10, 15, 30]
const memoryLimits = [128, 256, 512, 768, 1024, 1536, 2048, 3072, 4096]
const limits = [5, 10, 15, 25, 50, 75]
type Status = {
    manual_off?: boolean
    user_service?: boolean
    port?: number
    engine: string
    running: boolean
    enabled: boolean
    starting?: boolean
    healthy?: boolean
    installed: boolean
    awaiting_model?: boolean
}
type Snapshot = {
    running: boolean
    adopted: boolean
    settings?: { serverPort: number }
    external?: { preset?: string; port?: number }
    phase: string
}
type Reading = {
    Pid: number
    Path: string
    Name: string
    GPU: number
    MiB: number
    MemoryIgnored?: boolean
    Ignored: string
}
type Policy = { ports: Record<string, number>; exclude: string[] }
let processes: Reading[] = [],
    ports: Record<string, number> = {},
    checkedPorts = 0,
    highSamples = 0,
    previousSample = 0
let session = ''
let inputReset = -1
let observedOff = false
let telemetry = {
    session: '',
    mode: 'off',
    remaining: 0,
    total: 0,
    trigger: 'none',
    gpu: -1,
    mib: -1,
    limit: 0,
    threshold: 0
}
let lastSent = '',
    resetBy = 'none'
function clock(sec: number) {
    return Math.floor(sec / 60) + ':' + String(sec % 60).padStart(2, '0')
}
type DisplayState = 'on' | 'off' | 'unknown'
let displayState: DisplayState = 'unknown'
let resumeUntilSleep = false
function displayLabel() {
    if (displayState === 'unknown') return 'Waiting for display status'
    if (displayState === 'off') return 'Display asleep'
    return resumeUntilSleep ? 'Resumed until next display sleep' : 'Display on'
}
function displayBlocks() {
    if (!cfg.display || resumeUntilSleep) return false
    // A missing report must never wake a paused worker.
    return displayState === 'on' || (displayState === 'unknown' && (held || !!cfg.paused.length))
}

// One subscription per desktop. Closing stdin also releases the helper if PAIR exits.
let watcher: ReturnType<typeof spawn> | undefined
let retryDisplayAt = 0
function stopDisplay() {
    const child = watcher
    watcher = undefined
    child?.stdin?.end()
    displayState = 'unknown'
    retryDisplayAt = 0
}
function watchDisplay() {
    if (watcher || Date.now() < retryDisplayAt) return
    retryDisplayAt = Date.now() + 15000
    const child = spawn(join(process.resourcesPath, 'pair-display.exe'), [], {
        windowsHide: true, stdio: ['pipe','pipe','ignore']
    })
    watcher = child
    const lost = () => {
        if (watcher !== child) return
        watcher = undefined
        child.stdin?.end()
        displayState = 'unknown'
        retryDisplayAt = Date.now() + 15000
        epoch++
        if (!closed) void tick()
    }
    child.on('error', lost)
    child.on('close', lost)
    child.stdin?.on('error', lost)
    let buffer = ''
    child.stdout?.setEncoding('utf8')
    child.stdout?.on('data', (chunk: string) => {
        if (watcher !== child || closed || !cfg.display) return
        const lines = (buffer + chunk).split('\n')
        buffer = lines.pop() || ''
        for (const line of lines) {
            const value = line.trim()
            displayState = value === 'on' || value === 'off' ? value : 'unknown'
            if (displayState === 'off') resumeUntilSleep = false
        }
        if (lines.length) {
            epoch++
            void tick()
        }
    })
}

function progress() {
    if (cfg.display && !cfg.manual) return displayLabel()
    if (telemetry.mode === 'idle')
        return (
            'Resume in ' +
            clock(telemetry.remaining) +
            ' · ' +
            clock(telemetry.total - telemetry.remaining) +
            ' / ' +
            clock(telemetry.total)
        )
    if (telemetry.mode === 'unknown') return 'Waiting for GPU readings'
    if (telemetry.mode === 'manual') return 'Manual pause'
    if (telemetry.mode === 'busy') return 'Busy · ' + telemetry.trigger
    return ''
}
function processMenu(): Item[] {
    const items: Item[] = processes.slice(0, 25).map(p => ({
        label:
            p.Name +
            ' (' +
            p.Pid +
            ') · ' +
            p.GPU.toFixed(1) +
            '% · ' +
            Math.round(p.MiB) +
            ' MiB' +
            (p.Ignored ? ' · ' + p.Ignored : p.MemoryIgnored ? ' · VRAM ignored' : ''),
        enabled: !!p.Path && !p.Ignored && cfg.exclude.length < 32,
        submenu: [
            {
                label: 'Exclude ' + p.Path,
                click: () => configure({ exclude: [...new Set([...cfg.exclude, p.Path])] })
            }
        ]
    }))
    if (!items.length) items.push({ label: 'No GPU processes reported', enabled: false })
    if (cfg.exclude.length)
        items.push(
            { type: 'separator' },
            ...cfg.exclude.map(path => ({
                label: 'Remove exclusion · ' + path,
                click: () => configure({ exclude: cfg.exclude.filter(p => p !== path) })
            }))
        )
    return items
}
async function policy(): Promise<Policy> {
    if (getModularSupervisor().ready && Date.now() - checkedPorts >= 10000) {
        checkedPorts = Date.now()
        try {
            const list = await call<{ engines: Status[] }>('get-installed', undefined, 2500)
            ports = Object.fromEntries(Object.entries(ports).filter(([k]) => pending.has(k)))
            for (const e of list.engines)
                if (
                    (e.engine === 'strata' || e.engine === 'ollama') &&
                    on(e) &&
                    e.port &&
                    e.enabled
                )
                    ports[e.engine] = e.port
        } catch {
            ports = {}
        }
    }
    if(basalt?.info().enabled)ports.basalt=17836;else delete ports.basalt
    return { ports, exclude: cfg.exclude }
}
type Config = {
    display: boolean
    exclude: string[]
    manual: boolean
    vram: boolean
    mib: number
    input: boolean
    gpu: boolean
    minutes: number
    limit: number
    paused: string[]
}
const path = () => join(app.getPath('userData'), 'idle-engines.json')
const cfg: Config = {
    display: false,
    exclude:
        process.platform === 'win32' && hostname().toLowerCase() === 'joegaming'
            ? [
                  String.raw`C:\Program Files (x86)\Steam\steamapps\common\wallpaper_engine\bin\webwallpaper64.exe`
              ]
            : [],
    manual: false,
    vram: true,
    mib: 256,
    input: false,
    gpu: true,
    minutes: 5,
    limit: 10,
    paused: []
}
let refresh = () => {},
    timer: ReturnType<typeof setInterval> | undefined,
    closed = false,
    checking = false
let memory = 'Inactive'
let reason = 'Off',
    fault = '',
    gpu = 'Inactive',
    lastBusy = 0,
    epoch = 0,
    signature = ''
type Phase = 'ready' | 'draining' | 'paused' | 'resuming'
type Reply = { resume?: boolean; active: number; blocked: boolean; states?: Record<string, string> }
let held = false,
    phase: Phase = 'ready',
    lastLink = 0,
    lastCause = 'idle',
    cause = 'idle',
    needHealth = false
let listAt = 0,
    listRequest: Promise<Record<string, string>> | undefined
function link(state: Phase | 'list', why = 'idle') {
    return new Promise<Reply>((resolve, reject) => {
        execFile(
            join(process.resourcesPath, 'pair-worker-link.exe'),
            [join(app.getPath('userData'), 'cluster'), state, why, JSON.stringify({...telemetry,session})],
            { timeout: 7000, windowsHide: true, encoding: 'utf8' },
            (err, out) => {
                try {
                    if (err) throw err
                    const a = JSON.parse(out)
                    if (
                        a.protocol !== 'icarus-pause-1' ||
                        !Number.isSafeInteger(a.active) ||
                        a.active < 0 ||
                        a.blocked !== (state !== 'ready' && state !== 'list')
                    )
                        throw Error('invalid response')
                    resolve(a)
                } catch {
                    reject(Error('Icarus did not confirm'))
                }
            }
        )
    })
}
function badges() {
    if (!listRequest || Date.now() - listAt > 4000) {
        listAt = Date.now()
        listRequest = link('list')
            .then(a => a.states || {})
            .catch(() => ({}))
    }
    return listRequest
}
async function announce(state: Phase, why: string) {
    if (state !== 'ready') held = true
    if(state==='paused') observedOff=cfg.paused.includes('strata')
    if(state==='paused' && !session) session=randomUUID()
    if(state!=='paused') session=''
    const ack = await link(state, why)
    held = state !== 'ready'
    phase = state
    lastLink = Date.now()
    lastCause = why
    listAt = 0
    if(state==='paused' && ack.resume && !closed && !pending.size) {
      resumeNow()
      return 0
    }
    return ack.active
}

const pending = new Map<string, string>(),
    retry = new Map<string, number>()
function save() {
    const temp = path() + '.tmp'
    writeFileSync(temp, JSON.stringify({ ...cfg, resourceDefaults: 1 }, null, 2))
    renameSync(temp, path())
}
function loadIdleSettings() {
    try {
        const f = JSON.parse(readFileSync(path(), 'utf8'))
        // Only migrate the full old factory profile. Later opt-outs carry a marker.
        if (
            f.resourceDefaults === undefined &&
            f.display !== true &&
            f.gpu === false &&
            f.vram === false &&
            f.input === false &&
            f.manual === false &&
            f.minutes === 5 &&
            f.mib === 512 &&
            f.limit === 25 &&
            Array.isArray(f.paused) &&
            !f.paused.length
        ) {
            save()
            return
        }

        if (Array.isArray(f.exclude))
            cfg.exclude = f.exclude
                .filter((v: unknown) => typeof v === 'string' && v.length > 0 && v.length <= 512)
                .slice(0, 32)
        cfg.display = f.display === true
        cfg.manual = f.manual === true
        cfg.vram = typeof f.vram === 'boolean' ? f.vram : f.gpu !== false
        if (memoryLimits.includes(f.mib)) cfg.mib = f.mib
        cfg.input = f.input === true
        cfg.gpu = f.gpu !== false
        if (delays.includes(f.minutes)) cfg.minutes = f.minutes
        if (limits.includes(f.limit)) cfg.limit = f.limit
        if (Array.isArray(f.paused)) cfg.paused = known.filter(k => f.paused.includes(k))
    } catch (e) {
        if ((e as NodeJS.ErrnoException).code !== 'ENOENT') fault = 'Could not read idle settings'
    }
}
function update() {
    const next = JSON.stringify([
        displayState, resumeUntilSleep,
        reason,
        memory,
        gpu,
        fault,
        cfg,
        telemetry,
        processes.map(p => p.Pid),
        [...pending]
    ])
    if (!closed && next !== signature) {
        signature = next
        try {
            writeFileSync(
                join(app.getPath('userData'), 'idle-status.json'),
                JSON.stringify(
                    {
                        at: Date.now(),
                        displayState: cfg.display ? displayState : undefined,
                        reason,
                        fault,
                        phase,
                        gpu,
                        memory,
                        telemetry,
                        processes: processes.map(({ Pid, Name, GPU, MiB, Ignored }) => ({
                            Pid,
                            Name,
                            GPU,
                            MiB,
                            Ignored
                        })),
                        restore: cfg.paused,
                        pending: [...pending.values()],
                        lastOperation: Object.fromEntries(details)
                    },
                    null,
                    2
                )
            )
        } catch {
            /* diagnostics must never block engine control */
        }
        refresh()
    }
}
function resumeNow() {
    if(closed || pending.size) return
    const manual = cfg.manual
    cfg.manual = false
    try { save() } catch {
        cfg.manual = manual
        fault = 'Could not save resume'
        update()
        return
    }
    epoch++
    session = ''
    observedOff = false
    highSamples = previousSample = lastBusy = 0
    if (cfg.display && displayState !== 'off') resumeUntilSleep = true
    inputReset = Date.now()
    resetBy = 'none'
    lastSent = fault = ''
    retry.clear()
    if (cfg.paused.includes('strata')) needHealth = true
    reason = 'Resuming'
    update()
    if(!checking) void tick()
}

function configure(changes: Partial<Config>) {
    const prior = { ...cfg }
    try {
        Object.assign(cfg, changes)
        save()
        epoch++
        highSamples = 0
        lastSent = ''
        fault = ''
        retry.clear()
        if (!cfg.gpu) gpu = 'Inactive'
        if (!cfg.vram) memory = 'Inactive'
        if (cfg.display !== prior.display) {
            lastBusy = 0
            resumeUntilSleep = false
            inputReset = -1
            stopDisplay()
        }
        if (!cfg.input && !cfg.gpu && !cfg.vram && !cfg.manual) lastBusy = 0
        if (changes.paused?.length === 0) needHealth = false
        reason = 'Checking…'
    } catch {
        Object.assign(cfg, prior)
        fault = 'Could not save idle settings'
    }
    update()
    void tick()
}
function sample(rule: Policy) {
    return new Promise<{ gpu: number | null; mib: number | null }>(resolve => {
        execFile(
            join(process.resourcesPath, 'pair-gpu-sample.exe'),
            [String(process.pid), JSON.stringify(rule)],
            { timeout: 5500, windowsHide: true, encoding: 'utf8' },
            (err, out) => {
                const valid = (x: unknown) =>
                    typeof x === 'number' && Number.isFinite(x) && x >= 0 ? x : null
                try {
                    const result = err ? null : JSON.parse(out)
                    processes = Object.values<Reading>(result?.rows || {}).sort(
                        (a, b) => b.MiB - a.MiB || b.GPU - a.GPU
                    )
                    resolve({ gpu: valid(result?.gpu), mib: valid(result?.mib) })
                } catch {
                    resolve({ gpu: null, mib: null })
                }
            }
        )
    })
}
function activeJob() {
    const state = getModularBridgeState(),
        self = state.getSelfId()
    if (!self) return true
    return Object.values(state.getWorkloads()).some(
        w =>
            (w.state === 'running' || w.state === 'queued') &&
            (w.scheduledOn || w.originatedFrom) === self
    )
}
let basalt: any
async function call<T>(method: string, engine?: string, timeout = 15000):Promise<T> {
    if(engine==='basalt' && basalt) {
        if(method==='stop')return await basalt.stop()
        if(method==='start')return await basalt.start()
        return basalt.info()
    }
    const value=await nativeCall<any>(method,engine,timeout)
    if(method==='get-installed' && basalt && Array.isArray(value?.engines))
        return {...value, engines:[...value.engines,basalt.info()]} as T
    return value as T
}
async function nativeCall<T>(method: string, engine?: string, timeout = 15000) {
    return (await getModularSupervisor().callProcess(
        'broker',
        'engine:' + method,
        engine ? { engine, ...((method==="stop"||method==="start") ? {automatic:true} : {}) } : undefined,
        timeout
    )) as unknown as T
}
function discardManual(row: Status) {
    if (!row.manual_off) return
    if (row.engine === 'strata') { needHealth = false; observedOff = false }
    if (cfg.paused.includes(row.engine)) forget(row.engine)
    retry.delete(row.engine)
    details.delete(row.engine)
}
function forget(engine: string) {
    if(engine==='strata') observedOff=false
    cfg.paused = cfg.paused.filter(e => e !== engine)
    save()
}
const details = new Map<string, string>()
function on(row: Status) {
    return !!(row.running || row.starting || row.enabled || row.awaiting_model)
}
async function change(engine: string, stop: boolean, version: number) {
    pending.set(engine, (stop ? 'Stopping ' : 'Starting ') + engine)
    update()
    let stage = 'checking ownership'
    try {
        const info = await call<Snapshot>('get-settings', engine)
        const live = await call<Status>('status', engine)
        if (closed || version !== epoch || live.starting || info.phase === 'applying') return
        // Strata can be re-adopted after a desktop restart. Require both
        // the PAIR launch preset and the exact configured serving port.
        const ownedPreset =
            stop &&
            engine === 'strata' &&
            info.adopted &&
            live.enabled &&
            info.external?.preset === 'pair' &&
            !!info.settings?.serverPort &&
            info.external.port === info.settings.serverPort &&
            live.port === info.settings.serverPort
        if (live.manual_off) { discardManual(live); return }
        if (!live.user_service && !ownedPreset && (info.adopted !== false || info.external)) {
            details.set(engine, 'External engine · left running')
            fault = engine + ' externally managed · check Overview'
            retry.set(engine, Date.now() + 15000)
            return
        }
        if (stop) {
            if (!on(live) || activeJob() || !held || Date.now() - lastLink > 30000) return
            if (engine === 'strata') needHealth = true
            stage = 'saving restore list'
            if (!cfg.paused.includes(engine)) {
                cfg.paused.push(engine)
                try {
                    save()
                } catch (err) {
                    cfg.paused.pop()
                    throw err
                }
            }
            stage = 'stopping'
            await call<Status>('stop', engine, 120000)
            stage = 'verifying stop'
            const check = await call<Status>('status', engine)
            if (check.running !== false || check.enabled !== false || on(check))
                throw Error('still on')
            if(engine==='strata') observedOff = true
            details.set(engine, 'Off verified')
        } else {
            if (on(live) || lastBusy || !cfg.paused.includes(engine)) return
            if (!cfg.display && cfg.input && inputReset < 0 && powerMonitor.getSystemIdleTime() < cfg.minutes * 60) return
            stage = 'starting'
            if ((engine === 'strata' || engine === 'ollama') && info.settings?.serverPort)
                ports[engine] = info.settings.serverPort
            const result = await call<Status>('start', engine, 1860000)
            if (!result.running && !result.awaiting_model && !result.enabled)
                throw Error('start failed')
            forget(engine)
            details.set(engine, 'Restored')
        }
        retry.delete(engine)
    } catch {
        retry.set(engine, Date.now() + 6000)
        details.set(engine, 'Failed ' + stage)
        fault = engine + ' · failed ' + stage + ' · retry in 6s'
    } finally {
        checkedPorts = 0
        pending.delete(engine)
        update()
    }
}
async function tick() {
    if(basalt?.busy)return
    if (closed || checking) return
    if (
        !cfg.display && !cfg.input &&
        !cfg.gpu &&
        !cfg.vram &&
        !cfg.manual &&
        !cfg.paused.length &&
        !pending.size &&
        !held &&
        !needHealth
    ) {
        telemetry.mode = 'off'
        reason = 'Off'
        update()
        return
    }
    checking = true
    const version = epoch
    try {
        if (cfg.display) watchDisplay()
        const { gpu: use, mib } =
            !cfg.display && (cfg.gpu || cfg.vram) ? await sample(await policy()) : { gpu: null, mib: null }
        if (closed || version !== epoch) return
        const now = Date.now(),
            idle = cfg.display ? 0 : powerMonitor.getSystemIdleTime()
        // Ignore only the input that requested resume. A newer input re-arms the watcher.
        if(inputReset >= 0 && now - idle*1000 > inputReset + 999) inputReset = -1
        const recent = !cfg.display && cfg.input && inputReset < 0 && idle < 10
        const gpuHigh = cfg.gpu && use !== null && use >= cfg.limit
        const memoryHigh = cfg.vram && mib !== null && mib >= cfg.mib
        if (previousSample && now - previousSample > 10000) highSamples = 0
        previousSample = now
        highSamples = gpuHigh ? Math.min(2, highSamples + 1) : 0
        const hot = highSamples >= 2 || memoryHigh
        const unknown = cfg.display ? displayState === 'unknown' : (cfg.gpu && use === null) || (cfg.vram && mib === null)
        if (hot || recent) resetBy = memoryHigh ? 'VRAM' : hot ? 'GPU' : 'input'
        if (cfg.display) lastBusy = 0
        else if (unknown && (lastBusy || cfg.paused.length)) lastBusy = now

        if (!cfg.display && cfg.gpu)
            gpu =
                use === null
                    ? 'Counter unavailable'
                    : use.toFixed(1) + '% / ' + cfg.limit + '%' + (gpuHigh ? ' · Busy' : '')
        if (!cfg.display && cfg.vram)
            memory =
                mib === null
                    ? 'Counter unavailable'
                    : Math.floor(mib) + ' / ' + cfg.mib + ' MiB' + (memoryHigh ? ' · Busy' : '')
        if (recent || hot) lastBusy = now
        if (
            lastBusy &&
            now - lastBusy >= cfg.minutes * 60000 &&
            (!cfg.input || idle >= cfg.minutes * 60) &&
            !hot &&
            !gpuHigh &&
            !unknown
        )
            lastBusy = 0
        if (!getModularSupervisor().ready) {
            reason = 'Waiting for PAIR'
            return
        }
        if (!(cfg.display && cfg.manual) && observedOff && !pending.size && cfg.paused.includes('strata')) {
            const live = await call<Status>('status','strata')
            if(closed || version !== epoch) return
            if(live.manual_off) discardManual(live)
            else if(live.enabled || live.running || live.starting) {
                const owner = await call<Snapshot>('get-settings','strata')
                if (closed || epoch !== version) return
                if (live.user_service || (owner.adopted === false && !owner.external)) {
                resumeNow()
                return
                }
            }
        }
        const idleHold = lastBusy !== 0 ||
            !!(cfg.paused.length && ((cfg.input && inputReset < 0 && idle < cfg.minutes * 60) || hot))
        const wait = cfg.manual || (cfg.display ? displayBlocks() : idleHold)
        if (recent) cause = 'pc'
        if (hot) cause = 'gpu'
        if (cfg.manual || cfg.display) cause = 'pc'
        telemetry = {
            session,
            mode: !wait
                ? 'off'
                : cfg.manual
                  ? 'manual'
                  : hot || recent
                    ? 'busy'
                    : unknown
                      ? 'unknown'
                      : gpuHigh
                        ? 'checking'
                        : 'idle',
            remaining: Math.max(
                0,
                Math.min(cfg.minutes * 60, Math.ceil((lastBusy + cfg.minutes * 60000 - now) / 1000))
            ),
            total: cfg.minutes * 60,
            trigger: resetBy,
            gpu: cfg.gpu && use !== null ? Math.round(use * 10) / 10 : -1,
            mib: cfg.vram && mib !== null ? Math.floor(mib) : -1,
            limit: cfg.gpu ? cfg.limit : 0,
            threshold: cfg.vram ? cfg.mib : 0
        }
        if (cfg.display && !cfg.manual) {
            // Legacy gateways render mode off with reason pc as "PC in use".
            telemetry.mode = wait && unknown ? 'unknown' : 'off'
            telemetry.trigger = 'none'
            telemetry.remaining = telemetry.limit = telemetry.threshold = 0
        }
        const key =
            telemetry.mode +
            '-' +
            telemetry.trigger +
            '-' +
            String(lastBusy && telemetry.mode === 'idle' ? lastBusy : 0)
        if (!wait) {observedOff=false;session=''}
        if (wait) {
            if (
                phase === 'paused' &&
                !pending.size &&
                !activeJob() &&
                now - lastLink < 6000 &&
                key === lastSent &&
                lastCause === cause
            )
                return
            let inflight
            try {
                if (phase === 'paused' && !pending.size && !activeJob()) {
                    const current = await call<{ engines: Status[] }>('get-installed')
                    if (closed || version !== epoch) return
                    if (
                        current.engines.length &&
                        current.engines.every(
                            e => e.running === false && e.enabled === false && !on(e)
                        ) &&
                        cfg.paused.every(id => current.engines.some(e => e.engine === id)) &&
                        !activeJob()
                    ) {
                        if (!(await announce('paused', cause))) {
                            lastSent = key
                            reason = 'Paused · engines off · Icarus blocked'
                            return
                        }
                    }
                }
                inflight = await announce('draining', cause)
            } catch {
                reason = 'Waiting for Icarus · engines kept on'
                return
            }
            if (closed || version !== epoch) return
            if (inflight || activeJob() || pending.size) {
                reason = !getModularBridgeState().getSelfId()
                    ? 'Waiting for local node identity'
                    : pending.size
                      ? 'Draining · engine operation pending'
                      : inflight
                        ? 'Draining · Icarus has active jobs'
                        : 'Draining · local jobs'
                return
            }
            reason = 'Draining · checking engines'
        } else {
            if (pending.size || cfg.paused.length || needHealth) {
                if (phase !== 'resuming' || now - lastLink >= 14000) {
                    try {
                        await announce('resuming', 'idle')
                    } catch {
                        reason = 'Icarus unreachable · restoring locally'
                    }
                }
                if (closed || version !== epoch) return
                reason = 'Restoring engines'
            } else {
                if (held) {
                    try {
                        await announce('ready', 'idle')
                    } catch {
                        reason = 'Retrying Icarus resume'
                        return
                    }
                }
                reason = cfg.display || cfg.input || cfg.gpu || cfg.vram || cfg.manual ? 'Monitoring' : 'Off'
                return
            }
        }
        const list = await call<{ engines: Status[] }>('get-installed')
        if (closed || version !== epoch) return
        list.engines.forEach(discardManual)
        if (!wait && needHealth && !pending.size && !cfg.paused.includes('strata')) {
            const strata = list.engines.find(e => e.engine === 'strata')
            if (strata?.running && strata.healthy) needHealth = false
            else if (!strata || (!strata.enabled && !strata.starting && !strata.running)) {
                if (!cfg.paused.includes('strata')) {
                    cfg.paused.push('strata')
                    save()
                }
                reason = 'Waiting for Strata to recover'
            } else reason = 'Waiting for Strata health'
        }

        if (wait) {
            const rows = list.engines.filter(e => known.includes(e.engine))
            if (
                !rows.length ||
                rows.some(e => typeof e.running !== 'boolean' || typeof e.enabled !== 'boolean') ||
                cfg.paused.some(id => !rows.some(e => e.engine === id))
            )
                throw Error('missing status')
            const active = rows.filter(on)
            if (!active.length && !activeJob() && !pending.size) {
                fault = ''
                try {
                    observedOff=cfg.paused.includes('strata')
                    if (await announce('paused', cause)) {
                        reason = 'Draining · Icarus has active jobs'
                        return
                    }
                    lastSent = key
                    reason = 'Paused · engines off · Icarus blocked'
                } catch {
                    reason = 'Engines off · retrying Icarus'
                }
                return
            }
            for (const row of active) {
                const id = row.engine
                if (row.starting) {
                    reason = 'Draining · waiting for ' + id + ' startup'
                    continue
                }
                if ((retry.get(id) || 0) <= now && !pending.has(id)) void change(id, true, version)
            }
            return
        }
        for (const row of list.engines) {
            const id = row.engine
            if (
                !cfg.paused.includes(id) ||
                pending.has(id) ||
                row.starting ||
                !row.installed ||
                (retry.get(id) || 0) > now
            )
                continue
            if (on(row)) forget(id)
            else void change(id, false, version)
        }
        if (!wait && !pending.size && !cfg.paused.length && !needHealth && held) {
            try {
                await announce('ready', 'idle')
                reason = 'Available'
                fault = ''
            } catch {
                reason = 'Retrying Icarus resume'
            }
        }
    } catch {
        fault = 'Could not check local engines'
    } finally {
        checking = false
        update()
    }
}
export function startIdle(rebuild: () => void) {
    if (process.platform !== 'win32' || timer) return
    closed = false
    loadIdleSettings()
    // Basalt skips its own startup while blocked. Keep the user's enabled
    // preset in the restore list until the first confirmed display sleep.
    if (cfg.display && !cfg.paused.includes('basalt')) {
        try {
            const preset = JSON.parse(readFileSync(join(app.getPath('userData'), 'basalt-pair.json'), 'utf8').replace(/^\uFEFF/, ''))
            if (preset.enabled === true && preset.exe && !preset.manualOff) cfg.paused.push('basalt')
        } catch { /* No managed Basalt preset. */ }
    }
    held = cfg.paused.length > 0
    if (!cfg.display && held && (cfg.gpu || cfg.vram || cfg.input) && !cfg.manual) {
        lastBusy = Date.now()
        resetBy = 'restart'
    }
    needHealth = cfg.paused.includes('strata')
    ipcMain.handle('icarus:badges', () => badges())
    refresh = rebuild
    ipcMain.handle('pair:basalt',(event,action:unknown)=>{
        const frame=event.senderFrame
        if (!frame || frame!==event.sender.mainFrame || !frame.url.startsWith('file:') || typeof action!=='string') return
        return basalt?.action(action) ?? {state:'unavailable',detail:'Missing Basalt companion'}
    })
    if (require('electron').dialog) {
        try {
        basalt = require(join(process.resourcesPath,'basalt.cjs')).controller({
            app, updater:()=>require('./updater'), changing:()=>!!pending.size||phase==='draining'||phase==='resuming', dialog:require('electron').dialog, refresh:rebuild,invoke:nativeCall,
            blocked:()=>displayBlocks()||held||cfg.manual||!!cfg.paused.length||!!lastBusy||!!pending.size||closed,
            job:()=>{try{return activeJob()}catch{return true}},link,
            deferRestore:()=>{
                if(!cfg.paused.includes('strata'))cfg.paused.push('strata')
                held=true;needHealth=true;lastBusy=Date.now();save()
            },
            sampleBusy:async()=>{
              if(cfg.display) return cfg.manual || displayBlocks()
              const v=await sample(await policy())
              return cfg.manual || (cfg.gpu && (v.gpu===null||v.gpu>=cfg.limit)) ||
                  (cfg.vram && (v.mib===null||v.mib>=cfg.mib))
            }
        })
        void basalt.init().catch((error: unknown)=>console.error('Basalt initialization failed',error))
        } catch(error) {
            basalt = undefined
            console.warn('Basalt unavailable. Check resources/basalt.cjs',error)
        }
    }
    timer = setInterval(() => void tick(), 2000)
    void tick()
}
export function endIdle() {
    stopDisplay()
    resumeUntilSleep = false
    if(timer) ipcMain.removeHandler('pair:basalt')
    basalt?.close()
    if (timer) ipcMain.removeHandler('icarus:badges')
    closed = true
    epoch++
    clearInterval(timer)
    timer = undefined
}
export function idleMenu(): Item[] {
    if (process.platform !== 'win32') return []
    const submenu: Item[] = [
        { label: reason, enabled: false },
        ...(progress() ? [{ label: progress(), enabled: false }] : []),
        { enabled: !cfg.display, label: 'GPU processes and exclusions', submenu: processMenu() },
        ...(!cfg.display && cfg.gpu ? [{ label: 'External GPU · ' + gpu, enabled: false }] : []),
        ...(!cfg.display && cfg.vram ? [{ label: 'Peak external VRAM · ' + memory, enabled: false }] : []),
        ...(cfg.paused.length
            ? [{ label: 'Restore list · ' + cfg.paused.join(', '), enabled: false }]
            : []),
        ...Array.from(pending.values(), label => ({ label, enabled: false })),
        ...(fault ? [{ label: fault, enabled: false }] : []),
        { type: 'separator' },
        { label: 'Resume now', enabled: !pending.size && (held || cfg.manual || !!lastBusy || !!cfg.paused.length), click: resumeNow },
        {
            label: 'Follow display power',
            type: 'checkbox',
            checked: cfg.display,
            click: () => configure({ display: !cfg.display })
        },
        ...(cfg.display ? [{ label: 'On pauses, sleep resumes. Idle and GPU rules suspended.', enabled: false }] : []),
        {
            label: 'Pause now (until unchecked)',
            type: 'checkbox',
            checked: cfg.manual,
            click: () => configure({ manual: !cfg.manual })
        },
        {
            enabled: !cfg.display, label: 'Pause on external VRAM use',
            type: 'checkbox',
            checked: cfg.vram,
            click: () => configure({ vram: !cfg.vram })
        },
        {
            enabled: !cfg.display, label: 'VRAM threshold per process',
            submenu: memoryLimits.map(mib => ({
                label: mib + ' MiB',
                type: 'radio' as const,
                checked: mib === cfg.mib,
                click: () => configure({ mib })
            }))
        },
        {
            enabled: !cfg.display, label: 'Pause on keyboard or mouse activity',
            type: 'checkbox',
            checked: cfg.input,
            click: () => configure({ input: !cfg.input })
        },
        {
            enabled: !cfg.display, label: 'Pause for other GPU apps',
            type: 'checkbox',
            checked: cfg.gpu,
            click: () => configure({ gpu: !cfg.gpu })
        },
        {
            enabled: !cfg.display, label: 'GPU threshold',
            submenu: limits.map(limit => ({
                label: limit + '%',
                type: 'radio' as const,
                checked: limit === cfg.limit,
                click: () => configure({ limit })
            }))
        },
        {
            enabled: !cfg.display, label: 'Resume after',
            submenu: delays.map(minutes => ({
                label: minutes + ' min idle',
                type: 'radio' as const,
                checked: minutes === cfg.minutes,
                click: () => configure({ minutes })
            }))
        },
        { type: 'separator' },
        {
            label: 'Turn off and resume engines',
            click: () => configure({ display: false, gpu: false, input: false, manual: false, vram: false })
        },
        {
            label: 'Keep paused engines off',
            enabled: cfg.paused.length > 0 && !pending.size,
            click: () => configure({ paused: [] })
        }
    ]
    return [
        {
            label:
                'Engine auto-pause' +
                (cfg.display || cfg.input || cfg.gpu || cfg.vram || cfg.manual ? ' · On' : ''),
            submenu
        },

    ]
}
