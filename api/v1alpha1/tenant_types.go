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

package v1alpha1

import (
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// TenantQuota defines compute and object limits for a tenant namespace.
type TenantQuota struct {
	// CPU limit for the tenant namespace (e.g. "4", "500m").
	// +kubebuilder:validation:Required
	CPU resource.Quantity `json:"cpu"`

	// Memory limit for the tenant namespace (e.g. "8Gi", "512Mi").
	// +kubebuilder:validation:Required
	Memory resource.Quantity `json:"memory"`

	// Maximum number of pods allowed in the tenant namespace.
	// +kubebuilder:validation:Minimum=1
	Pods int32 `json:"pods"`
}

// TenantSpec defines the desired state of Tenant.
type TenantSpec struct {
	// List of Kubernetes user/group subjects granted admin access via RoleBinding.
	// +kubebuilder:validation:MinItems=1
	Owners []string `json:"owners"`

	// Compute and object quota enforced on the tenant namespace.
	// +kubebuilder:validation:Required
	Quota TenantQuota `json:"quota"`

	// When true, creates a default-deny ingress/egress NetworkPolicy allowing same-namespace traffic.
	// +kubebuilder:default=true
	// +optional
	NetworkIsolation bool `json:"networkIsolation,omitempty"`
}

// TenantStatus defines the observed state of Tenant.
type TenantStatus struct {
	// Name of the provisioned Namespace.
	// +optional
	Namespace string `json:"namespace,omitempty"`

	// Last spec generation processed by the controller.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Standard Kubernetes conditions (Ready, Degraded).
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster

// Tenant is the Schema for the tenants API
type Tenant struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of Tenant
	// +required
	Spec TenantSpec `json:"spec"`

	// status defines the observed state of Tenant
	// +optional
	Status TenantStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// TenantList contains a list of Tenant
type TenantList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []Tenant `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &Tenant{}, &TenantList{})
		return nil
	})
}
