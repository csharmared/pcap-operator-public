# Changelog

All notable changes to the Packet Capture Operator are documented here.

Versioning: **0.1.0** was the first public release. Current published tag: **[0.2.0-beta.2](https://github.com/csharmared/pcap-operator-public/releases/tag/v0.2.0-beta.2)**. Final **0.2.0** follows beta soak + catalogue update.

## [0.2.0-beta.2] — 2026-12-22

- Dashboard **Where to store pcap**: Default / PVC / SCP above Start capture
- SCP temporary **SSH password** when no Secret exists (ephemeral Secret; not left on the CR)
- SCP Secret may use `ssh-privatekey` and/or `password`
- PVC copy Job uses `pcap-capture` SA; skips Job when file already on operator-mounted PVC
- `hack/install.sh` applies beta PVC + CSV fsGroup by default (`ENABLE_PVC=0` to skip)
- `hack/cleanup.sh` removes artifact PVC, export Jobs, and ephemeral SCP Secrets

## [0.2.0-beta.1] — on branch `beta`

Development / testing stream for the **0.2.0** minor release.

- Configurable artifact storage: default emptyDir **or** customer PVC/PV ([#2](https://github.com/csharmared/pcap-operator-public/issues/2))
- Optional remote offload of pcaps via SCP ([#3](https://github.com/csharmared/pcap-operator-public/issues/3))
- Docs: `docs/STORAGE.md`, samples under `config/storage/`

## [0.1.0] — 2026-12-21

First release.

- PacketCapture CR for node- and pod-scoped captures
- Simultaneous multi-target capture with per-target interfaces
- Rolling capture with match-IP analysis and retry
- Standalone dashboard Route and OpenShift Console plugin
- OLM CatalogSource + Subscription install path (`./hack/install.sh`)
- OperatorHub-ready bundle (icon, relatedImages, OwnNamespace / SingleNamespace)
- SCC / capture SA applied outside the OLM bundle (InstallPlan-safe)

## Unreleased (after 0.2.0)

- Publish public registry images and land Community Operators catalog PR
- Channel graduation (`alpha` → `stable`) once catalogue CI is green
- Further operator / UI improvements
