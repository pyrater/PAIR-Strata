// SPDX-License-Identifier: Apache-2.0
// Private PAIR Strata channel. The local GitHub CLI owns authentication.
import { app, BrowserWindow } from 'electron'
import { execFile, spawn } from 'node:child_process'
import { promisify } from 'node:util'
import { existsSync, createReadStream } from 'node:fs'
import { copyFile, mkdtemp, access } from 'node:fs/promises'
import { constants } from 'node:fs'
import { join, dirname } from 'node:path'
import { createHash } from 'node:crypto'
import { strataVersion } from '@/shared/constants/strata-version'
import type { UpdateStatus } from '@/shared/types/update'
import { notifyUpdateAvailable } from './update-notification'

const repo = 'pyrater/PAIR-Strata'
const run = promisify(execFile)
type Asset = { name: string; digest: string }
type Release = { draft: boolean; prerelease: boolean; tag_name: string; assets: Asset[] }
type Choice = { version: string; tag: string; name: string; sha: string }
let selected: Choice | undefined
let zip = ''
let status: UpdateStatus = {
    phase: 'idle',
    currentVersion: strataVersion,
    latestVersion: null,
    downloadPercent: null,
    error: null
}
export function getUpdateStatus() {
    return status
}
function update(phase: UpdateStatus['phase'], error: string | null = null) {
    status = { ...status, phase, error, latestVersion: selected?.version ?? null }
    for (const win of BrowserWindow.getAllWindows())
        if (!win.isDestroyed()) win.webContents.send('update:status', status)
}
function cli() {
    const paths = [
        process.env.ProgramFiles,
        process.env.LOCALAPPDATA && join(process.env.LOCALAPPDATA, 'Programs')
    ]
    return paths
        .filter(Boolean)
        .map(p => join(p!, 'GitHub CLI', 'gh.exe'))
        .find(p => existsSync(p))
}
async function gh(exe: string, args: string[], timeout = 30000) {
    const { stdout } = await run(exe, args, {
        windowsHide: true,
        encoding: 'utf8',
        timeout,
        maxBuffer: 8 * 1024 * 1024,
        cwd: app.getPath('userData'),
        env: {
            ...process.env,
            GH_HOST: 'github.com',
            GH_PROMPT_DISABLED: '1',
            GH_NO_UPDATE_NOTIFIER: '1'
        }
    })
    return stdout
}
function compare(a: string, b: string) {
    const x = a.split('.').map(Number),
        y = b.split('.').map(Number)
    return x[0] - y[0] || x[1] - y[1] || x[2] - y[2]
}
function newest(releases: Release[]): Choice | undefined {
    const candidates = releases
        .filter(
            r =>
                !r.draft && !r.prerelease && /^windows-v\d{1,6}\.\d{1,6}\.\d{1,6}$/.test(r.tag_name)
        )
        .sort((a, b) => compare(b.tag_name.slice(9), a.tag_name.slice(9)))
    const r = candidates[0]
    if (!r) return
    const version = r.tag_name.slice(9)
    const name = 'PAIR-Strata-Windows-x64-' + version + '.zip'
    const asset = r.assets.find(a => a.name === name)
    if (!asset || !/^sha256:[a-f0-9]{64}$/.test(asset.digest)) throw new Error('Incomplete release')
    return { tag: r.tag_name, version, name, sha: asset.digest.slice(7) }
}
export async function checkForUpdates() {
    if (['checking', 'downloading', 'downloaded'].includes(status.phase)) return
    selected = undefined
    update('checking')
    const exe = cli()
    if (!exe)
        return update(
            'error',
            'Install GitHub CLI for Windows, then run gh auth login in PowerShell.'
        )
    try {
        const data = await gh(exe, [
            'api',
            '--hostname',
            'github.com',
            'repos/' + repo + '/releases?per_page=100'
        ])
        selected = newest(JSON.parse(data))
        if (!selected) return update('idle', 'No stable Windows release has been published.')
        if (compare(selected.version, strataVersion) <= 0) return update('not-available')
        update('available')
        notifyUpdateAvailable(selected.version)
    } catch (e) {
        const message = String((e as { stderr?: string }).stderr ?? '')
        update(
            'error',
            /401|403|404|auth login|not logged/i.test(message)
                ? 'Sign in with gh auth login using an account with access to pyrater/PAIR-Strata.'
                : message
                  ? 'Cannot reach GitHub. Check your connection and repository access.'
                  : 'Windows release metadata or SHA-256 unavailable. Check again later.'
        )
    }
}
export function initializeUpdater() {
    if (!app.isPackaged) return
    setTimeout(() => void checkForUpdates(), 5000)
    setInterval(() => void checkForUpdates(), 6 * 60 * 60 * 1000)
}
async function verify(path: string, sha: string) {
    const hash = createHash('sha256')
    for await (const chunk of createReadStream(path)) hash.update(chunk)
    if (hash.digest('hex') !== sha) throw Error('digest')
}
export async function downloadUpdate() {
    const asset = selected,
        exe = cli()
    if (!asset || !exe || status.phase !== 'available') return
    update('downloading')
    try {
        const dir = await mkdtemp(join(app.getPath('userData'), 'update-'))
        zip = join(dir, asset.name)
        await gh(
            exe,
            [
                'release',
                'download',
                asset.tag,
                '--repo',
                'github.com/' + repo,
                '--pattern',
                asset.name,
                '--dir',
                dir
            ],
            900000
        )
        await verify(zip, asset.sha)
        update('downloaded')
    } catch (e) {
        update(
            'error',
            e instanceof Error && e.message === 'digest'
                ? 'SHA-256 mismatch. Installation blocked.'
                : 'Download failed. Check GitHub access and disk space.'
        )
    }
}
export async function quitAndInstallUpdate() {
    if (!selected || status.phase !== 'downloaded' || !zip) return
    const asset = selected
    update('downloading')
    try {
        await verify(zip, asset.sha)
        const dir = dirname(process.execPath)
        await access(dirname(dir), constants.W_OK)
        const tool = join(dirname(zip), 'pair-install.exe')
        await copyFile(join(process.resourcesPath, 'pair-install.exe'), tool)
        const proc = spawn(tool, [dir, zip, asset.sha, String(process.pid)], {
            cwd: dirname(zip),
            detached: true,
            windowsHide: true,
            stdio: 'ignore'
        })
        proc.once('error', () => update('error', 'Could not start the installer.'))
        proc.once('spawn', () => {
            proc.unref()
            app.quit()
        })
    } catch {
        update(
            'error',
            'Cannot verify or stage this update. Check installation folder permissions.'
        )
    }
}
