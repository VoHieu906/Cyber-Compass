import fs from "node:fs";
import { cli } from "./cli";
import { ACCOUNTS_FILE } from "./accounts";

/** Deletes every e2e-*@example.test account, the ones registered through the UI included. */
export default async function globalTeardown() {
  if (process.env.E2E_KEEP_ACCOUNTS) return;
  cli("cybercompass:e2e-course-map", "remove");
  cli("cybercompass:e2e-users", "--purge");
  fs.rmSync(ACCOUNTS_FILE, { force: true });
}
