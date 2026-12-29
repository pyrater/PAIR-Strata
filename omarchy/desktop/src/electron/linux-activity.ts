// SPDX-License-Identifier: Apache-2.0
import { execFile } from "node:child_process";
import { readFileSync } from "node:fs";
import { createConnection, type Socket } from "node:net";
import { join, isAbsolute } from "node:path";
import { powerMonitor } from "electron";

// x86_64 Wayland wire format. Bind only a seat and the compositor's idle
// notifier. No input device is opened and no keyboard events are requested.
function word(n: number) {
  const b = Buffer.alloc(4);
  b.writeUInt32LE(n);
  return b;
}
function wire(id: number, op: number, ...fields: (number | string)[]) {
  const args = fields.map((v) => {
    if (typeof v === "number") return word(v);
    const n = Buffer.byteLength(v) + 1,
      b = Buffer.alloc((n + 3) & ~3);
    b.write(v);
    return Buffer.concat([word(n), b]);
  });
  const payload = Buffer.concat(args);
  return Buffer.concat([
    word(id),
    word((payload.length + 8) * 65536 + op),
    payload,
  ]);
}
let socket: Socket | undefined,
  enabled = false,
  attemptAt = 0;
let source = "Off",
  since = 0,
  confirmed = false;
const display = process.env.WAYLAND_DISPLAY;
export function idleSource() {
  return source;
}
export function watchInput(on: boolean) {
  enabled = on;
  if (!on) {
    socket?.destroy();
    socket = undefined;
    source = "Off";
    since = 0;
    confirmed = false;
    attemptAt = 0;
    return;
  }
  if (!display) {
    source = process.env.DISPLAY ? "X11" : "Input unavailable";
    return;
  }
  if (socket || Date.now() < attemptAt) return;
  attemptAt = Date.now() + 15000;
  const runtime = process.env.XDG_RUNTIME_DIR;
  if (!isAbsolute(display) && !runtime) {
    source = "Wayland unavailable";
    return;
  }
  source = "Connecting to Wayland";
  const s = createConnection(
    isAbsolute(display) ? display : join(runtime!, display),
  );
  socket = s;
  let registry = 0,
    seat = 0,
    version = 0,
    buffer: Buffer = Buffer.alloc(0);
  const timeout = setTimeout(() => {
    if (!confirmed) s.destroy();
  }, 7000);
  s.on("error", () => s.destroy());
  s.on("close", () => {
    clearTimeout(timeout);
    if (socket === s) {
      socket = undefined;
      confirmed = false;
      source = "Wayland idle unavailable";
    }
  });
  s.on("connect", () => s.write(Buffer.concat([wire(1, 1, 2), wire(1, 0, 3)])));
  s.on("data", (chunk: Buffer) => {
    if (s !== socket) return;
    buffer = Buffer.concat([buffer, chunk]);
    while (buffer.length >= 8) {
      const id = buffer.readUInt32LE(),
        op = buffer.readUInt16LE(4),
        len = buffer.readUInt16LE(6);
      if (len < 8 || len % 4) {
        s.destroy();
        return;
      }
      if (buffer.length < len) return;
      const b = buffer.subarray(0, len);
      buffer = buffer.subarray(len);
      if (id === 1 && op === 0) {
        s.destroy();
        return;
      }
      if (id === 2 && op === 0 && len >= 24) {
        const name = b.readUInt32LE(8),
          size = b.readUInt32LE(12);
        if (!size || size > len - 20) continue;
        const iface = b.toString("utf8", 16, 15 + size);
        if (iface === "wl_seat" && !seat) seat = name;
        if (iface === "ext_idle_notifier_v1") {
          registry = name;
          version = Math.min(2, b.readUInt32LE(len - 4));
        }
      } else if (id === 3 && op === 0) {
        if (!registry || !seat || !version) {
          s.destroy();
          return;
        }
        s.write(
          Buffer.concat([
            wire(2, 0, seat, "wl_seat", 1, 4),
            wire(2, 0, registry, "ext_idle_notifier_v1", version, 5),
            wire(5, version === 2 ? 2 : 1, 6, 2000, 4),
            wire(1, 0, 7),
          ]),
        );
      } else if (id === 7 && op === 0) {
        confirmed = true;
        clearTimeout(timeout);
        source = version === 2 ? "Wayland input" : "Wayland idle";
      } else if (id === 6 && op === 0) {
        since = Date.now() - 2000;
      } else if (id === 6 && op === 1) {
        since = 0;
      } else if (
        id === 2 &&
        op === 1 &&
        len >= 12 &&
        [registry, seat].includes(b.readUInt32LE(8))
      ) {
        s.destroy();
        return;
      }
    }
  });
}
export function idleSeconds() {
  if (!enabled) return Infinity;
  if (!display)
    return process.env.DISPLAY ? powerMonitor.getSystemIdleTime() : Infinity;
  watchInput(true);
  if (!confirmed) return Infinity;
  return since ? Math.max(0, (Date.now() - since) / 1000) : 0;
}
function ownProcess(pid: number) {
  for (let i = 0; i < 64 && pid > 1; i++) {
    if (pid === process.pid) return true;
    try {
      const raw = readFileSync("/proc/" + pid + "/stat", "utf8"),
        end = raw.lastIndexOf(")");
      pid = Number(raw.slice(end + 2).split(" ")[1]);
    } catch {
      return false;
    }
  }
  return false;
}
export function parsePmon(text: string, ignore = ownProcess) {
  let sm = 3,
    fb = -1,
    gpu: number | null = null,
    mib: number | null = null;
  const totals = new Map<string, number>();
  for (const line of text.split("\n")) {
    const f = line.trim().replace(/^#\s*/, "").toLowerCase().split(/\s+/);
    if (f[0] === "gpu" && f[1] === "pid") {
      sm = f.indexOf("sm");
      fb = f.findIndex((v) => v === "fb" || v === "fbmem" || v === "fb_memory");
      continue;
    }
    if (!/^\d+$/.test(f[0]) || f.length < 4) continue;
    if (f[1] === "-" || (/^\d+$/.test(f[1]) && ignore(Number(f[1])))) {
      if (sm >= 0) gpu ??= 0;
      if (fb >= 0) mib ??= 0;
      continue;
    }
    if (!/^\d+$/.test(f[1])) continue;
    const percent = Number(f[sm]),
      memory = Number(f[fb]);
    if (Number.isFinite(percent) && percent >= 0 && percent <= 100) {
      const total = Math.min(100, (totals.get(f[0]) ?? 0) + percent);
      totals.set(f[0], total);
      gpu = Math.max(gpu ?? 0, total);
    }
    if (Number.isFinite(memory) && memory >= 0)
      mib = Math.max(mib ?? 0, memory);
  }
  return { gpu, mib };
}
function run(args: string[]) {
  return new Promise<string>((resolve) =>
    execFile(
      "/usr/bin/nvidia-smi",
      args,
      { timeout: 3200, encoding: "utf8", env: { ...process.env, LC_ALL: "C" } },
      (err, out) => resolve(err ? "" : out),
    ),
  );
}
export function computePeak(data: string, ignore = ownProcess) {
  let peak: number | null = null;
  for (const row of data.split("\n")) {
    const [pid, value] = row.split(",").map(Number);
    if (
      Number.isInteger(pid) &&
      pid > 0 &&
      Number.isFinite(value) &&
      value >= 0
    )
      peak = Math.max(peak ?? 0, ignore(pid) ? 0 : value);
  }
  return peak;
}
export async function sample() {
  const raw = await run(["pmon", "-s", "um", "-c", "1"]);
  const result = parsePmon(raw);
  if (result.mib === null) {
    const fallback = await run([
      "--query-compute-apps=pid,used_gpu_memory",
      "--format=csv,noheader,nounits",
    ]);
    result.mib = computePeak(fallback);
  }
  if (!raw)
    result.gpu = parsePmon(await run(["pmon", "-s", "u", "-c", "1"])).gpu;
  return result;
}
