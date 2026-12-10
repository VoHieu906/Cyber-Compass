import { o } from "../../types";

const STOP = [
  o("-a --all", "Stop all running containers."),
  o("--cidfile", "Read container ID from the specified file and stop the container.", "value"),
  o("-f --filter", "Filter what containers stop.", "value"),
  o("-i --ignore", "Ignore errors when specified containers are not in the container store."),
  o("-l --latest", "Instead of providing the container name or ID, use the last created container."),
  o("-t --time", "Seconds to wait before forcibly stopping the container.", "value"),
];

export default STOP;
