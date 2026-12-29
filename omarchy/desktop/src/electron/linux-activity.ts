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
      const name = raw.slice(raw.indexOf("(") + 1, end);
      if (["Hyprland", "Xwayland", "Xorg"].includes(name)) return true;
      pid = Number(raw.slice(end + 2).split(" ")[1]);
    } catch {
      return false;
    }
  }
  return false;
}
export function parsePmon(text: string, ignore = ownProcess): number | null {
  let peak = 0,
    seen = false,
    unreadable = false;
  for (const row of text.split("\n")) {
    const fields = row.trim().split(/\s+/);
    if (!/^\d+$/.test(fields[0]) || fields.length < 4) continue;
    if (fields[1] === "-") {
      seen = true;
      continue;
    }
    const pid = Number(fields[1]);
    if (!Number.isInteger(pid) || pid <= 0) continue;
    if (ignore(pid)) {
      seen = true;
      continue;
    }
    const sm = Number(fields[3]);
    if (!Number.isFinite(sm) || sm < 0 || sm > 100) {
      unreadable = true;
      continue;
    }
    seen = true;
    peak = Math.max(peak, sm);
  }
  return seen && (peak > 0 || !unreadable) ? peak : null;
}
export function sample() {
  return new Promise<number | null>((resolve) => {
    execFile(
      "/usr/bin/nvidia-smi",
      ["pmon", "-s", "u", "-c", "1"],
      { timeout: 4500, encoding: "utf8", env: { ...process.env, LC_ALL: "C" } },
      (err, out) => resolve(err ? null : parsePmon(out)),
    );
  });
}
