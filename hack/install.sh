#!/usr/bin/env bash
# One-shot Packet Capture Operator install for OpenShift bastion hosts.
# Prerequisites: oc logged in as cluster-admin. No external registry required —
# images are built in-cluster via OpenShift Binary Builds.
#
# Installs via OLM CatalogSource + Subscription so Installed Operators shows
# a real Subscription (channel alpha, catalog pcap-operator-catalog).
#
# Usage:
#   oc login ...
#   ./hack/install.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
NS="${PCAP_NAMESPACE:-pcap-system}"
# OLM CSV package version stays 0.1.0 until catalogue graduation; product/beta
# tag comes from VERSION (e.g. 0.2.0-beta.2) for ImageStream tags + messaging.
CSV_VERSION="${CSV_VERSION:-0.1.0}"
PRODUCT_VERSION="$(tr -d '[:space:]' < "${ROOT}/VERSION" 2>/dev/null || echo "0.2.0-beta")"
PRODUCT_VERSION="${PRODUCT_VERSION:-0.2.0-beta}"
VERSION="${VERSION:-${CSV_VERSION}}"
CSV_NAME="pcap-operator.v${CSV_VERSION}"
INTERNAL_REG="image-registry.openshift-image-registry.svc:5000/${NS}"
# Prefer an immutable install tag so CatalogSource/Subscription never stick on a
# stale :latest digest from a previous lab build.
INSTALL_TAG="${INSTALL_TAG:-v${PRODUCT_VERSION}-$(date +%s)}"
ENABLE_PVC="${ENABLE_PVC:-1}"
PVC_NAME="${PVC_NAME:-pcap-artifacts}"
IMG_OPERATOR="${IMG_OPERATOR:-${INTERNAL_REG}/pcap-operator:${INSTALL_TAG}}"
IMG_CAPTURE="${IMG_CAPTURE:-${INTERNAL_REG}/pcap-capture:${INSTALL_TAG}}"
IMG_CONSOLE_PLUGIN="${IMG_CONSOLE_PLUGIN:-${INTERNAL_REG}/pcap-console-plugin:${INSTALL_TAG}}"
IMG_BUNDLE="${IMG_BUNDLE:-${INTERNAL_REG}/pcap-operator-bundle:${INSTALL_TAG}}"
IMG_CATALOG="${IMG_CATALOG:-${INTERNAL_REG}/pcap-operator-catalog:${INSTALL_TAG}}"
SKIP_BUILD="${SKIP_BUILD:-0}"

need() { command -v "$1" >/dev/null || { echo "missing required command: $1" >&2; exit 1; }; }
need oc
need sed
need curl
need python3

echo "==> Checking cluster login"
oc whoami >/dev/null
oc api-resources --api-group=operators.coreos.com >/dev/null

echo "==> Namespace ${NS}"
oc get ns "${NS}" >/dev/null 2>&1 || oc create ns "${NS}"

echo "==> ImageStreams + BuildConfigs"
oc apply -f "${ROOT}/config/build/buildconfigs.yaml"

# Retag :latest → INSTALL_TAG only after the ImageStream actually has an image.
wait_istag() {
  local name="$1"
  local tries="${2:-30}"
  local i
  for i in $(seq 1 "${tries}"); do
    if oc -n "${NS}" get istag "${name}:latest" -o jsonpath='{.image.dockerImageReference}' 2>/dev/null | grep -q .; then
      return 0
    fi
    sleep 2
  done
  echo "ERROR: ImageStreamTag ${name}:latest was not created. Build failed or did not push." >&2
  echo "       Check: oc -n ${NS} get builds,logs -f build/${name}-*" >&2
  return 1
}

retag_latest() {
  local name="$1"
  wait_istag "${name}"
  oc -n "${NS}" tag "${name}:latest" "${name}:${INSTALL_TAG}"
}

