# Install Packet Capture Operator

Works on **OpenShift Container Platform 4.12+** (forward-compatible toward OCP 5).  
Requires `cluster-admin` (or equivalent) for CRDs, SCC, and Console plugin enablement.

## Images

Build and push three artifacts to a registry your cluster can pull:

| Image | Purpose |
|-------|---------|
| `pcap-operator` | Operator + dashboard API/UI |
| `pcap-capture` | Privileged tcpdump Job image |
| `pcap-console-plugin` | OpenShift Console dynamic plugin |
| `pcap-operator-bundle` (optional) | OLM bundle for OperatorHub / catalog |

```bash
export VERSION=0.1.0
export REGISTRY=quay.io/<your-org>   # or any registry
export IMG_OPERATOR=$REGISTRY/pcap-operator:$VERSION
export IMG_CAPTURE=$REGISTRY/pcap-capture:$VERSION
export IMG_BUNDLE=$REGISTRY/pcap-operator-bundle:$VERSION

make docker-build docker-push \
  IMG_OPERATOR=$IMG_OPERATOR \
  IMG_CAPTURE=$IMG_CAPTURE

# Optional OLM bundle
make bundle-build IMG_OPERATOR=$IMG_OPERATOR IMG_CAPTURE=$IMG_CAPTURE IMG_BUNDLE=$IMG_BUNDLE
podman push $IMG_BUNDLE
```

## Option A — Manifest install (fastest)

```bash
export IMG_OPERATOR=quay.io/<your-org>/pcap-operator:0.1.0
export IMG_CAPTURE=quay.io/<your-org>/pcap-capture:0.1.0
./hack/install.sh
```

This installs:

- `PacketCapture` CRD  
- Operator Deployment + Route (dashboard)  
- Capture ServiceAccount + SCC  
- **ConsolePlugin** `pcap-console-plugin` and enables it on the cluster console  
- **ConsoleLink** under Application Menu → Networking  

Open the dashboard:

```bash
oc -n pcap-system get route pcap-dashboard
```

## Option B — OLM / OperatorHub style

1. Push the bundle image and index it in a catalog (e.g. `opm`).
2. Create a `CatalogSource` pointing at your catalog.
3. Create a `Subscription` for package `pcap-operator` channel `alpha`.

Example Subscription (adjust catalog source name):

```yaml
apiVersion: operators.coreos.com/v1alpha1
kind: Subscription
metadata:
  name: pcap-operator
  namespace: pcap-system
spec:
  channel: alpha
  name: pcap-operator
  source: pcap-catalog
  sourceNamespace: pcap-system
  installPlanApproval: Automatic
```

Also apply the SCC once per cluster (`config/scc/pcap-capture-scc.yaml`) if the CSV does not own it in your catalog packing flow.

## Verify

```bash
oc -n pcap-system get deploy,route,consoleplugin
oc get packetcaptures.network.pcap.io
```

Node capture sample:

```yaml
apiVersion: network.pcap.io/v1alpha1
kind: PacketCapture
metadata:
  name: demo-node
  namespace: pcap-system
spec:
  target:
    type: Node
    nodeName: <worker-node-name>
  interfaces: ["ens5"]   # or omit for any
  duration: 30s
```

Pod capture sample:

```yaml
apiVersion: network.pcap.io/v1alpha1
kind: PacketCapture
metadata:
  name: demo-pod
  namespace: pcap-system
spec:
  target:
    type: Pod
    pod:
      namespace: <ns>
      name: <pod>
  duration: 30s
```

Download when `status.phase=Succeeded` via the dashboard or `status.artifacts[].downloadURL`.

## Uninstall

```bash
oc delete packetcaptures.network.pcap.io --all -A --wait=false || true
oc delete consolelink pcap-dashboard-link --ignore-not-found
oc delete consoleplugin pcap-console-plugin --ignore-not-found
oc delete -f config/console-plugin/deployment.yaml --ignore-not-found
oc delete -f config/manager/deployment.yaml --ignore-not-found
oc delete -f config/route/route.yaml --ignore-not-found
oc delete -f config/rbac/role.yaml --ignore-not-found
oc delete -f config/scc/pcap-capture-scc.yaml --ignore-not-found
oc delete -f config/crd/bases/network.pcap.io_packetcaptures.yaml --ignore-not-found
oc delete ns pcap-system --wait=false || true
```

## Publishing as an RFE / internal catalog

1. Host images on your org registry (not a personal lab cluster registry).  
2. Publish this Git repository as the **solution** source.  
3. Build/push the **bundle** image and add it to your OpenShift catalog index.  
4. Open an RFE against the product backlog referencing the KCS-aligned capture approach and this operator package.  
5. Do **not** commit cluster credentials, tokens, customer hostnames, or lab IPs into the repo.
