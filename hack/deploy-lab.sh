#!/usr/bin/env bash
# Lab deploy: build images with podman, push to OpenShift internal registry, apply manifests.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
NS="${PCAP_NAMESPACE:-pcap-system}"
REGISTRY_NS="${PCAP_REGISTRY_NS:-pcap-system}"

need() { command -v "$1" >/dev/null || { echo "missing: $1" >&2; exit 1; }; }
need oc
need podman

echo "==> Checking cluster login"
oc whoami >/dev/null
oc project "${NS}" 2>/dev/null || oc new-project "${NS}"

echo "==> Applying CRD / RBAC / SCC / operator base"
oc apply -f "${ROOT}/config/crd/bases/network.pcap.io_packetcaptures.yaml"
oc apply -f "${ROOT}/config/rbac/role.yaml"
oc apply -f "${ROOT}/config/scc/pcap-capture-scc.yaml"
oc apply -f "${ROOT}/config/manager/deployment.yaml"
oc apply -f "${ROOT}/config/route/route.yaml"

echo "==> Ensuring imagestreams"
oc -n "${REGISTRY_NS}" create imagestream pcap-operator 2>/dev/null || true
oc -n "${REGISTRY_NS}" create imagestream pcap-capture 2>/dev/null || true

# Local build + push via exposed registry or in-cluster build strategy
HOST="$(oc get route default-route -n openshift-image-registry -o jsonpath='{.spec.host}' 2>/dev/null || true)"
if [[ -z "${HOST}" ]]; then
  echo "WARN: default-route for image registry not found; attempting to expose it"
  oc patch configs.imageregistry.operator.openshift.io/cluster --type merge -p '{"spec":{"defaultRoute":true}}' || true
  sleep 5
  HOST="$(oc get route default-route -n openshift-image-registry -o jsonpath='{.spec.host}')"
fi

echo "==> Building standalone UI"
(
  cd "${ROOT}/ui/standalone"
  npm install
  npm run build
)

echo "==> Building operator image"
podman build -t "${HOST}/${REGISTRY_NS}/pcap-operator:latest" -f "${ROOT}/Dockerfile" "${ROOT}"
echo "==> Building capture image"
podman build -t "${HOST}/${REGISTRY_NS}/pcap-capture:latest" -f "${ROOT}/capture-image/Dockerfile" "${ROOT}/capture-image"

echo "==> Logging into registry ${HOST}"
podman login -u "$(oc whoami)" -p "$(oc whoami -t)" --tls-verify=false "${HOST}"

echo "==> Pushing images"
podman push --tls-verify=false "${HOST}/${REGISTRY_NS}/pcap-operator:latest"
podman push --tls-verify=false "${HOST}/${REGISTRY_NS}/pcap-capture:latest"

echo "==> Pointing Deployment at pushed digests / tags"
oc -n "${NS}" set image deploy/pcap-operator \
  manager=image-registry.openshift-image-registry.svc:5000/${REGISTRY_NS}/pcap-operator:latest
oc -n "${NS}" set env deploy/pcap-operator \
  PCAP_CAPTURE_IMAGE=image-registry.openshift-image-registry.svc:5000/${REGISTRY_NS}/pcap-capture:latest

# Set public download base from Route
ROUTE_HOST="$(oc -n "${NS}" get route pcap-dashboard -o jsonpath='{.spec.host}')"
if [[ -n "${ROUTE_HOST}" ]]; then
  oc -n "${NS}" create configmap pcap-operator-config \
    --from-literal=downloadBaseURL="https://${ROUTE_HOST}" \
    -o yaml --dry-run=client | oc apply -f -
  oc -n "${NS}" set env deploy/pcap-operator PCAP_DOWNLOAD_BASE_URL="https://${ROUTE_HOST}"
fi

oc -n "${NS}" rollout restart deploy/pcap-operator
oc -n "${NS}" rollout status deploy/pcap-operator --timeout=180s

echo
echo "Dashboard: https://${ROUTE_HOST:-<pending>}"
echo "Done. Create a sample capture with hack/test-node-capture.sh"
