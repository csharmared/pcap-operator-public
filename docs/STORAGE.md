# Artifact storage (0.2.0-beta.2)

> Shipped on **`main`** / **`master`** / **`beta`** as tag **`v0.2.0-beta.2`**.
> Treat as beta until a final **0.2.0** catalogue release.
Captures still upload to the operator’s `--artifacts-dir` (default `/artifacts`).
What backs that directory, and whether files are also copied remotely, is configurable.

## Options

### Per-capture (dashboard / CR `spec.storage`) — preferred

In the dashboard, **above Start capture**, choose:

| Type | Fields | Behavior |
|------|--------|----------|
| **Default** | — | Keep on operator `/artifacts` |
| **PVC** | PVC name | After upload, copy into that PVC (same namespace) |
| **SCP / bastion** | host, user, remote dir, SSH Secret **or** temporary password | After upload, SCP using Secret (`ssh-privatekey` and/or `password`) |

Example CR snippet (Secret preferred):

```yaml
spec:
  storage:
    type: scp
    scp:
      host: bastion.example.com
      user: lab-user
      remoteDir: /tmp/pcaps
      secretName: pcap-scp
```

Create the Secret yourself (do **not** commit keys or host passwords):

```bash
oc -n pcap-system create secret generic pcap-scp \
  --from-file=ssh-privatekey=$HOME/.ssh/id_ed25519
# or password-only:
# oc -n pcap-system create secret generic pcap-scp --from-literal=password='…'
```

**Temporary password (dashboard):** leave SSH Secret empty and enter a password.
The API creates an ephemeral Secret labeled `pcap.io/ephemeral-scp=true` and clears
the password from the PacketCapture CR before it is stored.

### Operator-wide (Deployment env) — still supported

| Mode | Env | Behavior |
|------|-----|----------|
| **Default** | `PCAP_ARTIFACT_STORAGE=emptyDir` (or unset) | Ephemeral volume on the operator pod |
| **PVC** | `PCAP_ARTIFACT_STORAGE=pvc` + `PCAP_ARTIFACT_PVC_NAME` | Operator `/artifacts` backed by a PVC |
| **SCP** | `PCAP_ARTIFACT_EXPORT=scp` + SCP env | Export every upload (legacy) |

## PVC setup

```bash
# On beta build / lab cluster
oc apply -f config/storage/pvc.yaml
# edit storageClassName / size as needed, then:
oc -n pcap-system patch deploy/pcap-operator --patch-file config/storage/pvc-patch.yaml
oc -n pcap-system rollout status deploy/pcap-operator
```

**OLM note:** If the operator Deployment is owned by a CSV, patch the **CSV**
deployment spec (volume + env), not only the Deployment — OLM will otherwise
revert to `emptyDir`.

**Permissions:** the manager runs as UID `65532`. Set pod `securityContext.fsGroup: 0`
(or an initContainer `chmod`) so the PVC is group-writable. Without that, uploads
fail with `permission denied` on `/artifacts`.

Verify:

```bash
oc -n pcap-system exec deploy/pcap-operator -- df -h /artifacts
oc -n pcap-system logs deploy/pcap-operator | grep 'artifact storage'
```

## SCP to bastion

```bash
oc -n pcap-system create secret generic pcap-scp \
  --from-file=ssh-privatekey=$HOME/.ssh/id_rsa \
  --from-file=known_hosts=$HOME/.ssh/known_hosts   # recommended

# Mount Secret at /var/run/secrets/pcap-scp and set:
#   PCAP_ARTIFACT_EXPORT=scp
#   PCAP_ARTIFACT_SCP_HOST=<bastion>
#   PCAP_ARTIFACT_SCP_USER=<user>
#   PCAP_ARTIFACT_SCP_REMOTE_DIR=/var/tmp/pcaps
#   PCAP_ARTIFACT_SCP_PRIVATE_KEY=/var/run/secrets/pcap-scp/ssh-privatekey
#   PCAP_ARTIFACT_SCP_KNOWN_HOSTS=/var/run/secrets/pcap-scp/known_hosts
```

See `config/storage/scp-secret.example.yaml`.

Without `known_hosts`, the client uses insecure host-key mode (lab only).

Upload API response may include `exportedTo` or `exportError`. Local download still uses the operator path.

## Code

| Piece | Path |
|-------|------|
| Config / validation | `internal/artifacts/config.go` |
| SCP exporter | `internal/artifacts/export.go` |
| Upload hook | `internal/apiserver/server.go` → `handleUpload` |
| Boot wiring | `cmd/main.go` |

## Tracking

- https://github.com/csharmared/pcap-operator-public/issues/2 — PVC/default storage
- https://github.com/csharmared/pcap-operator-public/issues/3 — remote SCP
