#!/bin/bash
set -euo pipefail

CERT_DIR="${CERT_DIR:-/var/serving-cert}"
# Wait briefly for OpenShift service-ca to inject the cert
for i in $(seq 1 30); do
  if [[ -f "${CERT_DIR}/tls.crt" && -f "${CERT_DIR}/tls.key" ]]; then
    break
  fi
  sleep 1
done

if [[ ! -f "${CERT_DIR}/tls.crt" ]]; then
  if command -v openssl >/dev/null 2>&1; then
    echo "WARN: serving cert missing; generating self-signed for local/dev" >&2
    mkdir -p "${CERT_DIR}"
    openssl req -x509 -nodes -days 365 -newkey rsa:2048 \
      -keyout "${CERT_DIR}/tls.key" -out "${CERT_DIR}/tls.crt" \
      -subj "/CN=pcap-console-plugin.pcap-system.svc" 2>/dev/null
  else
    echo "ERROR: serving cert missing at ${CERT_DIR} and openssl unavailable" >&2
    exit 1
  fi
fi

# nginx on UBI may need writable temp paths
export NGINX_ENTRYPOINT_QUIET_LOGS=1
mkdir -p /tmp/nginx/client_body /tmp/nginx/proxy /tmp/nginx/fastcgi /tmp/nginx/uwsgi /tmp/nginx/scgi

sed \
  -e "s|__CERT_DIR__|${CERT_DIR}|g" \
  /etc/nginx/nginx.conf.template > /tmp/nginx.conf

exec nginx -g 'daemon off;' -c /tmp/nginx.conf
