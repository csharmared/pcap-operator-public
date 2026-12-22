# Packet Capture Operator — Architecture & Code Guide

**Version:** 0.2.0-beta.2  
**Scope:** How capture, storage, download, and UI/API pieces fit together, and which source files implement each function.

---

## 1. What the operator does

The Packet Capture Operator runs on OpenShift and lets admins capture traffic on a **Node** or **Pod** using a `PacketCapture` custom resource (or the dashboard / Console plugin).

Pipeline shown in the UI:

`Validate → Schedule → Capture → Upload → Ready`

| Step | Meaning |
|------|---------|
| Validate | Resolve target to a node name |
| Schedule | Create a privileged capture Job on that node |
| Capture | Job runs `tcpdump` (host or pod netns) |
| Upload | Job HTTP-PUTs the `.pcap` to the operator |
| Ready | File is on operator disk (and optionally copied to PVC / SCP); download API is available |

After upload, optional **per-capture storage** (`spec.storage`) can copy the file to a PVC or remote host (SCP via Secret or temporary password). See `docs/STORAGE.md`.

---

## 2. High-level component map

```mermaid
flowchart TB
  subgraph Users
    UI[Dashboard UI<br/>ui/standalone]
    CP[Console plugin<br/>ui/console-plugin]
    OC[oc / kubectl CR]
  end

  subgraph OperatorPod["Operator pod (pcap-system)"]
    MAIN[cmd/main.go]
    CTRL[PacketCaptureReconciler<br/>internal/controller]
    API[HTTP API + static UI<br/>internal/apiserver]
    DISK["/artifacts emptyDir<br/>node-local ephemeral"]
    MAIN --> CTRL
    MAIN --> API
    API --- DISK
  end

  subgraph CaptureNode["Capture node"]
    JOB[Capture Job<br/>internal/capture + capture-image]
    TD[tcpdump]
    JOB --> TD
  end

  UI --> API
  CP --> API
  OC --> CTRL
  API -->|create PacketCapture CR| CTRL
  CTRL -->|create Job| JOB
  JOB -->|PUT /api/v1/upload/file.pcap| API
  UI -->|GET .../download| API
```

---

## 3. Data path: capture → store → download

```mermaid
sequenceDiagram
  participant U as User / UI
  participant API as Operator API<br/>server.go
  participant C as Controller<br/>packetcapture_controller.go
  participant J as Capture Job<br/>entrypoint.sh
  participant D as /artifacts<br/>emptyDir on operator pod

  U->>API: POST /api/v1/captures (or batch)
  API->>C: PacketCapture CR created
  C->>C: Validate target → nodeName
  C->>C: Build filename + pipeline status
  C->>J: Create Job (pin to node)
  J->>J: tcpdump → /artifacts/file.pcap (Job local)
  J->>API: PUT /api/v1/upload/file.pcap
  API->>D: Write file under ArtifactsDir
  J-->>C: Job Succeeded
  C->>C: Phase=Succeeded, status.filename + downloadURL
  U->>API: GET /api/v1/captures/ns/name/download
  API->>D: Open status.filename
  API-->>U: Stream pcap (attachment)
```

### Where data lives

| Stage | Location | Persistence |
|-------|----------|-------------|
| During capture | Job container `/artifacts` (emptyDir on **capture** node) | Temporary |
| After upload | Operator container `/artifacts` (emptyDir on **operator** node) | Ephemeral — lost if operator pod is deleted/rescheduled |
| Metadata | `PacketCapture` CR `status.filename`, `status.artifacts` | In etcd |
| Download URL | `{PCAP_DOWNLOAD_BASE_URL}/api/v1/captures/{ns}/{name}/download` | Points at operator API |

**Important:** Final storage is **not** a PVC and **not** necessarily on the capture node. It is local disk of whichever node hosts the operator pod (`emptyDir`, default sizeLimit 10Gi in `config/manager/deployment.yaml`).

---

## 4. Lifecycle of a single PacketCapture

```mermaid
stateDiagram-v2
  [*] --> Pending: CR created
  Pending --> Running: Job created
  Running --> Succeeded: Job OK + file uploaded
  Running --> Failed: Job failed / validate error
  Succeeded --> [*]
  Failed --> [*]
```

Controller logic (`Reconcile`):

1. Load CR; if deleting, exit.
2. `resolveNode` — Node target uses `spec.target.nodeName`; Pod target looks up the pod’s `spec.nodeName`.
3. On first reconcile: set `status.filename` via `capture.BuildFilename`, init pipeline steps.
4. `ensureJob` → `capture.NewCaptureJob` if Job missing.
5. Poll Job; if not finished, requeue in 5s.
6. On success: mark Capture/Upload/Ready steps Succeeded; set `status.artifacts` with download URL.

---

## 5. Simultaneous & rolling (batch) captures

