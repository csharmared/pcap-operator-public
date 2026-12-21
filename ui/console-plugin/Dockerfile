# Stage 1: build OpenShift Console dynamic plugin (webpack federation)
FROM registry.access.redhat.com/ubi9/nodejs-20:latest AS builder
USER 0
WORKDIR /opt/app-root/src
COPY package.json package-lock.json* ./
RUN npm ci
COPY webpack.config.js tsconfig.json console-extensions.json console-plugin.json ./
COPY src ./src
RUN npm run build

# Stage 2: nginx serving plugin-manifest + remoteEntry over TLS
FROM registry.access.redhat.com/ubi9/ubi-minimal:latest
USER 0
RUN microdnf install -y nginx openssl \
    && microdnf clean all \
    && mkdir -p /var/serving-cert /usr/share/nginx/html /etc/nginx/conf.d /tmp/nginx \
    && chmod -R g+rwx /var/log/nginx /var/lib/nginx /usr/share/nginx/html /etc/nginx /tmp/nginx \
    && chown -R 1001:0 /var/log/nginx /var/lib/nginx /usr/share/nginx/html /etc/nginx /tmp/nginx

COPY --from=builder /opt/app-root/src/dist/ /usr/share/nginx/html/
COPY nginx-template.conf /etc/nginx/nginx.conf.template
COPY entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod +x /usr/local/bin/entrypoint.sh

USER 1001
EXPOSE 9443
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
