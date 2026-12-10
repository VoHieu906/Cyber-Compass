import { o } from "../../types";

const COMPOSE_LOGS = [
  o("-f --follow", "Follow log output"),
  o("--index", "index of the container if service has multiple replicas", "value"),
  o("--no-color", "Produce monochrome output"),
  o("--no-log-prefix", "Don't print prefix in logs"),
  o("--since", "Show logs since timestamp (e.g. 2013-01-02T13:23:37Z) or relative (e.g. 42m for 42 minutes)", "value"),
  o("-n --tail", "Number of lines to show from the end of the logs for each container", "value"),
  o("-t --timestamps", "Show timestamps"),
  o(
    "--until",
    "Show logs before a timestamp (e.g. 2013-01-02T13:23:37Z) or relative (e.g. 42m for 42 minutes)",
    "value",
  ),
];

export default COMPOSE_LOGS;