```mermaid
flowchart TD
  UI[UI mode: Simultaneous / Rolling] --> BAPI[POST /api/v1/batches]
  BAPI --> SESS[BatchSession in memory<br/>batch.go]
  SESS --> R1[createRoundCaptures]
  R1 --> CRS[N PacketCapture CRs<br/>one per target]
  CRS --> CTRL[Controller + Jobs as usual]
  CTRL --> WAIT[waitCaptures]
  WAIT --> ANALYZE{Rolling + matchIPs?}
  ANALYZE -->|no / match found| DONE[Session Succeeded]
  ANALYZE -->|no match| PRUNE[pruneRound: delete CRs + files]
  PRUNE --> NEXT{round < maxRounds?}
  NEXT -->|yes| R1
  NEXT -->|no| FAIL[Session finished / no match]
```

| Mode | Behavior |
|------|----------|
| Simultaneous | One round: create one CR per target (own interface), wait for all |
| Rolling | Multiple rounds; optionally analyze pcaps for match IPs / min bytes; prune and retry |

Analysis uses `pcap_analyze.go` (`pcapContainsIP`) against files already under `/artifacts`.

---

## 6. HTTP API surface

Implemented in `internal/apiserver/server.go` (+ `ifaces.go`, `batch.go`).

| Method | Path | Handler | Role |
|--------|------|---------|------|
| GET | `/api/v1/health` | `handleHealth` | Liveness for dashboard |
| GET | `/api/v1/nodes` | `handleNodes` | Node picker |
| GET | `/api/v1/namespaces` | `handleNamespaces` | NS picker |
| GET | `/api/v1/namespaces/{ns}/pods` | `handleNamespaceSub` | Pod picker |
| GET | `/api/v1/nodes/{node}/interfaces` | `listNodeInterfaces` | Iface discovery Job |
| GET | `/api/v1/namespaces/{ns}/pods/{pod}/interfaces` | `listPodInterfaces` | Iface discovery Job |
| GET/POST | `/api/v1/captures` | `handleCaptures` | List / create CRs |
| GET/DELETE | `/api/v1/captures/{ns}/{name}` | `handleCaptureSub` | Get / delete |
| GET | `/api/v1/captures/{ns}/{name}/download` | `serveDownload` | Stream pcap |
| PUT/POST | `/api/v1/upload/{filename}` | `handleUpload` | Job uploads artifact |
| GET/POST | `/api/v1/batches` | `handleBatches` | List / start batch |
| GET | `/api/v1/batches/{id}` | `handleBatchSub` | Batch status |
| * | `/` (static) | `spaHandler` | Dashboard assets from `/ui` |

Upload writes `{ArtifactsDir}/{basename}.pcap` via temp file + rename.  
Download opens `{ArtifactsDir}/{pc.Status.Filename}` and sets `Content-Disposition: attachment`.

---

## 7. Capture Job (on the target node)

Built by `internal/capture/job.go` → `NewCaptureJob`.  
Runtime: `capture-image/entrypoint.sh`.

```mermaid
flowchart LR
  ENV[Env: PCAP_FILENAME, DURATION,<br/>IFACES, TARGET_TYPE, ...]
  ENV --> ENT[entrypoint.sh]
  ENT -->|Node| HN[hostNetwork + tcpdump on ifaces]
  ENT -->|Pod| NS[crictl + nsenter --net + tcpdump]
  HN --> FILE[/artifacts/filename.pcap]
  NS --> FILE
  FILE --> PUT[curl PUT to operator upload URL]
```

| Concern | Code |
|---------|------|
| Job pod spec, mounts, SCC SA, env | `internal/capture/job.go` |
| Filename pattern | `internal/capture/filename.go` → `BuildFilename` |
| tcpdump / upload | `capture-image/entrypoint.sh` |
| Container image | `capture-image/Dockerfile` |

Filename pattern:

`<nodename>_<podname>_<namespace>_<timestamp>_<node|pod>.pcap`

---

## 8. Interface discovery

Dashboard needs interface lists without starting a full capture.

1. API receives `.../interfaces`.
2. `discoverInterfaces` in `ifaces.go` starts a short Job with `PCAP_MODE=list-ifaces`.
3. Entrypoint prints JSON iface list; API reads pod logs and returns JSON to the UI.

---

## 9. UI layers

| Surface | Path | Talks to |
|---------|------|----------|
| Standalone dashboard | `ui/standalone/src/App.jsx`, `api.js` | Operator Route → API |
| Console plugin | `ui/console-plugin/src/components/PcapPage.tsx` | Same API (or embeds dashboard) |
| Plugin nginx | `ui/console-plugin/Dockerfile`, `entrypoint.sh` | Serves federation assets over TLS |

Download button (dashboard):

```js
api.downloadURL(ns, name) // → /api/v1/captures/{ns}/{name}/download
```

---

## 10. Code map (functions → files)

### Process entry

| Function / piece | File | Responsibility |
|------------------|------|----------------|
| `main` | `cmd/main.go` | Flags, manager, start reconciler + API server |
| `envOr` | `cmd/main.go` | Env defaults for images / dirs |

### API types

