# Migraine Operator MVP Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Build a K8s operator that watches `MigraineRelease` CRD and runs migraine CLI via Jobs to apply/rollback database migrations atomically with app releases.

**Architecture:** Kubebuilder-scaffolded operator with a single controller. On `spec.tag` change, the controller creates a K8s Job with an initContainer (copies migrations from app image) and a main container (runs `migraine apply`). Status uses standard K8s conditions for Flux/ArgoCD health checks.

**Tech Stack:** Go 1.24+, kubebuilder v4.13, controller-runtime, envtest for testing

**Design doc:** `docs/plans/2026-03-01-k8s-operator-design.md` (in migraine repo)

**Operator repo:** `/home/nik/go/src/github.com/thegorangers/migraine-operator`

---

### Task 1: Install kubebuilder and scaffold the project

**Files:**
- Create: all scaffolded files in `/home/nik/go/src/github.com/thegorangers/migraine-operator/`

**Step 1: Install kubebuilder**

```bash
curl -L -o kubebuilder "https://go.kubebuilder.io/dl/latest/$(go env GOOS)/$(go env GOARCH)"
chmod +x kubebuilder && sudo mv kubebuilder /usr/local/bin/
kubebuilder version
```

Expected: version output showing v4.13.0

**Step 2: Initialize the project**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
kubebuilder init --domain thegorangers.com --repo github.com/thegorangers/migraine-operator
```

Expected: `PROJECT`, `Makefile`, `go.mod`, `cmd/main.go`, `config/` directory created

**Step 3: Create the MigraineRelease API**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
kubebuilder create api --group migraine --version v1alpha1 --kind MigraineRelease --resource --controller
```

Expected: `api/v1alpha1/migrainerelease_types.go` and `internal/controller/migrainerelease_controller.go` created

**Step 4: Verify build**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
make manifests && make generate && go build ./...
```

Expected: clean build, no errors

**Step 5: Commit**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
git add -A
git commit -m "feat: scaffold operator with kubebuilder"
```

---

### Task 2: Define CRD types (spec + status)

**Files:**
- Modify: `api/v1alpha1/migrainerelease_types.go`

**Step 1: Write the failing test**

Create `api/v1alpha1/migrainerelease_types_test.go`:

```go
package v1alpha1

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestMigraineReleaseSpec(t *testing.T) {
	release := &MigraineRelease{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-release",
			Namespace: "default",
		},
		Spec: MigraineReleaseSpec{
			Tag: "v1.2.0",
			Source: SourceSpec{
				Image: "registry.example.com/my-service",
				Path:  "/migrations",
			},
			MigraineImage: "ghcr.io/thegorangers/migraine:alpine",
			DSN: DSNSpec{
				SecretRef: SecretKeyRef{
					Name: "my-db-creds",
					Key:  "dsn",
				},
			},
		},
	}

	assert.Equal(t, "v1.2.0", release.Spec.Tag)
	assert.Equal(t, "registry.example.com/my-service", release.Spec.Source.Image)
	assert.Equal(t, "/migrations", release.Spec.Source.Path)
	assert.Equal(t, "my-db-creds", release.Spec.DSN.SecretRef.Name)
}

func TestMigraineReleaseStatus(t *testing.T) {
	release := &MigraineRelease{}
	release.Status.Phase = PhasePending
	release.Status.CurrentTag = ""

	assert.Equal(t, MigraineReleasePhase("Pending"), release.Status.Phase)
	assert.Empty(t, release.Status.CurrentTag)
}

func TestPhaseConstants(t *testing.T) {
	phases := []MigraineReleasePhase{
		PhasePending,
		PhaseRunning,
		PhaseApplied,
		PhaseFailed,
	}
	expected := []string{"Pending", "Running", "Applied", "Failed"}

	require.Len(t, phases, len(expected))
	for i, p := range phases {
		assert.Equal(t, expected[i], string(p))
	}
}
```

**Step 2: Run test to verify it fails**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
go test ./api/v1alpha1/ -run TestMigraineRelease -v
```

Expected: FAIL — types `SourceSpec`, `DSNSpec`, `SecretKeyRef`, `PhasePending`, etc. not defined

**Step 3: Write the CRD types**

Replace the generated content of `api/v1alpha1/migrainerelease_types.go` with:

```go
package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// MigraineReleasePhase represents the current state of a migration release.
type MigraineReleasePhase string

