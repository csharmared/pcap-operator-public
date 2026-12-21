# Publishing to the default OpenShift software catalogue

Goal: any OpenShift / RHOCP cluster can install **Packet Capture Operator** from **OperatorHub** (Community Operators) without a custom CatalogSource.

## How default OLM catalogues work

Every OpenShift cluster ships marketplace CatalogSources such as:

| CatalogSource | Who publishes |
|---------------|---------------|
| `community-operators` | Community Operators index |
| `redhat-operators` | Red Hat product operators |
| `certified-operators` | ISV certified operators |
| `redhat-marketplace` | Marketplace |

**Path for this operator:** submit the **0.1.0** bundle to  
[redhat-openshift-ecosystem/community-operators-prod](https://github.com/redhat-openshift-ecosystem/community-operators-prod)  
so it appears under **Ecosystem → Software Catalog → Community**.

(Red Hat–branded / certified catalogues are a separate certification track; this operator stays **Community** — no Red Hat marks in the logo.)

## Prerequisites before the catalogue PR

1. **Public images** (replace `quay.io/example/...` placeholders), for example:

   ```text
   quay.io/<org>/pcap-operator:0.1.0
   quay.io/<org>/pcap-capture:0.1.0
   quay.io/<org>/pcap-console-plugin:0.1.0
   quay.io/<org>/pcap-operator-bundle:0.1.0
   ```

2. Rebuild the bundle with real pullspecs:

   ```bash
   export VERSION=0.1.0 REGISTRY=quay.io/<org>
   make docker-build docker-push
   make bundle-build IMG_OPERATOR=$REGISTRY/pcap-operator:$VERSION \
     IMG_CAPTURE=$REGISTRY/pcap-capture:$VERSION \
     IMG_BUNDLE=$REGISTRY/pcap-operator-bundle:$VERSION
   podman push $REGISTRY/pcap-operator-bundle:$VERSION
   ```

3. Stage the contribution tree:

   ```bash
   ./hack/prepare-community-operators.sh
   # writes community-operators/pcap-operator/{ci.yaml,0.1.0/...}
   ```

4. Open a PR against `community-operators-prod` that adds only:

   ```text
   operators/pcap-operator/ci.yaml
   operators/pcap-operator/0.1.0/**
   ```

## After merge

- The Community Operators index rebuilds; clusters refresh `community-operators`.
- Admins install via **Software Catalog → Packet Capture Operator → Install** (creates a Subscription automatically).
- Lab/bastion path (`./hack/install.sh` + custom CatalogSource) remains supported for air-gapped or pre-catalogue use.

## Release policy

| Version | Status |
|---------|--------|
| **0.1.0** | First release (this tag) — freeze for catalogue submission |
| **0.2.0+** | All subsequent changes |

Bump `VERSION`, CSV name (`pcap-operator.vX.Y.Z`), and add a new directory under `operators/pcap-operator/<version>/` for each catalogue update.
