import { o } from "../../types";

const INSPECT_ANY = [
  o(
    "-f --format",
    "Format output using a custom template: 'json': Print in JSON format 'TEMPLATE': Print output using the given Go template. Refer to https://docs.docker.com/go/formatting/ for more information about formatting output with templates",
    "value",
  ),
  o("-s --size", "Display total file sizes if the type is container"),
  o("--type", "Only inspect objects of the given type", "value"),
];

export default INSPECT_ANY;