const (
	PhasePending MigraineReleasePhase = "Pending"
	PhaseRunning MigraineReleasePhase = "Running"
	PhaseApplied MigraineReleasePhase = "Applied"
	PhaseFailed  MigraineReleasePhase = "Failed"
)

// Condition types for MigraineRelease status.
const (
	ConditionReady = "Ready"
)

// Condition reasons.
const (
	ReasonMigrationsApplied = "MigrationsApplied"
	ReasonMigrationRunning  = "MigrationRunning"
	ReasonMigrationFailed   = "MigrationFailed"
	ReasonPending           = "Pending"
)

// SourceSpec defines where to find migration files.
type SourceSpec struct {
	// Image is the container image repository (without tag).
	// The controller appends spec.tag to this.
	// +kubebuilder:validation:Required
	Image string `json:"image"`

	// Path inside the image where migration files are located.
	// +kubebuilder:default="/migrations"
	Path string `json:"path,omitempty"`
}

// SecretKeyRef references a key within a Secret.
type SecretKeyRef struct {
	// Name of the Secret.
	// +kubebuilder:validation:Required
	Name string `json:"name"`

	// Key within the Secret data.
	// +kubebuilder:validation:Required
	Key string `json:"key"`
}

// DSNSpec defines the database connection.
type DSNSpec struct {
	// SecretRef references a Secret containing the DSN.
	// +kubebuilder:validation:Required
	SecretRef SecretKeyRef `json:"secretRef"`
}

// MigraineReleaseSpec defines the desired state of MigraineRelease.
type MigraineReleaseSpec struct {
	// Tag is the deploy tag. This is the only field GitOps tools update per release.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	Tag string `json:"tag"`

	// Source defines where to find migration files.
	// +kubebuilder:validation:Required
	Source SourceSpec `json:"source"`

	// MigraineImage is the migraine CLI container image.
	// +kubebuilder:default="ghcr.io/thegorangers/migraine:alpine"
	MigraineImage string `json:"migraineImage,omitempty"`

	// DSN defines the database connection.
	// +kubebuilder:validation:Required
	DSN DSNSpec `json:"dsn"`
}

