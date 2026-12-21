# Packet Capture Operator

OpenShift operator for **node** and **pod** packet captures driven by a `PacketCapture` custom resource.

- Filename format: `<nodename>_<podname>_<namespace>_<timestamp>_<node|pod>.pcap`
- Dashboard UI (Route) for create / pipeline status / download
- Interface picker (primary + secondary NICs)
- OpenShift **Console plugin** + Networking **ConsoleLink** on install
- OLM **bundle** layout for catalog / OperatorHub-style install (RFE-ready)

Compatible with **OpenShift 4.12+**, structured for forward compatibility with OCP 5.

## Capture approach

| Target | Method |
|--------|--------|
| Pod | Host mount + `crictl inspectp` + `nsenter --net` + `tcpdump` |
| Node | Privileged `hostNetwork` Job running `tcpdump` |

## Quick start

```bash
# Build & push (set your registry)
export VERSION=0.1.0 REGISTRY=quay.io/<your-org>
make docker-build docker-push \
  IMG_OPERATOR=$REGISTRY/pcap-operator:$VERSION \
  IMG_CAPTURE=$REGISTRY/pcap-capture:$VERSION

# Install on a cluster where you are already logged in with oc
export IMG_OPERATOR=$REGISTRY/pcap-operator:$VERSION
export IMG_CAPTURE=$REGISTRY/pcap-capture:$VERSION
./hack/install.sh
```

Full install, OLM bundle, and uninstall steps: **[docs/INSTALL.md](docs/INSTALL.md)**

## Repository layout

```
api/                 PacketCapture CRD types
cmd/                 Operator entrypoint
internal/            Controllers, capture Jobs, dashboard API
capture-image/       tcpdump Job image
ui/standalone/       Dashboard
ui/console-plugin/   Console dynamic plugin sources
config/              CRD, RBAC, SCC, Deployment, Route, ConsolePlugin
bundle/              OLM bundle manifests + metadata
hack/                install / lab helpers
docs/                Install guide
```

## Example CR

```yaml
apiVersion: network.pcap.io/v1alpha1
kind: PacketCapture
metadata:
  name: demo-node
  namespace: pcap-system
spec:
  target:
    type: Node
    nodeName: worker-0
  interfaces: ["ens5"]
  duration: 30s
```

## Development

```bash
go test ./...
cd ui/standalone && npm ci && npm run build
go build -o bin/manager ./cmd
```

## Security notes

- Capture Jobs require a dedicated SCC / privileged SA (shipped as `pcap-capture`).
- Do not commit kubeconfigs, tokens, or customer cluster hostnames to this repository.
