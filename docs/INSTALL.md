# Install Packet Capture Operator

Works on **OpenShift Container Platform 4.12+** (forward-compatible toward OCP 5).  
Requires `cluster-admin` (or equivalent) for CRDs, SCC, OLM, and Console plugin enablement.

**Current product tag:** `0.2.0-beta.2` (from `VERSION`). The OLM CSV package name remains `pcap-operator.v0.1.0` until OperatorHub catalogue graduation.

## Recommended — bastion one-shot

```bash
oc login ...
git clone https://github.com/csharmared/pcap-operator-public.git
cd pcap-operator-public
git checkout v0.2.0-beta.2   # or main
./hack/install.sh
```

This builds images in-cluster and installs via OLM **CatalogSource + Subscription** so **Packet Capture Operator** appears under **Ecosystem → Installed Operators** with a real **Subscription** tab. It also installs:

- CRD `packetcaptures.network.pcap.io`
- Capture ServiceAccount + SCC
- Dashboard Route
- Console plugin (`Networking → Packet Capture`)
- Artifact PVC `pcap-artifacts` + CSV volume/`fsGroup` patch (beta default; `ENABLE_PVC=0` to skip)

Useful env vars:

| Env | Default | Meaning |
|-----|---------|---------|
| `ENABLE_PVC` | `1` | Create/mount `pcap-artifacts` on the operator |
| `SKIP_BUILD` | `0` | Reuse existing ImageStream tags when `1` |
| `INSTALL_TAG` | `v$(cat VERSION)-<epoch>` | Immutable image tag for this install |
| `PCAP_NAMESPACE` | `pcap-system` | Install namespace |

## Pre-built images (skip in-cluster build)

```bash
export SKIP_BUILD=1
export INSTALL_TAG=v0.2.0-beta.2
export IMG_OPERATOR=quay.io/<your-org>/pcap-operator:$INSTALL_TAG
export IMG_CAPTURE=quay.io/<your-org>/pcap-capture:$INSTALL_TAG
export IMG_CONSOLE_PLUGIN=quay.io/<your-org>/pcap-console-plugin:$INSTALL_TAG
./hack/install.sh
```

Build & push yourself:

```bash
export VERSION=0.2.0-beta.2
export REGISTRY=quay.io/<your-org>
make docker-build docker-push \
  IMG_OPERATOR=$REGISTRY/pcap-operator:$VERSION \
  IMG_CAPTURE=$REGISTRY/pcap-capture:$VERSION \
  IMG_CONSOLE_PLUGIN=$REGISTRY/pcap-console-plugin:$VERSION
```

## Troubleshooting

If you see:

```text
error: "pcap-console-plugin:latest" is not currently pointing to an image
```

the console-plugin **build failed** before producing an image (often on older
Dockerfiles that ran `microdnf install nginx` on bare UBI). Check:

```bash
oc -n pcap-system get builds
oc -n pcap-system logs -f build/pcap-console-plugin-<N>
```

Then pull the latest repo and re-run `./hack/install.sh` (runtime image is now
`ubi9/nginx-124`, which does not need microdnf for nginx).

## Verify

```bash
oc -n pcap-system get csv
oc -n pcap-system get deploy,route,consoleplugin
oc get crd packetcaptures.network.pcap.io
```

Dashboard:

```bash
oc -n pcap-system get route pcap-dashboard
```

## Uninstall

```bash
./hack/cleanup.sh
```

Removes Subscription/CSV/catalog, builds, Console plugin, artifact PVC, export Jobs, and ephemeral SCP Secrets (`pcap.io/ephemeral-scp=true`).

Optional:

```bash
DELETE_NS=0 ./hack/cleanup.sh          # keep namespace
KEEP_CRD=1 ./hack/cleanup.sh           # leave PacketCapture CRD
PCAP_NAMESPACE=my-ns ./hack/cleanup.sh # custom namespace
```

## Per-capture storage (dashboard)

Above **Start capture**, choose **Default**, **PVC**, or **SCP / bastion** (SSH Secret or temporary password). Details: **[STORAGE.md](STORAGE.md)**.

## OLM bundle / catalog (optional)

For OperatorHub-style catalogs, build the bundle image and index it with `opm`, then create a `CatalogSource` + `Subscription` for package `pcap-operator` channel `alpha`. The bastion script above is enough for most lab and field installs.
