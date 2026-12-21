#!/usr/bin/env bash
# Generate a file-based catalog (FBC) for pcap-operator.
#
# Usage:
#   BUNDLE_IMG=<pullspec> ./hack/gen-catalog.sh <bundle-image-or-dir> [catalog-out-dir]
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BUNDLE_REF="${1:?usage: $0 <bundle-image-or-dir> [catalog-out-dir]}"
OUT_DIR="${2:-${ROOT}/catalog}"
OPM_VERSION="${OPM_VERSION:-v1.48.0}"
BUNDLE_IMG="${BUNDLE_IMG:-}"

need_opm() {
  if command -v opm >/dev/null 2>&1; then
    return 0
  fi
  local arch bin
  arch="$(uname -m)"
  case "${arch}" in
    x86_64|amd64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
  esac
  bin="${ROOT}/bin/opm"
  mkdir -p "${ROOT}/bin"
  echo "==> Downloading opm ${OPM_VERSION} -> ${bin}"
  curl -fsSL -o "${bin}" \
    "https://github.com/operator-framework/operator-registry/releases/download/${OPM_VERSION}/linux-${arch}-opm"
  chmod +x "${bin}"
  export PATH="${ROOT}/bin:${PATH}"
}

need_opm

if [[ -z "${BUNDLE_IMG}" ]]; then
  if [[ -d "${BUNDLE_REF}" ]]; then
    echo "ERROR: set BUNDLE_IMG to the cluster-pullable bundle image when rendering a directory" >&2
    exit 1
  fi
  BUNDLE_IMG="${BUNDLE_REF}"
fi

rm -rf "${OUT_DIR}"
mkdir -p "${OUT_DIR}"

echo "==> Rendering ${BUNDLE_REF}"
tmp="$(mktemp)"
opm render "${BUNDLE_REF}" -o yaml > "${tmp}"

# Force olm.bundle.image to the pullable bundle image.
python3 - "${tmp}" "${BUNDLE_IMG}" <<'PY'
import sys
path, img = sys.argv[1], sys.argv[2]
lines = open(path).read().splitlines()
out = []
in_bundle = False
replaced = False
for line in lines:
    if line.strip() == "schema: olm.bundle":
        in_bundle = True
        out.append(line)
        continue
    if in_bundle and line.startswith("image:"):
        out.append(f"image: {img}")
        replaced = True
        in_bundle = False
        continue
    # end bundle header on next schema
    if in_bundle and line.startswith("schema:"):
        if not replaced:
            out.append(f"image: {img}")
            replaced = True
        in_bundle = False
    out.append(line)
if in_bundle and not replaced:
    out.append(f"image: {img}")
open(path, "w").write("\n".join(out) + "\n")
print("bundle image ->", img)
PY

echo "==> Assembling FBC index"
{
  opm init pcap-operator --default-channel=alpha -o yaml
  echo "---"
  cat "${tmp}"
  cat <<EOF
---
schema: olm.channel
package: pcap-operator
name: alpha
entries:
  - name: pcap-operator.v0.1.0
EOF
} > "${OUT_DIR}/index.yaml"
rm -f "${tmp}"

# Drop empty documents / duplicate separators that confuse some opm versions
python3 - "${OUT_DIR}/index.yaml" <<'PY'
import sys
path = sys.argv[1]
docs = []
cur = []
for line in open(path):
    if line.strip() == "---":
        if any(l.strip() for l in cur):
            docs.append("".join(cur).strip("\n"))
        cur = []
        continue
    cur.append(line)
if any(l.strip() for l in cur):
    docs.append("".join(cur).strip("\n"))
open(path, "w").write("\n---\n".join(docs) + "\n")
PY

opm validate "${OUT_DIR}"
echo "==> Catalog written to ${OUT_DIR}"
# show image line for sanity
grep -n '^image:' "${OUT_DIR}/index.yaml" | head -5
