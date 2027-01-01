// SPDX-License-Identifier: Apache-2.0
// Inlined in the Electron main process. Keep the broker's raw state intact:
// errors:clear by id alone can delete a newer occurrence on the producer.
const pairErrorEvents = (() => {
  const fs = require('node:fs')
  const file = () => require('node:path').join(require('electron').app.getPath('userData'), 'pair-error-events.json')
  const key = e => require('node:crypto').createHash('sha256')
    .update(JSON.stringify([e.nodeId ?? '', e.id, e.timestamp])).digest('hex')
  const limit = 4096
  // A close callback can arrive just after an empty reconnect snapshot.
  // Accept only identities actually shown, never arbitrary future events.
  const shown = new Set()
  let hidden, visible = []
  function snapshot(rows, previous = visible) {
    // A push during get-initial wins over the in-flight response.
    if (previous !== visible) return visible
    if (!hidden) {
      hidden = new Set()
      try {
        const saved = JSON.parse(fs.readFileSync(file(), 'utf8'))
        if (Array.isArray(saved)) {
          for (const hash of saved.slice(-limit)) {
            if (typeof hash === 'string' && /^[a-f0-9]{64}$/.test(hash)) hidden.add(hash)
          }
        }
      } catch { /* First run, corrupt or inaccessible profile: show errors. */ }
    }
    visible = rows.filter(e => {
      const hash = key(e)
      if (hidden.has(hash)) return false
      shown.delete(hash)
      shown.add(hash)
      if (shown.size > limit) shown.delete(shown.values().next().value)
      return true
    })
    return visible
  }
  function dismiss(events) {
    if (!events.length) return
    for (const e of events) {
      const hash = key(e)
      shown.delete(hash)
      hidden.add(hash)
    }
    while (hidden.size > limit) hidden.delete(hidden.values().next().value)
    try {
      const target = file()
      fs.writeFileSync(target + '.tmp', JSON.stringify([...hidden]), {mode:0o600})
      fs.renameSync(target + '.tmp', target)
    } catch { /* Retain in memory on a read-only profile. */ }
    emitBridgePush('errors:update', visible)
  }
  function beforeRead(node) {
    // Capture only failures already observed when this RPC was issued. A
    // cached running status, optimistic overlay or old in-flight poll is not proof.
    const prefix = `pair-ui:engine-remote-toggle:${node}:`
    const pending = new Map()
    for (const e of visible) {
      if (!node || !e.id?.startsWith(prefix)) continue
      const engine = e.id.slice(prefix.length)
      if (!/^[a-zA-Z0-9_.-]+$/.test(engine) || (e.engineType && e.engineType !== engine) ||
          (e.operation && e.operation !== 'start') || !e.message?.startsWith(`Failed to start ${engine} on ${node}:`)) continue
      pending.set(key(e), engine)
    }
    return engines => {
      if (!pending.size || !Array.isArray(engines)) return
      dismiss(visible.filter(e => {
        const engine = pending.get(key(e))
        if (!engine) return false
        const facts = engines.filter(f => f?.engine === engine)
        return facts.length === 1 && facts[0].running === true && facts[0].installed !== false &&
          facts[0].starting !== true && facts[0].stopping !== true
      }))
    }
  }
  return {snapshot, beforeRead, current: () => visible,
    clear: events => dismiss(events.filter(e => e && shown.has(key(e))))}
})()
// end pairErrorEvents
