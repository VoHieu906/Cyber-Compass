import { o } from "../../types";

const RM = [
  o("-f --force", "Force the removal of a running container (uses SIGKILL)"),
  o("-l --link", "Remove the specified link"),
  o("-v --volumes", "Remove anonymous volumes associated with the container"),
];

export default RM;