if [[ "${SKIP_BUILD}" != "1" ]]; then
  echo "==> Building pcap-operator (includes dashboard UI)"
  oc -n "${NS}" start-build pcap-operator --from-dir="${ROOT}" --follow
  retag_latest pcap-operator

  echo "==> Building pcap-capture"
  oc -n "${NS}" start-build pcap-capture --from-dir="${ROOT}/capture-image" --follow
  retag_latest pcap-capture

  echo "==> Building pcap-console-plugin"
  oc -n "${NS}" start-build pcap-console-plugin --from-dir="${ROOT}/ui/console-plugin" --follow
  retag_latest pcap-console-plugin
else
  echo "==> SKIP_BUILD=1 — reusing existing ImageStream tags (${INSTALL_TAG})"
fi
echo "==> Install images"
echo "    operator=${IMG_OPERATOR}"
echo "    capture=${IMG_CAPTURE}"
echo "    plugin=${IMG_CONSOLE_PLUGIN}"
echo "    bundle=${IMG_BUNDLE}"
echo "    catalog=${IMG_CATALOG}"

echo "==> Staging OLM bundle with cluster image refs"
STAGE="$(mktemp -d)"
trap 'rm -rf "${STAGE}"' EXIT
mkdir -p "${STAGE}/bundle/manifests" "${STAGE}/bundle/metadata"
cp -a "${ROOT}/bundle/metadata/." "${STAGE}/bundle/metadata/"
cp -a "${ROOT}/bundle/manifests/." "${STAGE}/bundle/manifests/"
# bundle.Dockerfile expects COPY bundle/manifests from repo root layout
cp "${ROOT}/bundle.Dockerfile" "${STAGE}/bundle.Dockerfile"
# Fix Dockerfile paths for staged root (context = STAGE with bundle/ subdir)
cat > "${STAGE}/bundle.Dockerfile" <<'EOF'
FROM scratch
LABEL operators.operatorframework.io.bundle.mediatype.v1=registry+v1
LABEL operators.operatorframework.io.bundle.manifests.v1=manifests/
LABEL operators.operatorframework.io.bundle.metadata.v1=metadata/
LABEL operators.operatorframework.io.bundle.package.v1=pcap-operator
LABEL operators.operatorframework.io.bundle.channels.v1=alpha
LABEL operators.operatorframework.io.bundle.channel.default.v1=alpha
LABEL com.redhat.openshift.versions="v4.12-v4.21"
COPY bundle/manifests /manifests/
COPY bundle/metadata /metadata/
EOF

sed -i \
  -e "s|quay.io/example/pcap-operator:0.1.0|${IMG_OPERATOR}|g" \
  -e "s|quay.io/example/pcap-capture:0.1.0|${IMG_CAPTURE}|g" \
  -e "s|namespace: pcap-system|namespace: ${NS}|g" \
  "${STAGE}/bundle/manifests/pcap-operator.clusterserviceversion.yaml"

echo "==> Building bundle image"
# Binary build context must include bundle.Dockerfile at root.
# BuildConfigs publish :latest; retag to INSTALL_TAG for CatalogSource/Subscription.
oc -n "${NS}" start-build pcap-operator-bundle --from-dir="${STAGE}" --follow
retag_latest pcap-operator-bundle

echo "==> Generating file-based catalog"
BUNDLE_IMG="${IMG_BUNDLE}" "${ROOT}/hack/gen-catalog.sh" "${STAGE}/bundle" "${STAGE}/catalog"

# In-cluster builds may not pull quay.io/operator-framework/opm reliably.
# Stage a UBI catalog image that embeds local opm + grpc_health_probe (required by OLM probes).
arch="$(uname -m)"
case "${arch}" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
esac
OPM_VERSION="${OPM_VERSION:-v1.48.0}"
GRPC_HEALTH_PROBE_VERSION="${GRPC_HEALTH_PROBE_VERSION:-v0.4.37}"
mkdir -p "${ROOT}/bin"
if [[ ! -x "${ROOT}/bin/opm" ]]; then
  echo "==> Downloading opm ${OPM_VERSION}"
  curl -fsSL -o "${ROOT}/bin/opm" \
    "https://github.com/operator-framework/operator-registry/releases/download/${OPM_VERSION}/linux-${arch}-opm"
  chmod +x "${ROOT}/bin/opm"
