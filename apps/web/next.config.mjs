const dev = process.env.NODE_ENV !== "production";

// Everything the browser loads comes from this origin, except Cloudflare
// Turnstile (the login page's "I'm not a robot" check), whose script and
// iframe come from challenges.cloudflare.com; the page talks to the
// API only through this app's /api routes. Next.js injects inline bootstrap
// scripts, so script-src needs 'unsafe-inline' unless nonces are added.
const turnstile = "https://challenges.cloudflare.com";
const csp = [
  "default-src 'self'",
  `script-src 'self' 'unsafe-inline'${dev ? " 'unsafe-eval'" : ""} ${turnstile}`,
  `frame-src ${turnstile}`,
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data: blob:",
  "font-src 'self' data:",
  `connect-src 'self' ${turnstile}${dev ? " ws:" : ""}`,
  "frame-ancestors 'none'",
  "base-uri 'self'",
  "form-action 'self'",
  "object-src 'none'",
].join("; ");

const securityHeaders = [
  { key: "Content-Security-Policy", value: csp },
  { key: "X-Content-Type-Options", value: "nosniff" },
  { key: "X-Frame-Options", value: "DENY" },
  { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
  { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=()" },
  ...(dev ? [] : [{ key: "Strict-Transport-Security", value: "max-age=63072000; includeSubDomains" }]),
];

/** @type {import('next').NextConfig} */
const nextConfig = {
  // Produces .next/standalone, a minimal server for the Docker image.
  output: "standalone",
  poweredByHeader: false,
  // next/image is not used; turning the optimizer off removes its endpoint
  // and its image-processing attack surface.
  images: { unoptimized: true },
  async headers() {
    return [{ source: "/:path*", headers: securityHeaders }];
  },
};

export default nextConfig;