// MigraineReleaseStatus defines the observed state of MigraineRelease.
type MigraineReleaseStatus struct {
	// Phase is the current phase of the migration release.
	// +kubebuilder:validation:Enum=Pending;Running;Applied;Failed
	Phase MigraineReleasePhase `json:"phase,omitempty"`

	// CurrentTag is the last successfully applied tag.
	CurrentTag string `json:"currentTag,omitempty"`

	// LastTransitionTime is the time when the phase last changed.
	LastTransitionTime *metav1.Time `json:"lastTransitionTime,omitempty"`

	// Conditions represent the latest available observations of the resource's state.
	// +listType=map
	// +listMapKey=type
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// JobName is the name of the currently running or last completed Job.
	JobName string `json:"jobName,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Tag",type=string,JSONPath=`.spec.tag`
// +kubebuilder:printcolumn:name="Current",type=string,JSONPath=`.status.currentTag`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// MigraineRelease is the Schema for the migrainereleases API.
type MigraineRelease struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   MigraineReleaseSpec   `json:"spec,omitempty"`
	Status MigraineReleaseStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// MigraineReleaseList contains a list of MigraineRelease.
type MigraineReleaseList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []MigraineRelease `json:"items"`
}

func init() {
	SchemeBuilder.Register(&MigraineRelease{}, &MigraineReleaseList{})
}
```

**Step 4: Add testify dependency and run tests**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
go get github.com/stretchr/testify
go test ./api/v1alpha1/ -v -count=1
```

Expected: all 3 tests PASS

**Step 5: Generate CRD manifests**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
make manifests && make generate
```

Expected: `config/crd/bases/migraine.thegorangers.com_migrainereleases.yaml` generated with all fields

**Step 6: Verify build**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
go build ./...
```

Expected: clean build

**Step 7: Commit**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
git add -A
git commit -m "feat: define MigraineRelease CRD types with spec and status"
```

---

### Task 3: Implement Job builder

The Job builder creates K8s Jobs that run migraine CLI. It's a pure function (no K8s client calls), easy to test in isolation.

**Files:**
- Create: `internal/controller/job.go`
- Create: `internal/controller/job_test.go`

**Step 1: Write the failing test**

Create `internal/controller/job_test.go`:

```go
package controller

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	migrav1alpha1 "github.com/thegorangers/migraine-operator/api/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func newTestRelease() *migrav1alpha1.MigraineRelease {
	return &migrav1alpha1.MigraineRelease{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-migrations",
			Namespace: "production",
			UID:       "test-uid-123",
		},
		Spec: migrav1alpha1.MigraineReleaseSpec{
			Tag: "v1.2.0",
			Source: migrav1alpha1.SourceSpec{
				Image: "registry.example.com/my-service",
				Path:  "/migrations",
			},
			MigraineImage: "ghcr.io/thegorangers/migraine:alpine",
			DSN: migrav1alpha1.DSNSpec{
				SecretRef: migrav1alpha1.SecretKeyRef{
					Name: "my-db-creds",
					Key:  "dsn",
				},
			},
		},
	}
}

func TestBuildMigrationJob(t *testing.T) {
	release := newTestRelease()
	job := buildMigrationJob(release)

	// Job metadata
	assert.Equal(t, "production", job.Namespace)
	assert.Contains(t, job.Name, "test-migrations-migrate-")
	assert.Equal(t, "test-migrations", job.Labels["migraine.thegorangers.com/release"])

	// Owner reference
	require.Len(t, job.OwnerReferences, 1)
	assert.Equal(t, "test-migrations", job.OwnerReferences[0].Name)
	assert.Equal(t, "MigraineRelease", job.OwnerReferences[0].Kind)

	// Init container copies migrations from app image
	require.Len(t, job.Spec.Template.Spec.InitContainers, 1)
	initC := job.Spec.Template.Spec.InitContainers[0]
	assert.Equal(t, "copy-migrations", initC.Name)
	assert.Equal(t, "registry.example.com/my-service:v1.2.0", initC.Image)

	// Main container runs migraine
	require.Len(t, job.Spec.Template.Spec.Containers, 1)
	mainC := job.Spec.Template.Spec.Containers[0]
	assert.Equal(t, "migraine", mainC.Name)
	assert.Equal(t, "ghcr.io/thegorangers/migraine:alpine", mainC.Image)
	assert.Contains(t, mainC.Args, "--tag")
	assert.Contains(t, mainC.Args, "v1.2.0")

	// DSN from secret
	require.Len(t, mainC.Env, 1)
	assert.Equal(t, "MIGRAINE_DSN", mainC.Env[0].Name)
	assert.Equal(t, "my-db-creds", mainC.Env[0].ValueFrom.SecretKeyRef.Name)
	assert.Equal(t, "dsn", mainC.Env[0].ValueFrom.SecretKeyRef.Key)

	// Shared volume
	require.Len(t, job.Spec.Template.Spec.Volumes, 1)
	assert.Equal(t, "migrations", job.Spec.Template.Spec.Volumes[0].Name)
}

func TestBuildMigrationJob_DefaultPath(t *testing.T) {
	release := newTestRelease()
	release.Spec.Source.Path = "" // empty path defaults to /migrations
	job := buildMigrationJob(release)

	initC := job.Spec.Template.Spec.InitContainers[0]
	// Should use /migrations as default copy source
	assert.Contains(t, initC.Command, "/migrations")
}

func TestBuildMigrationJob_BackoffLimit(t *testing.T) {
	release := newTestRelease()
	job := buildMigrationJob(release)

	// Jobs should not retry (migration failures need investigation)
	require.NotNil(t, job.Spec.BackoffLimit)
	assert.Equal(t, int32(0), *job.Spec.BackoffLimit)
}
```

**Step 2: Run test to verify it fails**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
go test ./internal/controller/ -run TestBuildMigrationJob -v
```

Expected: FAIL — `buildMigrationJob` not defined

**Step 3: Implement the Job builder**

Create `internal/controller/job.go`:

```go
package controller

import (
	"fmt"

	migrav1alpha1 "github.com/thegorangers/migraine-operator/api/v1alpha1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func buildMigrationJob(release *migrav1alpha1.MigraineRelease) *batchv1.Job {
	backoffLimit := int32(0)
	sourcePath := release.Spec.Source.Path
	if sourcePath == "" {
		sourcePath = "/migrations"
	}

	appImage := fmt.Sprintf("%s:%s", release.Spec.Source.Image, release.Spec.Tag)

	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			GenerateName: fmt.Sprintf("%s-migrate-", release.Name),
			Namespace:    release.Namespace,
			Labels: map[string]string{
				"migraine.thegorangers.com/release": release.Name,
			},
			OwnerReferences: []metav1.OwnerReference{
				{
					APIVersion: release.APIVersion,
					Kind:       release.Kind,
					Name:       release.Name,
					UID:        release.UID,
					Controller: ptrBool(true),
				},
			},
		},
		Spec: batchv1.JobSpec{
			BackoffLimit: &backoffLimit,
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					InitContainers: []corev1.Container{
						{
							Name:    "copy-migrations",
							Image:   appImage,
							Command: []string{"cp", "-r", sourcePath, "/work/migrations"},
							VolumeMounts: []corev1.VolumeMount{
								{Name: "migrations", MountPath: "/work/migrations"},
							},
						},
					},
					Containers: []corev1.Container{
						{
							Name:  "migraine",
							Image: release.Spec.MigraineImage,
							Args:  []string{"apply", "--yes", "-d", "/work/migrations", "--tag", release.Spec.Tag},
							Env: []corev1.EnvVar{
								{
									Name: "MIGRAINE_DSN",
									ValueFrom: &corev1.EnvVarSource{
										SecretKeyRef: &corev1.SecretKeySelector{
											LocalObjectReference: corev1.LocalObjectReference{
												Name: release.Spec.DSN.SecretRef.Name,
											},
											Key: release.Spec.DSN.SecretRef.Key,
										},
									},
								},
							},
							VolumeMounts: []corev1.VolumeMount{
								{Name: "migrations", MountPath: "/work/migrations"},
							},
						},
					},
					Volumes: []corev1.Volume{
						{
							Name: "migrations",
							VolumeSource: corev1.VolumeSource{
								EmptyDir: &corev1.EmptyDirVolumeSource{},
							},
						},
					},
				},
			},
		},
	}
}

