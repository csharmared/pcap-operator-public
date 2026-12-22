#!/usr/bin/env bash
# Remove a Packet Capture Operator lab/install created by ./hack/install.sh.
#
# Usage:
#   oc login ...
#   ./hack/cleanup.sh
#
# Env:
#   PCAP_NAMESPACE   namespace to clean (default: pcap-system)
#   DELETE_NS=0      keep the namespace (default: delete it)
#   KEEP_CRD=1       leave the PacketCapture CRD installed
#   KEEP_CONSOLE=1   do not remove the plugin from the cluster Console CR
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
NS="${PCAP_NAMESPACE:-pcap-system}"
VERSION="${VERSION:-0.1.0}"
CSV_NAME="pcap-operator.v${VERSION}"
DELETE_NS="${DELETE_NS:-1}"
KEEP_CRD="${KEEP_CRD:-0}"
KEEP_CONSOLE="${KEEP_CONSOLE:-0}"

need() { command -v "$1" >/dev/null || { echo "missing required command: $1" >&2; exit 1; }; }
need oc

echo "==> Checking cluster login"
oc whoami >/dev/null

echo "==> Cleaning Packet Capture Operator from namespace ${NS}"

echo "==> Deleting PacketCapture CRs (all namespaces)"
oc delete packetcaptures.network.pcap.io --all -A --wait=false --ignore-not-found 2>/dev/null || true

echo "==> Removing capture / export Jobs and ephemeral SCP Secrets"
oc -n "${NS}" delete jobs -l app.kubernetes.io/name=pcap-operator --ignore-not-found --wait=false 2>/dev/null || true
oc -n "${NS}" delete jobs -l app.kubernetes.io/name=pcap-pvc-export --ignore-not-found --wait=false 2>/dev/null || true
oc -n "${NS}" delete jobs -l pcap.io/batch --ignore-not-found --wait=false 2>/dev/null || true
# Jobs named pcap-* left from captures
oc -n "${NS}" get jobs -o name 2>/dev/null | grep -E 'job.batch/pcap-' | xargs -r oc -n "${NS}" delete --wait=false --ignore-not-found 2>/dev/null || true
oc -n "${NS}" delete secret -l pcap.io/ephemeral-scp=true --ignore-not-found --wait=false 2>/dev/null || true
oc -n "${NS}" delete secret pcap-scp pcap-scp-smoke --ignore-not-found --wait=false 2>/dev/null || true

echo "==> Removing artifact PVC (beta storage)"
oc -n "${NS}" delete pvc pcap-artifacts --ignore-not-found --wait=false 2>/dev/null || true

echo "==> Removing Subscription / InstallPlans / CSV"
oc -n "${NS}" delete subscription pcap-operator --ignore-not-found --wait=false 2>/dev/null || true
oc -n "${NS}" delete installplan --all --ignore-not-found --wait=false 2>/dev/null || true
oc -n "${NS}" delete csv "${CSV_NAME}" --ignore-not-found --wait=false 2>/dev/null || true
# Any leftover CSVs for this package
oc -n "${NS}" get csv -o name 2>/dev/null | grep -E 'pcap-operator' | xargs -r oc -n "${NS}" delete --wait=false --ignore-not-found 2>/dev/null || true

echo "==> Removing OperatorGroup"
oc -n "${NS}" delete operatorgroup pcap-operator --ignore-not-found --wait=false 2>/dev/null || true

echo "==> Removing CatalogSource (openshift-marketplace)"
oc -n openshift-marketplace delete catalogsource pcap-operator-catalog --ignore-not-found --wait=false 2>/dev/null || true
oc -n openshift-marketplace delete pods -l olm.catalogSource=pcap-operator-catalog --ignore-not-found --wait=false 2>/dev/null || true

echo "==> Clearing OLM unpack cache for pcap-operator"
if oc -n openshift-marketplace get cm >/dev/null 2>&1; then
  TMP="$(mktemp)"
  oc -n openshift-marketplace get cm -o json > "${TMP}" || true
  python3 - "${TMP}" <<'PY' || true
import json, subprocess, sys
try:
    cm = json.load(open(sys.argv[1]))
except Exception:
    sys.exit(0)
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
        subprocess.call(["oc", "-n", "openshift-marketplace", "delete", "cm", name, "--ignore-not-found", "--wait=false"])
PY
  rm -f "${TMP}"
fi

echo "==> Removing ConsoleLink / ConsolePlugin / dashboard"
oc delete consolelink pcap-dashboard-link --ignore-not-found --wait=false 2>/dev/null || true
oc delete consoleplugin pcap-console-plugin --ignore-not-found --wait=false 2>/dev/null || true
oc -n "${NS}" delete route pcap-dashboard --ignore-not-found --wait=false 2>/dev/null || true
oc -n "${NS}" delete svc pcap-operator pcap-console-plugin --ignore-not-found --wait=false 2>/dev/null || true
oc -n "${NS}" delete deploy pcap-operator pcap-console-plugin --ignore-not-found --wait=false 2>/dev/null || true
oc -n "${NS}" delete secret pcap-console-plugin-cert --ignore-not-found --wait=false 2>/dev/null || true

