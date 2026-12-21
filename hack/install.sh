#!/usr/bin/env bash
# Install Packet Capture Operator (manifests) on an OpenShift 4.x+ cluster.
# Prerequisites: oc logged in as a cluster-admin; images reachable by the cluster.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
NS="${PCAP_NAMESPACE:-pcap-system}"
IMG_OPERATOR="${IMG_OPERATOR:-image-registry.openshift-image-registry.svc:5000/pcap-system/pcap-operator:latest}"
IMG_CAPTURE="${IMG_CAPTURE:-image-registry.openshift-image-registry.svc:5000/pcap-system/pcap-capture:latest}"
IMG_CONSOLE_PLUGIN="${IMG_CONSOLE_PLUGIN:-image-registry.openshift-image-registry.svc:5000/pcap-system/pcap-console-plugin:latest}"

need() { command -v "$1" >/dev/null || { echo "missing required command: $1" >&2; exit 1; }; }
need oc

echo "==> Using project ${NS}"
oc get ns "${NS}" >/dev/null 2>&1 || oc create ns "${NS}"
oc project "${NS}" >/dev/null

echo "==> CRD, RBAC, SCC"
oc apply -f "${ROOT}/config/crd/bases/network.pcap.io_packetcaptures.yaml"
oc apply -f "${ROOT}/config/rbac/role.yaml"
oc apply -f "${ROOT}/config/scc/pcap-capture-scc.yaml"

echo "==> Operator Deployment / Service / Route"
oc apply -f "${ROOT}/config/manager/deployment.yaml"
oc apply -f "${ROOT}/config/route/route.yaml"

oc -n "${NS}" set image deploy/pcap-operator "manager=${IMG_OPERATOR}"
oc -n "${NS}" set env deploy/pcap-operator "PCAP_CAPTURE_IMAGE=${IMG_CAPTURE}" --overwrite
oc -n "${NS}" patch deploy/pcap-operator --type=json -p="[
  {\"op\":\"replace\",\"path\":\"/spec/template/spec/containers/0/args\",\"value\":[
    \"--leader-elect=false\",
    \"--api-bind-address=:8443\",
    \"--artifacts-dir=/artifacts\",
    \"--ui-dir=/ui\",
    \"--capture-image=${IMG_CAPTURE}\"
  ]}
]"

echo "==> Console plugin"
oc apply -f "${ROOT}/config/console-plugin/deployment.yaml"
oc -n "${NS}" set image deploy/pcap-console-plugin "plugin=${IMG_CONSOLE_PLUGIN}"

if oc get consoles.operator.openshift.io cluster >/dev/null 2>&1; then
  CURRENT="$(oc get consoles.operator.openshift.io cluster -o jsonpath='{.spec.plugins}' 2>/dev/null || echo '')"
  if [[ "${CURRENT}" != *"pcap-console-plugin"* ]]; then
    oc patch consoles.operator.openshift.io cluster --type=json \
      -p='[{"op":"add","path":"/spec/plugins/-","value":"pcap-console-plugin"}]' 2>/dev/null \
      || oc patch consoles.operator.openshift.io cluster --type=merge \
        -p '{"spec":{"plugins":["pcap-console-plugin"]}}'
  fi
fi

oc -n "${NS}" rollout status deploy/pcap-operator --timeout=180s || true
oc -n "${NS}" rollout status deploy/pcap-console-plugin --timeout=180s || true

ROUTE_HOST="$(oc -n "${NS}" get route pcap-dashboard -o jsonpath='{.spec.host}' 2>/dev/null || true)"
if [[ -n "${ROUTE_HOST}" ]]; then
  oc -n "${NS}" set env deploy/pcap-operator "PCAP_DOWNLOAD_BASE_URL=https://${ROUTE_HOST}" --overwrite
  cat <<EOF | oc apply -f -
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
