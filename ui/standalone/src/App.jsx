import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api } from './api'

const DEFAULT_NS = 'pcap-system'

function phaseClass(phase) {
  return `badge ${phase || 'Pending'}`
}

function captureKey(c) {
  return `${c?.metadata?.namespace || ''}/${c?.metadata?.name || ''}`
}

/** Stable newest-first order (timestamp, then name) so polls don't reshuffle rows. */
function sortCaptures(list) {
  return (list || []).slice().sort((a, b) => {
    const ta = a.metadata?.creationTimestamp || ''
    const tb = b.metadata?.creationTimestamp || ''
    if (ta !== tb) return tb.localeCompare(ta)
    return captureKey(a).localeCompare(captureKey(b))
  })
}

function sameCaptureView(a, b) {
  if (!a || !b) return false
  if (captureKey(a) !== captureKey(b)) return false
  return (
    a.status?.phase === b.status?.phase &&
    a.status?.filename === b.status?.filename &&
    a.status?.nodeName === b.status?.nodeName &&
    a.status?.message === b.status?.message &&
    JSON.stringify(a.status?.pipeline || []) === JSON.stringify(b.status?.pipeline || [])
  )
}

function capturesFingerprint(list) {
  return (list || [])
    .map((c) => [
      captureKey(c),
      c.metadata?.creationTimestamp || '',
      c.status?.phase || '',
      c.status?.filename || '',
      c.status?.nodeName || '',
      (c.spec?.interfaces || []).join(','),
      c.metadata?.labels?.['pcap.io/batch'] || '',
      c.metadata?.labels?.['pcap.io/round'] || '',
    ].join('|'))
    .sort()
    .join('\n')
}

function isPrimaryIface(name) {
  if (!name) return false
  if (name === 'any' || name === 'lo') return true
  if (/^(eth|ens|enp|eno|bond|br-ex|vlan|macvlan|ipvlan|net\d)/i.test(name)) return true
  if (name === 'ovn-k8s-mp0') return true
  return false
}