func ptrBool(b bool) *bool {
	return &b
}
```

**Step 4: Run tests**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
go test ./internal/controller/ -run TestBuildMigrationJob -v -count=1
```

Expected: all 3 tests PASS

**Step 5: Commit**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
git add -A
git commit -m "feat: add Job builder for migration execution"
```

---

### Task 4: Implement controller reconciliation logic

The core logic: detect tag changes, create Jobs, watch completion, update status.

**Files:**
- Modify: `internal/controller/migrainerelease_controller.go`
- Create: `internal/controller/migrainerelease_controller_test.go`

**Step 1: Write the failing test**

Create `internal/controller/migrainerelease_controller_test.go`:

```go
package controller

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	migrav1alpha1 "github.com/thegorangers/migraine-operator/api/v1alpha1"
	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func newScheme() *runtime.Scheme {
	s := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(s)
	_ = migrav1alpha1.AddToScheme(s)
	_ = batchv1.AddToScheme(s)
	return s
}

func TestReconcile_NewRelease_CreatesJob(t *testing.T) {
	release := &migrav1alpha1.MigraineRelease{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-release",
			Namespace: "default",
		},
		Spec: migrav1alpha1.MigraineReleaseSpec{
			Tag: "v1.0.0",
			Source: migrav1alpha1.SourceSpec{
				Image: "registry.example.com/app",
				Path:  "/migrations",
			},
			MigraineImage: "ghcr.io/thegorangers/migraine:alpine",
			DSN: migrav1alpha1.DSNSpec{
				SecretRef: migrav1alpha1.SecretKeyRef{Name: "db", Key: "dsn"},
			},
		},
	}

	scheme := newScheme()
	client := fake.NewClientBuilder().WithScheme(scheme).WithObjects(release).
		WithStatusSubresource(release).Build()
	recorder := record.NewFakeRecorder(10)

	r := &MigraineReleaseReconciler{
		Client:   client,
		Scheme:   scheme,
		Recorder: recorder,
	}

	result, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "test-release", Namespace: "default"},
	})
	require.NoError(t, err)

	// Should requeue to check Job status
	assert.True(t, result.RequeueAfter > 0)

	// Should have created a Job
	jobList := &batchv1.JobList{}
	err = client.List(context.Background(), jobList)
	require.NoError(t, err)
	assert.Len(t, jobList.Items, 1)

	// Status should be Running
	updated := &migrav1alpha1.MigraineRelease{}
	err = client.Get(context.Background(), types.NamespacedName{Name: "test-release", Namespace: "default"}, updated)
	require.NoError(t, err)
	assert.Equal(t, migrav1alpha1.PhaseRunning, updated.Status.Phase)
}

