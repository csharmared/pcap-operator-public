import * as React from 'react'
import './pcap.css'

/**
 * Console dynamic plugin page.
 * Embeds the operator dashboard Route when known; otherwise shows operator API status + link hints.
 */
const PcapPage: React.FC = () => {
  const [health, setHealth] = React.useState<string>('checking…')
  const [dashboardURL, setDashboardURL] = React.useState('')

  React.useEffect(() => {
    const apiBase =
      (window as any).SERVER_FLAGS?.basePath ||
      ''
    // Prefer same-cluster operator service via console proxy if available; else relative.
    const candidates = [
      '/api/proxy/namespace/pcap-system/service/pcap-operator:80/api/v1/health',
      '/api/v1/health',
    ]
    ;(async () => {
      for (const path of candidates) {
        try {
          const res = await fetch(path)
          if (res.ok) {
            setHealth('ok')
            break
          }
        } catch {
          /* try next */
        }
      }
      if (health === 'checking…') setHealth('unreachable from console proxy — use the dashboard Route')
    })()

    // Discover public Route via operator if proxied
    fetch('/api/proxy/namespace/pcap-system/service/pcap-operator:80/api/v1/health')
      .then(() => {
        // ConsoleLink / Application menu also points at the Route; keep a relative convenience path
        setDashboardURL('/pcap-system/pcap-dashboard')
      })
      .catch(() => undefined)
  }, [])

  return (
    <div className="pcap-console">
      <div className="pcap-console__header">
        <div>
          <h1 className="co-m-pane__heading">Packet Capture</h1>
          <p>
            Capture node and pod traffic with <code>PacketCapture</code> CRs. API status: <strong>{health}</strong>
            {apiBase ? '' : ''}.
          </p>
        </div>
      </div>

      <div className="pcap-console__stats">
        <div>
          <span>Operator</span>
          <strong>pcap-system</strong>
        </div>
        <div>
          <span>CRD</span>
          <strong>packetcaptures.network.pcap.io</strong>
        </div>
        <div>
          <span>Dashboard</span>
          <strong>
            <a href="/k8s/ns/pcap-system/route.route.openshift.io/pcap-dashboard" data-test="pcap-route-link">
              Open Route
            </a>
          </strong>
        </div>
        <div>
          <span>Create</span>
          <strong>
            <a href="/k8s/ns/pcap-system/network.pcap.io~v1alpha1~PacketCapture">PacketCapture list</a>
          </strong>
        </div>
      </div>

      <div className="pcap-console__panel">
        <h2>How to capture</h2>
        <ol>
          <li>
            Open the <strong>Packet Capture Dashboard</strong> from the Application menu (Networking), or the Route above.
          </li>
          <li>
            Create a <code>PacketCapture</code> for a <strong>Node</strong> or <strong>Pod</strong>, pick an interface
            (primary/secondary), then download the pcap when Ready.
          </li>
        </ol>
        {dashboardURL ? (
          <p className="pcap-console__hint">
            Tip: bookmark the dashboard Route from <code>oc -n pcap-system get route pcap-dashboard</code>.
          </p>
        ) : null}
      </div>
    </div>
  )
}

export default PcapPage
