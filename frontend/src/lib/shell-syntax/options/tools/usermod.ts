import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/passwd/usermod.8.en.html (passwd package, read 2026-12-09)
export default tool("man usermod", "https://manpages.debian.org/bookworm/passwd/usermod.8.en.html", [
  o("-a --append", "Add the user to the supplementary group(s)."),
  o(
    "-c --comment",
    "update the comment field of the user in /etc/passwd, which is normally modified using the chfn(1) utility.",
    "value",
  ),
  o("-d --home", "The user's new login directory.", "value"),
  o("-e --expiredate", "The date on which the user account will be disabled.", "value"),
  o("-g --gid", "The name or numerical ID of the user's new primary group.", "value"),
  o("-G --groups", "A list of supplementary groups which the user is also a member of.", "value"),
  o("-l --login", "The name of the user will be changed from LOGIN to NEW_LOGIN.", "value"),
  o("-L --lock", "Lock a user's password."),
  o("-m --move-home", "moves the content of the user's home directory to the new location."),
  o("-p --password", "defines a new password for the user.", "value"),
  o("-r --remove", "Remove the user from named supplementary group(s)."),
  o("-s --shell", "changes the user's login shell.", "value"),
  o("-u --uid", "The new value of the user's ID.", "value"),
  o("-U --unlock", "Unlock a user's password."),
]);
