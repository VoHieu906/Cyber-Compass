import { o } from "../../types";

const INSPECT = [
  o(
    "-f --format",
    "Format output using a custom template: 'json': Print in JSON format 'TEMPLATE': Print output using the given Go template. Refer to https://docs.docker.com/go/formatting/ for more information about formatting output with templates",
    "value",
  ),
  o("-s --size", "Display total file sizes"),
];

export default INSPECT;
