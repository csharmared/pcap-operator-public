#!/usr/bin/env bash
set -euo pipefail

NS="${PCAP_NAMESPACE:-pcap-system}"
DURATION="${PCAP_DURATION:-20s}"
NAME="lab-pod-$(date +%s)"

POD_NS="${1:-openshift-console}"
POD_NAME="${2:-}"
if [[ -z "${POD_NAME}" ]]; then
  POD_NAME="$(oc -n "${POD_NS}" get pods -o jsonpath='{.items[0].metadata.name}')"
fi

echo "Using pod: ${POD_NS}/${POD_NAME}"

oc -n "${NS}" apply -f - <<EOF
apiVersion: network.pcap.io/v1alpha1
kind: PacketCapture
metadata:
  name: ${NAME}
  namespace: ${NS}
spec:
  target:
    type: Pod
    pod:
      namespace: ${POD_NS}
      name: ${POD_NAME}
  duration: ${DURATION}
  ttlSecondsAfterFinished: 3600
EOF

echo "Waiting for Succeeded..."
for i in $(seq 1 60); do
  PHASE="$(oc -n "${NS}" get pcap "${NAME}" -o jsonpath='{.status.phase}' 2>/dev/null || true)"
  FILE="$(oc -n "${NS}" get pcap "${NAME}" -o jsonpath='{.status.filename}' 2>/dev/null || true)"
  echo "  [$i] phase=${PHASE:-?} filename=${FILE:-?}"
  if [[ "${PHASE}" == "Succeeded" ]]; then
    URL="$(oc -n "${NS}" get pcap "${NAME}" -o jsonpath='{.status.artifacts[0].downloadURL}')"
    echo "OK: ${FILE}"
    echo "Download: ${URL}"
    exit 0
  fi
  if [[ "${PHASE}" == "Failed" ]]; then
    oc -n "${NS}" get pcap "${NAME}" -o yaml
    exit 1
  fi
  sleep 5
done
echo "Timed out"
oc -n "${NS}" get pcap "${NAME}" -o yaml
exit 1
