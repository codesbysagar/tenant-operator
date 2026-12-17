# tenant-operator

A Kubernetes operator built with Go, Kubebuilder, and `controller-runtime` that provides **Namespace-as-a-Service (NaaS)** through a cluster-scoped `Tenant` Custom Resource Definition (CRD).

## Architecture

```mermaid
flowchart LR
    User["Platform Admin / GitOps"] -->|"kubectl apply Tenant"| API["kube-apiserver"]
    API -->|"List / Watch"| Informer["Informer Cache & WorkQueue"]
    Informer -->|"Reconcile(req)"| Ctrl["TenantReconciler"]
    Ctrl -->|"CreateOrUpdate + OwnerRef"| NS["Namespace"]
    Ctrl -->|"CreateOrUpdate + OwnerRef"| RQ["ResourceQuota"]
    Ctrl -->|"CreateOrUpdate + OwnerRef"| LR["LimitRange"]
    Ctrl -->|"CreateOrUpdate + OwnerRef"| NP["NetworkPolicy"]
    Ctrl -->|"CreateOrUpdate + OwnerRef"| RB["RoleBinding (admin)"]
    NS & RQ & LR & NP & RB -.->|"Owns() Drift Watch"| Informer
    Ctrl -->|"/status"| API
    Ctrl -->|"/metrics"| Prom["Prometheus Scrape"]
```

## Features

- **Cluster-scoped `Tenant` CRD** (`platform.tenant-operator.codesbysagar.com/v1alpha1`) with OpenAPI v3 validation (`resource.Quantity`, `minItems`, `minimum`, defaults).
- **Idempotent Provisioning**: Uses `controllerutil.CreateOrUpdate` and `OwnerReferences` to manage:
  - `Namespace`
  - `ResourceQuota` (CPU/Memory requests & limits, Pod count)
  - `LimitRange` (per-container default requests & limits)
  - `NetworkPolicy` (default-deny ingress/egress, same-namespace allow, CoreDNS port `53` egress; deleted automatically if `networkIsolation: false`)
  - `RoleBinding` (binds `spec.owners` to `ClusterRole/admin` scoped to the tenant namespace)
- **Self-Healing Drift Correction**: Watches owned resources via `Owns()` and restores any manually modified or deleted child resource.
- **Finalizer Cleanup**: Uses `platform.tenant-operator.codesbysagar.com/finalizer` to clean up tenant resources before removing the `Tenant` object.
- **Observability**:
  - `Ready` / `Degraded` status conditions and `observedGeneration`
  - `events.k8s.io/v1` Kubernetes events (`Reconciled`, `CleanupStarted`, `ReconcileFailed`)
  - Prometheus metrics: `tenant_operator_tenants_total`, `tenant_operator_reconcile_errors_total`, `tenant_operator_reconcile_duration_seconds`
- **Packaging & CI**: Multi-stage distroless `Dockerfile`, Helm chart (`charts/tenant-operator`), and GitHub Actions CI (`golangci-lint`, `envtest`, `docker-build`, `helm lint`, `kind` e2e).

## Quick Start (Local `kind` + Helm)

```bash
# 1. Create a local kind cluster
kind create cluster --name tenant-dev

# 2. Build and load the operator image
make docker-build IMG=tenant-operator:v0.1.0
kind load docker-image tenant-operator:v0.1.0 --name tenant-dev

# 3. Install via Helm
helm install tenant-operator charts/tenant-operator \
  -n tenant-operator-system --create-namespace

# 4. Create a Tenant
kubectl apply -f - << 'EOF'
apiVersion: platform.tenant-operator.codesbysagar.com/v1alpha1
kind: Tenant
metadata:
  name: acme
spec:
  owners:
    - "alice@acme.com"
  quota:
    cpu: "4"
    memory: "8Gi"
    pods: 20
  networkIsolation: true
EOF

# 5. Inspect status, events, and provisioned resources
kubectl describe tenant acme
kubectl get resourcequota,limitrange,networkpolicy,rolebinding -n acme
```

## Development & Testing

```bash
make lint        # Run golangci-lint with logcheck plugin
make helm-lint   # Lint the Helm chart
make test        # Run table-driven unit tests + envtest integration suite
```

## License

Apache License 2.0 — see [LICENSE]([https://www.google.com/search?q=LICENSE](https://github.com/codesbysagar/tenant-operator/tree/main?tab=Apache-2.0-1-ov-file)).
