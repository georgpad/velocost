package hooks

import (
	"context"
	"time"
)

// IdentityProvider defines enterprise SSO/OIDC/RBAC integration.
type IdentityProvider interface {
	AuthenticateToken(ctx context.Context, bearerToken string) (Principal, error)
	AuthorizeCluster(ctx context.Context, principal Principal, clusterID, namespace string) bool
}

type Principal struct {
	Subject string
	Email   string
	Teams   []string
	Roles   []string
}

// BillingReconciler syncs cloud provider FOCUS 1.0 billing exports (AWS CUR, GCP BigQuery, Azure Cost Mgmt)
// to reconcile negotiated enterprise discounts with real-time cluster allocations.
type BillingReconciler interface {
	Provider() string
	SyncWindow(ctx context.Context, start, end time.Time) (ReconciliationReport, error)
}

type ReconciliationReport struct {
	Provider           string
	RecordsProcessed   int64
	EffectiveDiscount  float64
	ReconciledVariance float64
}

// RightsizingPRBot creates automated GitOps Pull Requests applying P95/P99 resource recommendations.
type RightsizingPRBot interface {
	OpenRightsizingPR(ctx context.Context, repo, branch, namespace, workload, yamlDiff string, monthlySavingsUSD float64) (prURL string, err error)
}

// AlertSink dispatches detected cost anomalies to external incident & chat channels.
type AlertSink interface {
	Name() string
	NotifyAnomaly(ctx context.Context, clusterID, namespace, workload, severity, description string, deltaPct float64) error
}
