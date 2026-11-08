# Next.js 15 frontend security hardening (CampusFlow web app)

Repo state as checked on 2026-12-06 (apps/web): next 15.5.29 and react 19.3.1 are installed, but package.json pins `"next": "^15.0.0"`. The CSP is static and set in next.config.mjs with `script-src 'self' 'unsafe-inline'`. middleware.ts only checks whether the `campusflow_session` cookie exists. `/api/v1/[...path]` checks the first path segment against an allowlist, rejects `..` and empty segments, re-encodes each segment, and wraps the upstream body in a new response with only Content-Type set. `sameOrigin()` returns true when Origin is missing and trusts `X-Forwarded-Host` before `Host`. The cookie name has no prefix, and it is `Secure` only when NODE_ENV=production.

## How to implement nonce-based CSP in Next.js 15 App Router, its trade-offs, and rollout

### Takeaway
Generate a per-request nonce in middleware (called `proxy.ts` in Next 16 docs; `middleware.ts` in 15) and set the CSP on both the request and the response. Next.js reads the nonce from the request CSP header and applies it to its own scripts. The cost is that every page must render dynamically: no static optimization, ISR, PPR or CDN caching. Experimental SRI (hash-based) keeps pages static. CampusFlow is an authenticated, per-user app that is probably already mostly dynamic, so nonces cost it little.

