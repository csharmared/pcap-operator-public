#!/usr/bin/env bash
set -euo pipefail

NS="${PCAP_NAMESPACE:-pcap-system}"
DURATION="${PCAP_DURATION:-20s}"
NAME="lab-node-$(date +%s)"

NODE="$(oc get nodes -l node-role.kubernetes.io/worker -o jsonpath='{.items[0].metadata.name}')"
if [[ -z "${NODE}" ]]; then
  NODE="$(oc get nodes -o jsonpath='{.items[0].metadata.name}')"
fi
echo "Using node: ${NODE}"

oc -n "${NS}" apply -f - <<EOF
apiVersion: network.pcap.io/v1alpha1
kind: PacketCapture
metadata:
  name: ${NAME}
  namespace: ${NS}
spec:
  target:
    type: Node
    nodeName: ${NODE}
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
