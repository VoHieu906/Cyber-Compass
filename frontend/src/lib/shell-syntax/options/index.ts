import type { ToolOptions } from "./types";

/**
 * The tools that have option explanations. One file per tool, loaded on demand (a page loads only the
 * tools its shell blocks run). To add a tool: write `tools/<name>.ts` and add a line here.
 */
export const TOOL_LOADERS: Readonly<Record<string, () => Promise<{ default: ToolOptions }>>> = {
  apt: () => import("./tools/apt"),
  "apt-get": () => import("./tools/apt"), // the file holds the apt-get(8) options
  awk: () => import("./tools/awk"),
  cat: () => import("./tools/cat"),
  chmod: () => import("./tools/chmod"),
  chown: () => import("./tools/chown"),
  cp: () => import("./tools/cp"),
  curl: () => import("./tools/curl"),
  df: () => import("./tools/df"),
  dmesg: () => import("./tools/dmesg"),
  docker: () => import("./tools/docker"),
  du: () => import("./tools/du"),
  echo: () => import("./tools/echo"),
  file: () => import("./tools/file"),
  find: () => import("./tools/find"),
  free: () => import("./tools/free"),
  gcc: () => import("./tools/gcc"),
  git: () => import("./tools/git"),
  grep: () => import("./tools/grep"),
  head: () => import("./tools/head"),
  ip: () => import("./tools/ip"),
  iptables: () => import("./tools/iptables"),
  journalctl: () => import("./tools/journalctl"),
  kill: () => import("./tools/kill"),
  ldd: () => import("./tools/ldd"),
  less: () => import("./tools/less"),
  ls: () => import("./tools/ls"),
  lsblk: () => import("./tools/lsblk"),
  lscpu: () => import("./tools/lscpu"),
  mkdir: () => import("./tools/mkdir"),
  mount: () => import("./tools/mount"),
  mv: () => import("./tools/mv"),
  nmap: () => import("./tools/nmap"),
  objdump: () => import("./tools/objdump"),
  openssl: () => import("./tools/openssl"),
  passwd: () => import("./tools/passwd"),
  ping: () => import("./tools/ping"),
  podman: () => import("./tools/podman"),
  ps: () => import("./tools/ps"),
  readelf: () => import("./tools/readelf"),
  rm: () => import("./tools/rm"),
  scp: () => import("./tools/scp"),
  sort: () => import("./tools/sort"),
  ss: () => import("./tools/ss"),
  ssh: () => import("./tools/ssh"),
  "ssh-keygen": () => import("./tools/ssh-keygen"),
  strace: () => import("./tools/strace"),
  sudo: () => import("./tools/sudo"),
  systemctl: () => import("./tools/systemctl"),
  tail: () => import("./tools/tail"),
  tar: () => import("./tools/tar"),
  tcpdump: () => import("./tools/tcpdump"),
  top: () => import("./tools/top"),
  ufw: () => import("./tools/ufw"),
  uname: () => import("./tools/uname"),
  uniq: () => import("./tools/uniq"),
  useradd: () => import("./tools/useradd"),
  usermod: () => import("./tools/usermod"),
  virsh: () => import("./tools/virsh"),
  vmstat: () => import("./tools/vmstat"),
  wget: () => import("./tools/wget"),
};

const loaded = new Map<string, Promise<ToolOptions | undefined>>();

/** Loads the dictionaries of the named tools (those that have one) and returns a lookup over them. */
export async function loadToolOptions(names: readonly string[]): Promise<(tool: string) => ToolOptions | undefined> {
  const got = new Map<string, ToolOptions>();
  await Promise.all(
    names.map(async (n) => {
      const load = Object.hasOwn(TOOL_LOADERS, n) ? TOOL_LOADERS[n] : undefined;
      if (!load) return;
      let p = loaded.get(n);
      if (!p)
        loaded.set(
          n,
          (p = load().then(
            (m) => m.default,
            () => undefined,
          )),
        );
      const d = await p;
      if (d) got.set(n, d);
    }),
  );
  return (n) => got.get(n);
}
