import { o } from "../../types";

const EXEC = [
  o("--cidfile", "Read the ID of the target container from the specified file.", "value"),
  o("-d --detach", "Start the exec session, but do not attach to it."),
  o("--detach-keys", "Specify the key sequence for detaching a container.", "value"),
  o("-e --env", "Set environment variables.", "value"),
  o("--env-file", "Read in a line-delimited file of environment variables.", "value"),
  o("-i --interactive", "When set to true, make stdin available to the contained process."),
  o("-l --latest", "Instead of providing the container name or ID, use the last created container."),
  o("--no-session", "Do not create a database session for the exec process."),
  o("--privileged", "Give extended privileges to this container."),
  o("-t --tty", "Allocate a pseudo-TTY."),
  o(
    "-u --user",
    "Sets the username or UID used and, optionally, the groupname or GID for the specified command.",
    "value",
  ),
  o("-w --workdir", "Working directory inside the container.", "value"),
];

export default EXEC;
