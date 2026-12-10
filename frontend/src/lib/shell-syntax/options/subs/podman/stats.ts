import { o } from "../../types";

const STATS = [
  o("-a --all", "Show all containers."),
  o("--format", "Pretty-print container statistics to JSON or using a Go template", "value"),
  o("-i --interval", "Time in seconds between stats reports, defaults to 5 seconds.", "value"),
  o("-l --latest", "Instead of providing the container name or ID, use the last created container."),
  o("--no-reset", "Do not clear the terminal/screen in between reporting intervals"),
  o("--no-stream", "Disable streaming stats and only pull the first result."),
  o("--no-trunc", "Do not truncate output"),
];

export default STATS;
