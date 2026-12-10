import { o } from "../../types";

const RM = [
  o("-a --all", "Remove all containers."),
  o("--cidfile", "Read container ID from the specified file and rm the container.", "value"),
  o("--depend", "Remove selected container and recursively remove all containers that depend on it."),
  o("--filter", "Filter what containers rm.", "value"),
  o("-f --force", "Force the removal of running and paused containers."),
  o("-i --ignore", "Ignore errors when specified containers are not in the container store."),
  o("-l --latest", "Instead of providing the container name or ID, use the last created container."),
  o("-t --time", "Seconds to wait before forcibly stopping the container.", "value"),
  o("-v --volumes", "Remove anonymous volumes associated with the container."),
];

export default RM;
