# Go (Gin) API Auth & Security Hardening

## Rate limiting, brute-force/credential-stuffing defense, real client IP

### Takeaway
Keep the per-account counter, but escalate delays exponentially instead of using a hard lockout. Add a per-IP token bucket and let users who are locked out recover through password reset. Read the client IP from proxy headers only when the request comes from a trusted proxy. The BFF calls the API server-side, so the API currently sees the BFF's IP as the client. To fix that, the BFF has to forward the end-user IP over an authenticated channel.

### Cited Findings
- Throttling caps how many guesses an attacker can make. Failure counters should be tied to the account, not the IP, so rotating IPs doesn't evade them. The key settings are the threshold, the observation window and the lockout duration. Exponential lockout (doubling short delays, capped) is an alternative to a fixed duration — [OWASP Authentication CS](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html)
- Attackers can abuse lockout to lock out real users. One mitigation is to let users log in through the forgotten-password flow while locked — [OWASP Authentication CS](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html)
- CAPTCHA is defense in depth, not prevention, because solvers exist. Showing it only after a few failures is friendlier for users — [OWASP Authentication CS](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html)
- Credential stuffing (breached pairs) and password spraying (one password against many accounts) need defenses beyond a per-account counter: breached-password blocking, MFA, and logging and review of failures — [OWASP Authentication CS](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html)
- NIST 800-63B rev 4 requires that consecutive failed attempts be limited to no more than 100, with a successful login resetting the count. Bot detection, increasing delays and risk-based controls are suggested to reduce lockout of real users — [NIST SP 800-63B-4](https://pages.nist.gov/800-63-4/sp800-63b.html)
- Gin `ClientIP()` reads `Engine.RemoteIPHeaders` (default `X-Forwarded-For`, `X-Real-IP`) only when the immediate peer is a trusted proxy. Otherwise it falls back to `Request.RemoteAddr`. Gin has platform constants `PlatformCloudflare` (`CF-Connecting-IP`), `PlatformGoogleAppEngine` and `PlatformFlyIO` — [pkg.go.dev gin](https://pkg.go.dev/github.com/gin-gonic/gin#Engine)

### Inferences
- With `SetTrustedProxies(nil)`, ClientIP is the TCP peer. Behind nginx that is the proxy's IP, and for BFF calls it is the Next.js server's IP. Per-IP limiting would then put every user into one bucket. Recommended setup: `SetTrustedProxies([]string{"<proxy CIDR>"})` limited to the known reverse proxy. For BFF-originated calls, have the BFF set a header such as `X-Client-IP`. The API should accept that header only from the BFF's network address, or only when a shared-secret or mTLS check passes. Otherwise anyone can spoof it.
- Suggested layering: (1) a per-IP token bucket on `/auth/login`, e.g. `golang.org/x/time/rate` in an LRU map keyed by IP for one instance, or `ulule/limiter` / `go-redis/redis_rate` with a Redis store for several replicas; (2) per-account exponential backoff in Postgres instead of a hard lock; (3) a global anomaly alert on the overall failure rate, to catch spraying; (4) always the same generic 401 response, with consistent timing.
- I didn't verify the library versions and maintenance status of ulule/limiter or redis_rate in this pass (see Gaps).

### Gaps
- I didn't fetch current release or maintenance details for ulule/limiter, redis_rate or golang.org/x/time/rate.

## Password hashing and policy

### Takeaway
OWASP now names argon2id as the first choice and treats bcrypt as legacy, with a minimum cost of 10. DefaultCost is 10, which is the floor, so raise the cost to 12 or more if latency allows. Alternatively, migrate to argon2id by rehashing on login. Enforce the 72-byte limit explicitly, set the minimum length per NIST rev 4, add a breached-password check, and drop composition rules and forced rotation.

### Cited Findings
- argon2id minimum: m=19 MiB (19456 KiB), t=2, p=1. Equivalent options are 46 MiB/t=1 and 12 MiB/t=3. Benchmark on the target hardware — [OWASP Password Storage CS](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)
- bcrypt is only for legacy systems where Argon2 and scrypt aren't available. Set the work factor as high as servers allow, minimum 10 — [OWASP Password Storage CS](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)
- bcrypt takes at most 72 bytes, so enforce a 72-byte maximum. OWASP advises against plain pre-hashing because of null-byte truncation and password shucking. If you must pre-hash, use `bcrypt(base64(hmac-sha384(pw, pepper)))` with the pepper kept outside the DB — [OWASP Password Storage CS](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)
- NIST 800-63B-4 rules:
  - Minimum length is 15 characters for single-factor passwords, or 8 when the password is used only inside MFA.
  - Allow at least 64 characters, and accept ASCII, spaces and Unicode, with NFC normalization.
  - Composition rules SHALL NOT be imposed.
  - Periodic rotation is prohibited.
  - New passwords must be checked against a blocklist of breached, common and context-specific values, and the user must be told the reason when one is rejected.

  Source: [NIST SP 800-63B-4](https://pages.nist.gov/800-63-4/sp800-63b.html)
- HIBP Pwned Passwords range API: send the first 5 hex characters of the SHA-1, then match the returned suffixes locally. No API key is needed. The `Add-Padding: true` header pads responses with zero-count entries — [HIBP API v3](https://haveibeenpwned.com/API/v3), [Cloudflare padding post](https://blog.cloudflare.com/pwned-passwords-padding-ft-lava-lamps-and-workers), [Troy Hunt](https://www.troyhunt.com/enhancing-pwned-passwords-privacy-with-padding/)

### Inferences
- Go: `golang.org/x/crypto/bcrypt` returns `ErrPasswordTooLong` for inputs over 72 bytes (since roughly 2022; from memory, not verified here). Even so, validate `len([]byte(pw)) <= 72` up front and return a clear error. If argon2id is adopted, use `golang.org/x/crypto/argon2.IDKey` with a PHC-format string, and rehash on successful login when the stored params are older.
- The MaxBytesReader limit must still cap the password size before hashing, to prevent CPU DoS.
- The HIBP check should fail open, with a timeout, so a network outage doesn't block registration.

### Gaps
- I didn't confirm the exact Go `bcrypt.ErrPasswordTooLong` behaviour against current x/crypto source.

## JWT pitfalls (golang-jwt v5) vs opaque sessions

### Takeaway
Pin the algorithm, require exp, iss and aud, and keep access tokens short-lived. The API already does a revocation lookup in Postgres on every request, so it is effectively stateful. An opaque random session token (store its SHA-256 in the DB) gives the same properties with less attack surface.

### Cited Findings
- Callers are "strongly encouraged" to use `WithValidMethods`. `alg=none` is accepted only with `jwt.UnsafeAllowNoneSignatureType`. `exp` is optional unless you set `WithExpirationRequired()` (v5.1.0+). `WithIssuer`, `WithAudience` and `WithSubject` make those claims mandatory. Use `WithLeeway` for clock skew. HMAC keys should come from `crypto/rand`, not readable strings. The fetched docs showed v5.4.0 and said newer versions exist — [pkg.go.dev golang-jwt/jwt/v5](https://pkg.go.dev/github.com/golang-jwt/jwt/v5)
- Example:
  ```go
  jwt.Parse(s, keyFunc,
    jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
    jwt.WithIssuer("campusflow-api"), jwt.WithAudience("campusflow-web"),
    jwt.WithExpirationRequired(), jwt.WithLeeway(5*time.Second))
  ```
  — [pkg.go.dev golang-jwt/jwt/v5](https://pkg.go.dev/github.com/golang-jwt/jwt/v5)
- OWASP REST guidance:
  - Choose the verification algorithm from config, never from the header.
  - Require iss, aud and exp.
  - Prefer signatures over MACs, because anyone holding a shared MAC key can mint tokens.
  - On logout, denylist the `jti` until it expires.

  Source: [OWASP REST Security CS](https://cheatsheetseries.owasp.org/cheatsheets/REST_Security_Cheat_Sheet.html)

### Inferences
- Key rotation with HMAC: put a `kid` in the header and have keyFunc look it up in a map of active and previous secrets, never using the kid as a file path or SQL value. Accept the old key until the longest-lived token has expired.
- A single service that both issues and verifies tokens is fine with HS256. Move to EdDSA or ES256 only if other services need to verify tokens.
- Because every request already hits Postgres for revocation, opaque tokens are simpler: 32 random bytes in a cookie or bearer token, with the hash stored in the DB. There is no alg or claims surface, and revocation is a single delete. Either way, use short idle and absolute timeouts, and rotate the session on login and on privilege change.

### Gaps
- I didn't check the latest golang-jwt v5.x patch version or its advisories (e.g. GHSA for excessive memory in header parsing, CVE-2025-30204, which I recall was fixed in v5.2.2; not verified in this session).

## Authorization: IDOR/BOLA and RBAC testing

### Takeaway
Route-group role middleware covers function-level authorization (API5). It does not cover object-level authorization (API1). Every handler that loads a record by a client-supplied ID has to check that the caller may act on that specific record, and a table-driven test matrix should enforce this.

### Cited Findings
- BOLA prevention: base authorization on user policies and hierarchy, check access in every function that uses client input to reach a record, prefer random IDs such as GUIDs, and write authorization tests that block deployment when they fail. Comparing the JWT user ID with the path parameter alone is insufficient — [OWASP API1:2023](https://api-security.owasp.org/editions/2023/en/0xa1-broken-object-level-authorization)
- Return 401 for a missing or invalid credential and 403 for an authenticated user without access — [OWASP REST Security CS](https://cheatsheetseries.owasp.org/cheatsheets/REST_Security_Cheat_Sheet.html)

### Inferences
- Pattern: scope repository queries, e.g. `WHERE id=$1 AND (owner_id=$2 OR $role='admin')`. For a resource that exists but is out of scope, return 404 rather than 403 to avoid enumeration.
- Test: build an httptest matrix of (role × endpoint × own/foreign object) → expected status, generated from the router's route list, so that a new route without a matrix entry fails CI.
- Sequential integer IDs make BOLA easier to exploit. UUIDv7 or random IDs help, but they are no substitute for the check.

### Gaps
- None material.

## Gin/Go specifics: body limits, recovery, CORS, headers, CI scanners, CVEs

### Takeaway
Add a global body-size middleware, custom recovery that returns a generic 500, strict CORS (or none, if only the BFF calls the API), and API security headers. Run govulncheck, gosec and staticcheck in CI, and keep Go on the latest patch release, since several 2025–2026 net/http DoS fixes landed there.

### Cited Findings
- API response headers: `Cache-Control: no-store`, `Content-Security-Policy: frame-ancestors 'none'` (and `default-src 'none'`), the correct `Content-Type`, HSTS, `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY` (legacy), `Referrer-Policy: no-referrer` and `Permissions-Policy` — [OWASP REST Security CS](https://cheatsheetseries.owasp.org/cheatsheets/REST_Security_Cheat_Sheet.html)
- Never return stack traces or internals, including on 500s. Log token-validation failures and sanitize logs against injection — [OWASP REST Security CS](https://cheatsheetseries.owasp.org/cheatsheets/REST_Security_Cheat_Sheet.html)
- CVE-2019-25211 (published 2024): a trailing wildcard origin in gin-contrib/cors matched more hosts than intended. Fixed in cors v1.6.0 — [GitLab advisory](https://advisories.gitlab.com/golang/github.com/gin-contrib/cors/CVE-2019-25211/)
- Older Gin core CVEs: CVE-2023-26125 (input validation, fixed v1.9.0) and CVE-2023-29401 (FileAttachment filename) — [NVD](https://nvd.nist.gov/vuln/detail/CVE-2023-26125), [GitLab](https://advisories.gitlab.com/pkg/golang/github.com/gin-gonic/gin/CVE-2023-29401/). Gin v1.11.0 (Sep 2025) and v1.12.0 have no security-labelled fixes that I could find — [Gin releases](https://github.com/gin-gonic/gin/releases)
- Go stdlib fixes:
  - CVE-2025-47910: CrossOriginProtection bypass, fixed in Go 1.25.1 — [Red Hat](https://bugzilla.redhat.com/show_bug.cgi?id=2397528)
  - CVE-2025-58186: unbounded cookie count, now capped at 3000, fixed in Go 1.25.2 — [golang-announce](https://groups.google.com/g/golang-announce/c/4Emdl2iQ_bI)
  - CVE-2025-61728: memory exhaustion from URL-encoded form parsing, fixed in Go 1.25.6 — [golang-announce](https://groups.google.com/g/golang-announce/c/Vd2tYVM8eUc)

  Debian already packages Go 1.25.11 — [Debian changelog](https://tracker.debian.org/media/packages/g/golang-1.25/changelog-1.25.11-1)

### Inferences
- Global body limit middleware: `c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)` applied in `r.Use` before routes. Also set `http.Server.ReadHeaderTimeout` (Slowloris) and `MaxHeaderBytes`.
- Replace `gin.Default()` / `gin.Recovery()` with `gin.CustomRecovery` that logs the panic with a request ID and returns `{"error":"internal error"}`. Run in `gin.ReleaseMode`.
- If the browser talks only to the Next.js BFF, the API needs no CORS. Leave CORS middleware off rather than using `*`. If CORS is needed, use an exact origin list with gin-contrib/cors ≥ v1.6.0.
- CI: `govulncheck ./...` (golang.org/x/vuln, reachability-based), `gosec ./...` and `staticcheck ./...` (or golangci-lint bundling gosec and staticcheck). Pin the `go` toolchain directive to the latest 1.25.x/1.26.x patch.

### Gaps
- I didn't run govulncheck against the repo, and I didn't enumerate the full 2026 Go security releases or Gin GHSA list. Check https://pkg.go.dev/vuln/ and https://github.com/gin-gonic/gin/security/advisories.

## MFA/TOTP for admins; audit log integrity

### Takeaway
Require MFA for admin roles. TOTP is acceptable at AAL2 but is not phishing-resistant, and NIST rev 4 says an AAL2 verifier must offer at least one phishing-resistant option (WebAuthn/passkeys). Make the audit log tamper-evident with append-only permissions and hash chaining.

### Cited Findings
- MFA is the strongest defense against most password attacks — [OWASP Authentication CS](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html)
- Manually entered OTPs are not phishing-resistant. AAL2 verifiers must offer a phishing-resistant option, and WebAuthn/FIDO2 (verifier name binding) is a recognized method — [NIST SP 800-63B-4](https://pages.nist.gov/800-63-4/sp800-63b.html)
- Write audit logs before and after security events — [OWASP REST Security CS](https://cheatsheetseries.owasp.org/cheatsheets/REST_Security_Cheat_Sheet.html)

### Inferences
- Go libraries: `github.com/pquerna/otp` (TOTP, RFC 6238) and `github.com/go-webauthn/webauthn` (passkeys). Not verified in this session.
- TOTP hygiene: store secrets encrypted, reject reuse of a code within its time step, rate-limit verification (6-digit codes can be brute-forced), and issue one-time recovery codes stored hashed.
- Audit integrity:
  - The app's DB role gets INSERT-only on the audit table (no UPDATE or DELETE).
  - Each row stores `hash = SHA256(prev_hash || row_json)`, and the chain head is periodically exported to external WORM storage or logs.
  - Record actor, IP and request ID.

### Gaps
- I found no primary source in this pass for audit-log hash-chaining standards (e.g. OWASP Logging CS was not fetched).
