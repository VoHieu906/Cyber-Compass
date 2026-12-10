import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/passwd/useradd.8.en.html (passwd package, read 2026-12-09)
export default tool("man useradd", "https://manpages.debian.org/bookworm/passwd/useradd.8.en.html", [
  o("-b --base-dir", "The default base directory for the system if -d HOME_DIR is not specified.", "value"),
  o("-c --comment", "Any text string.", "value"),
  o(
    "-d --home-dir",
    "The new user will be created using HOME_DIR as the value for the user's login directory.",
    "value",
  ),
  o("-e --expiredate", "The date on which the user account will be disabled.", "value"),
  o("-g --gid", "The name or the number of the user's primary group.", "value"),
  o("-G --groups", "A list of supplementary groups which the user is also a member of.", "value"),
  o(
    "-k --skel",
    "The skeleton directory, which contains files and directories to be copied in the user's home directory, when the home directory is created by useradd.",
    "value",
  ),
  o("-m --create-home", "Create the user's home directory if it does not exist."),
  o(
    "-M --no-create-home",
    "Do not create the user's home directory, even if the system wide setting from /etc/login.defs (CREATE_HOME) is set to yes.",
  ),
  o(
    "-N --no-user-group",
    "Do not create a group with the same name as the user, but add the user to the group specified by the -g option or by the GROUP variable in /etc/default/useradd.",
  ),
  o("-p --password", "defines an initial password for the account.", "value"),
  o("-r --system", "Create a system account."),
  o("-s --shell", "sets the path to the user's login shell.", "value"),
  o("-u --uid", "The numerical value of the user's ID.", "value"),
  o("-U --user-group", "Create a group with the same name as the user, and add the user to this group."),
]);
