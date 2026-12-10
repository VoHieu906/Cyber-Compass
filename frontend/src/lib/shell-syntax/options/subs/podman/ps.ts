import { o } from "../../types";

const PS = [
  o("-a --all", "Show all the containers, default is only running containers."),
  o(
    "--external",
    "Display external containers that are not controlled by Podman but are stored in containers storage.",
  ),
  o("-f --filter", "Filter what containers ps.", "value"),
  o("--format", "Pretty-print containers to JSON or using a Go template", "value"),
  o("-h --help", "Print usage statement"),
  o("-n --last", "Print the n last created containers (all states)", "value"),
  o("-l --latest", "Show the latest container created (all states)"),
  o("--namespace --ns", "Display namespace information"),
  o("--no-trunc", "Do not truncate the output (default false)."),
  o("--noheading", "Omit the table headings from the listing of containers."),
  o("-p --pod", "Display the pods the containers are associated with"),
  o("-q --quiet", "Print the numeric IDs of the containers only"),
  o("-s --size", "Display the total file size"),
  o(
    "--sort",
    "Sort by command, created, id, image, names, pod, runningfor, size, or status, Note: Choosing size sorts by size of rootFs, not alphabetically like the rest of the options",
    "value",
  ),
  o("--sync", "Force a sync of container state with the OCI runtime."),
  o("-w --watch", "Refresh the output with current containers on an interval in seconds.", "value"),
];

export default PS;
