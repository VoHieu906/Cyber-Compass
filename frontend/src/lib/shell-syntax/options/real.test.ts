import { describe, expect, it } from "vitest";

import { tokenizeShell } from "../tokenize";
import { explainOptions } from "./explain";
import { loadFor } from "./index";

/** The cases from the F16 brief, run over the real dictionaries. */
async function run(code: string) {
  const tokens = tokenizeShell(code, "bash");
  const lookup = await loadFor(tokens);
  return explainOptions(tokens, lookup).map(
    (e) => [e.word, e.parts.map((p) => (p.opt ? p.text : `?${p.text}`)), e.value] as const,
  );
}

describe("real dictionaries", () => {
  it("ls -la", async () => expect(await run("ls -la")).toEqual([["-la", ["-l", "-a"], undefined]]));
  it("tar -xzvf a.tar.gz", async () =>
    expect(await run("tar -xzvf a.tar.gz")).toEqual([["-xzvf", ["-x", "-z", "-v", "-f"], undefined]]));
  it("tar -xzf a.tar.gz -C /tmp", async () =>
    expect((await run("tar -xzf a.tar.gz -C /tmp")).map((r) => r[0])).toEqual(["-xzf", "-C"]));
  it("ssh -p2222 host", async () => expect(await run("ssh -p2222 host")).toEqual([["-p2222", ["-p"], "2222"]]));
  it("ssh -i key.pem -p 22 host", async () =>
    expect((await run("ssh -i key.pem -p 22 host")).map((r) => r[0])).toEqual(["-i", "-p"]));
  it("grep -rnI pattern .", async () =>
    expect(await run("grep -rnI pattern .")).toEqual([["-rnI", ["-r", "-n", "-I"], undefined]]));
  it("nmap -sS -p- 10.0.0.1: -sS is one option", async () =>
    expect(await run("nmap -sS -p- 10.0.0.1")).toEqual([
      ["-sS", ["-sS"], undefined],
      ["-p-", ["-p"], "-"],
    ]));
  it("ps aux is explained (BSD letters, no dash); ps -ef too", async () => {
    expect(await run("ps aux")).toEqual([["aux", ["a", "u", "x"], undefined]]);
    expect(await run("ps -ef")).toEqual([["-ef", ["-e", "-f"], undefined]]);
  });
  it("find / -perm -4000 -type f: the value -4000 is not an option", async () =>
    expect((await run("find / -perm -4000 -type f 2>/dev/null")).map((r) => r[0])).toEqual(["-perm", "-type"]));
  it("docker run --rm -it -p 8080:80 -v $PWD:/x nginx", async () =>
    expect((await run("docker run --rm -it -p 8080:80 -v $PWD:/x nginx")).map((r) => r[0])).toEqual([
      "--rm",
      "-it",
      "-p",
      "-v",
    ]));
  it("sudo ls -la | grep -c x: each command uses its own dictionary", async () =>
    expect((await run("sudo ls -la | grep -c x")).map((r) => r[0])).toEqual(["-la", "-c"]));
  it("ssh: everything after the destination is the remote command", async () => {
    expect((await run("ssh -p 2222 user@host 'tail -f /var/log/syslog'")).map((r) => r[0])).toEqual(["-p"]);
    expect((await run("ssh host ls -la")).map((r) => r[0])).toEqual([]);
    expect((await run("ssh -i key.pem -p 22 host")).map((r) => r[0])).toEqual(["-i", "-p"]);
  });

  it("apt list --upgradable and --upgradeable are one entry", async () => {
    for (const w of ["--upgradable", "--upgradeable"])
      expect((await run(`apt list ${w}`)).map((r) => r[0])).toEqual([w]);
  });
});

describe("split dictionaries", () => {
  const subsLoaded = async (code: string, tool: string) =>
    Object.keys((await loadFor(tokenizeShell(code, "bash")))(tool)?.sub ?? {});

  it("git commit -a loads commit only", async () =>
    expect(await subsLoaded("git commit -a", "git")).toEqual(["commit"]));
  it("docker compose up -d loads compose up only", async () =>
    expect(await subsLoaded("docker compose up -d", "docker")).toEqual(["compose up"]));
  it("a stash alias loads the stash piece", async () =>
    expect(await subsLoaded("git stash pop", "git")).toEqual(["stash", "stash pop"]));
  it("podman run explains its options", async () =>
    expect((await run("podman run -d -p 80:80 nginx"))[0][0]).toBe("-d"));
});

describe("review findings", () => {
  it("a subcommand named like an Object member is not a dictionary key", async () => {
    for (const w of ["constructor", "__proto__", "toString", "hasOwnProperty"])
      await expect(run(`git ${w} -x y`)).resolves.toBeDefined();
  });
  it("-- ends the options", async () => expect(await run("grep -- -r file")).toEqual([]));
  it("a count like head -5 is not an unknown option", async () => expect(await run("head -5 f")).toEqual([]));
  it("a short flag that has only a long optional value does not swallow the cluster", async () => {
    expect((await run("strace -yf ls"))[0][1]).toEqual(["-y", "-f"]);
    expect((await run("sudo -Eu root id"))[0][1]).toEqual(["-E", "-u"]);
  });
  it("the long form is still explained with its attached value", async () =>
    expect((await run("strace --decode-fds=all ls"))[0][1]).toEqual(["--decode-fds"]));
});
