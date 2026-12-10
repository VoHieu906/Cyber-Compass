import { o } from "../../types";

const STATS = [
  o("-a --all", "Show all containers (default shows just running)"),
  o(
    "--format",
    "Format output using a custom template: 'table': Print output in table format with column headers (default) 'table TEMPLATE': Print output in table format using the given Go template 'json': Print in JSON format 'TEMPLATE': Print output using the given Go template. Refer to https://docs.docker.com/go/formatting/ for more information about formatting output with templates",
    "value",
  ),
  o("--no-stream", "Disable streaming stats and only pull the first result"),
  o("--no-trunc", "Do not truncate output"),
];

export default STATS;
