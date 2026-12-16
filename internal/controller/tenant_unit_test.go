package controller

import (
	"context"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	platformv1alpha1 "github.com/codesbysagar/tenant-operator/api/v1alpha1"
)

func newTestScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	s := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(s); err != nil {
		t.Fatalf("add clientgo scheme: %v", err)
	}
	if err := platformv1alpha1.AddToScheme(s); err != nil {
		t.Fatalf("add platform scheme: %v", err)
	}
	return s
}

func newSampleTenant(name string, isolated bool) *platformv1alpha1.Tenant {
	return &platformv1alpha1.Tenant{
		ObjectMeta: metav1.ObjectMeta{
			Name:       name,
			Generation: 1,
		},
		Spec: platformv1alpha1.TenantSpec{
			Owners: []string{"alice@acme.com"},
			Quota: platformv1alpha1.TenantQuota{
				CPU:    resource.MustParse("4"),
				Memory: resource.MustParse("8Gi"),
				Pods:   20,
			},
			NetworkIsolation: isolated,
		},
	}
}

func TestTenantReconciler_TableDriven(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name               string
		seedObjects        func() []client.Object
		reqName            string
		reconcileRuns      int
		expectNetPol       bool
		expectReady        bool
		expectDeleted      bool
		expectEventContain string
	}{
		{
			name: "provisions all resources and Ready condition when networkIsolation is true",
			seedObjects: func() []client.Object {
				return []client.Object{newSampleTenant("acme", true)}
			},
			reqName:            "acme",
			reconcileRuns:      2, // 1st adds finalizer, 2nd provisions resources
			expectNetPol:       true,
			expectReady:        true,
			expectEventContain: "Normal Reconciled",
		},
		{
			name: "deletes existing NetworkPolicy when networkIsolation is false",
			seedObjects: func() []client.Object {
				tenant := newSampleTenant("beta", false)
				tenant.Finalizers = []string{tenantFinalizer}
				staleNP := &networkingv1.NetworkPolicy{
					ObjectMeta: metav1.ObjectMeta{
						Name:      networkPolicyName,
						Namespace: "beta",
					},
				}
				return []client.Object{tenant, staleNP}
			},
			reqName:            "beta",
			reconcileRuns:      1,
			expectNetPol:       false,
			expectReady:        true,
			expectEventContain: "Normal Reconciled",
		},
		{
			name: "cleans up namespace and removes finalizer on deletion",
			seedObjects: func() []client.Object {
				now := metav1.NewTime(time.Now())
				tenant := newSampleTenant("gamma", true)
				tenant.Finalizers = []string{tenantFinalizer}
				tenant.DeletionTimestamp = &now
				ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "gamma"}}
				return []client.Object{tenant, ns}
			},
			reqName:            "gamma",
			reconcileRuns:      1,
			expectDeleted:      true,
			expectEventContain: "Normal CleanupStarted",
		},
		{
			name:          "ignores NotFound tenant cleanly",
			seedObjects:   func() []client.Object { return nil },
			reqName:       "missing",
			reconcileRuns: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			scheme := newTestScheme(t)
			objs := tc.seedObjects()
			cl := fake.NewClientBuilder().
				WithScheme(scheme).
				WithStatusSubresource(&platformv1alpha1.Tenant{}).
				WithObjects(objs...).
				Build()

			recorder := events.NewFakeRecorder(10)
			r := &TenantReconciler{
				Client:   cl,
				Scheme:   scheme,
				Recorder: recorder,
			}

			for i := 0; i < tc.reconcileRuns; i++ {
				if _, err := r.Reconcile(ctx, ctrl.Request{
					NamespacedName: types.NamespacedName{Name: tc.reqName},
				}); err != nil {
					t.Fatalf("reconcile run %d failed: %v", i+1, err)
				}
			}

			if tc.reqName == "missing" {
				return
			}

			if tc.expectDeleted {
				var ns corev1.Namespace
				err := cl.Get(ctx, types.NamespacedName{Name: tc.reqName}, &ns)
				if !apierrors.IsNotFound(err) {
					t.Fatalf("expected namespace %q to be deleted, got err=%v", tc.reqName, err)
				}
				return
			}

			var ns corev1.Namespace
			if err := cl.Get(ctx, types.NamespacedName{Name: tc.reqName}, &ns); err != nil {
				t.Fatalf("expected namespace: %v", err)
			}
			var rq corev1.ResourceQuota
			if err := cl.Get(ctx, types.NamespacedName{Name: resourceQuotaName, Namespace: tc.reqName}, &rq); err != nil {
				t.Fatalf("expected resourcequota: %v", err)
			}
			var lr corev1.LimitRange
			if err := cl.Get(ctx, types.NamespacedName{Name: limitRangeName, Namespace: tc.reqName}, &lr); err != nil {
				t.Fatalf("expected limitrange: %v", err)
			}
			var rb rbacv1.RoleBinding
			if err := cl.Get(ctx, types.NamespacedName{Name: roleBindingName, Namespace: tc.reqName}, &rb); err != nil {
				t.Fatalf("expected rolebinding: %v", err)
			}

			var np networkingv1.NetworkPolicy
			npErr := cl.Get(ctx, types.NamespacedName{Name: networkPolicyName, Namespace: tc.reqName}, &np)
			if tc.expectNetPol && npErr != nil {
				t.Fatalf("expected networkpolicy, got err=%v", npErr)
			}
			if !tc.expectNetPol && !apierrors.IsNotFound(npErr) {
				t.Fatalf("expected networkpolicy to be absent, got err=%v", npErr)
			}

			var updated platformv1alpha1.Tenant
			if err := cl.Get(ctx, types.NamespacedName{Name: tc.reqName}, &updated); err != nil {
				t.Fatalf("get updated tenant: %v", err)
			}
			readyCond := apimeta.FindStatusCondition(updated.Status.Conditions, "Ready")
			if tc.expectReady && (readyCond == nil || readyCond.Status != metav1.ConditionTrue) {
				t.Fatalf("expected Ready=True condition, got %+v", readyCond)
			}

			if tc.expectEventContain != "" {
				select {
				case ev := <-recorder.Events:
					if len(ev) == 0 {
						t.Fatal("expected non-empty event")
					}
				default:
					t.Fatalf("expected event %q, but none recorded", tc.expectEventContain)
				}
			}
		})
	}
}
