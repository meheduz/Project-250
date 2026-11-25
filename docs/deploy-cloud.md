# Deploying on Supabase, Render and Vercel

This is the hosted alternative to the single-server Docker Compose setup:

| Part | Runs on | Region |
| --- | --- | --- |
| PostgreSQL | Supabase | Singapore (ap-southeast-1) |
| Go API (`services/api`) | Render web service | Singapore |
| Timetable worker (`services/scheduler`) | Render background worker | Singapore |
| Next.js web app (`apps/web`) | Vercel | Singapore (sin1) |

Supabase is used only as the database. CampusFlow keeps its own sign-in
(passwords, JWT sessions, OpenID Connect single sign-on); Supabase Auth, the
Data API and Storage are not used.

The browser only ever talks to the web app. The web app calls the API on
Render over HTTPS and sends a shared secret (`CAMPUSFLOW_PROXY_SECRET`) with
every request; the API refuses anything without it, apart from its health
check.

## 1. Supabase

1. Create a project in **Southeast Asia (Singapore)**. Keep the database
   password somewhere safe.
2. In **Project Settings > API**, turn off the **Data API** (CampusFlow does
   not use it). The roles script also keeps Supabase's `anon` and
   `authenticated` roles away from CampusFlow's tables.
3. Create the CampusFlow roles. Run `scripts/generate-secrets.sh` if
   `secrets/` is empty, then, with the **Session pooler** connection string
   from the project's **Connect** dialog:

   ```sh
   SUPABASE_DB_URL='postgresql://postgres.<ref>:<db password>@aws-0-ap-southeast-1.pooler.supabase.com:5432/postgres?sslmode=require' \
     scripts/supabase-roles.sh
   ```

   This uses `db/supabase/roles.sql`, the Supabase version of
   `db/init/roles.sql`.
4. The connection strings for the three roles use the same pooler host,
   port **5432** (session mode), and the user name `<role>.<project ref>`:

   ```
   postgres://campus_api.<ref>:<secrets/db_api_password>@aws-0-ap-southeast-1.pooler.supabase.com:5432/postgres?sslmode=require
   ```

   Do not use the transaction pooler (port 6543): the migration lock is a
   session-level advisory lock, and pgx caches prepared statements per
   connection. The direct host (`db.<ref>.supabase.co`) is IPv6-only unless
   you buy the IPv4 add-on, and Render connects over IPv4.

Free Supabase projects pause after a week without activity and have no
backups. Use the Pro plan for anything real; it includes daily backups.

## 2. Render

1. **New > Blueprint**, pick the repository; Render reads `render.yaml` and
   creates `campusflow-api` and `campusflow-scheduler`.
2. Fill in the values it asks for:
   - `CAMPUSFLOW_DATABASE_URL` (API): the `campus_api.<ref>` URL.
   - `CAMPUSFLOW_MIGRATOR_DATABASE_URL` (API): the `campus_migrator.<ref>`
     URL. The pre-deploy step runs `campusflow-api migrate` with it.
   - `CAMPUSFLOW_DATABASE_URL` (worker): the `campus_worker.<ref>` URL.
   - `CAMPUSFLOW_TIMEZONE`, e.g. `Asia/Dhaka`.
   - The bootstrap admin email, name and password.
   `CAMPUSFLOW_JWT_SECRET` and `CAMPUSFLOW_PROXY_SECRET` are generated.
3. The worker and the pre-deploy command need a paid instance type; Render's
   free plan has neither.
4. Once deployed, `https://campusflow-api.onrender.com/health` (or the name
   Render gave it) should answer `200`. Any other path answers `403` without
   the proxy secret.

## 3. Vercel

1. Import the repository and set **Root Directory** to `apps/web`.
   `apps/web/vercel.json` pins the functions to Singapore.
2. Environment variables (Production, and Preview if you use it):
   - `CAMPUSFLOW_API_URL`: the Render API address, e.g.
     `https://campusflow-api.onrender.com`.
   - `CAMPUSFLOW_PROXY_SECRET`: copy the value Render generated for the API.
     Mark it **Sensitive**.
   - `CAMPUSFLOW_APP_ORIGIN`: the public address, e.g.
     `https://project-250.vercel.app` or your own domain. CSRF checks and
     `__Host-` secure cookies depend on it.
   - Optional, the "I'm not a robot" check on the login page (Cloudflare
     Turnstile, free, no card): in the Cloudflare dashboard open
     **Turnstile → Add widget**, add your public hostname (and `localhost`
     for local testing), choose **Managed**, then set
     `NEXT_PUBLIC_TURNSTILE_SITE_KEY` (the site key) and
     `TURNSTILE_SECRET_KEY` (the secret key, mark it **Sensitive**). With
     either left empty the check is skipped, so you can deploy first and add
     the keys later. The site key is built into the page, so redeploy after
     changing it.
3. Redeploy after setting them.

Vercel Authentication (Deployment Protection) is on by default for
`*.vercel.app` addresses; turn it off for production, or add a custom
domain, before other people sign in.

## Single sign-on

Set the `CAMPUSFLOW_OIDC_*` variables from `.env.example` on the Render API
service, with `CAMPUSFLOW_OIDC_REDIRECT_URL` set to
`https://<CAMPUSFLOW_APP_ORIGIN host>/api/sso/callback`, and register that
URL with your identity provider.

## What changes compared with Docker Compose

- The API trusts the web app by shared secret instead of by the fixed
  address `172.28.0.10`. Login rate limiting uses the client address the web
  app sends in `X-CampusFlow-Client-IP`, which Vercel takes from its own
  `X-Forwarded-For`.
- Backups are Supabase's, not the `backup` container's.
- TLS is handled by Render and Vercel; there is no Caddy.