### Cited Findings
- Official pattern: `const nonce = Buffer.from(crypto.randomUUID()).toString('base64')`, then `script-src 'self' 'nonce-${nonce}' 'strict-dynamic'`, `style-src 'self' 'nonce-${nonce}'`, `object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'; upgrade-insecure-requests`. Set `x-nonce` and `Content-Security-Policy` on the request headers passed to `NextResponse.next({ request: { headers } })`, and set the CSP on the response too. — [Next.js CSP guide](https://nextjs.org/docs/app/guides/content-security-policy)
- During SSR, Next.js parses the CSP request header, extracts `'nonce-…'`, and attaches it to framework scripts, page bundles, its own inline scripts and styles, and `<Script nonce>`. Server components can read it with `(await headers()).get('x-nonce')`. — [Next.js CSP guide](https://nextjs.org/docs/app/guides/content-security-policy)
- Trade-offs: "all pages must be dynamically rendered". Static optimization and ISR are disabled, there is no CDN caching by default, and PPR is incompatible. Pages "build successfully but may encounter runtime errors" unless dynamic rendering is forced, for example with `await connection()`. — [Next.js CSP guide](https://nextjs.org/docs/app/guides/content-security-policy)
- Recommended matcher: skip `api`, `_next/static`, `_next/image` and `favicon.ico`, and skip prefetches using `missing: [{type:'header', key:'next-router-prefetch'}, {type:'header', key:'purpose', value:'prefetch'}]`. — [Next.js CSP guide](https://nextjs.org/docs/app/guides/content-security-policy)
- `'unsafe-eval'` is needed only in development. "Neither React nor Next.js use eval in production by default." — [Next.js CSP guide](https://nextjs.org/docs/app/guides/content-security-policy)
- Alternative: `experimental.sri: { algorithm: 'sha256' }` produces a hash-based CSP that keeps static generation. It is experimental and App Router only (since v14; Turbopack support added in 16.2.0). — [Next.js CSP guide](https://nextjs.org/docs/app/guides/content-security-policy)
- The official docs' "without nonces" example is the same `'unsafe-inline'` header CampusFlow uses now. — [Next.js CSP guide](https://nextjs.org/docs/app/guides/content-security-policy)

### Inferences
- Suggested next step for CampusFlow: move the CSP from next.config.mjs `headers()` into middleware.ts, merging it with the existing session-redirect logic. The matcher must still cover `/login`. Ship it first as `Content-Security-Policy-Report-Only` alongside the current enforced policy, collect violations through `report-to`/`report-uri` (Reporting-Endpoints header) or a small `/api/csp-report` route, then switch to enforcing. Keep the static headers (HSTS, nosniff, and so on) in next.config.mjs.
- If `style-src` with a nonce breaks Tailwind or inline `style=` attributes, keeping `style-src 'self' 'unsafe-inline'` is a common, lower-risk compromise. Script injection is the main threat.
- Consider adding HSTS `preload` only after the domain policy is confirmed (this is general practice and was not verified in a source here).

### Gaps
- No source was fetched on Reporting API syntax (`Reporting-Endpoints`, `report-to`) or browser support. Check MDN before implementing.

## Recent Next.js advisories relevant to 15.x, and whether middleware auth is safe

### Takeaway
Installed 15.5.29 is the 15.x patch level for the newest advisory found (Nov 2026), but the `^15.0.0` range in package.json allows a vulnerable lockfile to come back. Raise the floor to `>=15.5.29`. Never treat middleware as the only authorization layer. CampusFlow's API checks every request, which follows that advice.

### Cited Findings
- CVE-2025-29927 (CVSS 9.1): middleware bypass using the `x-middleware-subrequest` header. Fixed in 15.2.3, 14.2.25, 13.5.9 and 12.3.5. Self-hosted `next start` and `output: 'standalone'` deployments were affected; Vercel-hosted ones were not. Workaround: strip the header at the edge. — [Vercel postmortem](https://vercel.com/blog/postmortem-on-next-js-middleware-bypass); [Next.js blog](https://nextjs.org/blog/cve-2025-29927)
- Vercel: "We do not recommend Middleware to be the sole method of protecting routes in your application." Middleware is suitable only for optimistic checks such as cookie-based redirects. — [Vercel postmortem](https://vercel.com/blog/postmortem-on-next-js-middleware-bypass)
- CVE-2025-30218: a follow-up to the middleware fix (the `x-middleware-subrequest-id` was leaking). 15.x was patched; the exact version was not retrieved. — [Vercel changelog](https://vercel.com/changelog/cve-2025-30218-5DREmEH765PoeAsrNNQj3O)
- CVE-2025-55182 ("React2Shell", RSC remote code execution; the Next.js ID CVE-2025-66478 was rejected as a duplicate). 15.x fixes: 15.0.5, 15.1.9, 15.2.6, 15.3.6, 15.4.8, 15.5.7. On Dec 11, 2025, follow-up CVEs were published: CVE-2025-55183 (source exposure), CVE-2025-55184 and CVE-2025-67779 (DoS). These required upgrading again. — [Next.js advisory](https://nextjs.org/blog/CVE-2025-66478); [Next.js security update 2025-12-11](https://nextjs.org/blog/security-update-2025-12-11); [Vercel React2Shell bulletin](https://vercel.com/kb/bulletin/react2shell); [Snyk](https://snyk.io/blog/security-advisory-critical-rce-vulnerabilities-react-server-components)
- GHSA-2464-fhr4-w9xw / CVE-2026-96889 (Critical, CVSS 9.5, Oct 14, 2026): unauthenticated RCE in the Image Optimization API through SVG, on glibc Linux, caused by the upstream `sharp` library. Affects 15.x up to 15.5.27; fixed in 15.5.28 and 16.4.1. Workaround: make sure `sharp` is 0.35.5 or later. — [GitHub advisory](https://github.com/vercel/next.js/security/advisories/GHSA-2464-fhr4-w9xw)
- GHSA-pc58-hwjq-p385 / CVE-2026-119348 (Moderate, 6.3, Nov 3, 2026): in self-hosted apps whose route handlers return a fetched upstream response unchanged, the response framing can desynchronize behind an HTTP/1.1 pipelining reverse proxy, enabling cross-client response injection and disclosure. Affects 15.x up to 15.5.28; fixed in 15.5.29 and 16.4.5. No workaround is listed. — [GitHub advisory](https://github.com/vercel/next.js/security/advisories/GHSA-pc58-hwjq-p385)
- Other advisories published Nov 3, 2026: SVG rejection bypass in image optimization (GHSA-7qx7-33qx-rqx2); HttpOnly cookie exposure through an internal response header on Edge runtime routes (GHSA-f3mh-rxg3-f5g2); several `use cache` / Cache Components cache leak and poisoning issues. RCE in `next/og` ImageResponse (GHSA-vcvr-r3jv-pc5j) was published Sep 22, 2026. — [vercel/next.js advisories list](https://github.com/vercel/next.js/security/advisories)

### Inferences
- CampusFlow's BFF route matches the GHSA-pc58 pattern (it streams `response.body` from an upstream fetch), though it rebuilds the headers. It is self-hosted in Docker, so staying on 15.5.29 or later matters.
- The app doesn't appear to use `next/image`, `next/og`, `use cache` or the Edge runtime, which lowers exposure to most of the Nov 2026 batch. Patch anyway. Setting `images: { unoptimized: true }` would disable the optimizer endpoint entirely if it is unused (inference; check that it is unused first).
- Drop `x-middleware-subrequest` at the reverse proxy as defense in depth (cheap).
- Next.js 16 has been released (16.4.x). Plan to migrate before 15.x leaves support. The 15.x support window was not verified.

### Gaps
- The exact 15.x fixed versions for CVE-2025-30218 and for the Dec 11, 2025 RSC CVEs were not retrieved.
- Only the first page of GitHub advisories was reviewed. Older SSRF and cache-poisoning advisories from 2024–2025 (for example, the server actions SSRF in 14.1.1 and cache poisoning CVE-2024-46982) are known from training data only and were not verified here.

## CSRF defenses for route handlers: Origin/Host vs Fetch Metadata, X-Forwarded-Host pitfalls

### Takeaway
SameSite=Strict plus an Origin check is a strong combination for a single-origin app. OWASP now recommends Fetch Metadata (`Sec-Fetch-Site`) as the primary signal, with Origin/Referer as a fallback, and says a missing Origin is not proof of same-origin. CampusFlow should reject requests where `Sec-Fetch-Site` is `cross-site` (or `same-site`), and should only trust `X-Forwarded-Host` when it comes from a known proxy.

### Cited Findings
- Fetch Metadata: reject unsafe methods when `Sec-Fetch-Site: cross-site`, allow `same-origin`, and treat `same-site` conservatively. Fall back to Origin/Referer for browsers that don't send it, roll out log-only first, add `Vary`, and use HTTPS/HSTS. — [OWASP CSRF Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html)
- "Missing headers and `Origin: null` are not proof of same-origin." Never allowlist `null`. If neither Origin nor Referer establishes trust, reject unless another defense applies. — [OWASP CSRF Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html)
- SameSite is scoped to the registrable domain, so sibling subdomains count as same-site. It does not stop client-side CSRF and is "generally not enough on its own". — [OWASP CSRF Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html)
- `X-Forwarded-Host` should be trusted only from known proxies, which must overwrite client-supplied values, on every ingress path including direct access to the app. — [OWASP CSRF Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html)
- Login CSRF: login forms need protection too, and the session should be rotated after login. — [OWASP CSRF Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html)

### Inferences
- Concrete change: in `sameOrigin()`, check `Sec-Fetch-Site` first (`same-origin`, or `none` for user-initiated requests, is allowed; anything else is rejected). Fall back to Origin. If both are absent on a non-GET request, reject or log instead of `return true`.
- Better still, compare Origin against a configured canonical origin (for example an `APP_ORIGIN` environment variable) rather than X-Forwarded-Host/Host. This removes the proxy-trust question. The current code's claim that a browser cannot forge either header on a cross-site request is true for browsers, but the header is still spoofable by non-browser clients and on direct access to port 3000.
- Apply the same check to `/api/session` (login/logout), which protects against login CSRF. The current guard only covers `/api/v1`.
- Make sure no GET endpoint in the allowlist changes state, because GETs skip the check.

### Gaps
- No primary-source browser support figures for Sec-Fetch-Site were fetched (it is broadly supported in Chromium, Firefox and Safari as of 2023+, per training data).

## Hardening the BFF/proxy route (SSRF, path traversal, headers, size limits)

### Takeaway
The current design is sound: a fixed upstream base comes from an environment variable, segments are allowlisted and URL-encoded, and only the Authorization and Content-Type headers are forwarded. The remaining gaps are body size and time limits, response header hygiene, and encoded traversal edge cases.

### Cited Findings
- GHSA-pc58 shows that passing upstream responses through can be risky in self-hosted setups behind HTTP/1.1 proxies. — [GitHub advisory](https://github.com/vercel/next.js/security/advisories/GHSA-pc58-hwjq-p385)

### Inferences (no direct source fetched; general practice)
- Enforce a body cap. `await request.text()` reads an unbounded body (route handlers have no default limit, unlike server actions' 1 MB `bodySizeLimit`, which is from training data). Check `Content-Length` and stream with a byte counter, for example rejecting anything over 1 MB with 413. Also set a client limit at the reverse proxy.
- Add `signal: AbortSignal.timeout(10_000)` to the upstream fetch.
- Decoded segments: Next.js decodes `%2e%2e` to `..` before `params`, which the existing `..` check catches. Also reject segments containing `/`, `\` or `.`, and normalize. `encodeURIComponent` already encodes `/`.
- Pass through only safe upstream headers (Content-Type, perhaps Cache-Control: no-store). Add `Cache-Control: no-store` to the proxied JSON so authenticated data is never cached by intermediaries.
- Forward `X-Request-ID` for tracing, and never forward the incoming Cookie header to the API. The code already avoids forwarding it.
- Make `CAMPUSFLOW_API_URL` an internal-only network address. The Go API should not be published on the host in Docker.

### Gaps
- No authoritative Next.js documentation was fetched on route handler body size limits.

## Cookie hardening (__Host- prefix, Secure, expiry/rotation)

### Takeaway
Rename the session cookie to `__Host-campusflow_session`, which requires `Secure`, `Path=/` and no `Domain`. This blocks cookie injection and fixation from subdomains. Always set Secure behind TLS, and tie expiry to the API token lifetime.

### Cited Findings
- A `__Host-` cookie cannot be set from another subdomain, cannot have a Domain attribute, must use `Path=/`, and must be Secure. OWASP recommends it together with SameSite. `__Secure-` is weaker. — [OWASP CSRF Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html)
- Rotate the session after login to prevent fixation. — [OWASP CSRF Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html)

### Inferences
- Browsers reject a `__Host-` cookie without Secure, and over plain HTTP. Local dev over http://localhost needs a different name: Chrome and Firefox treat localhost as secure, but this is unverified here. Pick the name based on an environment flag rather than NODE_ENV alone. Docker "production" over plain HTTP would break login.
- Set an explicit `expires`/`maxAge` matching the token TTL, apply idle and absolute timeouts on the API side, delete the cookie on logout and on 401 (the code already does both), and issue a new token on password change.

### Gaps
- The OWASP Session Management Cheat Sheet was not fetched, so recommended timeout values are not cited.

## Dependency / supply chain hygiene for npm

### Takeaway
Pin Next.js to a patched floor, install with `npm ci` from the committed lockfile, run `npm audit` in CI, and automate updates with Dependabot or Renovate (grouping Next/React). The 2025 Shai-Hulud worm, which ran through install scripts, shows why install-time scripts and stolen tokens are the main risk.

### Cited Findings
- Shai-Hulud (Sept 2025 onward) was a multi-wave npm worm. It ran through `preinstall` lifecycle hooks, harvested credentials, and spread using stolen npm tokens and GitHub Actions OIDC trusted-publishing workflows. — [Microsoft Security blog](https://www.microsoft.com/security/blog/chaindrop-supply-chain-compromise); [CISA alert](https://www.cisa.gov/news-events/alerts/2025/09/23/widespread-supply-chain-compromise-impacting-npm-ecosystem)
- Mitigations from these sources: MFA on GitHub and npm, `npm audit`, watching for unexpected releases and workflow changes, and rotating credentials from a clean machine. — [Unit 42](https://unit42.paloaltonetworks.com/npm-supply-chain-attack/); [GitHub blog](https://github.blog/security/supply-chain-security/strengthening-supply-chain-security-preparing-for-the-next-malware-campaign/)

### Inferences
- In CI and the Dockerfile, use `npm ci` (lockfile-exact) and consider `--ignore-scripts`. Check whether `sharp` or other packages need their install scripts; sharp ships prebuilt binaries.
- Run `npm audit --omit=dev --audit-level=high` as a CI gate. Use `overrides` in package.json to force patched transitive versions, for example `"sharp": ">=0.35.5"`.
- Add `.github/dependabot.yml` (ecosystem npm, directory /apps/web, weekly, with a group for next/react/react-dom) plus a github-actions ecosystem entry. Pin Actions to commit SHAs. Renovate's `minimumReleaseAge` (a cooldown for brand-new releases) helps against worm-style malicious releases. Dependabot has a similar cooldown option, but its exact syntax was not verified.
- Change `"next": "^15.0.0"` to `"^15.5.29"`.

### Gaps
- No primary npm or GitHub documentation was fetched for `minimumReleaseAge`, Dependabot cooldown, or npm's 2025–2026 token and trusted-publishing changes.