| Type | File | Responsibility |
|------|------|----------------|
| `PacketCapture` / Spec / Status | `api/v1alpha1/packetcapture_types.go` | CRD schema, phases, pipeline steps, artifacts |
| DeepCopy | `api/v1alpha1/zz_generated.deepcopy.go` | Generated |

### Controller

| Function | File | Responsibility |
|----------|------|----------------|
| `Reconcile` | `internal/controller/packetcapture_controller.go` | Full CR lifecycle |
| `resolveNode` | same | Map Node/Pod target → node name |
| `ensureJob` | same | Create Job if missing |
| `fail` | same | Mark Failed + message |
| `initialPipeline` / `setStep` | same | UI pipeline status |
| `jobFinished` | same | Interpret Job conditions |
| `filenamePodParts` | same | Pod parts for filename |
| `SetupWithManager` | same | Watch PacketCapture (+ Jobs) |

### Capture helpers

| Function | File | Responsibility |
|----------|------|----------------|
| `NewCaptureJob` | `internal/capture/job.go` | Job object (privileged, mounts, env) |
| `BuildFilename` | `internal/capture/filename.go` | Artifact naming |
| `sanitize` / `sanitizeOrDash` | same | Safe path segments |

### API server

| Function | File | Responsibility |
|----------|------|----------------|
| `Start` | `internal/apiserver/server.go` | HTTP mux, listen |
| `handleCaptures` | same | List/create CRs |
| `handleCaptureSub` | same | Get/delete/download route |
| `serveDownload` | same | Stream file from disk |
| `handleUpload` | same | Persist Job uploads |
| `handleNodes` / `handleNamespaces` | same | Cluster inventory for UI |
| `spaHandler` / `withCORS` | same | Static UI + CORS |
| `listNodeInterfaces` / `listPodInterfaces` | `internal/apiserver/ifaces.go` | Iface picker |
| `discoverInterfaces` | same | Temporary discovery Job |
| `handleBatches` / `startBatch` / `runBatch` | `internal/apiserver/batch.go` | Simultaneous / rolling |
| `createRoundCaptures` / `waitCaptures` | same | Round orchestration |
| `analyzeRound` / `pruneRound` | same | Rolling match + cleanup |
| `pcapContainsIP` | `internal/apiserver/pcap_analyze.go` | Offline pcap IP check |

### Capture image

| Piece | File | Responsibility |
|-------|------|----------------|
| Capture + upload script | `capture-image/entrypoint.sh` | tcpdump, size limit, PUT upload |
| Image build | `capture-image/Dockerfile` | UBI + tcpdump/curl |

### Install / ops

| Script | Role |
|--------|------|
| `hack/install.sh` | In-cluster build + CatalogSource + Subscription + plugin |
| `hack/cleanup.sh` | Tear down lab install |
| `hack/gen-catalog.sh` | FBC catalog generation |
| `hack/prepare-community-operators.sh` | Stage OperatorHub tree |
| `config/manager/deployment.yaml` | Operator deploy, `/artifacts` emptyDir |
| `config/scc/pcap-capture-scc.yaml` | Privileged capture SCC |
| `docs/INSTALL.md` | Install / cleanup docs |
| `docs/OPERATORHUB.md` | Catalogue publication |

---

## 11. Security & privileges

- Capture Jobs use SA `pcap-capture` + SCC `pcap-capture` (hostNetwork, privileged, hostPath as needed for pod netns).
- Upload endpoint is cluster-internal (`pcap-operator.pcap-system.svc`); not authenticated beyond cluster network reachability in the current design.
- Download is exposed via the dashboard Route (same as the UI). Treat the Route as sensitive in shared clusters.

---

## 12. Operational notes

1. **Ephemeral storage** — Prefer backing `/artifacts` with a PVC if you need durable pcaps across operator restarts.
2. **Single replica** — Default Deployment is 1 replica; artifacts are local to that pod.
3. **OLM** — Lab path uses custom CatalogSource; Community Operators still needs public images (see `docs/OPERATORHUB.md`).
4. **Rebuild UI into operator** — Standalone UI is baked into the operator image (`Dockerfile` multi-stage); rebuild operator after UI changes.

---

## 13. Quick file tree (runtime-relevant)

```text
cmd/main.go                          # process entry
api/v1alpha1/packetcapture_types.go  # CRD types
internal/controller/...              # reconcile loop
internal/capture/job.go              # Job builder
internal/capture/filename.go         # naming
internal/apiserver/server.go         # REST + download/upload
internal/apiserver/batch.go          # multi-target / rolling
internal/apiserver/ifaces.go         # iface discovery
internal/apiserver/pcap_analyze.go   # rolling match helper
capture-image/entrypoint.sh          # tcpdump + upload
ui/standalone/src/{App.jsx,api.js}   # dashboard
ui/console-plugin/                   # OpenShift Console plugin
config/manager/deployment.yaml       # emptyDir /artifacts
hack/{install,cleanup}.sh            # lab lifecycle
```

---

*Generated for Packet Capture Operator 0.2.0-beta.2. For install steps see `docs/INSTALL.md`. Storage backends: `docs/STORAGE.md`.*