func TestReconcile_TagMatchesCurrent_NoOp(t *testing.T) {
	release := &migrav1alpha1.MigraineRelease{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-release",
			Namespace: "default",
		},
		Spec: migrav1alpha1.MigraineReleaseSpec{
			Tag: "v1.0.0",
			Source: migrav1alpha1.SourceSpec{
				Image: "registry.example.com/app",
			},
			MigraineImage: "ghcr.io/thegorangers/migraine:alpine",
			DSN: migrav1alpha1.DSNSpec{
				SecretRef: migrav1alpha1.SecretKeyRef{Name: "db", Key: "dsn"},
			},
		},
		Status: migrav1alpha1.MigraineReleaseStatus{
			Phase:      migrav1alpha1.PhaseApplied,
			CurrentTag: "v1.0.0",
		},
	}

	scheme := newScheme()
	client := fake.NewClientBuilder().WithScheme(scheme).WithObjects(release).
		WithStatusSubresource(release).Build()
	recorder := record.NewFakeRecorder(10)

	r := &MigraineReleaseReconciler{
		Client:   client,
		Scheme:   scheme,
		Recorder: recorder,
	}

	result, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "test-release", Namespace: "default"},
	})
	require.NoError(t, err)
	assert.False(t, result.Requeue)
	assert.Zero(t, result.RequeueAfter)

	// No Job should be created
	jobList := &batchv1.JobList{}
	err = client.List(context.Background(), jobList)
	require.NoError(t, err)
	assert.Empty(t, jobList.Items)
}

func TestReconcile_JobSucceeded_UpdatesStatus(t *testing.T) {
	release := &migrav1alpha1.MigraineRelease{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-release",
			Namespace: "default",
		},
		Spec: migrav1alpha1.MigraineReleaseSpec{
			Tag: "v1.0.0",
			Source: migrav1alpha1.SourceSpec{
				Image: "registry.example.com/app",
			},
			MigraineImage: "ghcr.io/thegorangers/migraine:alpine",
			DSN: migrav1alpha1.DSNSpec{
				SecretRef: migrav1alpha1.SecretKeyRef{Name: "db", Key: "dsn"},
			},
		},
		Status: migrav1alpha1.MigraineReleaseStatus{
			Phase:   migrav1alpha1.PhaseRunning,
			JobName: "test-release-migrate-abc",
		},
	}

	// Completed Job
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-release-migrate-abc",
			Namespace: "default",
			Labels: map[string]string{
				"migraine.thegorangers.com/release": "test-release",
			},
		},
		Status: batchv1.JobStatus{
			Succeeded: 1,
			Conditions: []batchv1.JobCondition{
				{Type: batchv1.JobComplete, Status: "True"},
			},
		},
	}

	scheme := newScheme()
	client := fake.NewClientBuilder().WithScheme(scheme).
		WithObjects(release, job).
		WithStatusSubresource(release).Build()
	recorder := record.NewFakeRecorder(10)

	r := &MigraineReleaseReconciler{
		Client:   client,
		Scheme:   scheme,
		Recorder: recorder,
	}

	_, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "test-release", Namespace: "default"},
	})
	require.NoError(t, err)

	updated := &migrav1alpha1.MigraineRelease{}
	err = client.Get(context.Background(), types.NamespacedName{Name: "test-release", Namespace: "default"}, updated)
	require.NoError(t, err)
	assert.Equal(t, migrav1alpha1.PhaseApplied, updated.Status.Phase)
	assert.Equal(t, "v1.0.0", updated.Status.CurrentTag)
}

