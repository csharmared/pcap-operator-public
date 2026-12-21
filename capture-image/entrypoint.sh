#!/bin/bash
# Capture logic aligned with Red Hat KCS:
#   Pod:  https://access.redhat.com/kb/4569211  (crictl inspectp + nsenter --net)
#   Node: https://access.redhat.com/kb/5074041  (tcpdump on RHCOS node / host net)
#
# Modes:
#   PCAP_MODE=capture (default) — run tcpdump and upload
#   PCAP_MODE=list-ifaces — emit JSON iface list on stdout (for dashboard picker)
set -euo pipefail

HOST_ROOT="${HOST_ROOT:-/host}"
TARGET_TYPE="${PCAP_TARGET_TYPE:-Node}"
PCAP_MODE="${PCAP_MODE:-capture}"

resolve_pod_nsenter() {
  POD_NS="${PCAP_POD_NAMESPACE:?}"
  POD_NAME="${PCAP_POD_NAME:?}"
  if [[ ! -d "${HOST_ROOT}" ]]; then
    echo "ERROR: host root ${HOST_ROOT} not mounted" >&2
    return 1
  fi
  POD_ID="$(chroot "${HOST_ROOT}" crictl pods --namespace "${POD_NS}" --name "${POD_NAME}" -q 2>/dev/null | head -n1 || true)"
  if [[ -z "${POD_ID}" ]]; then
    echo "ERROR: crictl could not find pod ${POD_NS}/${POD_NAME}" >&2
    return 1
  fi
  NET_NS_REL="$(chroot "${HOST_ROOT}" bash -c "crictl inspectp '${POD_ID}' | jq -r '.info.runtimeSpec.linux.namespaces[]|select(.type==\"network\").path'" 2>/dev/null || true)"
  if [[ -z "${NET_NS_REL}" || "${NET_NS_REL}" == "null" ]]; then
    echo "ERROR: failed to resolve network namespace path" >&2
    return 1
  fi
  if [[ "${NET_NS_REL}" == /host/* ]]; then
    NS_PATH="${NET_NS_REL}"
  elif [[ "${NET_NS_REL}" == /* ]]; then
    NS_PATH="${HOST_ROOT}${NET_NS_REL}"
  else
    NS_PATH="${HOST_ROOT}/${NET_NS_REL}"
  fi
  if [[ ! -e "${NS_PATH}" ]]; then
    echo "ERROR: netns path does not exist: ${NS_PATH}" >&2
    return 1
  fi
  NS_ARGS=(nsenter --net="${NS_PATH}" --)
}

# Emit one JSON object: {"scope":"...","interfaces":[{"name","state","addresses":[]}]}
list_interfaces_json() {
  local scope="$1"
  shift
  local ns_args=("$@")
  local tmp json_items name state rest
  tmp="$(mktemp)"
  if ! "${ns_args[@]}" ip -br a >"${tmp}" 2>/dev/null; then
    : >"${tmp}"
  fi

  json_items='[{"name":"any","state":"pseudo","addresses":[]}]'
  while read -r line; do
    [[ -z "${line}" ]] && continue
    name="$(awk '{print $1}' <<<"${line}" | cut -d@ -f1)"
    state="$(awk '{print $2}' <<<"${line}")"
    rest="$(awk '{for(i=3;i<=NF;i++) printf "%s%s", $i, (i<NF?" ":"");}' <<<"${line}")"
    [[ -z "${name}" || "${name}" == "any" ]] && continue
    # shellcheck disable=SC2086
    addrs_json="$(jq -nc --arg s "${rest}" '$s | split(" ") | map(select(length>0))')"
    item="$(jq -nc --arg n "${name}" --arg st "${state}" --argjson a "${addrs_json}" \
      '{name:$n, state:$st, addresses:$a}')"
    json_items="$(jq -nc --argjson cur "${json_items}" --argjson item "${item}" '$cur + [$item]')"
  done <"${tmp}"

  jq -nc --arg scope "${scope}" --argjson ifaces "${json_items}" \
    '{scope:$scope, interfaces:$ifaces}'
  rm -f "${tmp}"
}

if [[ "${PCAP_MODE}" == "list-ifaces" ]]; then
  NS_ARGS=()
  SCOPE="node"
  if [[ "${TARGET_TYPE}" == "Pod" ]]; then
    SCOPE="pod"
    resolve_pod_nsenter
  fi
  list_interfaces_json "${SCOPE}" "${NS_ARGS[@]}"
  exit 0
fi

ARTIFACTS_DIR="${PCAP_ARTIFACTS_DIR:-/artifacts}"
FILENAME="${PCAP_FILENAME:?PCAP_FILENAME required}"
DURATION="${PCAP_DURATION:-60s}"
FILTER="${PCAP_FILTER:-}"
IFACES="${PCAP_IFACES:-}"
SNAPLEN="${PCAP_SNAPLEN:-65535}"
PACKET_COUNT="${PCAP_PACKET_COUNT:-}"
MAX_BYTES="${PCAP_MAX_BYTES:-}"
OUT="${ARTIFACTS_DIR}/${FILENAME}"

mkdir -p "${ARTIFACTS_DIR}"

echo "==> Packet capture starting (KCS-aligned)"
echo "    filename=${FILENAME}"
echo "    target=${TARGET_TYPE}"
echo "    duration=${DURATION}"
echo "    filter=${FILTER:-<none>}"
echo "    ifaces=${IFACES:-any}"
echo "    max_bytes=${MAX_BYTES:-<none>}"
echo "    out=${OUT}"
echo "    host_root=${HOST_ROOT}"

to_seconds() {
  local d="$1"
  if [[ "${d}" =~ ^([0-9]+)s$ ]]; then echo "${BASH_REMATCH[1]}"; return; fi
  if [[ "${d}" =~ ^([0-9]+)m$ ]]; then echo $((BASH_REMATCH[1] * 60)); return; fi
  if [[ "${d}" =~ ^([0-9]+)h$ ]]; then echo $((BASH_REMATCH[1] * 3600)); return; fi
  if [[ "${d}" =~ ^[0-9]+$ ]]; then echo "${d}"; return; fi
  echo 60
}

IFACE_ARGS=()
if [[ -n "${IFACES}" ]]; then
  IFS=',' read -ra ARR <<< "${IFACES}"
  for i in "${ARR[@]}"; do
    [[ -z "${i}" || "${i}" == "any" ]] && continue
    IFACE_ARGS+=(-i "${i}")
  done
fi
if [[ ${#IFACE_ARGS[@]} -eq 0 ]]; then
  IFACE_ARGS=(-i any)
fi

COUNT_ARGS=()
if [[ -n "${PACKET_COUNT}" ]]; then
  COUNT_ARGS=(-c "${PACKET_COUNT}")
fi

FILTER_ARGS=()
if [[ -n "${FILTER}" ]]; then
  # shellcheck disable=SC2206
  FILTER_ARGS=(${FILTER})
fi

SECS="$(to_seconds "${DURATION}")"
echo "    timeout=${SECS}s"

NS_ARGS=()

if [[ "${TARGET_TYPE}" == "Pod" ]]; then
  echo "    pod=${PCAP_POD_NAMESPACE}/${PCAP_POD_NAME}"
  resolve_pod_nsenter
  echo "    nsenter --net=${NS_PATH}"
  echo "    interfaces in pod netns:"
  "${NS_ARGS[@]}" ip -br a 2>/dev/null || "${NS_ARGS[@]}" tcpdump -D 2>/dev/null || true
else
  echo "    node capture on host network (KB 5074041 equivalent)"
  ip -br a 2>/dev/null || true
fi

WATCHER_PID=""
if [[ -n "${MAX_BYTES}" && "${MAX_BYTES}" =~ ^[0-9]+$ && "${MAX_BYTES}" -gt 0 ]]; then
  (
    while true; do
      sleep 1
      [[ -f "${OUT}" ]] || continue
      SIZE_NOW="$(stat -c%s "${OUT}" 2>/dev/null || echo 0)"
      if [[ "${SIZE_NOW}" -ge "${MAX_BYTES}" ]]; then
        echo "==> Max file size ${MAX_BYTES} reached (${SIZE_NOW}); stopping tcpdump" >&2
        pkill -INT -f "tcpdump .* -w ${OUT}" 2>/dev/null || true
        exit 0
      fi
    done
  ) &
  WATCHER_PID=$!
fi

set +e
"${NS_ARGS[@]}" timeout --signal=INT --kill-after=10s "${SECS}s" \
  tcpdump -nn -s "${SNAPLEN}" -U -w "${OUT}" "${IFACE_ARGS[@]}" "${COUNT_ARGS[@]}" "${FILTER_ARGS[@]}"
RC=$?
set -e

if [[ -n "${WATCHER_PID}" ]]; then
  kill "${WATCHER_PID}" 2>/dev/null || true
  wait "${WATCHER_PID}" 2>/dev/null || true
fi

if [[ ${RC} -eq 124 || ${RC} -eq 0 ]]; then
  RC=0
fi

if [[ ! -f "${OUT}" ]]; then
  echo "ERROR: expected artifact missing: ${OUT}" >&2
  exit 1
fi

SIZE="$(stat -c%s "${OUT}" 2>/dev/null || wc -c < "${OUT}")"
echo "==> Capture finished rc=${RC} size=${SIZE} file=${OUT}"

UPLOAD_BASE="${PCAP_UPLOAD_URL:-http://pcap-operator.pcap-system.svc/api/v1/upload}"
UPLOAD_URL="${UPLOAD_BASE%/}/${FILENAME}"
echo "==> Uploading to ${UPLOAD_URL}"
if command -v curl >/dev/null 2>&1; then
  curl -fsS -X PUT --data-binary @"${OUT}" \
    -H "Content-Type: application/vnd.tcpdump.pcap" \
    "${UPLOAD_URL}"
elif command -v wget >/dev/null 2>&1; then
  wget -q -O - --method=PUT --body-file="${OUT}" \
    --header="Content-Type: application/vnd.tcpdump.pcap" \
    "${UPLOAD_URL}"
else
  echo "ERROR: curl/wget missing; cannot upload artifact" >&2
  exit 1
fi

echo "==> Upload complete"
exit "${RC}"
