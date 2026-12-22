const BASE = ''

async function req(path, options = {}) {
  const res = await fetch(`${BASE}${path}`, {
    headers: { 'Content-Type': 'application/json', ...(options.headers || {}) },
    ...options,
  })
  if (!res.ok) {
    const text = await res.text()
    throw new Error(text || res.statusText)
  }
  if (res.status === 204) return null
  return res.json()
}

export const api = {
  health: () => req('/api/v1/health'),
  listCaptures: (namespace) =>
    req(`/api/v1/captures${namespace ? `?namespace=${encodeURIComponent(namespace)}` : ''}`),
  getCapture: (ns, name) => req(`/api/v1/captures/${ns}/${name}`),
  createCapture: (body) =>
    req('/api/v1/captures', { method: 'POST', body: JSON.stringify(body) }),
  deleteCapture: (ns, name) =>
    req(`/api/v1/captures/${ns}/${name}`, { method: 'DELETE' }),
  listNodes: () => req('/api/v1/nodes'),
  listNamespaces: () => req('/api/v1/namespaces'),
  listPods: (ns) => req(`/api/v1/namespaces/${ns}/pods`),
  listNodeInterfaces: (nodeName) =>
    req(`/api/v1/nodes/${encodeURIComponent(nodeName)}/interfaces`),
  listPodInterfaces: (ns, pod) =>
    req(`/api/v1/namespaces/${encodeURIComponent(ns)}/pods/${encodeURIComponent(pod)}/interfaces`),
  downloadURL: (ns, name) => `/api/v1/captures/${ns}/${name}/download`,
  startBatch: (body) =>
    req('/api/v1/batches', { method: 'POST', body: JSON.stringify(body) }),
  getBatch: (id) => req(`/api/v1/batches/${encodeURIComponent(id)}`),
  listBatches: () => req('/api/v1/batches'),
  listPVCs: (namespace) =>
    req(`/api/v1/pvcs${namespace ? `?namespace=${encodeURIComponent(namespace)}` : ''}`),
  listSSHSecrets: (namespace) =>
    req(`/api/v1/secrets${namespace ? `?namespace=${encodeURIComponent(namespace)}` : ''}`),
}