func TestReconcile_JobFailed_SetsFailedPhase(t *testing.T) {
	release := &migrav1alpha1.MigraineRelease{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-release",
			Namespace: "default",
		},
		Spec: migrav1alpha1.MigraineReleaseSpec{
			Tag: "v1.0.0",
			Source: migrav1alpha1.SourceSpec{
				Image: "registry.example.com/app",
			},
			MigraineImage: "ghcr.io/thegorangers/migraine:alpine",
			DSN: migrav1alpha1.DSNSpec{
				SecretRef: migrav1alpha1.SecretKeyRef{Name: "db", Key: "dsn"},
			},
		},
		Status: migrav1alpha1.MigraineReleaseStatus{
			Phase:   migrav1alpha1.PhaseRunning,
			JobName: "test-release-migrate-abc",
		},
	}

	// Failed Job
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-release-migrate-abc",
			Namespace: "default",
			Labels: map[string]string{
				"migraine.thegorangers.com/release": "test-release",
			},
		},
		Status: batchv1.JobStatus{
			Failed: 1,
			Conditions: []batchv1.JobCondition{
				{Type: batchv1.JobFailed, Status: "True"},
			},
		},
	}

	scheme := newScheme()
	client := fake.NewClientBuilder().WithScheme(scheme).
		WithObjects(release, job).
		WithStatusSubresource(release).Build()
	recorder := record.NewFakeRecorder(10)

	r := &MigraineReleaseReconciler{
		Client:   client,
		Scheme:   scheme,
		Recorder: recorder,
	}

	_, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "test-release", Namespace: "default"},
	})
	require.NoError(t, err)

	updated := &migrav1alpha1.MigraineRelease{}
	err = client.Get(context.Background(), types.NamespacedName{Name: "test-release", Namespace: "default"}, updated)
	require.NoError(t, err)
	assert.Equal(t, migrav1alpha1.PhaseFailed, updated.Status.Phase)
}

func TestReconcile_NotFound_NoError(t *testing.T) {
	scheme := newScheme()
	client := fake.NewClientBuilder().WithScheme(scheme).Build()
	recorder := record.NewFakeRecorder(10)

	r := &MigraineReleaseReconciler{
		Client:   client,
		Scheme:   scheme,
		Recorder: recorder,
	}

	result, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "missing", Namespace: "default"},
	})
	require.NoError(t, err)
	assert.False(t, result.Requeue)
}
```

**Step 2: Run test to verify it fails**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
go test ./internal/controller/ -run TestReconcile -v
```

Expected: FAIL — `Recorder` field not found in `MigraineReleaseReconciler`

**Step 3: Implement the controller**

Replace the content of `internal/controller/migrainerelease_controller.go`:

