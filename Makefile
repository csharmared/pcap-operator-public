# Packet Capture Operator — build & bundle helpers
# Override images for your registry, e.g.:
#   make docker-build IMG_OPERATOR=quay.io/myorg/pcap-operator:0.1.0

VERSION ?= 0.1.0
IMG_OPERATOR ?= quay.io/example/pcap-operator:$(VERSION)
IMG_CAPTURE ?= quay.io/example/pcap-capture:$(VERSION)
IMG_BUNDLE ?= quay.io/example/pcap-operator-bundle:$(VERSION)
IMG_CATALOG ?= quay.io/example/pcap-operator-catalog:$(VERSION)

.PHONY: help build test ui docker-build docker-push bundle bundle-build install-manifests

help:
	@echo "Targets: build test ui docker-build docker-push bundle bundle-build install-manifests"

build:
	go build -o bin/manager ./cmd

test:
	go test ./...

ui:
	cd ui/standalone && npm ci && npm run build

docker-build: ui
	podman build -t $(IMG_OPERATOR) -f Dockerfile .
	podman build -t $(IMG_CAPTURE) -f capture-image/Dockerfile capture-image

docker-push:
	podman push $(IMG_OPERATOR)
	podman push $(IMG_CAPTURE)

# Refresh CSV image refs (sed-friendly placeholders)
bundle:
	sed -i.bak 's|quay.io/example/pcap-operator:0.1.0|$(IMG_OPERATOR)|g; s|quay.io/example/pcap-capture:0.1.0|$(IMG_CAPTURE)|g' \
	  bundle/manifests/pcap-operator.clusterserviceversion.yaml && rm -f bundle/manifests/*.bak

bundle-build: bundle
	podman build -t $(IMG_BUNDLE) -f bundle.Dockerfile .

install-manifests:
	./hack/install.sh
