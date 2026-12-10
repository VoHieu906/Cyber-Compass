import { o } from "../../types";

const LS = [
  o("-a --all", "Show all containers (default shows just running)"),
  o("-f --filter", "Filter output based on conditions provided", "value"),
  o(
    "--format",
    "Format output using a custom template: 'table': Print output in table format with column headers (default) 'table TEMPLATE': Print output in table format using the given Go template 'json': Print in JSON format 'TEMPLATE': Print output using the given Go template. Refer to https://docs.docker.com/go/formatting/ for more information about formatting output with templates",
    "value",
  ),
  o("-n --last", "Show n last created containers (includes all states)", "value"),
  o("-l --latest", "Show the latest created container (includes all states)"),
  o("--no-trunc", "Don't truncate output"),
  o("-q --quiet", "Only display container IDs"),
  o("-s --size", "Display total file sizes"),
];

export default LS;