if [[ "${KEEP_CONSOLE}" != "1" ]] && oc get consoles.operator.openshift.io cluster >/dev/null 2>&1; then
  CURRENT="$(oc get consoles.operator.openshift.io cluster -o jsonpath='{.spec.plugins[*]}' 2>/dev/null || true)"
  if [[ " ${CURRENT} " == *" pcap-console-plugin "* ]]; then
    echo "==> Removing pcap-console-plugin from cluster Console plugins"
    # Rebuild plugins list without our entry
    NEW_PLUGINS="$(python3 - <<PY
plugins = """${CURRENT}""".split()
print(" ".join(p for p in plugins if p != "pcap-console-plugin"))
PY
)"
    if [[ -z "${NEW_PLUGINS}" ]]; then
      oc patch consoles.operator.openshift.io cluster --type=json \
        -p='[{"op":"remove","path":"/spec/plugins"}]' 2>/dev/null || true
    else
      JSON_LIST="$(python3 - <<PY
import json
print(json.dumps("""${NEW_PLUGINS}""".split()))
PY
)"
      oc patch consoles.operator.openshift.io cluster --type=merge \
        -p "{\"spec\":{\"plugins\":${JSON_LIST}}}" 2>/dev/null || true
    fi
  fi
fi

echo "==> Removing BuildConfigs / ImageStreams / Builds"
oc -n "${NS}" delete buildconfig \
  pcap-operator pcap-capture pcap-console-plugin pcap-operator-bundle pcap-operator-catalog \
  --ignore-not-found --wait=false 2>/dev/null || true
oc -n "${NS}" delete imagestream \
  pcap-operator pcap-capture pcap-console-plugin pcap-operator-bundle pcap-operator-catalog \
  --ignore-not-found --wait=false 2>/dev/null || true
oc -n "${NS}" delete builds --all --ignore-not-found --wait=false 2>/dev/null || true

echo "==> Removing capture / operator RBAC + SCC"
oc delete clusterrolebinding pcap-operator pcap-capture --ignore-not-found --wait=false 2>/dev/null || true
oc delete clusterrole pcap-operator pcap-capture --ignore-not-found --wait=false 2>/dev/null || true
oc delete scc pcap-capture --ignore-not-found --wait=false 2>/dev/null || true
oc -n "${NS}" delete sa pcap-operator pcap-capture --ignore-not-found --wait=false 2>/dev/null || true
oc -n "${NS}" delete role,rolebinding -l app.kubernetes.io/name=pcap-operator --ignore-not-found --wait=false 2>/dev/null || true
# Fallback deletes matching install-owned names
if [[ -f "${ROOT}/config/rbac/role.yaml" ]]; then
  if [[ "${NS}" == "pcap-system" ]]; then
    oc delete -f "${ROOT}/config/rbac/role.yaml" --ignore-not-found --wait=false 2>/dev/null || true
  else
    sed "s|pcap-system|${NS}|g" "${ROOT}/config/rbac/role.yaml" | oc delete -f - --ignore-not-found --wait=false 2>/dev/null || true
  fi
fi
if [[ -f "${ROOT}/config/rbac/capture-sa.yaml" ]]; then
  if [[ "${NS}" == "pcap-system" ]]; then
    oc delete -f "${ROOT}/config/rbac/capture-sa.yaml" --ignore-not-found --wait=false 2>/dev/null || true
  else
    sed "s|pcap-system|${NS}|g" "${ROOT}/config/rbac/capture-sa.yaml" | oc delete -f - --ignore-not-found --wait=false 2>/dev/null || true
  fi
fi
if [[ -f "${ROOT}/config/scc/pcap-capture-scc.yaml" ]]; then
  if [[ "${NS}" == "pcap-system" ]]; then
    oc delete -f "${ROOT}/config/scc/pcap-capture-scc.yaml" --ignore-not-found --wait=false 2>/dev/null || true
  else
    sed "s|pcap-system|${NS}|g" "${ROOT}/config/scc/pcap-capture-scc.yaml" | oc delete -f - --ignore-not-found --wait=false 2>/dev/null || true
  fi
fi

if [[ "${KEEP_CRD}" != "1" ]]; then
  echo "==> Removing PacketCapture CRD"
  oc delete crd packetcaptures.network.pcap.io --ignore-not-found --wait=false 2>/dev/null || true
else
  echo "==> KEEP_CRD=1 — leaving packetcaptures.network.pcap.io"
fi

if [[ "${DELETE_NS}" == "1" ]]; then
  echo "==> Deleting namespace ${NS}"
  oc delete ns "${NS}" --ignore-not-found --wait=false 2>/dev/null || true
else
  echo "==> DELETE_NS=0 — leaving namespace ${NS}"
fi

echo
echo "============================================================"
echo " Packet Capture Operator cleanup requested"
echo "============================================================"
echo " Namespace : ${NS} (DELETE_NS=${DELETE_NS})"
echo " CRD       : $([ "${KEEP_CRD}" = "1" ] && echo kept || echo deleted)"
echo
echo " Verify:"
echo "   oc get ns ${NS}"
echo "   oc -n openshift-marketplace get catalogsource pcap-operator-catalog"
echo "   oc get crd packetcaptures.network.pcap.io"
echo "   oc get consoleplugin pcap-console-plugin"
echo "============================================================"
