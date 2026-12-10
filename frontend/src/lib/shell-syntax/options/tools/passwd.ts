import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/passwd/passwd.1.en.html (passwd package, read 2026-12-09)
export default tool("man passwd", "https://manpages.debian.org/bookworm/passwd/passwd.1.en.html", [
  o("-a --all", "This option can be used only with -S and causes show status for all users."),
  o("-d --delete", "Delete a user's password (make it empty)."),
  o("-e --expire", "Immediately expire an account's password."),
  o(
    "-i --inactive",
    "This option is used to disable an account after the password has been expired for a number of days.",
    "value",
  ),
  o(
    "-k --keep-tokens",
    "Indicate password change should be performed only for expired authentication tokens (passwords).",
  ),
  o("-l --lock", "Lock the password of the named account."),
  o("-n --mindays", "Set the minimum number of days between password changes to MIN_DAYS.", "value"),
  o("-q --quiet", "Quiet mode."),
  o("-S --status", "Display account status information."),
  o("-u --unlock", "Unlock the password of the named account."),
  o("-w --warndays", "Set the number of days of warning before a password change is required.", "value"),
  o("-x --maxdays", "Set the maximum number of days a password remains valid.", "value"),
]);
