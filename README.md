# Packet Capture Operator

OpenShift operator for **node** and **pod** packet captures driven by a `PacketCapture` custom resource.

**Current release: [`0.2.0-beta.2`](https://github.com/csharmared/pcap-operator-public/releases/tag/v0.2.0-beta.2)** (first catalogue release was `0.1.0` — see `CHANGELOG.md`). OperatorHub tile icon lives in `assets/` / CSV `spec.icon` (Community branding only — no Red Hat marks).

- Filename: `<nodename>_<podname>_<namespace>_<timestamp>_<node|pod>.pcap`
- Dashboard UI (Route) for create / pipeline status / download
- **Where to store pcap** — Default, PVC, or SCP (SSH Secret or temporary password)
- **Simultaneous capture** — multiple nodes/pods, each with its own interface
- **Rolling capture** — timed rounds with match-IP analysis; prune and retry until traffic is found
- Interface picker (primary + secondary NICs)
- OpenShift **Console plugin** under Networking
- OLM **CatalogSource + Subscription** — Packet Capture Operator under Installed Operators (with Subscription channel)
- Packaged for **RHOCP / Operator catalogue** contribution (`docs/CATALOG.md`)

Compatible with **OpenShift 4.12+** (forward-compatible toward OCP 5).

## Quick install (bastion)

On any host with `oc` logged in as `cluster-admin` (typically the bastion):

```bash
git clone https://github.com/csharmared/pcap-operator-public.git
cd pcap-operator-public
git checkout v0.2.0-beta.2   # or main
./hack/install.sh
```

The script:

1. Creates namespace `pcap-system`
2. Builds operator, capture, console-plugin, **bundle**, and **catalog** images in-cluster (tag from `VERSION`, e.g. `0.2.0-beta.2`)
3. Creates **CatalogSource** + **Subscription** (channel `alpha`) so the operator has a real Subscription
4. Enables the Console plugin and dashboard Route
5. (Beta default) Creates `pcap-artifacts` PVC and patches the CSV for PVC + `fsGroup` (`ENABLE_PVC=0` to skip)

Verify:

```bash
oc -n pcap-system get subscription,csv
# NAME            PACKAGE         SOURCE                   CHANNEL
# pcap-operator   pcap-operator   pcap-operator-catalog    alpha

oc get crd packetcaptures.network.pcap.io
oc -n pcap-system get route pcap-dashboard
```

In the OpenShift console: **Ecosystem → Installed Operators → Packet Capture Operator → Subscription**.

Cleanup:

```bash
./hack/cleanup.sh
```

Architecture (flows, storage, code map): **[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)** · PDF: **[docs/PacketCapture-Operator-Architecture.pdf](docs/PacketCapture-Operator-Architecture.pdf)**

Catalogue / OperatorHub: **[docs/OPERATORHUB.md](docs/OPERATORHUB.md)** · RHOCP notes: **[docs/CATALOG.md](docs/CATALOG.md)**

## Capture approach

| Target | Method |
|--------|--------|
| Pod | Host mount + `crictl inspectp` + `nsenter --net` + `tcpdump` |
| Node | Privileged `hostNetwork` Job running `tcpdump` |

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

## Repository layout

```
api/                 PacketCapture CRD types
cmd/                 Operator entrypoint
internal/            Controllers, capture Jobs, dashboard API
capture-image/       tcpdump Job image
ui/standalone/       Dashboard
ui/console-plugin/   Console dynamic plugin
config/              CRD, RBAC, SCC, Route, ConsolePlugin, OLM, Builds
bundle/              OLM bundle manifests + metadata
hack/install.sh      One-shot bastion install
docs/INSTALL.md      Extra options (pre-built images, uninstall)
```

## Optional: pre-built images

If you already pushed images to a registry the cluster can pull:

```bash
export SKIP_BUILD=1
export INSTALL_TAG=v0.2.0-beta.2
export IMG_OPERATOR=quay.io/<org>/pcap-operator:$INSTALL_TAG
export IMG_CAPTURE=quay.io/<org>/pcap-capture:$INSTALL_TAG
export IMG_CONSOLE_PLUGIN=quay.io/<org>/pcap-console-plugin:$INSTALL_TAG
./hack/install.sh
```

Full details: **[docs/INSTALL.md](docs/INSTALL.md)** · Storage: **[docs/STORAGE.md](docs/STORAGE.md)**
## Development

```bash
go test ./...
cd ui/standalone && npm ci && npm run build
go build -o bin/manager ./cmd
```

## Security notes

- Capture Jobs use a dedicated SCC / privileged ServiceAccount (`pcap-capture`), shipped with the install.
