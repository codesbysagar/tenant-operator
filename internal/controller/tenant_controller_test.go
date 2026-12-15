package controller

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	platformv1alpha1 "github.com/codesbysagar/tenant-operator/api/v1alpha1"
)

var _ = Describe("Tenant Controller", func() {
	Context("When reconciling a valid Tenant", func() {
		const resourceName = "envtest-acme"

		ctx := context.Background()
		typeNamespacedName := types.NamespacedName{Name: resourceName}

		BeforeEach(func() {
			By("creating the cluster-scoped Tenant custom resource")
			tenant := &platformv1alpha1.Tenant{}
			err := k8sClient.Get(ctx, typeNamespacedName, tenant)
			if err != nil && errors.IsNotFound(err) {
				resource := &platformv1alpha1.Tenant{
					ObjectMeta: metav1.ObjectMeta{
						Name: resourceName,
					},
					Spec: platformv1alpha1.TenantSpec{
						Owners: []string{"alice@acme.com"},
						Quota: platformv1alpha1.TenantQuota{
							CPU:    resource.MustParse("2"),
							Memory: resource.MustParse("4Gi"),
							Pods:   10,
						},
						NetworkIsolation: true,
					},
				}
				Expect(k8sClient.Create(ctx, resource)).To(Succeed())
			}
		})

		AfterEach(func() {
			resource := &platformv1alpha1.Tenant{}
			err := k8sClient.Get(ctx, typeNamespacedName, resource)
			if errors.IsNotFound(err) {
				return
			}
			Expect(err).NotTo(HaveOccurred())

			By("deleting the Tenant and reconciling finalizer cleanup")
			Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
			controllerReconciler := &TenantReconciler{
				Client:   k8sClient,
				Scheme:   k8sClient.Scheme(),
				Recorder: record.NewFakeRecorder(10),
			}
			_, err = controllerReconciler.Reconcile(ctx, reconcile.Request{NamespacedName: typeNamespacedName})
			Expect(err).NotTo(HaveOccurred())
		})

		It("should provision all tenant resources and set Ready=True", func() {
			controllerReconciler := &TenantReconciler{
				Client:   k8sClient,
				Scheme:   k8sClient.Scheme(),
				Recorder: record.NewFakeRecorder(10),
			}

			By("running first Reconcile to attach the finalizer")
			_, err := controllerReconciler.Reconcile(ctx, reconcile.Request{NamespacedName: typeNamespacedName})
			Expect(err).NotTo(HaveOccurred())

			By("running second Reconcile to provision child resources")
			_, err = controllerReconciler.Reconcile(ctx, reconcile.Request{NamespacedName: typeNamespacedName})
			Expect(err).NotTo(HaveOccurred())

			By("verifying Namespace, ResourceQuota, LimitRange, NetworkPolicy, and RoleBinding exist")
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: resourceName}, &corev1.Namespace{})).To(Succeed())
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: resourceQuotaName, Namespace: resourceName}, &corev1.ResourceQuota{})).To(Succeed())
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: limitRangeName, Namespace: resourceName}, &corev1.LimitRange{})).To(Succeed())
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: networkPolicyName, Namespace: resourceName}, &networkingv1.NetworkPolicy{})).To(Succeed())
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: roleBindingName, Namespace: resourceName}, &rbacv1.RoleBinding{})).To(Succeed())

			By("verifying Status.Namespace and Ready=True condition")
			updated := &platformv1alpha1.Tenant{}
			Expect(k8sClient.Get(ctx, typeNamespacedName, updated)).To(Succeed())
			Expect(updated.Status.Namespace).To(Equal(resourceName))
			readyCond := apimeta.FindStatusCondition(updated.Status.Conditions, "Ready")
			Expect(readyCond).NotTo(BeNil())
			Expect(readyCond.Status).To(Equal(metav1.ConditionTrue))
		})
	})

	Context("When validating CRD OpenAPI schema", func() {
		It("should reject a Tenant with empty owners", func() {
			invalid := &platformv1alpha1.Tenant{
				ObjectMeta: metav1.ObjectMeta{Name: "invalid-tenant"},
				Spec: platformv1alpha1.TenantSpec{
					Owners: []string{},
					Quota: platformv1alpha1.TenantQuota{
						CPU:    resource.MustParse("1"),
						Memory: resource.MustParse("1Gi"),
						Pods:   5,
					},
				},
			}
			err := k8sClient.Create(context.Background(), invalid)
			Expect(err).To(HaveOccurred())
		})
	})
})
