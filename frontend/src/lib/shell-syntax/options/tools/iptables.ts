import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/iptables/iptables.8.en.html (iptables 1.8.9, read 2026-12-09)
// and, for the match options, https://manpages.debian.org/bookworm/iptables/iptables-extensions.8.en.html.
// The first word after iptables is not a subcommand, so there is no `sub`: the commands (-A, -I, -D, -L, ...) are options.
// The page says --dport, --sport, --syn and --tcp-flags are options of the tcp match ("These extensions can be used if
// `--protocol tcp' is specified"); --state belongs to the state match and --ctstate to conntrack (-m state, -m conntrack).
export default tool(
  "man iptables",
  "https://manpages.debian.org/bookworm/iptables/iptables.8.en.html",
  [
    o("-t --table", "This option specifies the packet matching table which the command should operate on", "value"),
    o("-A --append", "Append one or more rules to the end of the selected chain", "value"),
    o("-C --check", "Check whether a rule matching the specification does exist in the selected chain", "value"),
    o("-D --delete", "Delete one or more rules from the selected chain", "value"),
    o("-I --insert", "Insert one or more rules in the selected chain as the given rule number", "value"),
    o("-R --replace", "Replace a rule in the selected chain", "value"),
    o("-L --list", "List all rules in the selected chain"),
    o("-S --list-rules", "Print all rules in the selected chain"),
    o("-F --flush", "Flush the selected chain (all the chains in the table if none is given)"),
    o(
      "-Z --zero",
      "Zero the packet and byte counters in all chains, or only the given chain, or only the given rule in a chain",
    ),
    o("-N --new-chain", "Create a new user-defined chain by the given name", "value"),
    o("-X --delete-chain", "Delete the chain specified"),
    o("-P --policy", "Set the policy for the built-in (non-user-defined) chain to the given target", "value"),
    o("-E --rename-chain", "Rename the user specified chain to the user supplied name", "value"),
    o("-p --protocol", "The protocol of the rule or of the packet to check", "value"),
    o("-s --source", "Source specification", "value"),
    o("-d --destination", "Destination specification", "value"),
    o(
      "-m --match",
      "Specifies a match to use, that is, an extension module that tests for a specific property",
      "value",
    ),
    o("-j --jump", "This specifies the target of the rule; i.e., what to do if the packet matches it", "value"),
    o("-g --goto", "This specifies that the processing should continue in a user specified chain", "value"),
    o(
      "-i --in-interface",
      "Name of an interface via which a packet was received (only for packets entering the INPUT, FORWARD and PREROUTING chains)",
      "value",
    ),
    o(
      "-o --out-interface",
      "Name of an interface via which a packet is going to be sent (for packets entering the FORWARD, OUTPUT and POSTROUTING chains)",
      "value",
    ),
    o(
      "-f --fragment",
      "This means that the rule only refers to second and further IPv4 fragments of fragmented packets",
    ),
    o("-v --verbose", "Verbose output"),
    o("-V --version", "Show program version and the kernel API used"),
    o("-w --wait", "Wait for the xtables lock"),
    o("-n --numeric", "Numeric output"),
    o("-x --exact", "Expand numbers"),
    o(
      "--line-numbers",
      "When listing rules, add line numbers to the beginning of each rule, corresponding to that rule's position in the chain",
    ),
    o("--source-port --sport", "Source port or port range specification", "value"),
    o("--destination-port --dport", "Destination port or port range specification", "value"),
    o("--source-ports --sports", "Match if the source port is one of the given ports", "value"),
    o("--destination-ports --dports", "Match if the destination port is one of the given ports", "value"),
    o("--state", "Where state is a comma separated list of the connection states to match", "value"),
    o("--ctstate", "statelist is a comma separated list of the connection states to match", "value"),
    o("--syn", "Only match TCP packets with the SYN bit set and the ACK,RST and FIN bits cleared"),
    o(
      "--log-prefix",
      "Prefix log messages with the specified prefix; up to 29 letters long, and useful for distinguishing messages in the logs",
      "value",
    ),
  ],
  { also: ["https://manpages.debian.org/bookworm/iptables/iptables-extensions.8.en.html"] },
);