function newTarget(type = 'Node') {
  return {
    id: `t-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
    type,
    nodeName: '',
    podNamespace: 'default',
    podName: '',
    iface: 'any',
    ifaceOptions: [{ name: 'any', state: 'pseudo', addresses: [] }],
    ifaceLoading: false,
    ifaceError: '',
  }
}

function CompactSelect({ label, value, onChange, options, placeholder, required, disabled }) {
  return (
    <label className="field">
      <span className="field-label">{label}</span>
      <select
        className="compact-select"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        required={required}
        disabled={disabled}
      >
        {placeholder != null && <option value="">{placeholder}</option>}
        {options.map((opt) => {
          const v = typeof opt === 'string' ? opt : opt.value
          const t = typeof opt === 'string' ? opt : opt.label
          return <option key={v} value={v}>{t}</option>
        })}
      </select>
    </label>
  )
}

export default function App() {
  const [captures, setCaptures] = useState([])
  const [nodes, setNodes] = useState([])
  const [namespaces, setNamespaces] = useState([])
  const [pods, setPods] = useState([])
  const [ifaces, setIfaces] = useState([{ name: 'any', state: 'pseudo', addresses: [] }])
  const [showAllIfaces, setShowAllIfaces] = useState(false)
  const [ifacesLoading, setIfacesLoading] = useState(false)
  const [ifaceError, setIfaceError] = useState('')
  const [selected, setSelected] = useState(null)
  const [apiOk, setApiOk] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [mode, setMode] = useState('simultaneous') // single | simultaneous | rolling
  const [targets, setTargets] = useState([newTarget('Node'), newTarget('Node')])
  const [targetPods, setTargetPods] = useState({}) // id -> pod list
  const [batchSession, setBatchSession] = useState(null)
  const [form, setForm] = useState({
    name: '',
    namespace: DEFAULT_NS,
    targetType: 'Node',
    nodeName: '',
    podNamespace: 'default',
    podName: '',
    duration: '30s',
    filter: '',
    interfaces: ['any'],
    matchIPs: '',
    maxRounds: '5',
    minBytes: '64',
    maxBytes: '',
    storageType: 'default', // default | pvc | scp
    pvcName: '',
    scpHost: '',
    scpUser: '',
    scpRemoteDir: '/tmp/pcaps',
    scpSecretName: '',
    scpPassword: '',
  })
  const [pvcs, setPvcs] = useState([])
  const [sshSecrets, setSshSecrets] = useState([])

  const selectedRef = useRef(selected)
  const batchSessionRef = useRef(batchSession)
  const formNsRef = useRef(form.namespace)
  useEffect(() => { selectedRef.current = selected }, [selected])
  useEffect(() => { batchSessionRef.current = batchSession }, [batchSession])
  useEffect(() => { formNsRef.current = form.namespace }, [form.namespace])

  const refresh = useCallback(async () => {
    try {
      const ns = formNsRef.current || DEFAULT_NS
      const [caps, nodeList, nsList, pvcList, secretList] = await Promise.all([
        api.listCaptures(),
        api.listNodes(),
        api.listNamespaces(),
        api.listPVCs(ns).catch(() => []),
        api.listSSHSecrets(ns).catch(() => []),
      ])
      const list = Array.isArray(caps) ? caps : []
      setCaptures((prev) => (capturesFingerprint(prev) === capturesFingerprint(list) ? prev : list))
      setNodes(Array.isArray(nodeList) ? nodeList : [])
      setNamespaces(Array.isArray(nsList) ? nsList : [])
      setPvcs(Array.isArray(pvcList) ? pvcList : [])
      setSshSecrets(Array.isArray(secretList) ? secretList : [])
      setApiOk(true)
      setError('')

      const cur = selectedRef.current
      if (cur) {
        const fresh = list.find((c) => captureKey(c) === captureKey(cur))
        if (fresh && !sameCaptureView(cur, fresh)) {
          setSelected(fresh)
        } else if (!fresh) {
          setSelected(null)
        }
      }

      const batch = batchSessionRef.current
      if (batch?.id && batch.phase === 'Running') {
        try {
          const sess = await api.getBatch(batch.id)
          setBatchSession(sess)
        } catch { /* ignore */ }
      }
    } catch (e) {
      setApiOk(false)
      setError(e.message)
    }
  }, [])

  useEffect(() => {
    refresh()
    const id = setInterval(refresh, 4000)
    return () => clearInterval(id)
  }, [refresh])

  const sortedCaptures = useMemo(() => sortCaptures(captures), [captures])

  useEffect(() => {
    if (form.targetType !== 'Pod' || !form.podNamespace) return
    api.listPods(form.podNamespace)
      .then((list) => setPods(Array.isArray(list) ? list : []))
      .catch(() => setPods([]))
  }, [form.targetType, form.podNamespace])

  useEffect(() => {
    if (!form.nodeName && nodes.length) {
      const worker = nodes.find((n) => (n.roles || []).includes('worker')) || nodes[0]
      setForm((f) => ({ ...f, nodeName: worker.name }))
    }
  }, [nodes, form.nodeName])

  // Seed default node names on targets when nodes load
  useEffect(() => {
    if (!nodes.length) return
    const worker = nodes.find((n) => (n.roles || []).includes('worker')) || nodes[0]
    setTargets((prev) => prev.map((t) => (t.type === 'Node' && !t.nodeName ? { ...t, nodeName: worker.name } : t)))
  }, [nodes])

  const loadInterfaces = useCallback(async () => {
    setIfaceError('')
    setIfacesLoading(true)
    try {
      let data
      if (form.targetType === 'Node') {
        if (!form.nodeName) throw new Error('Select a node first')
        data = await api.listNodeInterfaces(form.nodeName)
      } else {
        if (!form.podName) throw new Error('Select a pod first')
        data = await api.listPodInterfaces(form.podNamespace, form.podName)
      }
      const list = Array.isArray(data?.interfaces) ? data.interfaces : []
      setIfaces(list.length ? list : [{ name: 'any', state: 'pseudo', addresses: [] }])
      setForm((f) => {
        const available = new Set(list.map((i) => i.name))
        const kept = (f.interfaces || []).filter((n) => available.has(n))
        return { ...f, interfaces: kept.length ? kept : ['any'] }
      })
    } catch (e) {
      setIfaceError(e.message)
      setIfaces([{ name: 'any', state: 'pseudo', addresses: [] }])
    } finally {
      setIfacesLoading(false)
    }
  }, [form.targetType, form.nodeName, form.podNamespace, form.podName])

  useEffect(() => {
    if (form.targetType === 'Node' && form.nodeName) loadInterfaces()
  }, [form.targetType, form.nodeName]) // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (form.targetType === 'Pod' && form.podName) loadInterfaces()
    if (form.targetType === 'Pod' && !form.podName) {
      setIfaces([{ name: 'any', state: 'pseudo', addresses: [] }])
      setForm((f) => ({ ...f, interfaces: ['any'] }))
    }
  }, [form.targetType, form.podName]) // eslint-disable-line react-hooks/exhaustive-deps

  async function loadTargetIfaces(target) {
    setTargets((prev) => prev.map((t) => (t.id === target.id ? { ...t, ifaceLoading: true, ifaceError: '' } : t)))
    try {
      let data
      if (target.type === 'Node') {
        if (!target.nodeName) throw new Error('Select a node')
        data = await api.listNodeInterfaces(target.nodeName)
      } else {
        if (!target.podName) throw new Error('Select a pod')
        data = await api.listPodInterfaces(target.podNamespace, target.podName)
      }
      const list = Array.isArray(data?.interfaces) ? data.interfaces : [{ name: 'any', state: 'pseudo', addresses: [] }]
      setTargets((prev) => prev.map((t) => {
        if (t.id !== target.id) return t
        const names = new Set(list.map((i) => i.name))
        const iface = names.has(t.iface) ? t.iface : 'any'
        return { ...t, ifaceOptions: list, iface, ifaceLoading: false }
      }))
    } catch (e) {
      setTargets((prev) => prev.map((t) => (
        t.id === target.id
          ? { ...t, ifaceLoading: false, ifaceError: e.message, ifaceOptions: [{ name: 'any', state: 'pseudo', addresses: [] }], iface: 'any' }
          : t
      )))
    }
  }

  useEffect(() => {
    targets.forEach((t) => {
      if (t.type === 'Node' && t.nodeName) loadTargetIfaces(t)
      if (t.type === 'Pod' && t.podName) loadTargetIfaces(t)
    })
    // intentionally only when identity of targets change
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [targets.map((t) => `${t.id}:${t.type}:${t.nodeName}:${t.podNamespace}:${t.podName}`).join('|')])

  useEffect(() => {
    targets.filter((t) => t.type === 'Pod').forEach((t) => {
      if (!t.podNamespace) return
      api.listPods(t.podNamespace)
        .then((list) => setTargetPods((prev) => ({ ...prev, [t.id]: Array.isArray(list) ? list : [] })))
        .catch(() => setTargetPods((prev) => ({ ...prev, [t.id]: [] })))
    })
  }, [targets.map((t) => `${t.id}:${t.podNamespace}:${t.type}`).join('|')]) // eslint-disable-line react-hooks/exhaustive-deps

  const visibleIfaces = useMemo(() => {
    if (showAllIfaces) return ifaces
    const primary = ifaces.filter((i) => isPrimaryIface(i.name))
    return primary.length ? primary : ifaces.slice(0, 8)
  }, [ifaces, showAllIfaces])

  const stats = useMemo(() => {
    const total = captures.length
    const running = captures.filter((c) => c.status?.phase === 'Running').length
    const ok = captures.filter((c) => c.status?.phase === 'Succeeded').length
    const failed = captures.filter((c) => c.status?.phase === 'Failed').length
    return { total, running, ok, failed }
  }, [captures])

  function toggleIface(name) {
    setForm((f) => {
      let next = [...(f.interfaces || [])]
      if (name === 'any') return { ...f, interfaces: ['any'] }
      next = next.filter((n) => n !== 'any')
      if (next.includes(name)) next = next.filter((n) => n !== name)
      else next.push(name)
      if (!next.length) next = ['any']
      return { ...f, interfaces: next }
    })
  }

  function buildStorageSpec() {
    const t = form.storageType || 'default'
    if (t === 'pvc') {
      return { type: 'pvc', pvcName: form.pvcName }
    }
    if (t === 'scp') {
      const scp = {
        host: form.scpHost,
        user: form.scpUser || undefined,
        remoteDir: form.scpRemoteDir || '/tmp/pcaps',
      }
      if (form.scpSecretName) {
        scp.secretName = form.scpSecretName
      } else if (form.scpPassword) {
        scp.password = form.scpPassword
      }
      return { type: 'scp', scp }
    }
    return { type: 'default' }
  }

  function buildSpec(targetType, { nodeName, podNamespace, podName, interfaces }) {
    const selectedIfaces = (interfaces || []).filter((n) => n && n !== 'any')
    const spec = {
      target: { type: targetType },
      duration: form.duration || '30s',
      filter: form.filter || '',
      ttlSecondsAfterFinished: 3600,
      storage: buildStorageSpec(),
    }
    if (selectedIfaces.length) spec.interfaces = selectedIfaces
    if (targetType === 'Node') spec.target.nodeName = nodeName
    else spec.target.pod = { namespace: podNamespace, name: podName }
    return spec
  }

  function validateStorage() {
    if (form.storageType === 'pvc' && !form.pvcName) {
      return 'Select a PVC name for PVC storage'
    }
    if (form.storageType === 'scp') {
      if (!form.scpHost) return 'SCP host is required'
      if (!form.scpSecretName && !form.scpPassword) {
        return 'Select an SSH Secret or enter a temporary SSH password'
      }
    }
    return ''
  }

  function StorageFields() {
    return (
      <div className="field storage-box">
        <span className="field-label">Where to store pcap</span>
        <div className="seg storage-seg">
          <button type="button" className={form.storageType === 'default' ? 'active' : ''} onClick={() => setForm({ ...form, storageType: 'default' })}>Default</button>
          <button type="button" className={form.storageType === 'pvc' ? 'active' : ''} onClick={() => setForm({ ...form, storageType: 'pvc' })}>PVC</button>
          <button type="button" className={form.storageType === 'scp' ? 'active' : ''} onClick={() => setForm({ ...form, storageType: 'scp' })}>SCP / bastion</button>
        </div>
        <span className="iface-note">
          Default keeps the file on the operator volume. PVC copies into a claim in this namespace. SCP uses an SSH Secret or a temporary password (keys stay out of the UI).
        </span>
        {form.storageType === 'pvc' && (
          <CompactSelect
            label="PVC name"
            value={form.pvcName}
            onChange={(v) => setForm({ ...form, pvcName: v })}
            options={pvcs.map((p) => ({ value: p.name, label: `${p.name}${p.phase ? ` (${p.phase})` : ''}${p.capacity ? ` · ${p.capacity}` : ''}` }))}
            placeholder={pvcs.length ? 'Select PVC…' : 'No PVCs in namespace'}
            required
          />
        )}
        {form.storageType === 'scp' && (
          <>
            <label className="field">
              <span className="field-label">Remote host</span>
              <input className="compact-input mono" value={form.scpHost} onChange={(e) => setForm({ ...form, scpHost: e.target.value })} placeholder="bastion.example.com" required />
            </label>
            <label className="field">
              <span className="field-label">SSH user</span>
              <input className="compact-input" value={form.scpUser} onChange={(e) => setForm({ ...form, scpUser: e.target.value })} placeholder="lab-user" />
            </label>
            <label className="field">
              <span className="field-label">Remote directory</span>
              <input className="compact-input mono" value={form.scpRemoteDir} onChange={(e) => setForm({ ...form, scpRemoteDir: e.target.value })} placeholder="/tmp/pcaps" />
            </label>
            <CompactSelect
              label="SSH Secret (optional)"
              value={form.scpSecretName}
              onChange={(v) => setForm({ ...form, scpSecretName: v, scpPassword: v ? '' : form.scpPassword })}
              options={sshSecrets.map((s) => s.name)}
              placeholder={sshSecrets.length ? 'Select secret…' : 'No ssh-privatekey Secrets found'}
            />
            {!form.scpSecretName && (
              <label className="field">
                <span className="field-label">SSH password (temporary)</span>
                <input
                  className="compact-input"
                  type="password"
                  autoComplete="new-password"
                  value={form.scpPassword}
                  onChange={(e) => setForm({ ...form, scpPassword: e.target.value })}
                  placeholder="Used once; stored as an ephemeral Secret"
                />
              </label>
            )}
            <span className="iface-note">
              Prefer a Secret: oc -n {form.namespace || DEFAULT_NS} create secret generic pcap-scp --from-file=ssh-privatekey=PATH_TO_KEY
              {' '}— or enter a temporary password when no Secret exists (lab/bastion only).
            </span>
          </>
        )}
      </div>
    )
  }

  async function onCreate(e) {
    e.preventDefault()
    const storageErr = validateStorage()
    if (storageErr) {
      setError(storageErr)
      return
    }
    setBusy(true)
    setError('')
    try {
      const created = await api.createCapture({
        name: form.name || undefined,
        namespace: form.namespace || DEFAULT_NS,
        spec: buildSpec(form.targetType, form),
      })
      setSelected(created)
      await refresh()
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  function updateTarget(id, patch) {
    setTargets((prev) => prev.map((t) => (t.id === id ? { ...t, ...patch } : t)))
  }

  function addTarget(type) {
    const t = newTarget(type)
    if (type === 'Node' && nodes.length) {
      const worker = nodes.find((n) => (n.roles || []).includes('worker')) || nodes[0]
      t.nodeName = worker.name
    }
    setTargets((prev) => [...prev, t])
  }

  function removeTarget(id) {
    setTargets((prev) => (prev.length <= 1 ? prev : prev.filter((t) => t.id !== id)))
  }

  function buildBatchTargets() {
    return targets.map((t) => {
      const ifaces = t.iface && t.iface !== 'any' ? [t.iface] : ['any']
      if (t.type === 'Node') {
        return { type: 'Node', nodeName: t.nodeName, interfaces: ifaces }
      }
      return {
        type: 'Pod',
        podNamespace: t.podNamespace,
        podName: t.podName,
        interfaces: ifaces,
      }
    })
  }

  async function onStartBatch(e) {
    e.preventDefault()
    for (const t of targets) {
      if (t.type === 'Node' && !t.nodeName) {
        setError('Each node target needs a node selected')
        return
      }
      if (t.type === 'Pod' && (!t.podNamespace || !t.podName)) {
        setError('Each pod target needs namespace and pod')
        return
      }
    }
    if (mode === 'rolling' && !form.matchIPs.trim()) {
      setError('Rolling mode requires at least one match IP (traffic flow filter)')
      return
    }
    const storageErr = validateStorage()
    if (storageErr) {
      setError(storageErr)
      return
    }
    setBusy(true)
    setError('')
    try {
      const matchIPs = form.matchIPs.split(/[,\s]+/).map((s) => s.trim()).filter(Boolean)
      const sess = await api.startBatch({
        mode: mode === 'rolling' ? 'rolling' : 'simultaneous',
        namespace: form.namespace || DEFAULT_NS,
        duration: form.duration || '30s',
        filter: form.filter || '',
        matchIPs,
        maxRounds: parseInt(form.maxRounds, 10) || 5,
        minBytes: parseInt(form.minBytes, 10) || 64,
        maxBytes: parseInt(form.maxBytes, 10) || 0,
        targets: buildBatchTargets(),
        storage: buildStorageSpec(),
      })
      setBatchSession(sess)
      await refresh()
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  async function onDelete(cap) {
    if (!cap) return
    setBusy(true)
    try {
      await api.deleteCapture(cap.metadata.namespace, cap.metadata.name)
      if (selected?.metadata?.name === cap.metadata.name) setSelected(null)
      await refresh()
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  const nodeOptions = nodes.map((n) => ({
    value: n.name,
    label: `${n.name}${(n.roles || []).length ? ` [${n.roles.join(',')}]` : ''}${n.ready ? '' : ' (NotReady)'}`,
  }))
  const nsOptions = (namespaces.length ? namespaces : ['default']).map((ns) => ns)
  const podOptions = pods.map((p) => ({
    value: p.name,
    label: `${p.name}${p.nodeName ? ` @ ${p.nodeName}` : ''}`,
  }))

  const modeTitle = mode === 'rolling' ? 'Rolling capture' : mode === 'simultaneous' ? 'Simultaneous capture' : 'New capture'

  return (
    <div className="app">
      <header className="topbar">
        <div className="brand">
          <h1>Packet Capture</h1>
          <span className="tag">OPERATOR</span>
        </div>
        <div className="top-actions">
          <span className={`status-dot ${apiOk ? 'ok' : ''}`} title={apiOk ? 'API reachable' : 'API down'} />
          <button className="ghost" type="button" onClick={refresh}>Refresh</button>
        </div>
      </header>

      <section className="stats">
        <div className="stat"><div className="label">Total</div><div className="value">{stats.total}</div></div>
        <div className="stat"><div className="label">Running</div><div className="value">{stats.running}</div></div>
        <div className="stat"><div className="label">Succeeded</div><div className="value">{stats.ok}</div></div>
        <div className="stat"><div className="label">Failed</div><div className="value">{stats.failed}</div></div>
      </section>

      <main className="layout">
        <aside className="panel form-panel">
          <div className="panel-header"><h2>{modeTitle}</h2></div>
          <div className="panel-body">
            <div className="field mode-field">
              <span className="field-label">Capture mode</span>
              <div className="seg seg-3 mode-seg">
                <button type="button" className={mode === 'single' ? 'active' : ''} onClick={() => setMode('single')}>
                  Single
                </button>
                <button type="button" className={mode === 'simultaneous' ? 'active' : ''} onClick={() => setMode('simultaneous')}>
                  Simultaneous
                </button>
                <button type="button" className={mode === 'rolling' ? 'active' : ''} onClick={() => setMode('rolling')}>
                  Rolling
                </button>
              </div>
              <p className="mode-hint">
                {mode === 'single' && 'One node or pod. Switch to Simultaneous to capture many places at once (each with its own interface).'}
                {mode === 'simultaneous' && 'Add multiple nodes/pods below. Pick a different interface per target, then start — all run together.'}
                {mode === 'rolling' && 'Same multi-target layout as Simultaneous, plus match-IP analysis: timed rounds prune empty pcaps until traffic matches or max rounds.'}
              </p>
            </div>

            {mode === 'single' ? (
              <form className="form-grid" onSubmit={onCreate}>
                <label className="field">
                  <span className="field-label">Name (optional)</span>
                  <input className="compact-input" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} placeholder="auto if empty" />
                </label>
                <label className="field">
                  <span className="field-label">CR namespace</span>
                  <input className="compact-input" value={form.namespace} onChange={(e) => setForm({ ...form, namespace: e.target.value })} />
                </label>
                <div className="field">
                  <span className="field-label">Target</span>
                  <div className="seg">
                    <button type="button" className={form.targetType === 'Node' ? 'active' : ''} onClick={() => setForm({ ...form, targetType: 'Node', interfaces: ['any'] })}>Node</button>
                    <button type="button" className={form.targetType === 'Pod' ? 'active' : ''} onClick={() => setForm({ ...form, targetType: 'Pod', interfaces: ['any'], podName: '' })}>Pod</button>
                  </div>
                </div>
                {form.targetType === 'Node' ? (
                  <CompactSelect label="Node" value={form.nodeName} onChange={(v) => setForm({ ...form, nodeName: v, interfaces: ['any'] })} options={nodeOptions} required />
                ) : (
                  <>
                    <CompactSelect label="Pod namespace" value={form.podNamespace} onChange={(v) => setForm({ ...form, podNamespace: v, podName: '', interfaces: ['any'] })} options={nsOptions} />
                    <CompactSelect label="Pod" value={form.podName} onChange={(v) => setForm({ ...form, podName: v, interfaces: ['any'] })} options={podOptions} placeholder="Select a pod…" required />
                  </>
                )}
                <div className="iface-block">
                  <div className="iface-header">
                    <span className="field-label">{form.targetType === 'Node' ? 'Node interface' : 'Pod interface'}</span>
                    <div className="iface-actions">
                      <label className="tiny-check">
                        <input type="checkbox" checked={showAllIfaces} onChange={(e) => setShowAllIfaces(e.target.checked)} />
                        all
                      </label>
                      <button type="button" className="ghost tiny" onClick={loadInterfaces} disabled={ifacesLoading || (form.targetType === 'Pod' && !form.podName)}>
                        {ifacesLoading ? '…' : 'Rescan'}
                      </button>
                    </div>
                  </div>
                  <select className="compact-select iface-select" value={(form.interfaces || [])[0] || 'any'} onChange={(e) => setForm({ ...form, interfaces: [e.target.value] })} disabled={ifacesLoading}>
                    {visibleIfaces.map((iface) => (
                      <option key={iface.name} value={iface.name}>
                        {iface.name}
                        {iface.state && iface.state !== 'pseudo' ? ` (${iface.state})` : ''}
                        {iface.addresses?.[0] ? ` — ${iface.addresses[0]}` : ''}
                      </option>
                    ))}
                  </select>
                  <div className="iface-multi">
                    {visibleIfaces.filter((i) => i.name !== 'any').slice(0, showAllIfaces ? 40 : 12).map((iface) => (
                      <button key={iface.name} type="button" className={`chip ${(form.interfaces || []).includes(iface.name) ? 'on' : ''}`} onClick={() => toggleIface(iface.name)} title={(iface.addresses || []).join(', ')}>
                        {iface.name}
                      </button>
                    ))}
                    {(form.interfaces || []).includes('any') && <span className="chip on locked">any</span>}
                  </div>
                  {ifaceError && <div className="error">{ifaceError}</div>}
                </div>
                <label className="field">
                  <span className="field-label">Duration</span>
                  <input className="compact-input" value={form.duration} onChange={(e) => setForm({ ...form, duration: e.target.value })} placeholder="30s" />
                </label>
                <label className="field">
                  <span className="field-label">BPF filter</span>
                  <input className="compact-input mono" value={form.filter} onChange={(e) => setForm({ ...form, filter: e.target.value })} placeholder="tcp port 443" />
                </label>
                <StorageFields />
                <button className="primary" type="submit" disabled={busy}>{busy ? 'Starting…' : 'Start capture'}</button>
                {error && <div className="error">{error}</div>}
              </form>
            ) : (
              <form className="form-grid" onSubmit={onStartBatch}>
                <p className="sim-help">
                  {mode === 'rolling'
                    ? 'Rolling runs timed rounds on every target (each with its own interface). When a round ends, pcaps are checked for your match IPs. If none match, old pcaps are deleted and a new round starts until success or max rounds.'
                    : 'Each target has its own interface. All captures start together and share a batch id.'}
                </p>

                <label className="field">
                  <span className="field-label">CR namespace</span>
                  <input className="compact-input" value={form.namespace} onChange={(e) => setForm({ ...form, namespace: e.target.value })} />
                </label>

                <div className="field">
                  <div className="iface-header">
                    <span className="field-label">Targets ({targets.length})</span>
                    <div className="iface-actions">
                      <button type="button" className="ghost tiny" onClick={() => addTarget('Node')}>+ Node</button>
                      <button type="button" className="ghost tiny" onClick={() => addTarget('Pod')}>+ Pod</button>
                    </div>
                  </div>
                  <div className="target-list">
                    {targets.map((t, idx) => {
                      const opts = (t.ifaceOptions || []).filter((i) => showAllIfaces || isPrimaryIface(i.name) || i.name === t.iface)
                      const podOpts = (targetPods[t.id] || []).map((p) => ({
                        value: p.name,
                        label: `${p.name}${p.nodeName ? ` @ ${p.nodeName}` : ''}`,
                      }))
                      return (
                        <div key={t.id} className="target-card">
                          <div className="target-card__head">
                            <strong>#{idx + 1} {t.type}</strong>
                            <button type="button" className="ghost tiny" onClick={() => removeTarget(t.id)} disabled={targets.length <= 1}>Remove</button>
                          </div>
                          <div className="seg">
                            <button type="button" className={t.type === 'Node' ? 'active' : ''} onClick={() => updateTarget(t.id, { type: 'Node', podName: '', iface: 'any' })}>Node</button>
                            <button type="button" className={t.type === 'Pod' ? 'active' : ''} onClick={() => updateTarget(t.id, { type: 'Pod', nodeName: '', iface: 'any' })}>Pod</button>
                          </div>
                          {t.type === 'Node' ? (
                            <CompactSelect
                              label="Node"
                              value={t.nodeName}
                              onChange={(v) => updateTarget(t.id, { nodeName: v, iface: 'any' })}
                              options={nodeOptions}
                              required
                            />
                          ) : (
                            <>
                              <CompactSelect
                                label="Pod namespace"
                                value={t.podNamespace}
                                onChange={(v) => updateTarget(t.id, { podNamespace: v, podName: '', iface: 'any' })}
                                options={nsOptions}
                              />
                              <CompactSelect
                                label="Pod"
                                value={t.podName}
                                onChange={(v) => updateTarget(t.id, { podName: v, iface: 'any' })}
                                options={podOpts}
                                placeholder="Select a pod…"
                                required
                              />
                            </>
                          )}
                          <label className="field">
                            <span className="field-label">
                              Interface {t.ifaceLoading ? '(scanning…)' : ''}
                            </span>
                            <select
                              className="compact-select"
                              value={t.iface || 'any'}
                              onChange={(e) => updateTarget(t.id, { iface: e.target.value })}
                              disabled={t.ifaceLoading}
                            >
                              {(opts.length ? opts : [{ name: 'any' }]).map((iface) => (
                                <option key={iface.name} value={iface.name}>
                                  {iface.name}
                                  {iface.addresses?.[0] ? ` — ${iface.addresses[0]}` : ''}
                                </option>
                              ))}
                            </select>
                          </label>
                          {t.ifaceError && <div className="error">{t.ifaceError}</div>}
                          <button type="button" className="ghost tiny" onClick={() => loadTargetIfaces(t)} disabled={t.ifaceLoading}>
                            Rescan ifaces
                          </button>
                        </div>
                      )
                    })}
                  </div>
                </div>

                {mode === 'rolling' && (
                  <>
                    <label className="field">
                      <span className="field-label">Match IPs (traffic flow)</span>
                      <input
                        className="compact-input mono"
                        value={form.matchIPs}
                        onChange={(e) => setForm({ ...form, matchIPs: e.target.value })}
                        placeholder="10.0.1.5, 192.168.1.10"
                        required
                      />
                      <span className="iface-note">After each round, pcaps are analyzed. If any contain these IPs (and meet min size), all captures stop successfully. Otherwise older pcaps are deleted and a new round starts.</span>
                    </label>
                    <label className="field">
                      <span className="field-label">Max rounds</span>
                      <input className="compact-input" value={form.maxRounds} onChange={(e) => setForm({ ...form, maxRounds: e.target.value })} placeholder="5" />
                    </label>
                    <label className="field">
                      <span className="field-label">Min meaningful size (bytes)</span>
                      <input className="compact-input" value={form.minBytes} onChange={(e) => setForm({ ...form, minBytes: e.target.value })} placeholder="64" />
                    </label>
                    <label className="field">
                      <span className="field-label">Max pcap size per target (bytes, optional)</span>
                      <input className="compact-input" value={form.maxBytes} onChange={(e) => setForm({ ...form, maxBytes: e.target.value })} placeholder="e.g. 10485760" />
                      <span className="iface-note">Stops that target early when the file reaches this size (time limit still applies).</span>
                    </label>
                  </>
                )}

                <label className="field">
                  <span className="field-label">{mode === 'rolling' ? 'Round duration (time limit)' : 'Duration'}</span>
                  <input className="compact-input" value={form.duration} onChange={(e) => setForm({ ...form, duration: e.target.value })} placeholder="30s" />
                </label>
                <label className="field">
                  <span className="field-label">Extra BPF filter (optional)</span>
                  <input className="compact-input mono" value={form.filter} onChange={(e) => setForm({ ...form, filter: e.target.value })} placeholder="tcp port 443" />
                </label>

                <StorageFields />

                <button className="primary" type="submit" disabled={busy}>
                  {busy
                    ? 'Starting…'
                    : mode === 'rolling'
                      ? `Start rolling (${targets.length} targets)`
                      : `Start ${targets.length} simultaneous capture${targets.length === 1 ? '' : 's'}`}
                </button>
                {error && <div className="error">{error}</div>}
                {batchSession && (
                  <div className="batch-status">
                    <div><span>Session</span><strong className="mono">{batchSession.id}</strong></div>
                    <div><span>Phase</span><strong>{batchSession.phase}</strong></div>
                    <div><span>Round</span><strong>{batchSession.round}/{batchSession.maxRounds}</strong></div>
                    <div><span>Status</span><strong>{batchSession.message}</strong></div>
                    {batchSession.matchedFiles?.length > 0 && (
                      <div><span>Matched</span><strong className="mono">{batchSession.matchedFiles.join(', ')}</strong></div>
                    )}
                  </div>
                )}
              </form>
            )}
          </div>
        </aside>

        <section className="panel">
          <div className="panel-header">
            <h2>Capture history</h2>
            <span className="mono muted-sm">auto-refresh 4s</span>
          </div>
          <div className="panel-body" style={{ padding: 0 }}>
            {captures.length === 0 ? (
              <div className="empty">No captures yet.</div>
            ) : (
              <div className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>Name</th>
                      <th>Batch</th>
                      <th>Phase</th>
                      <th>Node</th>
                      <th>Iface</th>
                      <th>Filename</th>
                      <th>Created</th>
                    </tr>
                  </thead>
                  <tbody>
                    {sortedCaptures.map((c) => {
                        const sel = selected && captureKey(selected) === captureKey(c)
                        const ifacesLabel = (c.spec?.interfaces || []).length
                          ? c.spec.interfaces.join(',')
                          : 'any'
                        const batch = c.metadata?.labels?.['pcap.io/batch'] || ''
                        const round = c.metadata?.labels?.['pcap.io/round']
                        return (
                          <tr
                            key={captureKey(c)}
                            className={sel ? 'selected' : ''}
                            onClick={() => setSelected(c)}
                          >
                            <td className="mono">{c.metadata.name}</td>
                            <td>
                              {batch ? (
                                <span className="batch-pill" title={`${batch}${round ? ` round ${round}` : ''}`}>
                                  {(batch.replace(/^batch-/, '').slice(-8))}
                                  {round ? ` r${round}` : ''}
                                </span>
                              ) : (
                                <span className="muted-sm">—</span>
                              )}
                            </td>
                            <td><span className={phaseClass(c.status?.phase)}>{c.status?.phase || 'Pending'}</span></td>
                            <td className="mono">{c.status?.nodeName || '—'}</td>
                            <td className="mono">{ifacesLabel}</td>
                            <td className="mono truncate">{c.status?.filename || '—'}</td>
                            <td className="mono">{c.metadata.creationTimestamp?.replace('T', ' ').replace(/\.\d+Z$/, 'Z')}</td>
                          </tr>
                        )
                      })}
                  </tbody>
                </table>
              </div>
            )}

            {selected && (
              <div key={captureKey(selected)} className="detail detail-enter">
                <h3>{selected.metadata.namespace}/{selected.metadata.name}</h3>
                <div className="pipeline">
                  {(selected.status?.pipeline || [
                    { name: 'Validate', status: 'Pending' },
                    { name: 'Schedule', status: 'Pending' },
                    { name: 'Capture', status: 'Pending' },
                    { name: 'Upload', status: 'Pending' },
                    { name: 'Ready', status: 'Pending' },
                  ]).map((step) => (
                    <div key={step.name} className={`step ${step.status || 'Pending'}`}>
                      <div className="name">{step.name}</div>
                      <div className="state">{step.status || 'Pending'}</div>
                    </div>
                  ))}
                </div>
                <div className="meta-grid">
                  <div><span>Phase</span><strong>{selected.status?.phase || '—'}</strong></div>
                  <div><span>Interfaces</span><strong>{(selected.spec?.interfaces || []).join(', ') || 'any'}</strong></div>
                  <div><span>Node</span><strong>{selected.status?.nodeName || '—'}</strong></div>
                  <div><span>Filename</span><strong className="truncate">{selected.status?.filename || '—'}</strong></div>
                  <div><span>Storage</span><strong>{selected.spec?.storage?.type || 'default'}</strong></div>
                  <div><span>Exported</span><strong className="truncate">{selected.status?.artifacts?.[0]?.exportedTo || '—'}</strong></div>
                </div>
                <div className="row-actions">
                  {selected.status?.phase === 'Succeeded' && (
                    <a
                      className="primary"
                      style={{ textDecoration: 'none', display: 'inline-flex', alignItems: 'center' }}
                      href={api.downloadURL(selected.metadata.namespace, selected.metadata.name)}
                    >
                      Download pcap
                    </a>
                  )}
                  <button className="ghost" type="button" onClick={() => refresh()}>Reload</button>
                  <button className="danger" type="button" onClick={() => onDelete(selected)}>Delete</button>
                </div>
              </div>
            )}
          </div>
        </section>
      </main>
    </div>
  )
}
