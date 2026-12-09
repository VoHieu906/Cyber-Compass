/**
 * Tools whose first bare word is a subcommand (`git commit`, `docker compose up`).
 *
 * To add a tool: add one entry to `DATA` below and nothing else; `subcommands.test.ts`
 * builds one test per entry from this data.
 *  - `first`: `"any"` means the word directly after the tool is a subcommand (an option in
 *    between ends the search: `git -C dir status` marks nothing). A list means the first bare
 *    word after the tool, options skipped, is a subcommand only if it is in the list.
 *  - `second`: optional second level, keyed by a first-level word. The word directly after
 *    must be in the list; both words get the subcommand role.
 * Tools whose first bare word is not a subcommand (iptables, ss, journalctl) stay out.
 * Never guess: add words only where the tool's own manual defines them.
 */
export interface SubTool {
  readonly first: "any" | readonly string[];
  readonly second?: ReadonlyMap<string, readonly string[]>;
}

const w = (s: string): readonly string[] => s.split(" ");
const level2 = (o: Record<string, string>): ReadonlyMap<string, readonly string[]> =>
  new Map(Object.entries(o).map(([k, v]) => [k, w(v)]));

const CONTAINER_SECOND = {
  compose:
    "up down ps logs build pull push exec run restart stop start config ls rm create kill pause unpause top events port images cp",
  container:
    "ls ps run exec rm stop start restart logs inspect prune create kill pause unpause top stats cp diff port rename update wait attach commit export",
  image: "ls pull push rm build prune inspect tag history save load import",
  network: "ls create rm inspect connect disconnect prune",
  volume: "ls create rm inspect prune",
  system: "df info prune events",
};

const IP_VERBS = "show list add del delete flush change replace set get exec identify";
const NFT_OBJECTS = "table tables chain chains rule ruleset set sets map maps element counter counters quota flowtable";
const GH_PR = "create list view checkout merge close status diff comment edit reopen ready review";

const DATA: Record<string, { first: string; second?: Record<string, string> }> = {
  git: {
    first: "any",
    second: {
      remote: "add remove rm rename show set-url get-url prune update set-head",
      stash: "push pop apply list drop clear show branch create store save",
      submodule: "add init update status sync foreach deinit summary absorbgitdirs",
      worktree: "add list remove prune lock unlock move repair",
      bisect: "start good bad reset skip run log visualize replay",
    },
  },
  docker: { first: "any", second: CONTAINER_SECOND },
  podman: {
    first: "any",
    second: {
      ...CONTAINER_SECOND,
      pod: "create ls rm start stop ps inspect",
      machine: "init start stop ls rm ssh",
    },
  },
  kubectl: {
    first: "any",
    second: {
      config:
        "view use-context get-contexts current-context set-context set-cluster set-credentials delete-context delete-cluster delete-user rename-context set unset get-clusters get-users",
      rollout: "status history undo restart pause resume",
      auth: "can-i whoami reconcile",
      top: "pod node",
    },
  },
  helm: {
    first: "any",
    second: {
      repo: "add list update remove index",
      plugin: "install list update uninstall",
      dependency: "build list update",
      registry: "login logout",
      show: "all chart crds readme values",
      get: "all hooks manifest notes values metadata",
    },
  },
  ip: {
    first: "address addr a link l route r rule neigh neighbour n netns tunnel tuntap maddr mroute monitor vrf xfrm",
    second: Object.fromEntries(
      "address addr a link l route r rule neigh neighbour n netns".split(" ").map((o) => [o, IP_VERBS]),
    ),
  },
  systemctl: { first: "any" },
  apt: { first: "any" },
  "apt-get": { first: "any" },
  dnf: { first: "any" },
  yum: { first: "any" },
  snap: { first: "any" },
  brew: { first: "any" },
  npm: { first: "any" },
  yarn: { first: "any" },
  pnpm: { first: "any" },
  pip: { first: "any" },
  go: { first: "any" },
  cargo: { first: "any" },
  openssl: { first: "any" },
  aws: { first: "any" },
  gcloud: { first: "any" },
  az: { first: "any" },
  nmcli: {
    first: "general networking radio connection device agent monitor",
    second: {
      connection: "show up down add modify delete edit reload clone import export monitor load migrate",
      device: "status show connect reapply modify disconnect delete monitor wifi lldp set",
      general: "status hostname permissions logging reload",
      radio: "all wifi wwan",
      networking: "on off connectivity",
    },
  },
  virsh: { first: "any" },
  ufw: { first: "any" },
  nft: {
    first: "list add delete flush insert replace create monitor export import describe destroy rename reset get",
    second: Object.fromEntries(
      "list add delete flush insert replace create".split(" ").map((v) => [v, NFT_OBJECTS]),
    ),
  },
  gh: {
    first: "any",
    second: {
      pr: GH_PR,
      issue: "create list view close edit comment reopen status delete develop transfer",
      repo: "clone create fork view list delete edit archive sync",
      auth: "login logout status refresh setup-git token",
      run: "list view watch rerun cancel download delete",
      workflow: "list view run enable disable",
      release: "list view create delete download upload edit",
      gist: "create list view edit delete clone rename",
    },
  },
  terraform: {
    first: "any",
    second: {
      state: "list show mv rm pull push replace-provider",
      workspace: "list new select show delete",
      providers: "lock mirror schema",
    },
  },
  tmux: { first: "any" },
  netsh: {
    first: "advfirewall interface wlan winsock http lan dhcpclient routing trace",
    second: {
      advfirewall: "firewall show set reset export import",
      interface: "ip ipv4 ipv6 show set add delete portproxy tcp",
      wlan: "show connect disconnect add delete export set",
      winsock: "show reset",
    },
  },
};

export const SUBCOMMAND_TOOLS: ReadonlyMap<string, SubTool> = new Map(
  Object.entries(DATA).map(([tool, e]) => [
    tool,
    { first: e.first === "any" ? "any" : w(e.first), second: e.second ? level2(e.second) : undefined },
  ]),
);
