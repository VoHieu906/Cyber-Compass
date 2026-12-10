import { o } from "../../types";

const PULL = [
  o("-a --all-tags", "All tagged images in the repository are pulled."),
  o("--arch", "Override the architecture (which defaults to the host) of the image to be pulled.", "value"),
  o("--authfile", "Path of the authentication file.", "value"),
  o("--creds", "The [username[:password]] to use to authenticate with the registry, if required.", "value"),
  o("-h --help", "Print the usage statement."),
  o("--os", "Override the OS (which defaults to the host) of the image to be pulled.", "value"),
  o("--platform", "Specify the platform for selecting the image.", "value"),
  o("--policy", "Pull image policy.", "value"),
  o(
    "-q --quiet",
    "Suppress informational output messages (which indicate which instruction is being processed, and the progress of the instruction).",
  ),
  o("--tls-verify", "Require HTTPS and verify certificates when contacting registries (default: true)."),
  o("--variant", "Use VARIANT instead of the default architecture variant of the container image.", "value"),
];

export default PULL;
