/**
 * Reads mail the API's worker sent to Mailpit (the local mail catcher, `docker compose` service
 * `mailpit`, UI and API on port 8025). E2E_MAILPIT_URL replaces the address when it runs elsewhere.
 */
const MAILPIT = process.env.E2E_MAILPIT_URL ?? "http://localhost:8025";

export type Mail = { subject: string; text: string; html: string };

async function json<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${MAILPIT}${path}`, init);
  if (!response.ok) throw new Error(`Mailpit ${path}: ${response.status}`);
  return (await response.json()) as T;
}

/** Deletes the mail already sent to an address, so a test only sees its own. */
export async function clearMail(to: string) {
  await fetch(`${MAILPIT}/api/v1/search?query=${encodeURIComponent(`to:${to}`)}`, { method: "DELETE" });
}

/** Waits for the first mail to an address (the worker sends it a moment after the request). */
export async function waitForMail(to: string, timeoutMs = 30_000): Promise<Mail> {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const found = await json<{ messages: { ID: string }[] }>(`/api/v1/search?query=${encodeURIComponent(`to:${to}`)}`);
    if (found.messages.length > 0) {
      const m = await json<{ Subject: string; Text: string; HTML: string }>(`/api/v1/message/${found.messages[0].ID}`);
      return { subject: m.Subject, text: m.Text, html: m.HTML };
    }
    await new Promise((r) => setTimeout(r, 500));
  }
  throw new Error(`No mail to ${to} after ${timeoutMs} ms`);
}

/** The first link of a mail that points at a path of the app, as a path with its query. */
export function linkTo(mail: Mail, path: string): string {
  const match = mail.text.match(new RegExp(`https?://\\S+${path.replace(/\//g, "\\/")}\\?\\S+`));
  if (!match) throw new Error(`No ${path} link in the mail:\n${mail.text}`);
  // The link's origin is the API's FRONTEND_URL (the developer's :3000; Go's reset_test checks it),
  // while the suite may serve its own build elsewhere (:3100): open the path on the suite's server.
  const link = new URL(match[0]);
  return link.pathname + link.search;
}
