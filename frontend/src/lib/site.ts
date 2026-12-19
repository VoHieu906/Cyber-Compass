import "server-only";

/**
 * The public address of the app (SITE_URL, server-only, read at runtime), for canonical links and
 * Open Graph URLs. Not the request's Host: behind a CDN that may be the origin's name.
 */
export const siteUrl = () => new URL(process.env.SITE_URL ?? "http://localhost:3000");
