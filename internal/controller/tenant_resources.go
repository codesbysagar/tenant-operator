package controller

import (
	"context"

	platformv1alpha1 "github.com/codesbysagar/tenant-operator/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

const (
	tenantLabelKey    = "platform.tenant-operator.codesbysagar.com/tenant"
	resourceQuotaName = "tenant-quota"
	limitRangeName    = "tenant-limits"
	networkPolicyName = "tenant-isolation"
	roleBindingName   = "tenant-owners"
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

func (r *TenantReconciler) reconcileNetworkPolicy(ctx context.Context, tenant *platformv1alpha1.Tenant) error {
	log := logf.FromContext(ctx)
	np := &networkingv1.NetworkPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      networkPolicyName,
			Namespace: tenant.Name,
		},
	}

	if !tenant.Spec.NetworkIsolation {
		err := r.Delete(ctx, np)
		if client.IgnoreNotFound(err) != nil {
			return err
		}
		if err == nil {
			log.Info("Deleted NetworkPolicy because networkIsolition is false", "namespace", np.Namespace, "name", np.Name)
		}
		return nil
	}

	dnsUDP := corev1.ProtocolUDP
	dnsTCP := corev1.ProtocolTCP
	dnsPort := intstr.FromInt32(53)

	op, err := controllerutil.CreateOrUpdate(ctx, r.Client, np, func() error {
		if np.Labels == nil {
			np.Labels = make(map[string]string)
		}
		np.Labels[tenantLabelKey] = tenant.Name
		np.Spec = networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{},
			PolicyTypes: []networkingv1.PolicyType{
				networkingv1.PolicyTypeEgress,
				networkingv1.PolicyTypeIngress,
			},
			Ingress: []networkingv1.NetworkPolicyIngressRule{
				{
					From: []networkingv1.NetworkPolicyPeer{
						{
							PodSelector: &metav1.LabelSelector{},
						},
					},
				},
			},
			Egress: []networkingv1.NetworkPolicyEgressRule{
				{
					To: []networkingv1.NetworkPolicyPeer{
						{
							NamespaceSelector: &metav1.LabelSelector{
								MatchLabels: map[string]string{
									"kubernetes.io/metadata.name": "kube-system",
								},
							},
						},
					},
					Ports: []networkingv1.NetworkPolicyPort{
						{Protocol: &dnsUDP, Port: &dnsPort},
						{Protocol: &dnsTCP, Port: &dnsPort},
					},
				},
			},
		}
		return controllerutil.SetControllerReference(tenant, np, r.Scheme)
	})
	if err != nil {
		return err
	}
	if op != controllerutil.OperationResultNone {
		log.Info("Reconciled NetworkPolicy", "namespace", np.Namespace, "name", np.Name, "operation", op)
	}
	return nil
}

func (r *TenantReconciler) reconcileRoleBinding(ctx context.Context, tenant *platformv1alpha1.Tenant) error {
	log := logf.FromContext(ctx)
	rb := &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name:      roleBindingName,
			Namespace: tenant.Name,
		},
	}

	op, err := controllerutil.CreateOrUpdate(ctx, r.Client, rb, func() error {
		if rb.Labels == nil {
			rb.Labels = make(map[string]string)
		}
		rb.Labels[tenantLabelKey] = tenant.Name
		subjects := make([]rbacv1.Subject, 0, len(tenant.Spec.Owners))
		for _, owner := range tenant.Spec.Owners {
			subjects = append(subjects, rbacv1.Subject{
				Kind:     rbacv1.UserKind,
				APIGroup: rbacv1.GroupName,
				Name:     owner,
			})
		}

		rb.Subjects = subjects
		rb.RoleRef = rbacv1.RoleRef{
			APIGroup: rbacv1.GroupName,
			Kind:     "ClusterRole",
			Name:     "admin",
		}
		return controllerutil.SetControllerReference(tenant, rb, r.Scheme)
	})
	if err != nil {
		return nil
	}
	if op != controllerutil.OperationResultNone {
		log.Info("Reconciled RoleBinding", "namespace", rb.Namespace, "name", rb.Name, "operation", op)
	}
	return nil
}

func (r *TenantReconciler) cleanupTenant(ctx context.Context, tenant *platformv1alpha1.Tenant) error {
	log := logf.FromContext(ctx)
	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: tenant.Name,
		},
	}
	if err := r.Delete(ctx, ns); client.IgnoreNotFound(err) != nil {
		return err
	}
	log.Info("Cleaned up tenant resources", "namespace", tenant.Name)
	return nil
}
