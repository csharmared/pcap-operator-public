#!/usr/bin/env bash
# Stage an OperatorHub / community-operators-prod contribution tree from bundle/.
# Usage:
#   VERSION=0.1.0 ./hack/prepare-community-operators.sh
# Then copy community-operators/pcap-operator into a fork of
# redhat-openshift-ecosystem/community-operators-prod under operators/.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="${VERSION:-$(tr -d '[:space:]' < "${ROOT}/VERSION")}"
OUT="${ROOT}/community-operators/pcap-operator"
DEST="${OUT}/${VERSION}"

rm -rf "${DEST}"
mkdir -p "${DEST}"
cp -a "${ROOT}/bundle/manifests" "${DEST}/"
cp -a "${ROOT}/bundle/metadata" "${DEST}/"

# Package-level CI metadata for community-operators-prod
cat > "${OUT}/ci.yaml" <<EOF
---
# https://github.com/redhat-openshift-ecosystem/community-operators-prod
# Packet Capture Operator — first release ${VERSION}
reviewers:
  - csharmared
updateGraph: replaces-mode
EOF

cat > "${OUT}/pcap-operator.package.yaml" <<EOF
packageName: pcap-operator
channels:
  - name: alpha
    currentCSV: pcap-operator.v${VERSION}
defaultChannel: alpha
EOF

echo "==> Staged ${DEST}"
echo "    manifests: $(ls "${DEST}/manifests" | tr '\n' ' ')"
echo "    Next: push public quay images, rewrite CSV placeholders, then PR to community-operators-prod"
