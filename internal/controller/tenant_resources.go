package controller

import (
	"context"

	platformv1alpha1 "github.com/codesbysagar/tenant-operator/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

const (
	tenantLabelKey    = "platform.tenant-operator.codesbysagar.com/tenant"
	resourceQuotaName = "tenant-quota"
	limitRangeName    = "tenant-limits"
)

func (r *TenantReconciler) reconcileNamespace(ctx context.Context, tenant *platformv1alpha1.Tenant) error {
	log := logf.FromContext(ctx)
	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: tenant.Name,
		},
	}

	op, err := controllerutil.CreateOrUpdate(ctx, r.Client, ns, func() error {
		if ns.Labels == nil {
			ns.Labels = make(map[string]string)
		}

		ns.Labels[tenantLabelKey] = tenant.Name
		return controllerutil.SetControllerReference(tenant, ns, r.Scheme)
	})
	if err != nil {
		return err
	}
	if op != controllerutil.OperationResultNone {
		log.Info("Reconciled Namespace", "namespace", ns.Name, "operation", op)
	}
	return nil
}

func (r *TenantReconciler) reconcileResourceQuota(ctx context.Context, tenant *platformv1alpha1.Tenant) error {
	log := logf.FromContext(ctx)
	rq := &corev1.ResourceQuota{
		ObjectMeta: metav1.ObjectMeta{
			Name:      resourceQuotaName,
			Namespace: tenant.Name,
		},
	}

	op, err := controllerutil.CreateOrUpdate(ctx, r.Client, rq, func() error {
		if rq.Labels == nil {
			rq.Labels = make(map[string]string)
		}
		rq.Labels[tenantLabelKey] = tenant.Name

		podsQty := *resource.NewQuantity(int64(tenant.Spec.Quota.Pods), resource.DecimalSI)
		rq.Spec.Hard = corev1.ResourceList{
			corev1.ResourceRequestsCPU:    tenant.Spec.Quota.CPU.DeepCopy(),
			corev1.ResourceRequestsMemory: tenant.Spec.Quota.Memory.DeepCopy(),
			corev1.ResourceLimitsCPU:      tenant.Spec.Quota.CPU.DeepCopy(),
			corev1.ResourceLimitsMemory:   tenant.Spec.Quota.Memory.DeepCopy(),
			corev1.ResourcePods:           podsQty,
		}
		return controllerutil.SetControllerReference(tenant, rq, r.Scheme)
	})

	if err != nil {
		return nil
	}
	if op != controllerutil.OperationResultNone {
		log.Info("Reconciled ResourceQuota", "namespace", rq.Namespace, "name", rq.Name, "operation", op)
	}
	return nil
}

func (r *TenantReconciler) reconcileLimitRange(ctx context.Context, tenant *platformv1alpha1.Tenant) error {
	log := logf.FromContext(ctx)
	lr := &corev1.LimitRange{
		ObjectMeta: metav1.ObjectMeta{
			Name:      limitRangeName,
			Namespace: tenant.Name,
		},
	}
	op, err := controllerutil.CreateOrUpdate(ctx, r.Client, lr, func() error {
		if lr.Labels == nil {
			lr.Labels = make(map[string]string)
		}
		lr.Labels[tenantLabelKey] = tenant.Name
		lr.Spec.Limits = []corev1.LimitRangeItem{
			{
				Type: corev1.LimitTypeContainer,
				DefaultRequest: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse("100m"),
					corev1.ResourceMemory: resource.MustParse("128Mi"),
				},
				Default: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse("500m"),
					corev1.ResourceMemory: resource.MustParse("512Mi"),
				},
			},
		}
		return controllerutil.SetControllerReference(tenant, lr, r.Scheme)
	})
	if err != nil {
		return err
	}
	if op != controllerutil.OperationResultNone {
		log.Info("Reconciled LimitRange", "namespace", lr.Namespace, "name", lr.Name, "operation", op)
	}
	return nil
}
