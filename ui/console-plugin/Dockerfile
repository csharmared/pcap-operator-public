# Stage 1: build OpenShift Console dynamic plugin (webpack federation)
FROM registry.access.redhat.com/ubi9/nodejs-20:latest AS builder
USER 0
WORKDIR /opt/app-root/src
COPY package.json package-lock.json* ./
# Prefer reproducible npm ci; fall back when lockfile is missing/corrupt.
RUN if [ -s package-lock.json ]; then npm ci; else npm install; fi
COPY webpack.config.js tsconfig.json console-extensions.json console-plugin.json ./
COPY src ./src
RUN npm run build

# Stage 2: serve plugin-manifest + remoteEntry over TLS.
# Use the nginx UBI image so builds do not need microdnf/subscriptions
# (bare ubi-minimal + microdnf install often fails on fresh clusters).
FROM registry.access.redhat.com/ubi9/nginx-124:latest
USER 0
RUN mkdir -p /var/serving-cert /usr/share/nginx/html /tmp/nginx \
    && chmod -R g+rwx /usr/share/nginx/html /tmp/nginx /var/serving-cert \
    && chown -R 1001:0 /usr/share/nginx/html /tmp/nginx /var/serving-cert

COPY --from=builder /opt/app-root/src/dist/ /usr/share/nginx/html/
COPY nginx-template.conf /etc/nginx/nginx.conf.template
COPY entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod +x /usr/local/bin/entrypoint.sh

USER 1001
EXPOSE 9443
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
