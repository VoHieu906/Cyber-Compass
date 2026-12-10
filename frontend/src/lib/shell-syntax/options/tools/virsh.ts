import { o, tool } from "../types";

// https://libvirt.org/manpages/virsh.html (read 2026-12-09). The page describes a command's options inside its prose, not one
// paragraph per option, so each sentence is the page's own sentence about that option (several options may share one).
// `-v --version[=short]` and `-V --version=long` are two options of the page; `-V` is a flag here.
// Not listed: -o --output (the tokenizer lists it, the page does not show it).

const SHARED_DOMAIN_STATE =
  "--state-running for running domains, --state-paused for paused domains, --state-shutoff for turned off domains and --state-other for all other states as a fallback.";
const SHARED_NET_FILTER =
  "You may also want to filter the returned networks by --persistent to list the persistent ones, --transient to list the transient ones, --autostart to list the ones with autostart enabled, and --no-autostart to list the ones with autostart disabled.";
const NET_ALL =
  "Returns the list of active networks, if --all is specified this will also include defined but inactive networks, if --inactive is specified only the inactive ones will be listed.";
const MODE =
  "To specify an alternative method, the --mode parameter can specify a comma separated list which includes acpi, agent, initctl, signal and paravirt.";
const VALIDATE =
  "Optionally, the format of the input XML file can be validated against an internal RNG schema with --validate (identical to using virt-xml-validate(1) tool).";
const CONFIG_LIVE = "If --live is specified, the guest domain must be active, and the change takes place immediately.";

const LIST = [
  o("--inactive", "To list inactive domains specify --inactive or --all to list both active and inactive domains."),
  o("--all", "To list inactive domains specify --inactive or --all to list both active and inactive domains."),
  o(
    "--managed-save",
    "If --managed-save is specified, then domains that have managed save state (only possible if they are in the shut off state, so you need to specify --inactive or --all to actually list them) will instead show as saved in the listing.",
  ),
  o("--title", "If --title is specified, then the short domain description (title) is printed in an extra column."),
  o("--table", "Flag --table specifies that the legacy table-formatted output should be used."),
  o("--name", "If --name is specified, domain names are printed instead of the table formatted one per line."),
  o("--id", "If --id is specified then domain's ID's are printed indead of names."),
  o("--uuid", "If --uuid is specified domain's UUID's are printed instead of names."),
  o("--persistent", "Flag --persistent is used to include persistent guests in the returned list."),
  o("--transient", "To include transient guests specify --transient."),
  o("--with-managed-save", "To list domains having a managed save image specify flag --with-managed-save."),
  o("--without-managed-save", "For domains that don't have a managed save image specify --without-managed-save."),
  o("--autostart", "To list autostarting domains use the flag --autostart."),
  o("--no-autostart", "To list domains with this feature disabled use --no-autostart."),
  o(
    "--with-snapshot",
    "Domains that have snapshot images can be listed using flag --with-snapshot, domains without a snapshot --without-snapshot.",
  ),
  o("--state-running", SHARED_DOMAIN_STATE),
  o("--state-paused", SHARED_DOMAIN_STATE),
  o("--state-shutoff", SHARED_DOMAIN_STATE),
  o("--state-other", SHARED_DOMAIN_STATE),
];

const START = [
  o("--console", "If --console is requested, attach to the console after creation."),
  o(
    "--paused",
    "The domain will be paused if the --paused option is used and supported by the driver; otherwise it will be running.",
  ),
  o(
    "--autodestroy",
    "If --autodestroy is requested, then the guest will be automatically destroyed when virsh closes its connection to libvirt, or otherwise exits.",
  ),
  o(
    "--bypass-cache",
    "If --bypass-cache is specified, and managedsave state exists, the restore will avoid the file system cache, although this may slow down the operation.",
  ),
  o("--force-boot", "If --force-boot is specified, then any managedsave state is discarded and a fresh boot occurs."),
  o(
    "--pass-fds",
    "If --pass-fds is specified, the argument is a comma separated list of open file descriptors which should be pass on into the guest.",
    "value",
  ),
  o(
    "--reset-nvram",
    "If --reset-nvram is specified, any existing NVRAM/varstore file will be deleted and re-initialized from its pristine template.",
  ),
];

const CREATE = [
  o("--console", "If --console is requested, attach to the console after creation."),
  o(
    "--paused",
    "The domain will be paused if the --paused option is used and supported by the driver; otherwise it will be running.",
  ),
  o(
    "--autodestroy",
    "If --autodestroy is requested, then the guest will be automatically destroyed when virsh closes its connection to libvirt, or otherwise exits.",
  ),
  o(
    "--pass-fds",
    "If --pass-fds is specified, the argument is a comma separated list of open file descriptors which should be pass on into the guest.",
    "value",
  ),
  o(
    "--reset-nvram",
    "If --reset-nvram is specified, any existing NVRAM/varstore file will be deleted and re-initialized from its pristine template.",
  ),
];

