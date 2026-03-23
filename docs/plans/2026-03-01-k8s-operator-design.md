# Migraine K8s Operator Design

**Date:** 2026-03-01
**Goal:** K8s operator for atomic, GitOps-native database migrations — apply and rollback migrations together with application releases via Flux/ArgoCD.
**Repository:** `thegorangers/migraine-operator` (separate repo)

## Problem

Current setup uses Helm Jobs (`post-install,pre-upgrade` hooks) to run migraine CLI. Limitations:
- No `--tag` passing — tag-based rollback doesn't work
- Helm hooks are fire-and-forget — ArgoCD/Flux can't track migration status
- No auto-rollback on failure — failed migrations leave the system in an inconsistent state
- Job logs are ephemeral (TTL 300s)

## Solution: K8s Operator with `MigraineRelease` CRD

### CRD: MigraineRelease

```yaml
apiVersion: migraine.thegorangers.com/v1alpha1
kind: MigraineRelease
metadata:
  name: my-service-migrations
  namespace: production
spec:
  # Deploy tag — the only field GitOps tools update on each release
  tag: v1.2.0

  # Where to find migration files
  source:
    image: registry.example.com/my-service   # repo only, no tag (uses spec.tag)
    path: /migrations                         # path inside the image

  # Migraine CLI image
  migraineImage: ghcr.io/thegorangers/migraine:alpine

  # Database connection
  dsn:
    secretRef:
      name: my-service-db-credentials
      key: dsn

  # Error handling
  rollback:
    auto: true          # auto-rollback on migration failure
    backoffLimit: 3     # retry attempts before giving up

status:
  phase: Applied         # Pending → Running → Applied | Failed | RolledBack
  currentTag: v1.2.0     # last successfully applied tag
  lastTransitionTime: "2026-03-01T12:00:00Z"
  conditions:
    - type: Ready
      status: "True"
      reason: MigrationsApplied
      message: "Successfully applied migrations for tag v1.2.0"
  history:
    - tag: v1.2.0
      phase: Applied
      timestamp: "2026-03-01T12:00:00Z"
    - tag: v1.1.0
      phase: Applied
      timestamp: "2026-02-15T10:00:00Z"
```

Key decisions:
- `source.image` stores repo without tag — controller appends `spec.tag`
- Only `spec.tag` changes per deploy — single field for GitOps
- `status.conditions` follows standard K8s pattern — works with kstatus (Flux) and ArgoCD health checks
- `status.history` provides audit trail

### Controller Reconciliation Loop

```
spec.tag changed?
    │
    ├─ tag > currentTag → Forward (apply)
    │   1. Create Job: initContainer copies migrations from app image:tag
    │   2. Container runs: migraine apply --yes --tag <spec.tag>
    │   3. Watch Job completion
    │   4. Success → phase=Applied, currentTag=spec.tag
    │   5. Fail → enter rollback flow
    │
    ├─ tag < currentTag → Rollback
    │   1. Create Job: migraine apply --yes --tag <spec.tag>
    │      (migraine runs DOWN migrations for everything newer than tag)
    │   2. Success → phase=Applied, currentTag=spec.tag
    │   3. Fail → phase=Failed
    │
    └─ tag == currentTag → No-op (already applied)
```

### Auto-Rollback on Migration Failure

```
Job failed (migration error)
    │
    ├─ rollback.auto: true
    │   1. phase = RollingBack
    │   2. Create rollback Job: migraine apply --yes --tag <currentTag>
    │      (rollback to last successful tag)
    │   3. Success → phase=RolledBack, emit Warning Event
    │   4. Fail → phase=Failed, requires manual intervention
    │
    └─ rollback.auto: false
        1. phase = Failed
        2. Emit Warning Event
        3. Wait for manual intervention
```

### GitOps Integration

**ArgoCD:**
- Custom health check (lua script) reads `status.conditions[type=Ready]`
- Ready=True → Healthy, Ready=False+Failed → Degraded
- Degraded blocks app Deployment sync

**Flux CD:**
- kstatus natively understands `status.conditions` (standard K8s pattern)
- Stalled/InProgress/Current mapped from conditions
- Flux Kustomization health checks respect kstatus

**Both tools:**
- Update `spec.tag` in git → tool syncs → controller reconciles
- If phase=Failed → resource appears Degraded → blocks app deploy

### Usage Example

```yaml
# In your Helm chart or Kustomize overlay:
apiVersion: migraine.thegorangers.com/v1alpha1
kind: MigraineRelease
metadata:
  name: my-service-migrations
spec:
  tag: v1.2.0                    # GitOps tool updates this
  source:
    image: registry.example.com/my-service
    path: /migrations
  migraineImage: ghcr.io/thegorangers/migraine:alpine
  dsn:
    secretRef:
      name: my-service-db
      key: dsn
  rollback:
    auto: true
    backoffLimit: 3
---
# App deployment depends on migration success:
apiVersion: apps/v1
kind: Deployment
metadata:
  name: my-service
  # ArgoCD: sync-wave ensures migrations run first
  annotations:
    argocd.argoproj.io/sync-wave: "1"
spec:
  template:
    spec:
      containers:
        - name: my-service
          image: registry.example.com/my-service:v1.2.0
```

## Tech Stack

- **kubebuilder** for CRD scaffolding and controller boilerplate
- **controller-runtime** for reconciler, watches, event recording
- **Go 1.24** (same as migraine)
- Separate repo: `thegorangers/migraine-operator`

## MVP Scope

**Included in MVP:**
1. CRD `MigraineRelease` with spec (tag, source, dsn, migraineImage) and status (phase, currentTag, conditions)
2. Controller: watch CRD → create Job → track completion → update status
3. Standard conditions for ArgoCD/Flux health checks
4. K8s Events for migration lifecycle
5. RBAC (ServiceAccount, ClusterRole)
6. Kustomize manifests for operator deployment

**Deferred to later versions:**
- Auto-rollback (`rollback.auto` ignored, always manual)
- `status.history` (audit trail)
- Helm chart for operator installation
- Metrics/monitoring integration
- Multi-database support