```go
package controller

import (
	"context"
	"fmt"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	migrav1alpha1 "github.com/thegorangers/migraine-operator/api/v1alpha1"
)

const requeueInterval = 10 * time.Second

// MigraineReleaseReconciler reconciles a MigraineRelease object.
type MigraineReleaseReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Recorder record.EventRecorder
}

// +kubebuilder:rbac:groups=migraine.thegorangers.com,resources=migrainereleases,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=migraine.thegorangers.com,resources=migrainereleases/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=migraine.thegorangers.com,resources=migrainereleases/finalizers,verbs=update
// +kubebuilder:rbac:groups=batch,resources=jobs,verbs=get;list;watch;create;delete
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get
// +kubebuilder:rbac:groups="",resources=events,verbs=create;patch

func (r *MigraineReleaseReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	release := &migrav1alpha1.MigraineRelease{}
	if err := r.Get(ctx, req.NamespacedName, release); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	// No-op: tag already applied
	if release.Spec.Tag == release.Status.CurrentTag && release.Status.Phase == migrav1alpha1.PhaseApplied {
		return ctrl.Result{}, nil
	}

	// If a Job is running, check its status
	if release.Status.Phase == migrav1alpha1.PhaseRunning && release.Status.JobName != "" {
		return r.checkJobStatus(ctx, release)
	}

	// Tag changed or first run — create a new Job
	if release.Spec.Tag != release.Status.CurrentTag || release.Status.Phase == "" || release.Status.Phase == migrav1alpha1.PhaseFailed {
		return r.createMigrationJob(ctx, release)
	}

	return ctrl.Result{}, nil
}

func (r *MigraineReleaseReconciler) createMigrationJob(ctx context.Context, release *migrav1alpha1.MigraineRelease) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	job := buildMigrationJob(release)
	if err := r.Create(ctx, job); err != nil {
		logger.Error(err, "failed to create migration Job")
		return ctrl.Result{}, err
	}

	logger.Info("created migration Job", "job", job.Name, "tag", release.Spec.Tag)
	r.Recorder.Eventf(release, "Normal", "MigrationStarted",
		"Created migration Job %s for tag %s", job.Name, release.Spec.Tag)

	// Update status
	now := metav1.Now()
	release.Status.Phase = migrav1alpha1.PhaseRunning
	release.Status.JobName = job.Name
	release.Status.LastTransitionTime = &now
	meta.SetStatusCondition(&release.Status.Conditions, metav1.Condition{
		Type:               migrav1alpha1.ConditionReady,
		Status:             metav1.ConditionFalse,
		Reason:             migrav1alpha1.ReasonMigrationRunning,
		Message:            fmt.Sprintf("Migration Job %s running for tag %s", job.Name, release.Spec.Tag),
		LastTransitionTime: now,
	})

	if err := r.Status().Update(ctx, release); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{RequeueAfter: requeueInterval}, nil
}

func (r *MigraineReleaseReconciler) checkJobStatus(ctx context.Context, release *migrav1alpha1.MigraineRelease) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	job := &batchv1.Job{}
	if err := r.Get(ctx, types.NamespacedName{
		Name:      release.Status.JobName,
		Namespace: release.Namespace,
	}, job); err != nil {
		if apierrors.IsNotFound(err) {
			// Job was deleted externally — reset to allow retry
			logger.Info("migration Job not found, resetting phase")
			release.Status.Phase = migrav1alpha1.PhasePending
			release.Status.JobName = ""
			return ctrl.Result{Requeue: true}, r.Status().Update(ctx, release)
		}
		return ctrl.Result{}, err
	}

	now := metav1.Now()

	// Check Job completion
	if isJobComplete(job) {
		logger.Info("migration succeeded", "tag", release.Spec.Tag)
		r.Recorder.Eventf(release, "Normal", "MigrationApplied",
			"Successfully applied migrations for tag %s", release.Spec.Tag)

		release.Status.Phase = migrav1alpha1.PhaseApplied
		release.Status.CurrentTag = release.Spec.Tag
		release.Status.LastTransitionTime = &now
		meta.SetStatusCondition(&release.Status.Conditions, metav1.Condition{
			Type:               migrav1alpha1.ConditionReady,
			Status:             metav1.ConditionTrue,
			Reason:             migrav1alpha1.ReasonMigrationsApplied,
			Message:            fmt.Sprintf("Successfully applied migrations for tag %s", release.Spec.Tag),
			LastTransitionTime: now,
		})

		return ctrl.Result{}, r.Status().Update(ctx, release)
	}

	if isJobFailed(job) {
		logger.Info("migration failed", "tag", release.Spec.Tag)
		r.Recorder.Eventf(release, "Warning", "MigrationFailed",
			"Migration Job %s failed for tag %s", job.Name, release.Spec.Tag)

		release.Status.Phase = migrav1alpha1.PhaseFailed
		release.Status.LastTransitionTime = &now
		meta.SetStatusCondition(&release.Status.Conditions, metav1.Condition{
			Type:               migrav1alpha1.ConditionReady,
			Status:             metav1.ConditionFalse,
			Reason:             migrav1alpha1.ReasonMigrationFailed,
			Message:            fmt.Sprintf("Migration Job %s failed for tag %s", job.Name, release.Spec.Tag),
			LastTransitionTime: now,
		})

		return ctrl.Result{}, r.Status().Update(ctx, release)
	}

	// Job still running — requeue
	return ctrl.Result{RequeueAfter: requeueInterval}, nil
}

func isJobComplete(job *batchv1.Job) bool {
	for _, c := range job.Status.Conditions {
		if c.Type == batchv1.JobComplete && c.Status == "True" {
			return true
		}
	}
	return false
}

func isJobFailed(job *batchv1.Job) bool {
	for _, c := range job.Status.Conditions {
		if c.Type == batchv1.JobFailed && c.Status == "True" {
			return true
		}
	}
	return false
}

// SetupWithManager sets up the controller with the Manager.
func (r *MigraineReleaseReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&migrav1alpha1.MigraineRelease{}).
		Owns(&batchv1.Job{}).
		Complete(r)
}
```

**Step 4: Run tests**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
go test ./internal/controller/ -v -count=1
```

Expected: all tests PASS (5 reconcile tests + 3 job builder tests)

**Step 5: Commit**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
git add -A
git commit -m "feat: implement controller reconciliation with Job tracking"
```

---

### Task 5: Wire up controller in main.go and configure RBAC

