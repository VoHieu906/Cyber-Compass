import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/apt/apt.8.en.html (apt 2.6.1, read 2026-12-09)
// apt(8) gives no option descriptions, only the names in SYNOPSIS and one sentence naming
// --installed, --upgradeable and --all-versions of `list`: they are listed under `sub.list` with that sentence.
// apt also accepts the spelling --upgradable (our content uses it; apt's history has "Accept --upgradeable as
// synonym for --upgradable" and older apt(8) pages list --upgradable), so both are names of one entry.
// The options of the same names are described in apt-get(8), which this file draws from (`also`).
// apt-get(8) writes "--yes" and friends; `--assume-yes` and `--yes` are both on its page.
const LIST =
  "It supports glob(7) patterns for matching package names as well as options to list installed (--installed), upgradeable (--upgradeable) or all available (--all-versions) versions.";

export default tool(
  "man apt",
  "https://manpages.debian.org/bookworm/apt/apt.8.en.html",
  [
    o(
      "-y --yes --assume-yes",
      'Automatic yes to prompts; assume "yes" as answer to all prompts and run non-interactively.',
    ),
    o(
      "-s --simulate --just-print --dry-run --recon --no-act",
      "No action; perform a simulation of events that would occur based on the current system state but do not actually change the system.",
    ),
    o("-q --quiet", "Quiet; produces output suitable for logging, omitting progress indicators."),
    o("-d --download-only", "Download only; package files are only retrieved, not unpacked or installed."),
    o("-f --fix-broken", "Fix; attempt to correct a system with broken dependencies in place."),
    o(
      "-m --ignore-missing --fix-missing",
      "Ignore missing packages; if packages cannot be retrieved or fail the integrity check after retrieval (corrupted package files), hold back those packages and handle the result.",
    ),
    o("--no-install-recommends", "Do not consider recommended packages as a dependency for installing."),
    o("--install-suggests", "Consider suggested packages as a dependency for installing."),
    o("--no-download", "Disables downloading of packages."),
    o("--assume-no", 'Automatic "no" to all prompts.'),
    o("--no-show-upgraded", "Do not show a list of all packages that are to be upgraded."),
    o("-V --verbose-versions", "Show full versions for upgraded and installed packages."),
    o("--ignore-hold", "Ignore package holds; this causes apt-get to ignore a hold placed on a package."),
    o("--with-new-pkgs", "Allow installing new packages when used in conjunction with upgrade."),
    o(
      "--only-upgrade",
      "Do not install new packages; when used in conjunction with install, only-upgrade will install upgrades for already installed packages only and ignore requests to install new packages.",
    ),
    o("--print-uris", "Instead of fetching the files to install their URIs are printed."),
    o("--purge", "Use purge instead of remove for anything that would be removed."),
  ],
  {
    also: ["https://manpages.debian.org/bookworm/apt/apt-get.8.en.html"],
    sub: {
      list: [o("--installed", LIST), o("--upgradeable --upgradable", LIST), o("--all-versions", LIST)],
    },
  },
);
