import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/sudo/sudo.8.en.html (sudo 1.9.x, read 2026-12-09)
// Only sudo's own options; the command after it is tokenized on its own. -h means --help alone and
// --host=host with a value, so it is left out.
export default tool("man sudo", "https://manpages.debian.org/bookworm/sudo/sudo.8.en.html", [
  o("-B --bell", "Ring the bell as part of the password prompt when a terminal is present."),
  o("-b --background", "Run the given command in the background."),
  o("-D --chdir", "Run the command in the specified directory instead of the current working directory.", "value"),
  o("-E", "Indicates to the security policy that the user wishes to preserve their existing environment variables."),
  o(
    "--preserve-env",
    "Indicates to the security policy that the user wishes to preserve their existing environment variables.",
    "optional",
  ),
  o("-e --edit", "Edit one or more files instead of running a command."),
  o(
    "-g --group",
    "Run the command with the primary group set to group instead of the primary group specified by the target user's password database entry.",
    "value",
  ),
  o(
    "-H --set-home",
    "Request that the security policy set the HOME environment variable to the home directory specified by the target user's password database entry.",
  ),
  o("-i --login", "Run the shell specified by the target user's password database entry as a login shell."),
  o(
    "-K --remove-timestamp",
    "Similar to the -k option, except that it removes every cached credential for the user, regardless of the terminal or parent process ID.",
  ),
  o(
    "-k --reset-timestamp",
    "When used without a command, invalidates the user's cached credentials for the current session.",
  ),
  o(
    "-l --list",
    "If no command is specified, list the privileges for the invoking user (or the user specified by the -U option) on the current host.",
  ),
  o("-n --non-interactive", "Avoid prompting the user for input of any kind."),
  o("-P --preserve-groups", "Preserve the invoking user's group vector unaltered."),
  o("-p --prompt", "Use a custom password prompt with optional escape sequences.", "value"),
  o(
    "-S --stdin",
    "Write the prompt to the standard error and read the password from the standard input instead of using the terminal device.",
  ),
  o(
    "-s --shell",
    "Run the shell specified by the SHELL environment variable if it is set or the shell specified by the invoking user's password database entry.",
  ),
  o(
    "-U --other-user",
    "Used in conjunction with the -l option to list the privileges for user instead of for the invoking user.",
    "value",
  ),
  o("-u --user", "Run the command as a user other than the default target user (usually root).", "value"),
  o("-V --version", "Print the sudo version string as well as the version string of any configured plugins."),
  o("-v --validate", "Update the user's cached credentials, authenticating the user if necessary."),
]);
