import { tool } from "../types";

// https://docs.podman.io/en/latest/markdown/podman.1.html (global options are not listed; the pages below were read 2026-12-09).
// One page per command: podman-run.1, podman-exec.1, podman-ps.1, podman-logs.1, podman-stats.1, podman-stop.1,
// podman-rm.1, podman-images.1, podman-build.1, podman-pull.1 under https://docs.podman.io/en/latest/markdown/.
// Quirks: `podman stop` and `podman rm` give `-t` as `--time`; on `podman logs` `-n` is `--names` and the line count is `--tail`.
// The ps page shows `--last, -n` with no value placeholder; it takes one (the n in "the n last created containers").

// One file per command in subs/podman/, loaded when a block uses that command.
const RUN = () => import("../subs/podman/run");
const EXEC = () => import("../subs/podman/exec");
const PS = () => import("../subs/podman/ps");
const LOGS = () => import("../subs/podman/logs");
const STATS = () => import("../subs/podman/stats");
const STOP = () => import("../subs/podman/stop");
const RM = () => import("../subs/podman/rm");
const IMAGES = () => import("../subs/podman/images");
const BUILD = () => import("../subs/podman/build");
const PULL = () => import("../subs/podman/pull");

const P = "https://docs.podman.io/en/latest/markdown/podman-";

export default tool("podman", "https://docs.podman.io/en/latest/markdown/podman.1.html", [], {
  subFiles: {
    run: RUN,
    "container run": RUN,
    exec: EXEC,
    "container exec": EXEC,
    ps: PS,
    "container ps": PS,
    "container ls": PS,
    "container list": PS,
    logs: LOGS,
    "container logs": LOGS,
    stats: STATS,
    "container stats": STATS,
    stop: STOP,
    "container stop": STOP,
    rm: RM,
    "container rm": RM,
    images: IMAGES,
    "image ls": IMAGES,
    "image list": IMAGES,
    build: BUILD,
    "image build": BUILD,
    pull: PULL,
    "image pull": PULL,
  },
  stopAtArg: ["run", "container run", "exec", "container exec"],
  subUrl: {
    run: `${P}run.1.html`,
    "container run": `${P}run.1.html`,
    exec: `${P}exec.1.html`,
    "container exec": `${P}exec.1.html`,
    ps: `${P}ps.1.html`,
    "container ps": `${P}ps.1.html`,
    "container ls": `${P}ps.1.html`,
    "container list": `${P}ps.1.html`,
    logs: `${P}logs.1.html`,
    "container logs": `${P}logs.1.html`,
    stats: `${P}stats.1.html`,
    "container stats": `${P}stats.1.html`,
    stop: `${P}stop.1.html`,
    "container stop": `${P}stop.1.html`,
    rm: `${P}rm.1.html`,
    "container rm": `${P}rm.1.html`,
    images: `${P}images.1.html`,
    "image ls": `${P}images.1.html`,
    "image list": `${P}images.1.html`,
    build: `${P}build.1.html`,
    "image build": `${P}build.1.html`,
    pull: `${P}pull.1.html`,
    "image pull": `${P}pull.1.html`,
  },
});
