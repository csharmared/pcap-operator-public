# Packet Capture Operator — OLM catalog & RHOCP catalogue

This operator is packaged as an OLM **bundle** (`bundle/`) plus a **file-based catalog** so it can be installed with a real **Subscription** (Ecosystem → Installed Operators → Subscription tab) and later published into an OpenShift / RHOCP operator catalogue.

## What “Subscription” means

| Install style | Subscription tab |
|---------------|------------------|
| Direct CSV apply (older lab path) | **No Operator Subscription** |
| **CatalogSource + Subscription** (supported path) | Shows channel, source, approval, updates |

Package metadata:

| Field | Value |
|-------|--------|
| Package name | `pcap-operator` |
| Default channel | `alpha` |
| CSV | `pcap-operator.v0.1.0` (OLM package; product tag may be `0.2.0-beta.x`) |
| Display name | Packet Capture Operator |
| Categories | Networking, Monitoring |
| Min OCP | 4.12+ (`com.redhat.openshift.versions: v4.12-v4.21`) |

## Bastion install (with Subscription)

```bash
oc login ...
git clone https://github.com/csharmared/pcap-operator-public.git
cd pcap-operator-public
./hack/install.sh
```

`hack/install.sh` now:

1. Builds operator / capture / console-plugin images in-cluster  
2. Stages the OLM bundle with those image digests/tags  
3. Builds **bundle** + **catalog** ImageStreams  
4. Creates **CatalogSource** `pcap-operator-catalog` in `openshift-marketplace`  
5. Creates **Subscription** `pcap-operator` in `pcap-system`  
6. Waits for CSV `Succeeded` and finishes Route / Console plugin extras  

Verify:

```bash
oc -n pcap-system get subscription,csv,installplan
oc -n openshift-marketplace get catalogsource pcap-operator-catalog
```

In the console: **Ecosystem → Installed Operators → Packet Capture Operator → Subscription**.

## Building bundle & catalog for a shared registry (RHOCP)

Point images at a registry your clusters (and catalogue pipeline) can pull:

```bash
export VERSION=0.1.0
export REGISTRY=quay.io/<org>   # or internal brew/quay for RHOCP
export IMG_OPERATOR=$REGISTRY/pcap-operator:$VERSION
export IMG_CAPTURE=$REGISTRY/pcap-capture:$VERSION
export IMG_CONSOLE_PLUGIN=$REGISTRY/pcap-console-plugin:$VERSION
export IMG_BUNDLE=$REGISTRY/pcap-operator-bundle:$VERSION
export IMG_CATALOG=$REGISTRY/pcap-operator-catalog:$VERSION

make docker-build docker-push
make bundle-build IMG_OPERATOR=$IMG_OPERATOR IMG_CAPTURE=$IMG_CAPTURE IMG_BUNDLE=$IMG_BUNDLE
podman push $IMG_BUNDLE

# Generate FBC from the pushed bundle, then build/push catalog
BUNDLE_IMG=$IMG_BUNDLE ./hack/gen-catalog.sh "$IMG_BUNDLE"
podman build -t "$IMG_CATALOG" -f catalog.Dockerfile .
podman push "$IMG_CATALOG"
```

Validate before promoting:

```bash
opm validate catalog/
operator-sdk bundle validate ./bundle --select-optional suite=operatorframework || true
```

## Publishing into an RHOCP catalogue

For **internal Red Hat / RHOCP** catalogues the usual path is:

1. **Host images** on the approved registry (not a personal lab ImageStream).  
2. **Bundle + catalog** images built from this repo (`bundle/`, `catalog.Dockerfile`).  
3. Add the catalog image to the target catalogue index (internal `opm/index` or the platform’s catalog pipeline — e.g. Konflux / Operator pipelines / `oc-mirror` for disconnected).  
4. Clusters get a **CatalogSource** pointing at that index (or inherit it from the managed marketplace).  
5. Admins install via **OperatorHub → Packet Capture Operator → Install**, which creates the Subscription automatically.

For **default cluster OperatorHub (Community Operators)** see **[docs/OPERATORHUB.md](OPERATORHUB.md)** — that is the path for any cluster to install from the software catalogue without a custom CatalogSource.

Recommended CSV polish before catalogue review:

- Replace `quay.io/example/...` placeholders with real production pullspecs  
- `spec.icon` is set (Community packet-capture tile — no Red Hat marks)  
- Maintainers / support contacts for the catalogue listing  
- `spec.relatedImages` for disconnected mirroring  
- Keep SCC (`pcap-capture`) **out of the OLM bundle** (OLM InstallPlans mark `SecurityContextConstraints` as `UnsupportedResource`). Apply it with `hack/install.sh` / `config/scc/` and call privileged capture out in the catalogue listing  
- Run `operator-sdk bundle validate` and scorecard where required by your catalogue gate  
- **0.1.0 is the first catalogue release**; lab/product tags may be `0.2.0-beta.x` while the OLM CSV stays `v0.1.0` until the next catalogue PR

## Uninstall (Subscription path)

```bash
oc -n pcap-system delete subscription pcap-operator --ignore-not-found
oc -n pcap-system delete csv -l operators.coreos.com/pcap-operator.pcap-system= --ignore-not-found
oc -n openshift-marketplace delete catalogsource pcap-operator-catalog --ignore-not-found
# plus Route / ConsolePlugin / SCC cleanup from docs/INSTALL.md as needed
```
