/** What this frontend build was stamped with (next.config.ts; deploy.sh for a release). */
export type Build = { version: string; sha: string; builtAt: string };

export const APP_BUILD: Build = {
  version: process.env.NEXT_PUBLIC_APP_VERSION || "unknown",
  sha: process.env.NEXT_PUBLIC_GIT_SHA || "unknown",
  builtAt: process.env.NEXT_PUBLIC_BUILD_TIME || "unknown",
};

/** True when the frontend and the API are different builds: a half-finished deploy. An unknown SHA never counts as a difference. */
export function buildsDiffer(a: Build, b: Build): boolean {
  const known = a.sha !== "unknown" && b.sha !== "unknown";
  return a.version !== b.version || (known && a.sha !== b.sha);
}
