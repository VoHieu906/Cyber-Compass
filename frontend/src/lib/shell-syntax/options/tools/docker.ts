import { tool } from "../types";

// Generated from the references the docs are built from: https://github.com/docker/docs/tree/main/data/cli/engine
// and, for `docker compose`, https://github.com/docker/compose/tree/main/docs/reference (one YAML per command, read 2026-12-09). An option takes a value when its `value_type` is not "bool";
// `hidden` and `deprecated` options are left out; descriptions are the reference's own words.

// One file per command in subs/docker/, loaded when a block uses that command.
const RUN = () => import("../subs/docker/run");
const EXEC = () => import("../subs/docker/exec");
const LS = () => import("../subs/docker/ls");
const LOGS = () => import("../subs/docker/logs");
const STATS = () => import("../subs/docker/stats");
const STOP = () => import("../subs/docker/stop");
const RM = () => import("../subs/docker/rm");
const INSPECT = () => import("../subs/docker/inspect");
const INSPECT_ANY = () => import("../subs/docker/inspect-any");
const COMPOSE_UP = () => import("../subs/docker/compose-up");
const COMPOSE_DOWN = () => import("../subs/docker/compose-down");
const COMPOSE_LOGS = () => import("../subs/docker/compose-logs");
const COMPOSE_PS = () => import("../subs/docker/compose-ps");

export default tool("docker", "https://docs.docker.com/reference/cli/docker/", [], {
  subFiles: {
    "container run": RUN,
    run: RUN,
    "container exec": EXEC,
    exec: EXEC,
    "container ls": LS,
    "container list": LS,
    "container ps": LS,
    ps: LS,
    "container logs": LOGS,
    logs: LOGS,
    "container stats": STATS,
    stats: STATS,
    "container stop": STOP,
    stop: STOP,
    "container rm": RM,
    "container remove": RM,
    rm: RM,
    "container inspect": INSPECT,
    inspect: INSPECT_ANY,
    "compose up": COMPOSE_UP,
    "compose down": COMPOSE_DOWN,
    "compose logs": COMPOSE_LOGS,
    "compose ps": COMPOSE_PS,
  },
  stopAtArg: ["run", "container run", "exec", "container exec"],
  subUrl: {
    "container run": "https://github.com/docker/docs/blob/main/data/cli/engine/docker_container_run.yaml",
    run: "https://github.com/docker/docs/blob/main/data/cli/engine/docker_container_run.yaml",
    "container exec": "https://github.com/docker/docs/blob/main/data/cli/engine/docker_container_exec.yaml",
    exec: "https://github.com/docker/docs/blob/main/data/cli/engine/docker_container_exec.yaml",
    "container ls": "https://github.com/docker/docs/blob/main/data/cli/engine/docker_container_ls.yaml",
    "container list": "https://github.com/docker/docs/blob/main/data/cli/engine/docker_container_ls.yaml",
    "container ps": "https://github.com/docker/docs/blob/main/data/cli/engine/docker_container_ls.yaml",
    ps: "https://github.com/docker/docs/blob/main/data/cli/engine/docker_container_ls.yaml",
    "container logs": "https://github.com/docker/docs/blob/main/data/cli/engine/docker_container_logs.yaml",
    logs: "https://github.com/docker/docs/blob/main/data/cli/engine/docker_container_logs.yaml",
    "container stats": "https://github.com/docker/docs/blob/main/data/cli/engine/docker_container_stats.yaml",
    stats: "https://github.com/docker/docs/blob/main/data/cli/engine/docker_container_stats.yaml",
    "container stop": "https://github.com/docker/docs/blob/main/data/cli/engine/docker_container_stop.yaml",
    stop: "https://github.com/docker/docs/blob/main/data/cli/engine/docker_container_stop.yaml",
    "container rm": "https://github.com/docker/docs/blob/main/data/cli/engine/docker_container_rm.yaml",
    "container remove": "https://github.com/docker/docs/blob/main/data/cli/engine/docker_container_rm.yaml",
    rm: "https://github.com/docker/docs/blob/main/data/cli/engine/docker_container_rm.yaml",
    "container inspect": "https://github.com/docker/docs/blob/main/data/cli/engine/docker_container_inspect.yaml",
    inspect: "https://github.com/docker/docs/blob/main/data/cli/engine/docker_inspect.yaml",
    "compose up": "https://github.com/docker/compose/blob/main/docs/reference/docker_compose_up.yaml",
    "compose down": "https://github.com/docker/compose/blob/main/docs/reference/docker_compose_down.yaml",
    "compose logs": "https://github.com/docker/compose/blob/main/docs/reference/docker_compose_logs.yaml",
    "compose ps": "https://github.com/docker/compose/blob/main/docs/reference/docker_compose_ps.yaml",
  },
});
