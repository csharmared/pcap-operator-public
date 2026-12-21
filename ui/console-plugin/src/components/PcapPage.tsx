import * as React from 'react'
import './pcap.css'

const NS = 'pcap-system'
const ROUTE_NAME = 'pcap-dashboard'
const LIST_HREF = `/k8s/ns/${NS}/network.pcap.io~v1alpha1~PacketCapture`
const ROUTE_API = `/api/kubernetes/apis/route.openshift.io/v1/namespaces/${NS}/routes/${ROUTE_NAME}`

type Health = 'checking' | 'ok' | 'down'

/**
 * Compact console page: toolbar + embedded Packet Capture dashboard.
 */
const PcapPage: React.FC = () => {
  const [health, setHealth] = React.useState<Health>('checking')
  const [dashboardURL, setDashboardURL] = React.useState<string>('')
  const [routeError, setRouteError] = React.useState('')

  React.useEffect(() => {
    let cancelled = false
    ;(async () => {
      try {
        const res = await fetch(ROUTE_API, {
          headers: { Accept: 'application/json' },
        })
        if (!res.ok) throw new Error(`Route lookup failed (${res.status})`)
        const data = await res.json()
        const host = data?.spec?.host as string | undefined
        if (!host) throw new Error('Route has no host')
        const base = `https://${host}`
        if (!cancelled) {
          setDashboardURL(base)
          setRouteError('')
        }
        // Probe the same public API the dashboard uses (console service proxy is unreliable here).
        try {
          const healthRes = await fetch(`${base}/api/v1/health`)
          if (!cancelled) setHealth(healthRes.ok ? 'ok' : 'down')
        } catch {
          if (!cancelled) setHealth('down')
        }
      } catch (e) {
        if (!cancelled) {
          setRouteError(e instanceof Error ? e.message : 'Unable to resolve dashboard Route')
          setHealth('down')
        }
      }
    })()
    return () => {
      cancelled = true
    }
  }, [])

  return (
    <div className="pcap-console">
      <header className="pcap-bar">
        <div className="pcap-bar__title">
          <h1>Packet Capture</h1>
          <span className={`pcap-pill pcap-pill--${health}`}>
            {health === 'checking' ? 'API…' : health === 'ok' ? 'API ok' : 'API down'}
          </span>
        </div>
        <div className="pcap-bar__actions">
          <a className="pcap-link" href={LIST_HREF}>
            Captures
          </a>
          {dashboardURL ? (
            <a className="pcap-btn" href={dashboardURL} target="_blank" rel="noopener noreferrer">
              Open dashboard
            </a>
          ) : (
            <span className="pcap-muted">{routeError || 'Resolving Route…'}</span>
          )}
        </div>
      </header>

      {dashboardURL ? (
        <iframe
          className="pcap-frame"
          title="Packet Capture Dashboard"
          src={dashboardURL}
          referrerPolicy="no-referrer-when-downgrade"
        />
      ) : (
        <div className="pcap-fallback">
          <p>
            {routeError
              ? routeError
              : 'Loading dashboard Route…'}
          </p>
          <p className="pcap-muted">
            Fallback: <code>oc -n {NS} get route {ROUTE_NAME}</code>
          </p>
          <a className="pcap-link" href={LIST_HREF}>
            Open PacketCapture list
          </a>
        </div>
      )}
    </div>
  )
}

export default PcapPage
