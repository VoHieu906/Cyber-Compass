import { execSync } from "node:child_process";
import { readFileSync } from "node:fs";
import type { NextConfig } from "next";
import createNextIntlPlugin from "next-intl/plugin";

const withNextIntl = createNextIntlPlugin("./src/i18n/request.ts");

// The build stamp shown in the footer and the admin About panel (src/lib/app-version.ts). A release
// image gets NEXT_PUBLIC_APP_VERSION and NEXT_PUBLIC_GIT_SHA from deploy.sh; any other build is
// stamped <VERSION>-dev+<sha> from the repository, like the API's dev builds
// (backend/docker/ldflags.sh), so it is never mistaken for a release. Nothing here fails a build.
function run(command: string): string {
  try {
    return execSync(command, { stdio: ["ignore", "pipe", "ignore"] })
      .toString()
      .trim();
  } catch {
    return "";
  }
}
function readVersionFile(): string {
  try {
    return readFileSync("../VERSION", "utf8").trim();
  } catch {
    return "";
  }
}
const gitSha = process.env.NEXT_PUBLIC_GIT_SHA || run("git rev-parse --short HEAD") || "unknown";
const appVersion = process.env.NEXT_PUBLIC_APP_VERSION || `${readVersionFile() || "unknown"}-dev+${gitSha}`;

const nextConfig: NextConfig = {
  env: {
    NEXT_PUBLIC_APP_VERSION: appVersion,
    NEXT_PUBLIC_GIT_SHA: gitSha,
    NEXT_PUBLIC_BUILD_TIME: new Date().toISOString().replace(/\.\d{3}Z$/, "Z"),
  },
  // Self-contained server bundle for the Docker image (see frontend/Dockerfile).
  output: "standalone",
  // The build type-checks the app only (tsconfig.build.json): tests may read fixtures from backend/, which
  // the web image's build context does not have. The e2e run builds into its own folder so it never
  // shares .next with a developer's `next dev` (playwright.config.ts), with the same check.
  ...(process.env.NEXT_DIST_DIR
    ? { distDir: process.env.NEXT_DIST_DIR, typescript: { tsconfigPath: "tsconfig.e2e.json" } }
    : { typescript: { tsconfigPath: "tsconfig.build.json" } }),
  // Cache Components is off on purpose: every route depends on request cookies
  // (locale, theme, session) and user data is fetched from the Go API.
  // See docs/ARCHITECTURE.md, decision D9.
  poweredByHeader: false,
  async headers() {
    return [
      {
        // Every page except the 3D sandbox, which must be framable by the app and sets its own
        // headers below. The CSP itself is set per request with a nonce (src/proxy.ts, D42).
        source: "/((?!sandbox/).*)",
        headers: [
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "X-Frame-Options", value: "DENY" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=(), payment=(), usb=()" },
          { key: "Cross-Origin-Opener-Policy", value: "same-origin" },
          // Browsers ignore HSTS over plain HTTP, so this is harmless locally and binding in production.
          { key: "Strict-Transport-Security", value: "max-age=31536000; includeSubDomains" },
        ],
      },
      {
        // The reset token is in this page's address: never send it to another site as a referrer.
        source: "/reset-password",
        headers: [{ key: "Referrer-Policy", value: "no-referrer" }],
      },
      {
        // Sandboxed 3D scenes (docs/SANDBOXED_3D.md). These documents only ever load inside
        // <iframe sandbox="allow-scripts">, so they run with an opaque origin. The CSP keeps all
        // network access out, including from the worker that runs scene code (blob workers inherit it).
        source: "/sandbox/:path*",
        headers: [
          {
            key: "Content-Security-Policy",
            value: [
              "default-src 'none'",
              "script-src 'self' 'unsafe-eval'",
              "worker-src blob:",
              "style-src 'self'",
              "img-src blob: data:",
              "connect-src 'none'",
              "form-action 'none'",
              "base-uri 'none'",
              "frame-ancestors 'self'",
              "sandbox allow-scripts",
            ].join("; "),
          },
          { key: "Referrer-Policy", value: "no-referrer" },
          { key: "X-Content-Type-Options", value: "nosniff" },
          // The sandboxed document has an opaque origin, so its own scripts count as cross-origin loads.
          // These are public static files with nothing secret in them.
          { key: "Cross-Origin-Resource-Policy", value: "cross-origin" },
        ],
      },
    ];
  },
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default withNextIntl(nextConfig);
