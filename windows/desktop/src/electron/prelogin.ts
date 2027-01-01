// SPDX-License-Identifier: Apache-2.0
//
// Local Windows GUI extension. Pre-login overlay for the opt-in worker in
// windows/prelogin: it requests the handoff when the desktop takes over, flips
// the opt-in switch and reads the owner record. No backend or remote-node
// policy changes.
//
// File names and JSON shapes mirror windows/prelogin/paths.go and
// windows/prelogin/config.go. The paired identity (<userData>\cluster) and the
// idle protections (idle-engines.json) are reused by the worker directly;
// nothing here copies credentials, triggers autologin or stores a plaintext
// password.
import { app } from 'electron'
import { join } from 'node:path'
import { lstatSync, mkdirSync, readFileSync, renameSync, writeFileSync } from 'node:fs'

// File names, kept in sync with windows/prelogin/paths.go.
export const OWNER_FILE = 'prelogin-owner.json'
export const CONFIG_FILE = 'prelogin.json'
export const HANDOFF_FILE = 'prelogin-handoff.json'
export const COMMAND_FILE = 'prelogin-command.json'

// OwnerRecord mirrors the worker's prelogin-owner.json. No secrets: only the
// pid, host, phase and timestamps.
export type OwnerRecord = {
    pid: number
    host: string
    phase: string
    startedAt: number
    heartbeatAt: number
}

// PreloginConfig mirrors the worker's prelogin.json opt-in switch.
export type PreloginConfig = {
    enabled: boolean
    note?: string
}

function userData(): string {
    return app.getPath('userData')
}

function writeJsonAtomic(file: string, value: unknown): void {
    mkdirSync(userData(), { recursive: true })
    const temp = `${file}.tmp`
    writeFileSync(temp, JSON.stringify(value, null, 2))
    renameSync(temp, file)
}

// requestHandoff asks the pre-login worker to drain active jobs, release the
// broker and exit so the desktop can take over. Best-effort: when no worker is
// running the file waits for the next boot, and a worker that starts later
// ignores requests older than its own boot time.
export function requestHandoff(reason: string): void {
    writeJsonAtomic(join(userData(), HANDOFF_FILE), { requestedAt: Date.now(), reason })
}

// Only absence is clearance. Even a malformed or old record can be a live drain.
export async function awaitWorkerRelease(timeoutMs = 120000): Promise<void> {
    const held = () => lstatSync(join(userData(), OWNER_FILE), { throwIfNoEntry: false }) !== undefined
    if (!held()) return
    requestHandoff('desktop-starting')
    const deadline = Date.now() + timeoutMs
    while (held()) {
        if (Date.now() >= deadline) throw new Error('Pre-login worker has not released the broker')
        await new Promise(resolve => setTimeout(resolve, 200))
    }
}

// readOwner returns the worker's owner record, or null when absent, unreadable
// or malformed. The desktop uses it to decide when the worker has handed off.
export function readOwner(): OwnerRecord | null {
    try {
        const rec = JSON.parse(readFileSync(join(userData(), OWNER_FILE), 'utf8')) as OwnerRecord
        if (typeof rec?.pid !== 'number' || typeof rec?.phase !== 'string') return null
        return rec
    } catch {
        return null
    }
}

// isOptIn reports whether the pre-login worker is enabled. A missing or broken
// file means disabled, matching the Go worker's default.
export function isOptIn(): boolean {
    try {
        const cfg = JSON.parse(readFileSync(join(userData(), CONFIG_FILE), 'utf8')) as PreloginConfig
        return cfg.enabled === true
    } catch {
        return false
    }
}

// setOptIn flips the opt-in switch. The worker polls the file and stops within
// one step when it is turned off; turning it on takes effect at the next boot
// (or when the scheduled task is triggered manually).
export function setOptIn(enabled: boolean, note?: string): void {
    const cfg: PreloginConfig = { enabled }
    if (note) cfg.note = note
    writeJsonAtomic(join(userData(), CONFIG_FILE), cfg)
}

// writeCommand sends a one-shot operator command ("off"/"stop"/"on") to a
// running worker. The worker consumes and removes the file.
export function writeCommand(command: 'off' | 'stop' | 'on'): void {
    writeJsonAtomic(join(userData(), COMMAND_FILE), { command, at: Date.now() })
}