import { o } from "../../types";

const BUILD = [
  o("--add-host", "Add a custom host-to-IP mapping to the container’s /etc/hosts file.", "value"),
  o("--annotation", "Add an image annotation (e.g. annotation=value) to the image metadata.", "value"),
  o(
    "--arch",
    "Set the architecture of the image to be built, and that of the base image to be pulled, if the build uses one, to the provided value instead of using the architecture of the build host.",
    "value",
  ),
  o("--authfile", "Path of the authentication file.", "value"),
  o(
    "--build-arg",
    "Specifies a build argument and its value, which is interpolated in instructions read from the Containerfiles in the same way that environment variables are, but which are not added to environment variable list in the resulting image’s configuration.",
    "value",
  ),
  o("--build-arg-file", "Specifies a file containing lines of build arguments of the form arg=value.", "value"),
  o("--cache-from", "Repository to utilize as a potential cache source.", "value"),
  o(
    "-D --disable-compression",
    "Don’t compress filesystem layers when building the image unless it is required by the location where the image is being written.",
  ),
  o("--env", "Add a value (e.g. env=value) to the built image.", "value"),
  o(
    "-f --file",
    "Specifies a Containerfile which contains instructions for building the image, either a local file or an http or https URL.",
    "value",
  ),
  o("--force-rm", "Always remove intermediate containers after a build, even if the build fails (default true)."),
  o("--format", "Control the format for the built image’s manifest and configuration data."),
  o("--from", "Overrides the first FROM instruction within the Containerfile."),
  o("-h --help", "Print usage statement"),
  o("--iidfile", "Write the built image’s ID to the file.", "value"),
  o("--jobs", "Run up to N concurrent stages in parallel.", "value"),
  o("--label", "Add an image label (e.g. label=value) to the image metadata.", "value"),
  o("--layers", "Cache intermediate images during the build process (Default is true)."),
  o("-m --memory", "Memory limit.", "value"),
  o("--network --net", "Sets the configuration for network namespaces when handling RUN instructions.", "value"),
  o("--no-cache", "Do not use existing cached images for the container build."),
  o("-o --output", "Output destination (format: type=local,dest=path)", "value"),
  o(
    "--platform",
    "Set the os/arch of the built image (and its base image, when using one) to the provided value instead of using the current operating system and architecture of the host (for example linux/arm).",
    "value",
  ),
  o("--pull", "Pull image policy.", "value"),
  o(
    "-q --quiet",
    "Suppress informational output messages (which indicate which instruction is being processed, and the progress of the instruction).",
  ),
  o("--rm", "Remove intermediate containers after a successful build (default true)."),
  o(
    "--secret",
    "Pass secret information to be used in the Containerfile for building images in a safe way that will not end up stored in the final image, or be seen in other stages.",
    "value",
  ),
  o(
    "--squash",
    "Squash all of the image’s new layers into a single new layer; any preexisting layers are not squashed.",
  ),
  o(
    "--squash-all",
    "Squash all of the new image’s layers (including those inherited from a base image) into a single new layer.",
  ),
  o(
    "-t --tag",
    "Specifies the name which is assigned to the resulting image if the build process completes successfully.",
    "value",
  ),
  o("--target", "Set the target build stage to build.", "value"),
  o("--tls-verify", "Require HTTPS and verify certificates when contacting registries (default: true)."),
  o("-v --volume", "Mount a host directory into containers when executing RUN instructions during the build.", "value"),
];

export default BUILD;
