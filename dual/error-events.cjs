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
    const matches = e => e.id === `pair-ui:engine-remote-toggle:${node}:strata` &&
      e.message.startsWith(`Failed to start strata on ${node}:`) &&
      (!e.engineType || e.engineType === 'strata') && (!e.operation || e.operation === 'start')
    const pending = new Set(visible.filter(matches).map(key))
    return engines => {
      if (!pending.size || !Array.isArray(engines)) return
      const facts = engines.filter(e => e?.engine === 'strata')
      if (facts.length !== 1 || facts[0].running !== true || facts[0].installed === false || facts[0].starting === true) return
      dismiss(visible.filter(e => matches(e) && pending.has(key(e))))
    }
  }
  return {snapshot, beforeRead, current: () => visible,
    clear: events => dismiss(events.filter(e => e && shown.has(key(e))))}
})()
// end pairErrorEvents
