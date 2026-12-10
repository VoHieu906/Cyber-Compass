import { o } from "../../types";

const LOGS = [
  o("--details", "Show extra details provided to logs"),
  o("-f --follow", "Follow log output"),
  o(
    "--since",
    "Show logs since timestamp (e.g. `2013-01-02T13:23:37Z`) or relative (e.g. `42m` for 42 minutes)",
    "value",
  ),
  o("-n --tail", "Number of lines to show from the end of the logs", "value"),
  o("-t --timestamps", "Show timestamps"),
  o(
    "--until",
    "Show logs before a timestamp (e.g. `2013-01-02T13:23:37Z`) or relative (e.g. `42m` for 42 minutes)",
    "value",
  ),
];

export default LOGS;
