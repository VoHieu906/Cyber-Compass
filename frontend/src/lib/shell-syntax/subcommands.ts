/**
 * Tools whose first bare word is a subcommand (`git commit`, `docker compose up`).
 *
 * To add a tool: add one entry to `DATA` below and nothing else; `subcommands.test.ts`
 * builds one test per entry from this data.
 *  - `first`: `"any"` means the word directly after the tool is a subcommand (an option in
 *    between ends the search: `git -C dir status` marks nothing). A list means the first bare
 *    word after the tool, options skipped, is a subcommand only if it is in the list.
 *  - `globals`: options that may come before the subcommand: `value` ones take the next word
 *    (`kubectl -n kube-system get`; `--name=value` is one word and needs no skipping), `flag`
 *    ones take nothing (`git --no-pager log`). They are skipped; any other option before the
 *    subcommand ends the search for an "any" tool. Options that belong to one subcommand
 *    (`kubectl get -A`) are not global: leave them out.
 *  - `second`: optional second level, keyed by a first-level word. The word directly after
 *    must be in the list; both words get the subcommand role.
 * Tools whose first bare word is not a subcommand (iptables, ss, journalctl) stay out.
 * Never guess: add words only where the tool's own manual defines them. An entry with a URL above
 * it had its global options checked against that page.
 */
