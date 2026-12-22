# Install Packet Capture Operator

Works on **OpenShift Container Platform 4.12+** (forward-compatible toward OCP 5).  
Requires `cluster-admin` (or equivalent) for CRDs, SCC, OLM, and Console plugin enablement.

## Recommended — bastion one-shot

```bash
oc login ...
git clone https://github.com/csharmared/pcap-operator-public.git
cd pcap-operator-public
./hack/install.sh
```

This builds images in-cluster and installs via OLM **CatalogSource + Subscription** so **Packet Capture Operator** appears under **Ecosystem → Installed Operators** with a real **Subscription** tab. It also installs:

- CRD `packetcaptures.network.pcap.io`
- Capture ServiceAccount + SCC
- Dashboard Route
- Console plugin (`Networking → Packet Capture`)

## Pre-built images (skip in-cluster build)

```bash
export SKIP_BUILD=1
export IMG_OPERATOR=quay.io/<your-org>/pcap-operator:0.1.0
export IMG_CAPTURE=quay.io/<your-org>/pcap-capture:0.1.0
export IMG_CONSOLE_PLUGIN=quay.io/<your-org>/pcap-console-plugin:0.1.0
./hack/install.sh
```

Build & push yourself:

```bash
export VERSION=0.1.0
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
oc delete packetcaptures.network.pcap.io --all -A --wait=false || true
oc -n pcap-system delete csv pcap-operator.v0.1.0 --ignore-not-found
oc -n pcap-system delete operatorgroup pcap-operator --ignore-not-found
oc delete consolelink pcap-dashboard-link --ignore-not-found
oc delete consoleplugin pcap-console-plugin --ignore-not-found
oc delete -f config/console-plugin/deployment.yaml --ignore-not-found
oc delete -f config/route/route.yaml --ignore-not-found
oc delete -f config/rbac/role.yaml --ignore-not-found
oc delete -f config/scc/pcap-capture-scc.yaml --ignore-not-found
oc delete -f config/crd/bases/network.pcap.io_packetcaptures.yaml --ignore-not-found
oc delete -f config/build/buildconfigs.yaml --ignore-not-found
oc delete ns pcap-system --wait=false || true
```

## OLM bundle / catalog (optional)

For OperatorHub-style catalogs, build the bundle image and index it with `opm`, then create a `CatalogSource` + `Subscription` for package `pcap-operator` channel `alpha`. The bastion script above is enough for most lab and field installs.
