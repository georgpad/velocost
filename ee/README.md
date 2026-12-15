# VeloCost Enterprise (`ee/`)

Extension points for optional enterprise & commercial FinOps capabilities:

1. **SSO / OIDC / SAML & RBAC (`IdentityProvider`)** — Multi-tenant team isolation, namespace-scoped chargeback views, and audit logs.
2. **Cloud Billing FOCUS Sync (`BillingReconciler`)** — Automated ingestion of AWS CUR 2.0, GCP BigQuery Billing Export, and Azure Cost Management exports in FOCUS 1.0 format to reconcile negotiated EDP discounts, Savings Plans, and CUDs against real-time telemetry.
3. **GitOps Rightsizing PR Bots (`RightsizingPRBot`)** — Automated GitHub / GitLab Pull Requests patching Helm values or Kustomize overlays from P95/P99 rightsizing recommendations, with CI cost-diff comments.
4. **Anomaly Alert Routing (`AlertSink`)** — Slack, PagerDuty, MS Teams, and Webhook delivery for open cost and egress anomalies.

All extension interfaces live in `ee/hooks/interfaces.go`.