fi
if [[ ! -x "${ROOT}/bin/grpc_health_probe" ]]; then
  echo "==> Downloading grpc_health_probe ${GRPC_HEALTH_PROBE_VERSION}"
  curl -fsSL -o "${ROOT}/bin/grpc_health_probe" \
    "https://github.com/grpc-ecosystem/grpc-health-probe/releases/download/${GRPC_HEALTH_PROBE_VERSION}/grpc_health_probe-linux-${arch}"
  chmod +x "${ROOT}/bin/grpc_health_probe"
fi
cp "${ROOT}/bin/opm" "${STAGE}/opm"
cp "${ROOT}/bin/grpc_health_probe" "${STAGE}/grpc_health_probe"
cat > "${STAGE}/catalog.Dockerfile" <<'EOF'
FROM registry.access.redhat.com/ubi9/ubi-minimal:latest
USER 0
COPY opm /bin/opm
COPY grpc_health_probe /bin/grpc_health_probe
RUN chmod +x /bin/opm /bin/grpc_health_probe
COPY catalog/ /configs/
RUN /bin/opm validate /configs \
 && /bin/opm serve /configs --cache-dir=/tmp/cache --cache-only \
 && chown -R 1001:0 /configs /tmp/cache \
 && chmod -R g+rwX /configs /tmp/cache
USER 1001
ENTRYPOINT ["/bin/opm"]
CMD ["serve", "/configs", "--cache-dir=/tmp/cache"]
EOF

echo "==> Building catalog image"
if ! oc -n "${NS}" start-build pcap-operator-catalog --from-dir="${STAGE}" --follow; then
  echo "ERROR: catalog image build failed" >&2
  exit 1
fi
retag_latest pcap-operator-catalog

echo "==> Allow marketplace / OLM to pull catalog + bundle from ${NS}"
oc policy add-role-to-group system:image-puller system:serviceaccounts:openshift-marketplace -n "${NS}" 2>/dev/null || true
oc policy add-role-to-group system:image-puller system:serviceaccounts:openshift-operator-lifecycle-manager -n "${NS}" 2>/dev/null || true

echo "==> CRD extras (SCC / capture SA) — Subscription owns operator RBAC via CSV"
oc apply -f "${ROOT}/config/crd/bases/network.pcap.io_packetcaptures.yaml"
if [[ "${NS}" == "pcap-system" ]]; then
  oc apply -f "${ROOT}/config/rbac/capture-sa.yaml"
  oc apply -f "${ROOT}/config/scc/pcap-capture-scc.yaml"
else
  sed "s|pcap-system|${NS}|g" "${ROOT}/config/rbac/capture-sa.yaml" | oc apply -f -
  sed "s|pcap-system|${NS}|g" "${ROOT}/config/scc/pcap-capture-scc.yaml" | oc apply -f -
fi

echo "==> OperatorGroup"
if [[ "${NS}" == "pcap-system" ]]; then
  oc apply -f "${ROOT}/config/olm/operatorgroup.yaml"
else
  sed "s|pcap-system|${NS}|g" "${ROOT}/config/olm/operatorgroup.yaml" | oc apply -f -
fi

# Remove a CSV that was applied without a Subscription so OLM can take over cleanly.
if oc -n "${NS}" get csv "${CSV_NAME}" >/dev/null 2>&1; then
  SUB_OWNED="$(oc -n "${NS}" get csv "${CSV_NAME}" -o jsonpath='{.metadata.labels.operators\.coreos\.com/pcap-operator\.pcap-system}' 2>/dev/null || true)"
  if [[ -z "${SUB_OWNED}" ]]; then
    echo "==> Replacing direct CSV install with Subscription-managed CSV"
    oc -n "${NS}" delete csv "${CSV_NAME}" --wait=false || true
    sleep 3
  fi
