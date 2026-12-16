/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	platformv1alpha1 "github.com/codesbysagar/tenant-operator/api/v1alpha1"
)

const tenantFinalizer = "platform.tenant-operator.codesbysagar.com/finalizer"

// TenantReconciler reconciles a Tenant object
type TenantReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Recorder events.EventRecorder
}

// +kubebuilder:rbac:groups=platform.tenant-operator.codesbysagar.com,resources=tenants,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=platform.tenant-operator.codesbysagar.com,resources=tenants/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=platform.tenant-operator.codesbysagar.com,resources=tenants/finalizers,verbs=update
// +kubebuilder:rbac:groups=networking.k8s.io,resources=networkpolicies,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=rbac.authorization.k8s.io,resources=rolebindings,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=rbac.authorization.k8s.io,resources=clusterroles,resourceNames=admin,verbs=bind
// +kubebuilder:rbac:groups=events.k8s.io,resources=events,verbs=create;patch

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// TODO(user): Modify the Reconcile function to compare the state specified by
// the Tenant object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.25.0/pkg/reconcile
func (r *TenantReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	start := time.Now()
	defer func() {
		reconcileDurationSeconds.Observe(float64(time.Since(start).Seconds()))
	}()
	defer r.refreshTenantsGauge(ctx)
	var tenant platformv1alpha1.Tenant
	if err := r.Get(ctx, req.NamespacedName, &tenant); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if tenant.DeletionTimestamp.IsZero() {
		if !controllerutil.ContainsFinalizer(&tenant, tenantFinalizer) {
			controllerutil.AddFinalizer(&tenant, tenantFinalizer)
			if err := r.Update(ctx, &tenant); err != nil {
				return ctrl.Result{}, err
			}
			return ctrl.Result{}, nil
		}
	} else {
		if controllerutil.ContainsFinalizer(&tenant, tenantFinalizer) {
			r.emitEvent(&tenant, corev1.EventTypeNormal, "CleanupStarted", "Cleaning up tenant namespace and resources")
			if err := r.cleanupTenant(ctx, &tenant); err != nil {
				r.emitEvent(&tenant, corev1.EventTypeWarning, "CleanupFailed", err.Error())
				reconcileErrorsTotal.WithLabelValues("cleanup").Inc()
				return ctrl.Result{}, err
			}
			controllerutil.RemoveFinalizer(&tenant, tenantFinalizer)
			if err := r.Update(ctx, &tenant); err != nil {
				return ctrl.Result{}, err
			}
		}
		return ctrl.Result{}, nil
	}

	if err := r.reconcileResources(ctx, &tenant); err != nil {
		r.emitEvent(&tenant, corev1.EventTypeWarning, "ReconcileFailed", err.Error())
		_ = r.updateStatus(ctx, &tenant, false, "ReconcileFailed", err.Error())
		reconcileErrorsTotal.WithLabelValues("resources").Inc()
		return ctrl.Result{}, err
	}

	if err := r.updateStatus(ctx, &tenant, true, "Reconciled", "All tenant resources are provisioned and healthy"); err != nil {
		reconcileErrorsTotal.WithLabelValues("status").Inc()
		return ctrl.Result{}, err
	}
	r.emitEvent(&tenant, corev1.EventTypeNormal, "Reconciled", "Tenant resources reconciled successfully")

	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *TenantReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&platformv1alpha1.Tenant{}).
		Owns(&corev1.Namespace{}).
		Owns(&corev1.ResourceQuota{}).
		Owns(&corev1.LimitRange{}).
		Owns(&networkingv1.NetworkPolicy{}).
		Owns(&rbacv1.RoleBinding{}).
		Named("tenant").
		Complete(r)
}

func (r *TenantReconciler) emitEvent(tenant *platformv1alpha1.Tenant, eventType, reason, message string) {
	if r.Recorder != nil {
		r.Recorder.Eventf(tenant, nil, eventType, reason, "%s", message)
	}
}

func (r *TenantReconciler) updateStatus(ctx context.Context, tenant *platformv1alpha1.Tenant, ready bool, reason, message string) error {
	oldStatus := tenant.Status.DeepCopy()

	tenant.Status.Namespace = tenant.Name
	tenant.Status.ObservedGeneration = tenant.Generation

	readyStatus := metav1.ConditionFalse
	degradedStatus := metav1.ConditionTrue
	degradedReason := reason
	degradedMsg := message

	if ready {
		readyStatus = metav1.ConditionTrue
		degradedStatus = metav1.ConditionFalse
		degradedReason = "Healthy"
		degradedMsg = "No errors detected"
	}

	apimeta.SetStatusCondition(&tenant.Status.Conditions, metav1.Condition{
		Type:               "Ready",
		Status:             readyStatus,
		ObservedGeneration: tenant.Generation,
		Reason:             reason,
		Message:            message,
	})
	apimeta.SetStatusCondition(&tenant.Status.Conditions, metav1.Condition{
		Type:               "Degraded",
		Status:             degradedStatus,
		ObservedGeneration: tenant.Generation,
		Reason:             degradedReason,
		Message:            degradedMsg,
	})

	if equality.Semantic.DeepEqual(oldStatus, &tenant.Status) {
		return nil
	}
	return r.Status().Update(ctx, tenant)
}

func (r *TenantReconciler) reconcileResources(ctx context.Context, tenant *platformv1alpha1.Tenant) error {
	if err := r.reconcileNamespace(ctx, tenant); err != nil {
		return err
	}
	if err := r.reconcileResourceQuota(ctx, tenant); err != nil {
		return err
	}
	if err := r.reconcileLimitRange(ctx, tenant); err != nil {
		return err
	}
	if err := r.reconcileNetworkPolicy(ctx, tenant); err != nil {
		return err
	}
	return r.reconcileRoleBinding(ctx, tenant)
}

func (r *TenantReconciler) refreshTenantsGauge(ctx context.Context) {
	var list platformv1alpha1.TenantList
	if err := r.List(ctx, &list); err == nil {
		tenantsTotal.Set(float64(len(list.Items)))
	}
}
