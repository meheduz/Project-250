# Production security hardening for a small Compose deployment (Go API + Go worker + Next.js standalone + PostgreSQL, GitHub Actions CI)

Researched 2026-12-06. Items marked [unverified] come from background knowledge and were not fetched in this session. Check them before relying on them.

## TLS termination and reverse proxy (Caddy vs Traefik vs nginx)

### Takeaway
For a small team on Compose, Caddy is the lowest-effort choice. It gets and renews certificates automatically, and by default it throws away client-supplied X-Forwarded-* headers, so clients can't spoof them. Put only the proxy on 80/443. Bind the web app (currently 0.0.0.0:3000) to the internal Docker network or 127.0.0.1, and make the apps trust forwarding headers only when they come from the proxy.

### Cited Findings
- Caddy's reverse_proxy passes the incoming Host through unchanged. It sets or appends X-Forwarded-For and sets X-Forwarded-Proto and X-Forwarded-Host. "By default it ignores existing values of the X-Forwarded-* headers from incoming requests", which prevents spoofing. Behind a CDN or another proxy, list the trusted CIDRs in the global `servers > trusted_proxies` option, not per proxy. The docs warn that Cloudflare setups can still be exposed to XFF spoofing — [Caddy reverse_proxy docs](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy)
- `request_buffers` controls buffering, not size limits, and the docs discourage it — [Caddy reverse_proxy docs](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy)
- [unverified] Caddy has a separate `request_body { max_size 10MB }` directive for body limits ([docs](https://caddyserver.com/docs/caddyfile/directives/request_body)). It enables automatic HTTPS (ACME, Let's Encrypt/ZeroSSL) whenever the site address is a public domain ([docs](https://caddyserver.com/docs/automatic-https)). Server timeouts are set through the global `servers { timeouts { read_body / read_header / write / idle } }` option. Rate limiting is not built in and needs the third-party `mholt/caddy-ratelimit` module, built with xcaddy. HSTS has to be added yourself with the `header` directive.
- OWASP Rule #5a: control which ports are published, because Docker's port publishing bypasses UFW rules — [OWASP Docker Security Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Docker_Security_Cheat_Sheet.html)

Example Caddyfile [unverified syntax, check against the docs]:
```
{
  servers { timeouts { read_header 10s  read_body 30s  write 60s  idle 2m } }
}
campus.example.edu {
  encode zstd gzip
  header {
    Strict-Transport-Security "max-age=31536000; includeSubDomains"
    X-Content-Type-Options nosniff
    Referrer-Policy strict-origin-when-cross-origin
    -Server
  }
  request_body { max_size 5MB }
  handle /api/* { reverse_proxy api:8080 }
  handle { reverse_proxy web:3000 }
}
```
Compose: only `caddy` gets `ports: ["80:80","443:443","443:443/udp"]`. Give `caddy_data` a named volume, or certificates are lost on restart and you risk hitting ACME rate limits. web and api publish no ports at all and sit only on the internal network.

### Inferences
- Traefik suits label-driven, dynamic multi-service routing and has built-in rate-limit middleware. nginx gives the most control (`client_max_body_size`, `limit_req`) but needs certbot or acme.sh for certificates. For about four services, Caddy has the fewest moving parts.
- The Go API should take the client IP from X-Forwarded-For only when the immediate peer is the proxy. Use the rightmost untrusted hop, never the leftmost value. This matters for login rate limiting and audit logs.
- Keep application-level rate limiting on the login and bootstrap endpoints even with edge limits in place.

### Gaps
- Current Traefik and nginx documentation was not fetched. The comparison is based on general knowledge.

## Secrets management

### Takeaway
Move the JWT secret, DB password and bootstrap admin password from `.env` environment variables to Compose file-based secrets mounted at `/run/secrets/*`. Postgres supports `POSTGRES_PASSWORD_FILE`, and the Go services should read `*_FILE` paths. Generate secrets with a CSPRNG. Keep them out of build args and out of the Next.js standalone `.env` copy. For a small team, SOPS+age encrypted files in git, or a managed secret manager, are the next step up.

### Cited Findings
- Compose secrets are declared at the top level and granted per service. Each one is mounted at `/run/secrets/<name>`, using a `file:` source at runtime or an `environment:` source for builds. Postgres and MySQL images read `*_FILE` variables. Docker warns that environment variables "are often visible to all processes", that access to them is hard to track, and that they can end up in logs during debugging — [Docker: Manage secrets in Compose](https://docs.docker.com/compose/how-tos/use-secrets/)
- With provenance enabled, the attestation for a public repo includes build-arg values. Pass secrets through secret mounts, not build args, and rotate any secret that has already been exposed this way — [Docker build attestations docs](https://docs.docker.com/build/ci/github-actions/attestations/)
- In Next.js standalone output, any `.env` or `.env.production` the build loaded is copied into `.next/standalone` and used as runtime defaults. Keep only non-secret defaults there, keep `.env` out of the build context with `.dockerignore`, or `rm -f .next/standalone/.env*` after the build — [Next.js output docs (updated 2026-12-01)](https://nextjs.org/docs/app/api-reference/config/next-config-js/output)
- OWASP Rule #12 covers using secrets management rather than env vars or files baked into images — [OWASP cheat sheet](https://cheatsheetseries.owasp.org/cheatsheets/Docker_Security_Cheat_Sheet.html)

Snippet:
```yaml
secrets:
  db_password: { file: ./secrets/db_password }
  jwt_secret:  { file: ./secrets/jwt_secret }
services:
  postgres:
    environment: { POSTGRES_PASSWORD_FILE: /run/secrets/db_password }
    secrets: [db_password]
  api:
    environment: { JWT_SECRET_FILE: /run/secrets/jwt_secret, DB_PASSWORD_FILE: /run/secrets/db_password }
    secrets: [jwt_secret, db_password]
```
Generate each secret with `openssl rand -base64 48 > secrets/jwt_secret; chmod 600`. Add `secrets/` to `.gitignore` and `.dockerignore`.

### Inferences
- JWT rotation: support two keys, current and previous (e.g. a `kid` header, or verify against both), so a rotation doesn't log everyone out. Keep access tokens short-lived.
- DB password rotation: `ALTER ROLE ... PASSWORD`, update the secret file, then restart api and worker. Use a dedicated least-privilege app role, not the superuser.
- The bootstrap admin password should work once: force a change on first login, or disable it after first use.
- Never log config structs. Redact in middleware.
- SOPS ([getsops/sops](https://github.com/getsops/sops)), Doppler, AWS Secrets Manager, GCP Secret Manager and Vault are options. CI can reach a cloud secret store through OIDC with no stored long-lived credentials ([GitHub hardening docs](https://docs.github.com/en/actions/security-for-github-actions/security-guides/security-hardening-for-github-actions)).

### Gaps
- Doppler and SOPS documentation was not fetched. No pricing or feature comparison.

## Image hardening

### Takeaway
Move the static Go binaries (built with CGO_ENABLED=0) to `gcr.io/distroless/static-debian13:nonroot`, pinned by digest. Run every service with `read_only: true`, tmpfs where something needs to write, `cap_drop: [ALL]`, `no-new-privileges`, memory, CPU and pids limits, and healthchecks. Distroless has no shell, so healthchecks need a built-in `-healthcheck` subcommand in the binary.

### Cited Findings
- Distroless example: CGO_ENABLED=0, then copy into `gcr.io/distroless/static-debian13`. Tags are `latest`, `nonroot`, `debug` and `debug-nonroot`. The page says other tags are deprecated and no longer updated, so debian12 tags should be treated as outdated. Images are cosign-signed (keyless) and can be checked with `cosign verify`. The `:debug` tags add a busybox shell — [GoogleContainerTools/distroless](https://github.com/GoogleContainerTools/distroless)
- OWASP rules: non-root user (#2); `--cap-drop all`, never `--privileged` (#3); `no-new-privileges` (#4); memory, CPU, restart, nofile and nproc limits (#7); `--read-only` plus a tmpfs for /tmp and `:ro` volumes (#8); never mount docker.sock (#1); seccomp/AppArmor (#6); scanning in CI (#9) — [OWASP Docker Security Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Docker_Security_Cheat_Sheet.html)
- Next.js standalone ships a minimal `server.js` and does not copy `public` or `.next/static`, which must be copied in manually. Use `PORT` and `HOSTNAME` env vars — [Next.js output docs](https://nextjs.org/docs/app/api-reference/config/next-config-js/output)

Compose snippet:
```yaml
x-hardening: &hardening
  read_only: true
  cap_drop: [ALL]
  security_opt: ["no-new-privileges:true"]
  pids_limit: 200
  restart: unless-stopped
  tmpfs: ["/tmp:size=16m"]
services:
  api:
    <<: *hardening
    image: ghcr.io/org/api@sha256:...
    deploy: { resources: { limits: { memory: 256M, cpus: "1.0" } } }
    healthcheck: { test: ["CMD","/app","healthcheck"], interval: 30s, timeout: 3s, retries: 3 }
  web:
    <<: *hardening
    tmpfs: ["/tmp", "/app/.next/cache"]   # Next writes its image/ISR cache here
```
Dockerfile: `FROM golang:1.x@sha256:... AS build` … `FROM gcr.io/distroless/static-debian13:nonroot@sha256:...`, `COPY --from=build /out/api /app`, `USER nonroot:nonroot`, `ENTRYPOINT ["/app"]`.

### Inferences
- alpine:3.20 reached end of support in 2026 [unverified: Alpine supports each branch about 2 years, so 3.20 ended around April 2026]. If you stay on Alpine, move to a currently supported branch.
- Postgres can't run with `read_only` as easily (it needs writable data and run dirs). Apply cap_drop selectively there and test, and never publish it beyond 127.0.0.1.
- Digest pins only make sense alongside Dependabot or Renovate bumping them. Otherwise the images go stale.

### Gaps
- The CIS Docker Benchmark text was not fetched; the current version is behind a login.

## Supply chain in CI

### Takeaway
2025–2026 saw repeated tag-hijack attacks on popular Actions: tj-actions/changed-files in 2025, then trivy-action and setup-trivy in March 2026. That makes SHA pinning, or GitHub's new Actions lockfiles (GA 2026-10-28), mandatory rather than optional. Add default read-only `permissions:`, Dependabot for gomod, npm, docker and github-actions, Trivy or Grype scanning, SBOM and provenance through build-push-action, and keyless cosign signing.

### Cited Findings
- CISA alert, 2025-03-18: tj-actions/changed-files compromise, CVE-2025-30066. Tags were repointed to a malicious commit that dumped secrets into workflow logs. It was added to KEV. Fixed in v46 — [CISA](https://cisa.gov/news-events/alerts/2025/03/18/supply-chain-compromise-third-party-github-action-cve-2025-30066), [NVD](https://nvd.nist.gov/vuln/detail/CVE-2025-30066)
- March 2026 Trivy compromise (CVE-2026-33634, GHSA-69fq-xp46-6x23). On 2026-03-19 an attacker used stolen credentials to publish malicious Trivy v0.69.4 and repoint 76 of 77 trivy-action tags and all setup-trivy tags to a credential stealer. The window was about 17:43 UTC 03-19 to 05:40 UTC 03-20. The root cause was an earlier `pull_request_target` exploit. Counts differ between sources (75/76 vs 76/77) — [Aqua](https://www.aquasec.com/blog/trivy-supply-chain-attack-what-you-need-to-know/), [GHSA](https://github.com/aquasecurity/trivy/security/advisories/GHSA-69fq-xp46-6x23), [Microsoft](https://microsoft.com/en-us/security/blog/2026/03/24/detecting-investigating-defending-against-trivy-supply-chain-compromise). The point to carry over: even the security scanner action has to be SHA-pinned.
- Shai-Hulud npm worm. CISA alert 2025-09-23: more than 500 packages compromised; it stole npm and GitHub tokens and planted workflow files. Wave 2.0 started 2025-11-24 — [CISA](https://www.cisa.gov/news-events/alerts/2025/09/23/widespread-supply-chain-compromise-impacting-npm-ecosystem), [Unit 42](https://unit42.paloaltonetworks.com/npm-supply-chain-attack/)
- GitHub's hardening guide: pin actions to a full commit SHA from the original repository. Lockfiles, if adopted, supersede SHA pinning. Default GITHUB_TOKEN to read-only and grant more per job. Avoid `pull_request_target`. Route untrusted `${{ }}` values through env vars. Use OIDC instead of long-lived cloud secrets — [GitHub docs](https://docs.github.com/en/actions/security-for-github-actions/security-guides/security-hardening-for-github-actions)
- 2025-08-15: the allowed-actions policy can enforce SHA pinning (unpinned workflows fail) and block specific actions — [GitHub changelog](https://github.blog/changelog/2025-08-15-github-actions-policy-now-supports-blocking-and-sha-pinning-actions/)
- Actions lockfiles: `.github/workflows/actions.lock` is generated by the `gh actions-lock` extension and covers transitive (composite) dependencies. Public preview 2026-10-14, GA 2026-10-28. Dependabot updates the lock entries, and admins can enforce a "Require lockfile" policy. A lock does not prove the locked code is safe. A 2026-11-02 changelog says `pull_request_target` is blocked by default from December 2 — [InfoQ](https://infoq.com/news/2026/11/github-actions-lockfiles-ga) (secondary source; confirm in the GitHub changelog). A 2026-11 report describes a way around SHA pinning — [The Hacker News](https://thehackernews.com/2026/11/hackers-found-way-around-github-sha.html) (not read). Also relevant: the policy only checks that the reference is a 40-character SHA, not that the commit belongs to the upstream repo, per [Palo Alto](https://www.paloaltonetworks.com/blog/cloud-security/unpinnable-actions-github-security/).
- build-push-action (v4+) adds provenance by default: mode=max for public repos, mode=min for private. SBOM needs `sbom: true`. Both require `push: true` (not `load: true`). Example uses `docker/build-push-action@v7` with `provenance: mode=max` and `sbom: true` — [Docker docs](https://docs.docker.com/build/ci/github-actions/attestations/)

Workflow snippet:
```yaml
permissions: { contents: read }
jobs:
  image:
    permissions: { contents: read, packages: write, id-token: write, attestations: write }
    steps:
      - uses: actions/checkout@<40-char-sha> # v4.x
        with: { persist-credentials: false }
      - uses: docker/build-push-action@<sha> # v7
        id: build
        with: { push: true, provenance: mode=max, sbom: true, tags: ghcr.io/org/api:${{ github.sha }} }
      - uses: aquasecurity/trivy-action@<sha> # pin post-incident safe version
        with: { image-ref: ghcr.io/org/api@${{ steps.build.outputs.digest }}, severity: CRITICAL,HIGH, exit-code: '1', ignore-unfixed: true }
      - uses: sigstore/cosign-installer@<sha>
      - run: cosign sign --yes ghcr.io/org/api@${{ steps.build.outputs.digest }}
```
`.github/dependabot.yml`: ecosystems `gomod` (services/api), `npm` (apps/web), `docker` (each Dockerfile dir), `github-actions` (/), on a weekly schedule.

### Inferences
- Prefer `npm ci --ignore-scripts` where possible, and use Dependabot's cooldown or Renovate's `minimumReleaseAge` to delay brand-new releases (the worm-era lesson). [unverified feature names; check the docs]
- Alternatives: `actions/attest-build-provenance` for GitHub-native SLSA provenance, Grype or Docker Scout instead of Trivy, and OpenSSF Scorecard (`ossf/scorecard-action`) as a periodic posture check. [unverified, not fetched]
- On the deploy host, pull by digest and optionally run `cosign verify`.

### Gaps
- Sigstore, SLSA and Scorecard documentation was not fetched. Exact current action versions and SHAs were not looked up.

## Runtime operations

### Takeaway
Minimum viable setup: unattended security updates on the host, an SSH key-only firewall that allows only 22/80/443, a log driver with rotation plus central log shipping, uptime and TLS-expiry monitoring, error tracking, tested encrypted Postgres backups, and a one-page incident runbook (rotate secrets, revoke tokens, restore).

### Cited Findings
- OWASP: keep the host and Docker updated (#0), set the logging level appropriately (#10), consider rootless mode (#11), and remember that published ports bypass UFW (#5a) — [OWASP cheat sheet](https://cheatsheetseries.owasp.org/cheatsheets/Docker_Security_Cheat_Sheet.html)
- The CISA guidance after the npm and Actions incidents is to review dependencies and rotate developer and CI secrets — [CISA npm alert](https://www.cisa.gov/news-events/alerts/2025/09/23/widespread-supply-chain-compromise-impacting-npm-ecosystem)

### Inferences
- Set `logging: { driver: json-file, options: { max-size: 10m, max-file: "5" } }` for every service, or ship logs with Loki/Promtail or Vector. Structured JSON logs from Go `slog`, with no PII or tokens.
- Monitoring: Prometheus plus Grafana, or a hosted uptime checker. Alert on 5xx rate, healthcheck failures, disk use and certificate expiry. Error tracking: Sentry, or self-hosted GlitchTip.
- Host: Ubuntu `unattended-upgrades`, fail2ban or CrowdSec, no password SSH. For DDoS and WAF, put Cloudflare or a similar service in front, and then configure `trusted_proxies` correctly.
- Incident response: know how to rotate the JWT secret (invalidates sessions), the DB password and CI tokens, and check Actions logs for exfiltration.

### Gaps
- No primary sources were fetched for logging, monitoring or host-hardening tooling. These points are practitioner consensus.

## Compliance context (FERPA / GDPR)

### Takeaway
Both regimes come down to: access control and least privilege, encryption in transit (TLS) and at rest (disk or volume encryption, encrypted backups), audit logging of who accessed which records, tested backup and restore, breach detection and notification, data minimisation and retention limits, and regular testing of the controls.

### Cited Findings
- GDPR Art. 32(1) requires, as appropriate to the risk: (a) pseudonymisation and encryption; (b) ongoing confidentiality, integrity, availability and resilience; (c) the ability to restore availability and access in a timely manner after an incident; (d) a process for regularly testing and evaluating the security measures — [GDPR Art. 32](https://gdpr-info.eu/art-32-gdpr/)
- [unverified] GDPR Art. 33 requires notifying the supervisory authority within 72 hours of becoming aware of a breach ([Art. 33](https://gdpr-info.eu/art-33-gdpr/)). FERPA (34 CFR Part 99) requires "reasonable methods" to make sure school officials access only the education records they have a legitimate educational interest in (§99.31(a)(1)(ii)), and requires a record of disclosures (§99.32). The Dept. of Education's Student Privacy Policy Office publishes security best-practice guidance at [studentprivacy.ed.gov](https://studentprivacy.ed.gov).

### Inferences
- Concrete controls for CampusFlow: role-based authorization in the API, per-record audit logs, TLS everywhere including between internal services if they cross hosts, an encrypted Postgres volume and backups, retention and deletion jobs, DPA and vendor review for any SaaS logging or error tracker (scrub PII from Sentry events), and a written breach-response process.

### Gaps
- The ed.gov FERPA page timed out. The FERPA specifics above are not verified in this session.