fi
# Drop stale subscription / installplans if recreating
oc -n "${NS}" delete subscription pcap-operator --ignore-not-found || true
oc -n "${NS}" delete installplan --all --ignore-not-found || true

# OLM caches unpacked bundles in openshift-marketplace ConfigMaps keyed by image
# reference (often :latest). Clear ours so a rebuilt bundle is re-unpacked —
# stale caches can keep unsupported objects (e.g. SCC) and fail InstallPlans.
echo "==> Clearing stale OLM unpack cache for pcap-operator-bundle"
oc -n openshift-marketplace get cm -o json > "${STAGE}/mkt-cms.json"
python3 - "${STAGE}/mkt-cms.json" <<'PY'
import json, subprocess, sys
cm = json.load(open(sys.argv[1]))
for item in cm.get("items", []):
    meta = item.get("metadata") or {}
    ann = meta.get("annotations") or {}
    owners = meta.get("ownerReferences") or []
    src = ann.get("olm.sourceImage", "")
    owner_names = [o.get("name") for o in owners]
    keys = list((item.get("binaryData") or {}).keys()) + list((item.get("data") or {}).keys())
    hit = (
        "pcap-operator-catalog" in owner_names
        or "pcap-operator-bundle" in src
        or any(k.startswith("pcap-") or "packetcapture" in k for k in keys)
    )
    if hit:
        name = meta["name"]
        print(f"    delete cm/{name}")
        subprocess.call(["oc", "-n", "openshift-marketplace", "delete", "cm", name, "--ignore-not-found"])
PY

echo "==> CatalogSource (openshift-marketplace)"
cat <<EOF | oc apply -f -
apiVersion: operators.coreos.com/v1alpha1
kind: CatalogSource
metadata:
  name: pcap-operator-catalog
  namespace: openshift-marketplace
  labels:
    app.kubernetes.io/name: pcap-operator
spec:
  displayName: Packet Capture Operator Catalog
  publisher: Community
  sourceType: grpc
  image: ${IMG_CATALOG}
  updateStrategy:
    registryPoll:
      interval: 10m
  grpcPodConfig:
    securityContextConfig: restricted
EOF

echo "==> Waiting for CatalogSource READY"
CATALOG_READY=0
for _ in $(seq 1 60); do
  STATE="$(oc -n openshift-marketplace get catalogsource pcap-operator-catalog -o jsonpath='{.status.connectionState.lastObservedState}' 2>/dev/null || true)"
  echo "    catalog state: ${STATE:-…}"
  if [[ "${STATE}" == "READY" ]]; then
    CATALOG_READY=1
    break
  fi
  sleep 5
done
if [[ "${CATALOG_READY}" != "1" ]]; then
  echo "ERROR: CatalogSource pcap-operator-catalog did not become READY" >&2
  oc -n openshift-marketplace get catalogsource pcap-operator-catalog -o yaml >&2 || true
  oc -n openshift-marketplace get pods -l olm.catalogSource=pcap-operator-catalog -o wide >&2 || true
  exit 1
fi

echo "==> Subscription"
cat <<EOF | oc apply -f -
apiVersion: operators.coreos.com/v1alpha1
kind: Subscription
metadata:
  name: pcap-operator
  namespace: ${NS}
  labels:
    app.kubernetes.io/name: pcap-operator
spec:
  channel: alpha
  name: pcap-operator
  source: pcap-operator-catalog
  sourceNamespace: openshift-marketplace
  installPlanApproval: Automatic
  startingCSV: ${CSV_NAME}
EOF

