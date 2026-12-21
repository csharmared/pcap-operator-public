import * as React from 'react'
import './pcap.css'

/**
 * Console dynamic plugin page for Packet Capture.
 * Links into the operator CR list and dashboard Route.
 */
const PcapPage: React.FC = () => {
  const [health, setHealth] = React.useState<string>('checking…')

  React.useEffect(() => {
    let cancelled = false
    const candidates = [
      '/api/proxy/namespace/pcap-system/service/pcap-operator:80/api/v1/health',
    ]
    ;(async () => {
      for (const path of candidates) {
        try {
          const res = await fetch(path)
          if (res.ok && !cancelled) {
            setHealth('ok')
            return
          }
        } catch {
          /* try next */
        }
      }
      if (!cancelled) {
        setHealth('use dashboard Route / Application menu link')
      }
    })()
    return () => {
      cancelled = true
    }
  }, [])

  return (
    <div className="pcap-console">
      <div className="pcap-console__header">
        <div>
          <h1 className="co-m-pane__heading">Packet Capture</h1>
          <p>
            Capture node and pod traffic with <code>PacketCapture</code> CRs. Operator API:{' '}
            <strong>{health}</strong>.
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
            <a href="/k8s/ns/pcap-system/route.route.openshift.io/pcap-dashboard">Open Route</a>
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
            Open the <strong>Packet Capture Dashboard</strong> from the Application menu (Networking), or the Route
            above.
          </li>
          <li>
            Create a <code>PacketCapture</code> for a <strong>Node</strong> or <strong>Pod</strong>, pick an interface
            (primary/secondary), then download the pcap when Ready.
          </li>
        </ol>
        <p className="pcap-console__hint">
          Tip: <code>oc -n pcap-system get route pcap-dashboard</code>
        </p>
      </div>
    </div>
  )
}

export default PcapPage
