import { o } from "../../types";

const LOGS = [
  o("--color", "Output the containers with different colors in the log."),
  o("-f --follow", "Follow log output."),
  o("-l --latest", "Instead of providing the container name or ID, use the last created container."),
  o("-n --names", "Output the container names instead of the container IDs in the log."),
  o("--since", "Show logs since TIMESTAMP.", "value"),
  o("--tail", "Output the specified number of LINES at the end of the logs.", "value"),
  o("-t --timestamps", "Show timestamps in the log outputs."),
  o("--until", "Show logs until TIMESTAMP.", "value"),
];

export default LOGS;
