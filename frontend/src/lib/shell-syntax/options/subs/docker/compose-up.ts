import { o } from "../../types";

const COMPOSE_UP = [
  o("--abort-on-container-exit", "Stops all containers if any container was stopped. Incompatible with -d"),
  o("--abort-on-container-failure", "Stops all containers if any container exited with failure. Incompatible with -d"),
  o("--always-recreate-deps", "Recreate dependent containers. Incompatible with --no-recreate."),
  o("--attach", "Restrict attaching to the specified services. Incompatible with --attach-dependencies.", "value"),
  o("--attach-dependencies", "Automatically attach to log output of dependent services"),
  o("--build", "Build images before starting containers"),
  o("-d --detach", "Detached mode: Run containers in the background"),
  o(
    "--exit-code-from",
    "Return the exit code of the selected service container. Implies --abort-on-container-exit",
    "value",
  ),
  o("--force-recreate", "Recreate containers even if their configuration and image haven't changed"),
  o(
    "--menu",
    "Enable interactive shortcuts when running attached. Incompatible with --detach. Can also be enable/disable by setting COMPOSE_MENU environment var.",
  ),
  o("--no-attach", "Do not attach (stream logs) to the specified services", "value"),
  o("--no-build", "Don't build an image, even if it's policy"),
  o("--no-color", "Produce monochrome output"),
  o("--no-deps", "Don't start linked services"),
  o("--no-log-prefix", "Don't print prefix in logs"),
  o("--no-recreate", "If containers already exist, don't recreate them. Incompatible with --force-recreate."),
  o("--no-start", "Don't start the services after creating them"),
  o("--pull", 'Pull image before running ("always"|"missing"|"never")', "value"),
  o("--quiet-build", "Suppress the build output"),
  o("--quiet-pull", "Pull without printing progress information"),
  o("--remove-orphans", "Remove containers for services not defined in the Compose file"),
  o("-V --renew-anon-volumes", "Recreate anonymous volumes instead of retrieving data from the previous containers"),
  o(
    "--scale",
    "Scale SERVICE to NUM instances. Overrides the `scale` setting in the Compose file if present.",
    "value",
  ),
  o(
    "-t --timeout",
    "Use this timeout in seconds for container shutdown when attached or when containers are already running",
    "value",
  ),
  o("--timestamps", "Show timestamps"),
  o("--wait", "Wait for services to be running|healthy, streaming their logs unless --detach is set"),
  o("--wait-timeout", "Maximum duration in seconds to wait for the project to be running|healthy", "value"),
  o("-w --watch", "Watch source code and rebuild/refresh containers when files are updated."),
  o("-y --yes", 'Assume "yes" as answer to all prompts and run non-interactively'),
];

export default COMPOSE_UP;
