# Security Policy

## Supported Versions

Security updates and patches are actively provided for the following VeloCost versions:

| Version | Supported          |
| ------- | ------------------ |
| 1.0.x   | :white_check_mark: |
| < 1.0   | :x:                |

## Reporting a Vulnerability

**Please do not report security vulnerabilities through public GitHub Issues.**

Instead, please report them privately using GitHub Security Advisories:
- https://github.com/georgpad/velocost/security/advisories/new

Please include as much detail as possible:
- Affected component (`agent`, `engine`, `ui`, or `deploy/helm/velocost`)
- VeloCost version / image tag
- Steps to reproduce or proof-of-concept
- Potential impact

### Response Timeline
- **Initial acknowledgment**: within **72 hours**
- **Triage & status update**: within **7 days**
- **Fix & coordinated disclosure**: confirmed vulnerabilities will be patched in a security release and credited to the reporter (unless anonymity is requested).

## Deployment Security Best Practices

When deploying VeloCost to production clusters:
1. **Protect the UI & REST API**: Place the VeloCost UI Ingress behind SSO / OAuth2-Proxy, VPN, or an internal network boundary.
2. **Secure ClickHouse**: Set a strong `clickhouse.password` / `engine.clickhouse.password` via Kubernetes Secrets.
3. **Encrypt cross-cluster telemetry**: Enable `agent.tls.enabled: true` and Engine TLS (`VELOCOST_TLS_CERT` / `VELOCOST_TLS_KEY`) whenever streaming gRPC telemetry across clusters.
4. **Pin release versions**: Deploy pinned image tags (e.g., `1.0.0`) rather than floating tags.
