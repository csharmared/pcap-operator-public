import * as React from 'react'
import './pcap.css'

const API_BASE =
  (window as any).PCAP_OPERATOR_URL ||
  '/api/proxy/namespace/pcap-system/service/pcap-operator:80'

type Capture = {
  metadata: { name: string; namespace: string; creationTimestamp?: string }
  spec?: { target?: { type?: string } }
  status?: {
    phase?: string
    nodeName?: string
    filename?: string
    message?: string
    pipeline?: { name: string; status: string }[]
    artifacts?: { downloadURL?: string; ready?: boolean }[]
  }
}

const PcapPage: React.FC = () => {
  const [captures, setCaptures] = React.useState<Capture[]>([])
  const [error, setError] = React.useState('')
  const [standaloneURL, setStandaloneURL] = React.useState('')

  React.useEffect(() => {
    let cancelled = false
    const load = async () => {
      try {
        const res = await fetch(`${API_BASE}/api/v1/captures`)
        if (!res.ok) throw new Error(await res.text())
        const data = await res.json()
        if (!cancelled) {
          setCaptures(Array.isArray(data) ? data : [])
          setError('')
        }
      } catch (e: any) {
        if (!cancelled) {
          setError(
            e?.message ||
              'Unable to reach pcap-operator API. Open the standalone dashboard Route, or ensure the Console plugin proxy is configured.',
          )
        }
      }
    }
    load()
    const id = setInterval(load, 5000)
    // Best-effort: console users can also open the Route
    setStandaloneURL('/pcap-system/pcap-dashboard')
    return () => {
      cancelled = true
      clearInterval(id)
    }
  }, [])

  return (
    <div className="pcap-console">
      <div className="pcap-console__header">
        <div>
          <h1>Packet Capture</h1>
          <p>Node and pod pcaps via PacketCapture CRs — pipeline status and downloads.</p>
        </div>
        <a className="pcap-console__btn" href={standaloneURL || '#'} target="_blank" rel="noreferrer">
          Open standalone dashboard
        </a>
      </div>

      {error && <div className="pcap-console__error">{error}</div>}

      <div className="pcap-console__stats">
        <div><span>Total</span><strong>{captures.length}</strong></div>
        <div><span>Running</span><strong>{captures.filter((c) => c.status?.phase === 'Running').length}</strong></div>
        <div><span>Succeeded</span><strong>{captures.filter((c) => c.status?.phase === 'Succeeded').length}</strong></div>
        <div><span>Failed</span><strong>{captures.filter((c) => c.status?.phase === 'Failed').length}</strong></div>
      </div>

      <table className="pcap-console__table">
        <thead>
          <tr>
            <th>Name</th>
            <th>Phase</th>
            <th>Node</th>
            <th>Filename</th>
            <th>Download</th>
          </tr>
        </thead>
        <tbody>
          {captures.length === 0 ? (
            <tr><td colSpan={5}>No captures found in cluster.</td></tr>
          ) : (
            captures.map((c) => (
              <tr key={`${c.metadata.namespace}/${c.metadata.name}`}>
                <td>{c.metadata.namespace}/{c.metadata.name}</td>
                <td>{c.status?.phase || 'Pending'}</td>
                <td>{c.status?.nodeName || '—'}</td>
                <td><code>{c.status?.filename || '—'}</code></td>
                <td>
                  {c.status?.phase === 'Succeeded' ? (
                    <a href={`${API_BASE}/api/v1/captures/${c.metadata.namespace}/${c.metadata.name}/download`}>
                      Download
                    </a>
                  ) : (
                    '—'
                  )}
                </td>
              </tr>
            ))
          )}
        </tbody>
      </table>
    </div>
  )
}

export default PcapPage
