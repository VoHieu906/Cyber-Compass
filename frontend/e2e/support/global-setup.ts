import fs from "node:fs";
import path from "node:path";
import { cli, cliJson } from "./cli";
import { ACCOUNTS_FILE, SESSIONS_DIR, type Accounts } from "./accounts";

/**
 * Purges what an interrupted run left, then makes this run's throwaway accounts. The test course
 * map (F3, `cybercompass:e2e-course-map`) returns with the course map in Phase 3.
 */
export default async function globalSetup() {
  cli("cybercompass:e2e-users", "--purge");
  const accounts = cliJson<Accounts>("cybercompass:e2e-users", "--learners=15", "--admins=5");
  fs.mkdirSync(path.dirname(ACCOUNTS_FILE), { recursive: true });
  fs.writeFileSync(ACCOUNTS_FILE, JSON.stringify(accounts));
  fs.rmSync(SESSIONS_DIR, { recursive: true, force: true });
  fs.mkdirSync(SESSIONS_DIR, { recursive: true });
}
