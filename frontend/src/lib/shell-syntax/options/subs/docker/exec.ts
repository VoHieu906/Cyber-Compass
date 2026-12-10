import { o } from "../../types";

const EXEC = [
  o("-d --detach", "Detached mode: run command in the background"),
  o("--detach-keys", "Override the key sequence for detaching a container", "value"),
  o("-e --env", "Set environment variables", "value"),
  o("--env-file", "Read in a file of environment variables", "value"),
  o("-i --interactive", "Keep STDIN open even if not attached"),
  o("--privileged", "Give extended privileges to the command"),
  o("-t --tty", "Allocate a pseudo-TTY"),
  o("-u --user", "Username or UID (format: `<name|uid>[:<group|gid>]`)", "value"),
  o("-w --workdir", "Working directory inside the container", "value"),
];

export default EXEC;