const SHUTDOWN = [o("--mode", MODE, "value")];

const DESTROY = [
  o(
    "--graceful",
    "If --graceful is specified, don't resort to extreme measures (e.g. SIGKILL) when the guest doesn't stop after a reasonable timeout; return an error instead.",
  ),
  o("--remove-logs", "If --remove-logs is specified, remove per domain log files."),
];

const DEFINE = [o("--validate", VALIDATE)];

const UNDEFINE = [
  o(
    "--managed-save",
    "The --managed-save flag guarantees that any managed save image (see the managedsave command) is also cleaned up.",
  ),
  o(
    "--snapshots-metadata",
    "The --snapshots-metadata flag guarantees that any snapshots (see the snapshot-list command) are also cleaned up when undefining an inactive domain.",
  ),
  o(
    "--checkpoints-metadata",
    "The --checkpoints-metadata flag guarantees that any checkpoints (see the checkpoint-list command) are also cleaned up when undefining an inactive domain.",
  ),
  o(
    "--nvram",
    "The --nvram and --keep-nvram flags specify whether to delete or keep the NVRAM (/domain/os/nvram/) or varstore (/domain/os/varstore) file respectively.",
  ),
  o(
    "--keep-nvram",
    "The --nvram and --keep-nvram flags specify whether to delete or keep the NVRAM (/domain/os/nvram/) or varstore (/domain/os/varstore) file respectively.",
  ),
  o(
    "--storage",
    "The --storage flag takes a parameter volumes, which is a comma separated list of volume target names or source paths of storage volumes to be removed along with the undefined domain.",
    "value",
  ),
  o(
    "--remove-all-storage",
    "The --remove-all-storage flag specifies that all of the domain's storage volumes should be deleted as if they were specified via --storage.",
  ),
  o("--wipe-storage", "The flag --wipe-storage specifies that the storage volumes should be wiped before removal."),
];

const CONSOLE = [
  o(
    "--safe",
    "If the flag --safe is specified, the connection is only attempted if the driver supports safe console handling.",
  ),
  o(
    "--force",
    "Optionally the --force flag may be specified, requesting to disconnect any existing sessions, such as in a case of a broken connection.",
  ),
  o("--resume", "If the flag --resume is specified then the guest is resumed after connecting to the console."),
];

const AUTOSTART = [
  o("--once", "The --once option configures the domain to be started on the next boot of the host."),
  o("--disable", "The option --disable disables the corresponding autostarting."),
];

const DOMSTATE = [o("--reason", "--reason tells virsh to also print reason for the state.")];

const DUMPXML = [
  o(
    "--inactive",
    "--inactive tells virsh to dump domain configuration that will be used on next start of the domain as opposed to the current domain configuration.",
  ),
  o("--security-info", "Using --security-info will also include security sensitive information in the XML dump."),
  o("--update-cpu", "--update-cpu updates domain CPU requirements according to host CPU."),
  o(
    "--migratable",
    "With --migratable one can request an XML that is suitable for migrations, i.e., compatible with older libvirt releases and possibly amended with internal run-time options.",
  ),
  o(
    "--xpath",
    "If the --xpath argument provides an XPath expression, it will be evaluated against the output XML and only those matching nodes will be printed.",
    "value",
  ),
  o(
    "--wrap",
    "The default behaviour is to print each matching node as a standalone document, however, for ease of additional processing, the --wrap argument will cause the matching node to be wrapped in a common root node.",
  ),
];

const SETMEM = [
  o("--live", "If --live is specified, perform a memory balloon of a running guest."),
  o("--config", "If --config is specified, affect the next start of a persistent guest."),
  o(
    "--current",
    "If --current is specified, it is equivalent to either --live or --config, depending on the current state of the guest.",
  ),
];

const SETVCPUS = [
  o(
    "--config",
    "If the --config flag is specified, the change is made to the stored XML configuration for the guest domain, and will only take effect when the guest domain is next started.",
  ),
  o("--live", CONFIG_LIVE),
  o(
    "--current",
    "If --current is specified, it is equivalent to either --live or --config, depending on the current state of the guest.",
  ),
  o(
    "--maximum",
    "The --maximum flag controls the maximum number of virtual cpus that can be hot-plugged the next time the domain is booted.",
  ),
  o("--guest", "If --guest is specified, then the count of cpus is modified in the guest instead of the hypervisor."),
  o("--async", "If --async is specified, live vCPU unplug requests are fired without waiting for the guest to comply."),
  o(
    "--hotpluggable",
    "To allow adding vcpus to persistent definitions that can be later hotunplugged after the domain is booted it is necessary to specify the --hotpluggable flag.",
  ),
];

