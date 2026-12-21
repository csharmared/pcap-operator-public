import { useCallback, useEffect, useMemo, useState } from 'react'
import { api } from './api'

const DEFAULT_NS = 'pcap-system'

function phaseClass(phase) {
  return `badge ${phase || 'Pending'}`
}

/** Prefer primary/secondary NICs; hide noisy veth/hash names unless showAll. */
function isPrimaryIface(name) {
  if (!name) return false
  if (name === 'any' || name === 'lo') return true
  if (/^(eth|ens|enp|eno|bond|br-ex|vlan|macvlan|ipvlan|net\d)/i.test(name)) return true
  if (name === 'ovn-k8s-mp0') return true
  return false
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
  })

  const refresh = useCallback(async () => {
    try {
      const [caps, nodeList, nsList] = await Promise.all([
        api.listCaptures(),
        api.listNodes(),
        api.listNamespaces(),
      ])
      setCaptures(Array.isArray(caps) ? caps : [])
      setNodes(Array.isArray(nodeList) ? nodeList : [])
      setNamespaces(Array.isArray(nsList) ? nsList : [])
      setApiOk(true)
      setError('')
      if (selected) {
        const fresh = (Array.isArray(caps) ? caps : []).find(
          (c) => c.metadata?.name === selected.metadata?.name &&
            c.metadata?.namespace === selected.metadata?.namespace,
        )
        if (fresh) setSelected(fresh)
      }
    } catch (e) {
      setApiOk(false)
      setError(e.message)
    }
  }, [selected])

  useEffect(() => {
    refresh()
    const id = setInterval(refresh, 4000)
    return () => clearInterval(id)
  }, [refresh])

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

  async function onCreate(e) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const selectedIfaces = (form.interfaces || []).filter((n) => n && n !== 'any')
      const spec = {
        target: { type: form.targetType },
        duration: form.duration || '30s',
        filter: form.filter || '',
        ttlSecondsAfterFinished: 3600,
      }
      if (selectedIfaces.length) spec.interfaces = selectedIfaces
      if (form.targetType === 'Node') {
        spec.target.nodeName = form.nodeName
      } else {
        spec.target.pod = { namespace: form.podNamespace, name: form.podName }
      }
      const created = await api.createCapture({
        name: form.name || undefined,
        namespace: form.namespace || DEFAULT_NS,
        spec,
      })
      setSelected(created)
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
          <div className="panel-header"><h2>New capture</h2></div>
          <div className="panel-body">
            <form className="form-grid" onSubmit={onCreate}>
              <label className="field">
                <span className="field-label">Name (optional)</span>
                <input
                  className="compact-input"
                  value={form.name}
                  onChange={(e) => setForm({ ...form, name: e.target.value })}
                  placeholder="auto if empty"
                />
              </label>

              <label className="field">
                <span className="field-label">CR namespace</span>
                <input
                  className="compact-input"
                  value={form.namespace}
                  onChange={(e) => setForm({ ...form, namespace: e.target.value })}
                />
              </label>

              <div className="field">
                <span className="field-label">Target</span>
                <div className="seg">
                  <button
                    type="button"
                    className={form.targetType === 'Node' ? 'active' : ''}
                    onClick={() => setForm({ ...form, targetType: 'Node', interfaces: ['any'] })}
                  >
                    Node
                  </button>
                  <button
                    type="button"
                    className={form.targetType === 'Pod' ? 'active' : ''}
                    onClick={() => setForm({ ...form, targetType: 'Pod', interfaces: ['any'], podName: '' })}
                  >
                    Pod
                  </button>
                </div>
              </div>

              {form.targetType === 'Node' ? (
                <CompactSelect
                  label="Node"
                  value={form.nodeName}
                  onChange={(v) => setForm({ ...form, nodeName: v, interfaces: ['any'] })}
                  options={nodeOptions}
                  required
                />
              ) : (
                <>
                  <CompactSelect
                    label="Pod namespace"
                    value={form.podNamespace}
                    onChange={(v) => setForm({ ...form, podNamespace: v, podName: '', interfaces: ['any'] })}
                    options={nsOptions}
                  />
                  <CompactSelect
                    label="Pod"
                    value={form.podName}
                    onChange={(v) => setForm({ ...form, podName: v, interfaces: ['any'] })}
                    options={podOptions}
                    placeholder="Select a pod…"
                    required
                  />
                </>
              )}

              <div className="iface-block">
                <div className="iface-header">
                  <span className="field-label">
                    {form.targetType === 'Node' ? 'Node interface' : 'Pod interface'}
                  </span>
                  <div className="iface-actions">
                    <label className="tiny-check">
                      <input
                        type="checkbox"
                        checked={showAllIfaces}
                        onChange={(e) => setShowAllIfaces(e.target.checked)}
                      />
                      all
                    </label>
                    <button
                      type="button"
                      className="ghost tiny"
                      onClick={loadInterfaces}
                      disabled={ifacesLoading || (form.targetType === 'Pod' && !form.podName)}
                    >
                      {ifacesLoading ? '…' : 'Rescan'}
                    </button>
                  </div>
                </div>
                <select
                  className="compact-select iface-select"
                  value={(form.interfaces || [])[0] || 'any'}
                  onChange={(e) => setForm({ ...form, interfaces: [e.target.value] })}
                  disabled={ifacesLoading}
                >
                  {visibleIfaces.map((iface) => (
                    <option key={iface.name} value={iface.name}>
                      {iface.name}
                      {iface.state && iface.state !== 'pseudo' ? ` (${iface.state})` : ''}
                      {iface.addresses?.[0] ? ` — ${iface.addresses[0]}` : ''}
                    </option>
                  ))}
                </select>
                <div className="iface-multi">
                  {visibleIfaces.filter((i) => i.name !== 'any').slice(0, showAllIfaces ? 40 : 12).map((iface) => {
                    const checked = (form.interfaces || []).includes(iface.name)
                    return (
                      <button
                        key={iface.name}
                        type="button"
                        className={`chip ${checked ? 'on' : ''}`}
                        onClick={() => toggleIface(iface.name)}
                        title={(iface.addresses || []).join(', ')}
                      >
                        {iface.name}
                      </button>
                    )
                  })}
                  {(form.interfaces || []).includes('any') && (
                    <span className="chip on locked">any</span>
                  )}
                </div>
                {ifaceError && <div className="error">{ifaceError}</div>}
                <p className="iface-note">Pick one NIC (primary/secondary) or leave <span className="mono">any</span>.</p>
              </div>

              <label className="field">
                <span className="field-label">Duration</span>
                <input
                  className="compact-input"
                  value={form.duration}
                  onChange={(e) => setForm({ ...form, duration: e.target.value })}
                  placeholder="30s"
                />
              </label>

              <label className="field">
                <span className="field-label">BPF filter</span>
                <input
                  className="compact-input mono"
                  value={form.filter}
                  onChange={(e) => setForm({ ...form, filter: e.target.value })}
                  placeholder="tcp port 443"
                />
              </label>

              <button className="primary" type="submit" disabled={busy}>
                {busy ? 'Starting…' : 'Start capture'}
              </button>
              {error && <div className="error">{error}</div>}
            </form>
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
                      <th>Phase</th>
                      <th>Node</th>
                      <th>Iface</th>
                      <th>Filename</th>
                      <th>Created</th>
                    </tr>
                  </thead>
                  <tbody>
                    {captures
                      .slice()
                      .sort((a, b) => (b.metadata?.creationTimestamp || '').localeCompare(a.metadata?.creationTimestamp || ''))
                      .map((c) => {
                        const sel =
                          selected?.metadata?.name === c.metadata?.name &&
                          selected?.metadata?.namespace === c.metadata?.namespace
                        const ifacesLabel = (c.spec?.interfaces || []).length
                          ? c.spec.interfaces.join(',')
                          : 'any'
                        return (
                          <tr
                            key={`${c.metadata.namespace}/${c.metadata.name}`}
                            className={sel ? 'selected' : ''}
                            onClick={() => setSelected(c)}
                          >
                            <td className="mono">{c.metadata.name}</td>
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
              <div className="detail">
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
