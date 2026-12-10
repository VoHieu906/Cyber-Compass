import { o } from "../../types";

const COMPOSE_DOWN = [
  o("--remove-orphans", "Remove containers for services not defined in the Compose file"),
  o(
    "--rmi",
    'Remove images used by services. "local" remove only images that don\'t have a custom tag ("local"|"all")',
    "value",
  ),
  o("-t --timeout", "Specify a shutdown timeout in seconds", "value"),
  o(
    "-v --volumes",
    'Remove named volumes declared in the "volumes" section of the Compose file and anonymous volumes attached to containers',
  ),
];

export default COMPOSE_DOWN;
