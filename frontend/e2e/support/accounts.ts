import fs from "node:fs";
import path from "node:path";

export const ACCOUNTS_FILE = path.resolve(__dirname, "../.auth/accounts.json");
/** Saved sessions per account (support/test.ts `signIn`), cleared by global-setup. */
export const SESSIONS_DIR = path.resolve(__dirname, "../.auth/sessions");

/** Written by global-setup: one password for every throwaway account of the run. */
export type Accounts = { password: string; learners: string[]; admins: string[] };

/** Fixed roles, so specs running side by side never share an account (or its rate limits). */
export const LEARNER = {
  auth: 0,
  labs: 1,
  search: 2,
  phone: 3,
  security: 4,
  perf: 5,
  sweep: 6,
  sweep2: 7,
  uploads: 8,
  compass: 9,
  compass2: 10,
  courseMap: 11,
  evidence: 12,
  incident: 13,
  account: 14,
  reset: 15,
  lesson: 16,
  roadmap: 17,
  shell: 18,
  assessmentOptions: 19,
  uiPolish: 20,
  nodePopover: 21,
  publishCourse: 22,
  cliLabs: 23,
  cliLabs2: 24,
  officeLab: 25,
  tunnelLab: 26,
  failoverLab: 27,
} as const;

export type Account = { email: string; password: string };

/**
 * "admin" is shared by the admin, blog, security, performance and sweep specs; "mapAdmin" is a
 * second admin for the course map suggestions spec and "packagesAdmin" a third for the content
 * packages spec and "labsAdmin" a fourth for the lab management spec and "labPackagesAdmin" a fifth for the lab packages spec and "courseAdmin" a sixth for the course admin spec and "zoomAdmin" a seventh for the zoom block spec and "bulkAdmin" an eighth for the lessons bulk spec and "publishAdmin" a ninth for the publish course spec, because the admin rate limit (120 a minute)
 * is per user and the specs run in parallel. Never raise the limit for tests.
 */
export function account(
  role:
    | keyof typeof LEARNER
    | "admin"
    | "mapAdmin"
    | "packagesAdmin"
    | "labsAdmin"
    | "labPackagesAdmin"
    | "courseAdmin"
    | "zoomAdmin"
    | "bulkAdmin"
    | "publishAdmin",
): Account {
  const accounts = JSON.parse(fs.readFileSync(ACCOUNTS_FILE, "utf8")) as Accounts;
  const email =
    role === "admin"
      ? accounts.admins[0]
      : role === "mapAdmin"
        ? accounts.admins[1]
        : role === "packagesAdmin"
          ? accounts.admins[2]
          : role === "labsAdmin"
            ? accounts.admins[3]
            : role === "labPackagesAdmin"
              ? accounts.admins[4]
              : role === "courseAdmin"
                ? accounts.admins[5]
                : role === "zoomAdmin"
                  ? accounts.admins[6]
                  : role === "bulkAdmin"
                    ? accounts.admins[7]
                    : role === "publishAdmin"
                      ? accounts.admins[8]
                      : accounts.learners[LEARNER[role]];
  return { email, password: accounts.password };
}