echo "==> Waiting for CSV Succeeded (Subscription)"
for _ in $(seq 1 90); do
  PHASE="$(oc -n "${NS}" get csv "${CSV_NAME}" -o jsonpath='{.status.phase}' 2>/dev/null || true)"
  REASON="$(oc -n "${NS}" get csv "${CSV_NAME}" -o jsonpath='{.status.reason}' 2>/dev/null || true)"
  if [[ "${PHASE}" == "Succeeded" ]]; then
    echo "    CSV phase: Succeeded"
    break
  fi
  if [[ "${PHASE}" == "Failed" ]]; then
    echo "ERROR: CSV Failed (${REASON})" >&2
    oc -n "${NS}" get csv "${CSV_NAME}" -o yaml | sed -n '/^status:/,$p' | head -80 >&2 || true
    exit 1
  fi
  echo "    CSV phase: ${PHASE:-Pending} (${REASON:-waiting for InstallPlan…})"
  sleep 5
done
PHASE="$(oc -n "${NS}" get csv "${CSV_NAME}" -o jsonpath='{.status.phase}' 2>/dev/null || true)"
if [[ "${PHASE}" != "Succeeded" ]]; then
  echo "WARN: CSV not Succeeded yet (phase=${PHASE}). Check: oc -n ${NS} get sub,ip,csv" >&2
fi

echo "==> Dashboard Service / Route"
oc apply -f - <<EOF
apiVersion: v1
kind: Service
metadata:
  name: pcap-operator
  namespace: ${NS}
  labels:
    app.kubernetes.io/name: pcap-operator
spec:
  selector:
    app.kubernetes.io/name: pcap-operator
  ports:
    - name: http
      port: 80
      targetPort: api
EOF
if [[ "${NS}" == "pcap-system" ]]; then
  oc apply -f "${ROOT}/config/route/route.yaml"
else
  sed "s|pcap-system|${NS}|g" "${ROOT}/config/route/route.yaml" | oc apply -f -
fi

echo "==> Console plugin"
if [[ "${NS}" == "pcap-system" ]]; then
  oc apply -f "${ROOT}/config/console-plugin/deployment.yaml"
else
  sed "s|pcap-system|${NS}|g" "${ROOT}/config/console-plugin/deployment.yaml" | oc apply -f -
fi
oc -n "${NS}" set image deploy/pcap-console-plugin "plugin=${IMG_CONSOLE_PLUGIN}"
oc -n "${NS}" rollout status deploy/pcap-console-plugin --timeout=180s || true

if oc get consoles.operator.openshift.io cluster >/dev/null 2>&1; then
  CURRENT="$(oc get consoles.operator.openshift.io cluster -o jsonpath='{.spec.plugins}' 2>/dev/null || echo '')"
  if [[ "${CURRENT}" != *"pcap-console-plugin"* ]]; then
    oc patch consoles.operator.openshift.io cluster --type=json \
      -p='[{"op":"add","path":"/spec/plugins/-","value":"pcap-console-plugin"}]' 2>/dev/null \
      || oc patch consoles.operator.openshift.io cluster --type=merge \
        -p '{"spec":{"plugins":["pcap-console-plugin"]}}'
  fi
fi

ROUTE_HOST="$(oc -n "${NS}" get route pcap-dashboard -o jsonpath='{.spec.host}' 2>/dev/null || true)"
if [[ -n "${ROUTE_HOST}" ]]; then
  oc -n "${NS}" set env deploy/pcap-operator "PCAP_DOWNLOAD_BASE_URL=https://${ROUTE_HOST}" --overwrite || true
  oc apply -f - <<EOF
apiVersion: console.openshift.io/v1
kind: ConsoleLink
metadata:
  name: pcap-dashboard-link
spec:
  href: https://${ROUTE_HOST}
  location: ApplicationMenu
  text: Packet Capture Dashboard
  applicationMenu:
    section: Networking
    imageURL: ""
EOF
fi

# Ensure SA exists (OLM can race after CSV replace) and pin install image on deploy.
oc -n "${NS}" get sa pcap-operator >/dev/null 2>&1 || oc -n "${NS}" create sa pcap-operator >/dev/null
oc -n "${NS}" set image deploy/pcap-operator "manager=${IMG_OPERATOR}" 2>/dev/null || true
oc -n "${NS}" set image deploy/pcap-console-plugin "plugin=${IMG_CONSOLE_PLUGIN}" 2>/dev/null || true

