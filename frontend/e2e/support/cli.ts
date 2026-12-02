import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

/**
 * Runs a backend command in the API container: `docker compose exec -T api cybercompass …` from the
 * repository root. E2E_BACKEND_CLI replaces the prefix when the API runs elsewhere (space
 * separated, for example "go run ./cmd/cybercompass" from backend/).
 */
export function cli(...args: string[]): string {
  const prefix = process.env.E2E_BACKEND_CLI?.split(" ").filter(Boolean) ?? [
    "docker",
    "compose",
    "exec",
    "-T",
    "api",
    "cybercompass",
  ];
  const [command, ...rest] = prefix;
  return execFileSync(executable(command), [...rest, ...args], {
    cwd: path.resolve(__dirname, "../../.."),
    env: { ...process.env, PATH: dockerPath() },
    encoding: "utf8",
    stdio: ["ignore", "pipe", "pipe"],
  });
}

/** The last JSON line of a command's output. */
export function cliJson<T>(...args: string[]): T {
  const line = cli(...args)
    .trim()
    .split(/\r?\n/)
    .reverse()
    .find((l) => l.startsWith("{"));
  if (!line) throw new Error(`cybercompass ${args.join(" ")} printed no JSON`);
  return JSON.parse(line) as T;
}

// Without a shell, Windows needs the .exe name (and Docker Desktop may not be on PATH).
function executable(command: string): string {
  return process.platform === "win32" && !command.endsWith(".exe") ? `${command}.exe` : command;
}

function dockerPath(): string {
  const current = process.env.PATH ?? "";
  if (process.platform !== "win32" || !process.env.LOCALAPPDATA) return current;
  const desktop = path.join(process.env.LOCALAPPDATA, "Programs", "DockerDesktop", "resources", "bin");
  return fs.existsSync(desktop) ? `${desktop}${path.delimiter}${current}` : current;
}

/**
 * Clears the stored rate limit windows (local and testing only). The suite shares one client
 * address, so a spec that logs in many times starts from an empty window; no limit is loosened.
 */
export function clearLimits(): void {
  cli("cybercompass:e2e-users", "--clear-limits");
}
