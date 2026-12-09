import { o, tool } from "../types";

// https://docs.docker.com/reference/cli/docker/container/run/ (read 2026-12-09). `docker run` and `docker container run` share it.
// The page has no argument column: which options take a value is read from its examples (-p 127.0.0.1:80:8080/tcp, --name test).
const RUN = [
  o("-d --detach", "Run container in background and print container ID."),
  o("-i --interactive", "Keep STDIN open even if not attached."),
  o("-t --tty", "Allocate a pseudo-TTY."),
  o("-p --publish", "Publish a container's port(s) to the host.", "value"),
  o("-P --publish-all", "Publish all exposed ports to random ports."),
  o("-v --volume", "Bind mount a volume.", "value"),
  o("-e --env", "Set environment variables.", "value"),
  o("--name", "Assign a name to the container.", "value"),
  o("--rm", "Automatically remove the container and its associated anonymous volumes when it exits."),
  o("-m --memory", "Memory limit.", "value"),
  o("--cpus", "Number of CPUs.", "value"),
  o("--pids-limit", "Tune container pids limit (set -1 for unlimited).", "value"),
  o("-w --workdir", "Working directory inside the container.", "value"),
  o("-u --user", "Username or UID (format: name|uid[:group|gid]).", "value"),
  o("--network", "Connect a container to a network.", "value"),
  o("--restart", "Restart policy to apply when a container exits.", "value"),
  o("--read-only", "Mount the container's root filesystem as read only."),
  o("--cap-drop", "Drop Linux capabilities.", "value"),
  o("--privileged", "Give extended privileges to this container."),
  o("--entrypoint", "Overwrite the default ENTRYPOINT of the image.", "value"),
  o("-h --hostname", "Container host name.", "value"),
];

export default tool("docker run", "https://docs.docker.com/reference/cli/docker/container/run/", [], {
  sub: { run: RUN, "container run": RUN },
});
