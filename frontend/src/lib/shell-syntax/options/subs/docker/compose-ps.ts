import { o } from "../../types";

const COMPOSE_PS = [
  o("-a --all", "Show all stopped containers (including those created by the run command)"),
  o("--filter", "Filter services by a property (supported filters: status)", "value"),
  o(
    "--format",
    "Format output using a custom template: 'table': Print output in table format with column headers (default) 'table TEMPLATE': Print output in table format using the given Go template 'json': Print in JSON format 'TEMPLATE': Print output using the given Go template. Refer to https://docs.docker.com/go/formatting/ for more information about formatting output with templates",
    "value",
  ),
  o("--no-trunc", "Don't truncate output"),
  o("--orphans", "Include orphaned services (not declared by project)"),
  o("-q --quiet", "Only display IDs"),
  o("--services", "Display services"),
  o(
    "--status",
    "Filter services by status. Values: [paused | restarting | removing | running | dead | created | exited]",
    "value",
  ),
];

export default COMPOSE_PS;