const DOMBLKLIST = [
  o(
    "--inactive",
    "If --inactive is specified, query the block devices that will be used on the next boot, rather than those currently in use by a running domain.",
  ),
  o("--details", "If --details is specified, disk type and device value will also be printed."),
];

const DOMIFADDR = [
  o(
    "--full",
    'If --full is specified, the interface name and MAC address is always displayed when the interface has multiple IP addresses or aliases; otherwise, only the interface name and MAC address is displayed for the first name and MAC address with "-" for the others using the same name and MAC address.',
  ),
  o(
    "--source",
    "The --source argument specifies what data source to use for the addresses, currently 'lease' to read DHCP leases, 'agent' to query the guest OS via an agent, or 'arp' to get IP from host's arp tables.",
    "value",
  ),
];

const VCPUINFO = [o("--pretty", "With --pretty, cpu affinities are shown as ranges.")];

const NET_LIST = [
  o("--all", NET_ALL),
  o("--inactive", NET_ALL),
  o("--table", "Flag --table specifies that the legacy table-formatted output should be used."),
  o("--name", "If --name is specified, network names are printed instead of the table formatted one per line."),
  o("--uuid", "If --uuid is specified network's UUID's are printed instead of names."),
  o("--persistent", SHARED_NET_FILTER),
  o("--transient", SHARED_NET_FILTER),
  o("--autostart", SHARED_NET_FILTER),
  o("--no-autostart", SHARED_NET_FILTER),
  o("--title", "If --title is specified, then the short network description (title) is printed in an extra column."),
];

const NET_AUTOSTART = [o("--disable", "The --disable option disable autostarting.")];

const URL = "https://libvirt.org/manpages/virsh.html";

export default tool(
  "virsh",
  URL,
  [
    o(
      "-c --connect",
      "Connect to the specified URI, as if by the connect command, instead of the default connection.",
      "value",
    ),
    o("-d --debug", "Enable debug messages at integer LEVEL and above.", "value"),
    o("-e --escape", "Set alternative escape sequence for console command.", "value"),
    o("-h --help", "Ignore all other arguments, and behave as if the help command were given instead."),
    o(
      "-k --keepalive-interval",
      "Set an INTERVAL (in seconds) for sending keepalive messages to check whether connection to the server is still alive.",
      "value",
    ),
    o(
      "-K --keepalive-count",
      "Set a number of times keepalive message can be sent without getting an answer from the server without marking the connection dead.",
      "value",
    ),
    o("-l --log", "Output logging details to FILE.", "value"),
    o("-q --quiet", "Avoid extra informational messages."),
    o("-r --readonly", "Make the initial connection read-only, as if by the --readonly option of the connect command."),
    o("-t --timing", "Output elapsed time information for each command."),
    o(
      "--no-pkttyagent",
      "Do not register pkttyagent as authentication agent with the polkit system daemon, even if virsh has been started from a terminal.",
    ),
    o(
      "-v --version",
      "Ignore all other arguments, and prints the version of the libvirt library virsh is coming from",
      "optional",
    ),
    o(
      "-V",
      "Ignore all other arguments, and prints the version of the libvirt library virsh is coming from and which options and driver are compiled in.",
    ),
  ],
  {
    sub: {
      list: LIST,
      start: START,
      create: CREATE,
      shutdown: SHUTDOWN,
      reboot: SHUTDOWN,
      destroy: DESTROY,
      define: DEFINE,
      undefine: UNDEFINE,
      console: CONSOLE,
      autostart: AUTOSTART,
      domstate: DOMSTATE,
      dumpxml: DUMPXML,
      setmem: SETMEM,
      setvcpus: SETVCPUS,
      domblklist: DOMBLKLIST,
      domifaddr: DOMIFADDR,
      vcpuinfo: VCPUINFO,
      "net-list": NET_LIST,
      "net-autostart": NET_AUTOSTART,
    },
    subUrl: Object.fromEntries(
      "list start create shutdown reboot destroy define undefine console autostart domstate dumpxml setmem setvcpus domblklist domifaddr vcpuinfo net-list net-autostart"
        .split(" ")
        .map((k) => [k, `${URL}#${k}`]),
    ),
  },
);