export interface SubTool {
  readonly first: "any" | readonly string[];
  readonly second?: ReadonlyMap<string, readonly string[]>;
  readonly globals?: { readonly value: ReadonlySet<string>; readonly flag: ReadonlySet<string> };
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

interface Entry {
  first: string;
  second?: Record<string, string>;
  /** Space-separated option lists, see `globals` above. */
  globals?: { value?: string; flag?: string };
}

const DATA: Record<string, Entry> = {
  // https://git-scm.com/docs/git (checked 2026-12-09)
  // The page writes --git-dir=<path> with "="; git also reads a separate word, so both forms are skipped.
  // --exec-path takes its optional value only with "=", so it is a flag here.
  git: {
    globals: {
      value: "-C -c --git-dir --work-tree --namespace --config-env --attr-source",
      flag: "--no-pager -p --paginate -P --bare --no-replace-objects --no-lazy-fetch --no-optional-locks --no-advice --literal-pathspecs --glob-pathspecs --noglob-pathspecs --icase-pathspecs --exec-path",
    },
    first: "any",
    second: {
      remote: "add remove rm rename show set-url get-url prune update set-head",
      stash: "push pop apply list drop clear show branch create store save",
      submodule: "add init update status sync foreach deinit summary absorbgitdirs",
      worktree: "add list remove prune lock unlock move repair",
      bisect: "start good bad reset skip run log visualize replay",
    },
  },
  // https://docs.docker.com/reference/cli/docker/ (checked 2026-12-09)
  docker: {
    globals: {
      value: "-H --host --context -c -l --log-level --config --tlscacert --tlscert --tlskey",
      flag: "-D --debug --tls --tlsverify",
    },
    first: "any",
    second: CONTAINER_SECOND,
  },
  // https://docs.podman.io/en/latest/markdown/podman.1.html (checked 2026-12-09)
  podman: {
    globals: {
      value:
        "--connection -c --url --identity --root --runroot --log-level --storage-driver --runtime --cgroup-manager --tmpdir --cdi-spec-dir --config --conmon --events-backend --hooks-dir --imagestore --module --network-config-dir --out --runtime-flag --ssh --storage-opt --tls-ca --tls-cert --tls-details --tls-key --volumepath",
      flag: "-r --remote --syslog --transient-store",
    },
    first: "any",
    second: {
      ...CONTAINER_SECOND,
      pod: "create ls rm start stop ps inspect",
      machine: "init start stop ls rm ssh",
    },
  },
  // https://kubernetes.io/docs/reference/kubectl/kubectl/ (checked 2026-12-09)
  // --all-namespaces / -A is per command, not global. --disable-compression is not on the page, so it is not listed.
  kubectl: {
    globals: {
      value:
        "-n --namespace --context --kubeconfig --cluster --user -s --server --token --as --as-group --request-timeout --certificate-authority --client-certificate --client-key --cache-dir --username --password --profile --profile-output --tls-server-name -v --v --log-flush-frequency --log-backtrace-at --log-dir --log-file --log-file-max-size --stderrthreshold --vmodule --default-not-ready-toleration-seconds --default-unreachable-toleration-seconds --azure-container-registry-config --cloud-provider-gce-l7lb-src-cidrs --cloud-provider-gce-lb-src-cidrs",
      flag: "--insecure-skip-tls-verify --warnings-as-errors --match-server-version --one-output --skip-headers --skip-log-headers --add-dir-header --alsologtostderr --logtostderr --version",
    },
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
    globals: {
      value:
        "-n --namespace --kube-context --kubeconfig --kube-apiserver --kube-as-user --kube-as-group --kube-token --kube-ca-file --registry-config --repository-cache --repository-config --burst-limit --kube-tls-server-name",
      flag: "--debug --kube-insecure-skip-tls-verify",
    },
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
    globals: {
      value: "-f --family -n --netns -b --batch",
      flag: "-s --stats -d --details -r --resolve -4 -6 -o --oneline -j --json -p --pretty -c --color",
    },
    first: "address addr a link l route r rule neigh neighbour n netns tunnel tuntap maddr mroute monitor vrf xfrm",
    second: Object.fromEntries(
      "address addr a link l route r rule neigh neighbour n netns".split(" ").map((o) => [o, IP_VERBS]),
    ),
  },
  systemctl: {
    globals: { value: "-H --host -M --machine", flag: "--user --system --no-pager --no-ask-password -q --quiet" },
    first: "any",
  },
  apt: { globals: { value: "-o -c -t", flag: "-y --yes --assume-yes -q -qq -s --simulate" }, first: "any" },
  "apt-get": { globals: { value: "-o -c -t", flag: "-y --yes --assume-yes -q -qq -s --simulate" }, first: "any" },
  dnf: {
    globals: {
      value: "-c --config --releasever --installroot --setopt -x --exclude",
      flag: "-y --assumeyes -q --quiet -C --cacheonly --nogpgcheck --refresh",
    },
    first: "any",
  },
  yum: {
    globals: {
      value: "-c --config --releasever --installroot --setopt -x --exclude",
      flag: "-y --assumeyes -q --quiet -C --cacheonly --nogpgcheck",
    },
    first: "any",
  },
  snap: { first: "any" },
  brew: { first: "any" },
  npm: {
    globals: {
      value: "--prefix --registry --userconfig --workspace -w --loglevel",
      flag: "-g --global --silent --verbose --no-color",
    },
    first: "any",
  },
  yarn: { globals: { value: "--cwd" }, first: "any" },
  pnpm: { globals: { value: "-C --dir -F --filter", flag: "-w --workspace-root" }, first: "any" },
  pip: {
    globals: {
      value:
        "--python --proxy --retries --timeout --exists-action --trusted-host --cert --client-cert --cache-dir --log",
      flag: "-v --verbose -q --quiet --no-cache-dir --disable-pip-version-check --no-color --isolated --require-virtualenv",
    },
    first: "any",
  },
  go: { first: "any" },
  cargo: {
    globals: { value: "-C --color --config -Z", flag: "-v --verbose -q --quiet --frozen --locked --offline" },
    first: "any",
  },
  openssl: { first: "any" },
  aws: {
    globals: {
      value:
        "--profile --region --output --query --endpoint-url --ca-bundle --color --cli-read-timeout --cli-connect-timeout",
      flag: "--debug --no-verify-ssl --no-paginate --no-sign-request",
    },
    first: "any",
  },
  gcloud: {
    globals: {
      value: "--project --account --configuration --format --verbosity --impersonate-service-account --billing-project",
      flag: "--quiet -q",
    },
    first: "any",
  },
  az: { first: "any" },
  nmcli: {
    globals: {
      value: "-f --fields -m --mode -c --colors -w --wait -e --escape",
      flag: "-t --terse -p --pretty -a --ask -s --show-secrets",
    },
    first: "general networking radio connection device agent monitor",
    second: {
      connection: "show up down add modify delete edit reload clone import export monitor load migrate",
      device: "status show connect reapply modify disconnect delete monitor wifi lldp set",
      general: "status hostname permissions logging reload",
      radio: "all wifi wwan",
      networking: "on off connectivity",
    },
  },
  virsh: {
    globals: {
      value: "-c --connect -d --debug -e --escape -k -K -l --log -o --output",
      flag: "-q --quiet -r --readonly -t --timing",
    },
    first: "any",
  },
  ufw: { globals: { flag: "--dry-run" }, first: "any" },
  nft: {
    first: "list add delete flush insert replace create monitor export import describe destroy rename reset get",
    second: Object.fromEntries("list add delete flush insert replace create".split(" ").map((v) => [v, NFT_OBJECTS])),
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
    globals: { value: "-chdir" },
    first: "any",
    second: {
      state: "list show mv rm pull push replace-provider",
      workspace: "list new select show delete",
      providers: "lock mirror schema",
    },
  },
  tmux: { globals: { value: "-c -f -L -S -T", flag: "-2 -C -D -l -N -u -v" }, first: "any" },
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
    {
      first: e.first === "any" ? "any" : w(e.first),
      second: e.second ? level2(e.second) : undefined,
      globals: e.globals
        ? {
            value: new Set(w(e.globals.value ?? "").filter(Boolean)),
            flag: new Set(w(e.globals.flag ?? "").filter(Boolean)),
          }
        : undefined,
    },
  ]),
);