Kubebuilder generates `cmd/main.go` with a TODO for setting up the reconciler. We need to add the Recorder field and ensure RBAC markers generate correct roles.

**Files:**
- Modify: `cmd/main.go` (add Recorder to reconciler setup)

**Step 1: Update main.go**

In `cmd/main.go`, find the reconciler setup section (generated by kubebuilder) and ensure the `Recorder` field is set:

```go
if err = (&controller.MigraineReleaseReconciler{
    Client:   mgr.GetClient(),
    Scheme:   mgr.GetScheme(),
    Recorder: mgr.GetEventRecorderFor("migrainerelease-controller"),
}).SetupWithManager(mgr); err != nil {
    setupLog.Error(err, "unable to create controller", "controller", "MigraineRelease")
    os.Exit(1)
}
```

**Step 2: Regenerate RBAC manifests**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
make manifests
```

Expected: `config/rbac/role.yaml` updated with rules for jobs, secrets, events

**Step 3: Verify build**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
go build ./...
```

Expected: clean build

**Step 4: Run all tests**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
go test ./... -v -count=1
```

Expected: all tests PASS

**Step 5: Commit**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
git add -A
git commit -m "feat: wire up controller with event recorder, update RBAC"
```

---

### Task 6: Add Dockerfile, Kustomize deployment config, and README

**Files:**
- Modify: `Dockerfile` (kubebuilder generated, may need sqlc removal)
- Create: `config/samples/migraine_v1alpha1_migrainerelease.yaml`
- Create: `README.md`

**Step 1: Create a sample CR**

Create `config/samples/migraine_v1alpha1_migrainerelease.yaml`:

```yaml
apiVersion: migraine.thegorangers.com/v1alpha1
kind: MigraineRelease
metadata:
  name: example-migrations
  namespace: default
spec:
  tag: v1.0.0
  source:
    image: registry.example.com/my-service
    path: /migrations
  migraineImage: ghcr.io/thegorangers/migraine:alpine
  dsn:
    secretRef:
      name: my-service-db
      key: dsn
```

**Step 2: Write README.md**

Create `README.md`:

```markdown
# migraine-operator

K8s operator for atomic, GitOps-native database migrations. Runs [migraine](https://github.com/thegorangers/migraine) CLI via Jobs, tracks migration status in CRD, and integrates with Flux/ArgoCD health checks.

## How it works

1. Define a `MigraineRelease` resource with `spec.tag` pointing to your app version
2. GitOps tool (Flux/ArgoCD) updates `spec.tag` on each release
3. Operator creates a Job that copies migrations from your app image and runs `migraine apply --tag <tag>`
4. Status conditions report success/failure — Flux kstatus and ArgoCD health checks react accordingly

## Quick start

### Install CRDs

    kubectl apply -k config/crd

### Deploy operator

    make deploy IMG=ghcr.io/thegorangers/migraine-operator:latest

### Create a MigraineRelease

    kubectl apply -f config/samples/migraine_v1alpha1_migrainerelease.yaml

### Check status

    kubectl get migrainereleases

## CRD Reference

See [design doc](https://github.com/thegorangers/migraine/blob/master/docs/plans/2026-03-01-k8s-operator-design.md) for full CRD specification, controller reconciliation flow, and GitOps integration details.

## Development

### Prerequisites

- Go 1.24+
- kubebuilder v4.13+
- Access to a K8s cluster

### Build and test

    make manifests generate
    go test ./... -v

### Run locally

    make install   # Install CRDs
    make run       # Run controller outside cluster
```

**Step 3: Verify Kustomize configs**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
ls config/default/ config/manager/ config/rbac/ config/crd/
```

Expected: kubebuilder-generated kustomize files present

**Step 4: Final build and test**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
make manifests generate
go build ./...
go test ./... -v -count=1
```

Expected: clean build, all tests PASS

**Step 5: Commit**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
git add -A
git commit -m "feat: add sample CR, README, finalize deployment config"
```

---

### Task 7: Push to remote and verify

**Step 1: Verify all tests pass**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
go test ./... -v -count=1 -race
```

Expected: all tests PASS with race detector

**Step 2: Review git log**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
git log --oneline
```

Expected: 6 commits (scaffold → types → job builder → controller → wiring → deployment)

**Step 3: Push (with user confirmation)**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine-operator
git push -u origin main
```
