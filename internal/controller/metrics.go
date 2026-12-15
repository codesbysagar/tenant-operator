package controller

import (
	"sigs.k8s.io/controller-runtime/pkg/metrics"

	"github.com/prometheus/client_golang/prometheus"
)

var (
	tenantsTotal = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "tenant_operator_tenants_total",
			Help: "Current number of Tenant custom resources in the cluster.",
		},
	)
	reconcileErrorsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "tenant_operator_reconcile_errors_total",
			Help: "Total number of Tenant reconciliation errors by stage.",
		},
		[]string{"stage"},
	)
	reconcileDurationSeconds = prometheus.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "tenant_operator_reconcile_duration_seconds",
			Help:    "Duration of Tenant reconciliation in seconds",
			Buckets: prometheus.DefBuckets,
		},
	)
)

func init() {
	metrics.Registry.MustRegister(
		tenantsTotal,
		reconcileErrorsTotal,
		reconcileDurationSeconds,
	)
}
