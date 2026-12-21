FROM registry.access.redhat.com/ubi9/ubi-minimal:latest

USER 0
# tcpdump/nsenter/ip for capture; jq for crictl inspectp + iface JSON (KB 4569211).
# UBI minimal already ships curl-minimal — do not install full curl (conflicts).
RUN microdnf install -y tcpdump iproute procps-ng util-linux jq \
    && microdnf clean all

COPY entrypoint.sh /usr/local/bin/pcap-entrypoint.sh
RUN chmod +x /usr/local/bin/pcap-entrypoint.sh

VOLUME ["/artifacts"]
ENTRYPOINT ["/usr/local/bin/pcap-entrypoint.sh"]