if [[ "${ENABLE_PVC}" == "1" ]]; then
  echo "==> Beta storage: PVC pcap-artifacts + CSV volume/fsGroup patch"
  if [[ "${NS}" == "pcap-system" ]]; then
    oc apply -f "${ROOT}/config/storage/pvc.yaml" || true
  else
    sed "s|pcap-system|${NS}|g" "${ROOT}/config/storage/pvc.yaml" | oc apply -f - || true
  fi
  if oc -n "${NS}" get csv "${CSV_NAME}" >/dev/null 2>&1; then
    oc -n "${NS}" get csv "${CSV_NAME}" -o json > "${STAGE}/csv.json"
    python3 - "${STAGE}/csv.json" "${IMG_OPERATOR}" <<'PY'
import json, sys
from pathlib import Path
csv = json.loads(Path(sys.argv[1]).read_text())
img = sys.argv[2]
pod = csv["spec"]["install"]["spec"]["deployments"][0]["spec"]["template"]["spec"]
for c in pod["containers"]:
    if c.get("name") == "manager":
        c["image"] = img
        env = {e["name"]: e for e in (c.get("env") or [])}
        env["PCAP_ARTIFACT_STORAGE"] = {"name": "PCAP_ARTIFACT_STORAGE", "value": "pvc"}
        env["PCAP_ARTIFACT_PVC_NAME"] = {"name": "PCAP_ARTIFACT_PVC_NAME", "value": "pcap-artifacts"}
        env.setdefault("PCAP_ARTIFACT_EXPORT", {"name": "PCAP_ARTIFACT_EXPORT", "value": "none"})
        c["env"] = list(env.values())
vols = []
for v in pod.get("volumes") or []:
    if v.get("name") == "artifacts":
        vols.append({"name": "artifacts", "persistentVolumeClaim": {"claimName": "pcap-artifacts"}})
    else:
        vols.append(v)
if not any(v.get("name") == "artifacts" for v in vols):
    vols.append({"name": "artifacts", "persistentVolumeClaim": {"claimName": "pcap-artifacts"}})
pod["volumes"] = vols
sc = pod.setdefault("securityContext", {})
sc["fsGroup"] = 0
sc["fsGroupChangePolicy"] = "OnRootMismatch"
Path(sys.argv[1]).write_text(json.dumps(csv))
print("    patched CSV for PVC artifacts")
PY
    oc -n "${NS}" replace -f "${STAGE}/csv.json"
    sleep 5
    oc -n "${NS}" set image deploy/pcap-operator "manager=${IMG_OPERATOR}" 2>/dev/null || true
    oc -n "${NS}" rollout status deploy/pcap-operator --timeout=180s || true
  fi
fi

echo
echo "============================================================"
echo " Packet Capture Operator installed (Subscription)"
echo "============================================================"
echo " Display version      : ${PRODUCT_VERSION}"
echo " Install tag          : ${INSTALL_TAG}"
echo " Subscription         : pcap-operator (${NS})"
echo " CatalogSource        : pcap-operator-catalog (openshift-marketplace)"
echo " Channel              : alpha"
echo " CSV                  : ${CSV_NAME}"
echo " Artifact PVC         : $([ "${ENABLE_PVC}" = "1" ] && echo enabled || echo skipped)"
echo " Dashboard            : https://${ROUTE_HOST:-<pending>}"
echo " Console              : Networking → Packet Capture"
echo
echo " Verify:"
echo "   oc -n ${NS} get subscription,csv,installplan,pvc"
echo "   oc -n openshift-marketplace get catalogsource pcap-operator-catalog"
echo "   oc -n ${NS} logs deploy/pcap-operator | grep 'artifact storage'"
echo " Catalogue docs: docs/CATALOG.md  Storage: docs/STORAGE.md"
echo "============================================================"
