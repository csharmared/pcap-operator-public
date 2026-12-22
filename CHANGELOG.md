# Changelog

All notable changes to the Packet Capture Operator are documented here.

Versioning: **0.1.0 is the first public release.** Any change after this tag ships in a later release (next planned: **0.2.0**).

## [0.1.0] — 2026-12-21

First release.

- PacketCapture CR for node- and pod-scoped captures
- Simultaneous multi-target capture with per-target interfaces
- Rolling capture with match-IP analysis and retry
- Standalone dashboard Route and OpenShift Console plugin
- OLM CatalogSource + Subscription install path (`./hack/install.sh`)
- OperatorHub-ready bundle (icon, relatedImages, OwnNamespace / SingleNamespace)
- SCC / capture SA applied outside the OLM bundle (InstallPlan-safe)

## Unreleased (targets 0.2.0)

- Configurable artifact storage: default emptyDir **or** customer PVC/PV ([#2](https://github.com/csharmared/pcap-operator-public/issues/2))
- Optional remote offload of pcaps (e.g. SCP to bastion) ([#3](https://github.com/csharmared/pcap-operator-public/issues/3))
- Publish public registry images and land Community Operators catalog PR
- Channel graduation (`alpha` → `stable`) once catalogue CI is green
- Further operator / UI improvements after 0.1.0
