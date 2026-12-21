#!/usr/bin/env bash
# One-shot Packet Capture Operator install for OpenShift bastion hosts.
# Prerequisites: oc logged in as cluster-admin. No external registry required —
# images are built in-cluster via OpenShift Binary Builds.
#
# Result:
#   - CRD packetcaptures.network.pcap.io
#   - CSV "Packet Capture Operator" under Ecosystem → Installed Operators
#   - Dashboard Route + Console plugin (Networking → Packet Capture)
#
# Usage:
#   oc login ...
#   ./hack/install.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
NS="${PCAP_NAMESPACE:-pcap-system}"
VERSION="${VERSION:-0.1.0}"
CSV_NAME="pcap-operator.v${VERSION}"
INTERNAL_REG="image-registry.openshift-image-registry.svc:5000/${NS}"
IMG_OPERATOR="${IMG_OPERATOR:-${INTERNAL_REG}/pcap-operator:latest}"
IMG_CAPTURE="${IMG_CAPTURE:-${INTERNAL_REG}/pcap-capture:latest}"
IMG_CONSOLE_PLUGIN="${IMG_CONSOLE_PLUGIN:-${INTERNAL_REG}/pcap-console-plugin:latest}"
SKIP_BUILD="${SKIP_BUILD:-0}"

need() { command -v "$1" >/dev/null || { echo "missing required command: $1" >&2; exit 1; }; }
need oc
need sed


echo "==> Checking cluster login"
oc whoami >/dev/null
oc api-resources --api-group=operators.coreos.com >/dev/null

echo "==> Namespace ${NS}"
oc get ns "${NS}" >/dev/null 2>&1 || oc create ns "${NS}"

echo "==> ImageStreams + BuildConfigs"
oc apply -f "${ROOT}/config/build/buildconfigs.yaml"

if [[ "${SKIP_BUILD}" != "1" ]]; then
  echo "==> Building pcap-operator (includes dashboard UI)"
  oc -n "${NS}" start-build pcap-operator --from-dir="${ROOT}" --follow

  echo "==> Building pcap-capture"
  oc -n "${NS}" start-build pcap-capture --from-dir="${ROOT}/capture-image" --follow

  echo "==> Building pcap-console-plugin"
  oc -n "${NS}" start-build pcap-console-plugin --from-dir="${ROOT}/ui/console-plugin" --follow
else
  echo "==> SKIP_BUILD=1 — reusing existing ImageStream tags"
fi

echo "==> CRD + RBAC + SCC"
oc apply -f "${ROOT}/config/crd/bases/network.pcap.io_packetcaptures.yaml"
# Rewrite namespaces in RBAC if needed
if [[ "${NS}" == "pcap-system" ]]; then
  oc apply -f "${ROOT}/config/rbac/role.yaml"
  oc apply -f "${ROOT}/config/scc/pcap-capture-scc.yaml"
else
  sed "s|pcap-system|${NS}|g" "${ROOT}/config/rbac/role.yaml" | oc apply -f -
  sed "s|pcap-system|${NS}|g" "${ROOT}/config/scc/pcap-capture-scc.yaml" | oc apply -f -
fi

echo "==> OperatorGroup (OLM)"
if [[ "${NS}" == "pcap-system" ]]; then
  oc apply -f "${ROOT}/config/olm/operatorgroup.yaml"
else
  sed "s|pcap-system|${NS}|g" "${ROOT}/config/olm/operatorgroup.yaml" | oc apply -f -
fi

# Remove a previous non-OLM Deployment so the CSV can own the pods.
if oc -n "${NS}" get deploy pcap-operator >/dev/null 2>&1; then
  OWNER="$(oc -n "${NS}" get deploy pcap-operator -o jsonpath='{.metadata.ownerReferences[0].kind}' 2>/dev/null || true)"
  if [[ "${OWNER}" != "ClusterServiceVersion" ]]; then
    echo "==> Removing non-OLM Deployment so CSV can own pcap-operator"
    oc -n "${NS}" delete deploy pcap-operator --wait=false || true
    sleep 2
  fi
fi

echo "==> ClusterServiceVersion (${CSV_NAME}) — Packet Capture Operator"
TMP_CSV="$(mktemp)"
sed \
  -e "s|quay.io/example/pcap-operator:0.1.0|${IMG_OPERATOR}|g" \
  -e "s|quay.io/example/pcap-capture:0.1.0|${IMG_CAPTURE}|g" \
  -e "s|namespace: pcap-system|namespace: ${NS}|g" \
  "${ROOT}/bundle/manifests/pcap-operator.clusterserviceversion.yaml" > "${TMP_CSV}"
oc apply -f "${TMP_CSV}"
rm -f "${TMP_CSV}"


echo "==> Waiting for CSV Succeeded"
for _ in $(seq 1 72); do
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
  echo "    CSV phase: ${PHASE:-Pending} (${REASON:-…})"
  sleep 5
done
PHASE="$(oc -n "${NS}" get csv "${CSV_NAME}" -o jsonpath='{.status.phase}' 2>/dev/null || true)"
if [[ "${PHASE}" != "Succeeded" ]]; then
  echo "WARN: CSV not Succeeded yet (phase=${PHASE}). Check: oc -n ${NS} get csv ${CSV_NAME} -o yaml" >&2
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

echo
echo "============================================================"
echo " Packet Capture Operator installed"
echo "============================================================"
echo " Installed Operators : Packet Capture Operator (${CSV_NAME})"
echo " Namespace           : ${NS}"
echo " CRD                 : packetcaptures.network.pcap.io"
echo " Dashboard           : https://${ROUTE_HOST:-<pending>}"
echo " Console             : Networking → Packet Capture"
echo
echo " Verify:"
echo "   oc -n ${NS} get csv,deploy,route"
echo "   oc get crd packetcaptures.network.pcap.io"
echo "============================================================"
