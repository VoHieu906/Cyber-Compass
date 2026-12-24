import { z } from "zod";
import "@/lib/zod-config";
import type { Engine } from "@/features/labs/types";
import type { PathMessages } from "./types";

/*
 * zod mirrors of the engines' scenario JSON Schemas (backend/contracts/labs/<engine>.json,
 * D76). schemas.test.ts holds both sides to the same fixtures. They give the editor feedback as you
 * type; what a schema cannot say (a checkpoint's file or route exists, an address is valid) is the
 * server's reference check, and the server stays the authority on save.
 */

const id = z
  .string()
  .regex(/^[a-z0-9]+(-[a-z0-9]+)*$/, "Use lowercase words joined by hyphens.")
  .max(60);
const title = z.string().min(1).max(300);
const hint = z.string().max(500).optional();
const path = z.string().regex(/^\//, "Start with /.");
const ident = z
  .string()
  .regex(
    /^[a-z][a-z0-9-]{0,31}$/,
    "Use lowercase letters, digits and hyphens, starting with a letter (at most 32 characters).",
  );

const unique = <List extends z.ZodType<string[]>>(list: List) =>
  list.refine((items) => new Set(items).size === items.length, "Name each one once.");

/** What every task has: its text and its place on the task map (core/plan.json, D118). */
const task = {
  id,
  title,
  hint,
  phase: id.optional(),
  type: z.enum(["investigate", "fix", "verify", "protect", "decide"]).optional(),
  optional: z.boolean().optional(),
  after: unique(z.array(id).max(10)).optional(),
  why: z.string().min(1).max(600).optional(),
};
/** What every scenario has besides its engine's fields. */
const plan = {
  phases: z
    .array(z.strictObject({ id, title: z.string().min(1).max(80) }))
    .min(1)
    .max(8)
    .optional(),
};

const answer = z.strictObject({
  ...task,
  kind: z.literal("answer"),
  answers: z.array(z.string().min(1).max(200)).min(1).max(20),
});

/** The core `conclusion` checkpoint (D80), added to every engine like the backend does. */
const conclusion = z.strictObject({
  ...task,
  kind: z.literal("conclusion"),
  question: z.string().min(1).max(500),
  options: z
    .array(z.strictObject({ id, text: z.string().min(1).max(200) }))
    .min(2)
    .max(6),
  answer: z.string().max(60),
  evidence: z.array(z.string().min(1).max(120)).min(1).max(30),
  min_cited: z.number().int().min(1).max(30).optional(),
  max_cited: z.number().int().min(1).max(30).optional(),
  explanation: z.string().max(600).optional(),
});

const checkpoints = <T extends z.core.$ZodTypeDiscriminable[]>(...kinds: T) =>
  z
    .array(z.discriminatedUnion("kind", [answer, conclusion, ...kinds] as [typeof answer, typeof conclusion, ...T]))
    .min(1)
    .max(40);

/** The declared system of a shell (D119): what its commands read and change. */
const name = z
  .string()
  .regex(/^[a-z][a-z0-9-]*$/, "Use lowercase letters, digits and hyphens, starting with a letter.")
  .max(40);
const value = z.string().min(1).max(100);
const ids = unique(z.array(id).min(1).max(20));
const atMost = (count: number) => [(entries: object) => Object.keys(entries).length <= count, `Use at most ${count}.`] as const;
const when = z
  .record(
    z.string(),
    z.union([
      z.string(),
      z.boolean(),
      z.array(z.union([z.string(), z.boolean()])).min(1).max(20),
      z
        .strictObject({
          min: z.number().optional(),
          max: z.number().optional(),
          contains: z.string().min(1).max(200).optional(),
        })
        .refine((range) => Object.keys(range).length > 0, "Say min, max or contains."),
    ]),
  )
  .refine((entries) => Object.keys(entries).length >= 1, "Name at least one condition.")
  .refine(...atMost(12));
const flags = z
  .array(
    z.strictObject({
      names: z.array(z.string().regex(/^[-+]/, "Start with - or +.").max(60)).min(1).max(4),
      arg: name.optional(),
      means: z.string().min(1).max(200),
    }),
  )
  .max(30);
const pictureStates = z
  .array(
    z.strictObject({ when: when.optional(), status: z.enum(["ok", "warn", "bad", "off"]), text: z.string().min(1).max(60) }),
  )
  .min(1)
  .max(8);
const command = z.strictObject({
  id,
  run: z.array(z.string().regex(/^\S/, "Start with the name of the tool.").max(200)).min(1).max(12),
  goal: z.string().min(1).max(100),
  about: z.string().min(1).max(400),
  parts: z
    .array(z.strictObject({ text: z.string().min(1).max(80), means: z.string().min(1).max(200) }))
    .max(10)
    .optional(),
  flags: flags.optional(),
  args: z
    .record(
      z.string(),
      z.strictObject({
        means: z.string().max(200).optional(),
        values: z.array(z.string().min(1).max(300)).min(1).max(40).optional(),
        default: z.string().max(200).optional(),
        otherwise: z.string().max(1000).optional(),
      }),
    )
    .refine(...atMost(12))
    .optional(),
  needs_root: z.string().min(1).max(500).optional(),
  outcomes: z
    .array(
      z.strictObject({
        when: when.optional(),
        output: z.string().max(8000),
        error: z.boolean().optional(),
        set: z.record(z.string(), value).refine(...atMost(12)).optional(),
        add: z.record(z.string(), value).refine(...atMost(4)).optional(),
        write: z.record(path, z.string().max(8000).nullable()).refine(...atMost(6)).optional(),
        reveals: ids.optional(),
        consequence: z.string().min(1).max(400).optional(),
        harm: z.boolean().optional(),
        show: z
          .strictObject({
            as: z.enum(["table", "chart"]),
            columns: z.array(z.string().min(1).max(40)).min(2).max(12),
            unit: z.string().max(20).optional(),
          })
          .optional(),
      }),
    )
    .min(1)
    .max(40),
});
const declaredSystem = {
  writable: z.boolean().optional(),
  sudo: z.boolean().optional(),
  vars: z
    .record(
      name,
      z.strictObject({ initial: value, values: unique(z.array(value).min(2).max(12)).optional(), lines: z.literal(true).optional() }),
    )
    .refine(...atMost(40))
    .optional(),
  facts: z
    .array(
      z.strictObject({
        id: name,
        any: z.array(when).min(1).max(12).optional(),
        file: path.optional(),
        contains: z.array(z.string().min(1).max(200)).max(10).optional(),
        lacks: z.array(z.string().min(1).max(200)).max(10).optional(),
      }),
    )
    .max(40)
    .optional(),
  discoveries: z.record(id, z.string().min(1).max(200)).refine(...atMost(60)).optional(),
  reads: z
    .array(z.strictObject({ path, when: when.optional(), reveals: ids }))
    .max(40)
    .optional(),
  tools: z
    .array(
      z.strictObject({
        name: z.string().regex(/^[a-z][a-z0-9._-]*$/, "Use the name of a command.").max(40),
        about: z.string().min(1).max(300),
        flags: flags.optional(),
      }),
    )
    .max(20)
    .optional(),
  commands: z.array(command).max(80).optional(),
  picture: z
    .strictObject({
      title: z.string().min(1).max(100),
      nodes: z
        .array(
          z.strictObject({
            id,
            label: z.string().min(1).max(40),
            icon: z.string().max(40),
            hidden_until: ids.optional(),
            status_after: ids.optional(),
            states: pictureStates.optional(),
          }),
        )
        .min(1)
        .max(12),
      links: z
        .array(z.strictObject({ from: id, to: id, status_after: ids.optional(), states: pictureStates.optional() }))
        .max(20)
        .optional(),
    })
    .optional(),
};

const shell = z.strictObject({
  ...plan,
  hostname: ident,
  user: ident,
  home: path,
  cwd: path,
  files: z
    .record(path, z.string())
    .refine((f) => Object.keys(f).length >= 1 && Object.keys(f).length <= 200, "Use 1 to 200 files."),
  dirs: z.array(path).max(100).optional(),
  ...declaredSystem,
  checkpoints: checkpoints(
    z.strictObject({ ...task, kind: z.literal("read"), path }),
    z.strictObject({ ...task, kind: z.literal("discover"), found: ids, any: z.boolean().optional() }),
    z.strictObject({ ...task, kind: z.literal("state"), when }),
  ),
});

const rule = z.strictObject({
  action: z.enum(["allow", "deny"]),
  proto: z.enum(["tcp", "udp", "any"]),
  port: z.number().int().min(1).max(65535).nullable().optional(),
  source: z.string().max(18),
});

const firewall = z.strictObject({
  ...plan,
  server: z.strictObject({ name: z.string().min(1).max(60), ip: z.string().max(15) }),
  default: z.enum(["allow", "deny"]),
  rules: z.array(rule).max(20),
  checkpoints: checkpoints(
    z.strictObject({
      ...task,
      kind: z.literal("traffic"),
      packets: z
        .array(
          z.strictObject({
            proto: z.enum(["tcp", "udp"]),
            port: z.number().int().min(1).max(65535),
            source: z.string().max(15),
            expect: z.enum(["allow", "deny"]),
          }),
        )
        .min(1)
        .max(20),
    }),
  ),
});

const method = z.enum(["GET", "POST", "PUT", "DELETE"]);
// An empty object reaches the server as an empty list in data stored earlier (an empty list and an empty object look the same there); the Go API sends an object.
const strings = z.union([
  z.record(z.string(), z.string().max(1000)).refine((r) => Object.keys(r).length <= 20, "Use at most 20."),
  z.array(z.never()).max(0),
]);
const response = z.strictObject({
  status: z.number().int().min(100).max(599),
  headers: strings,
  body: z.string().max(20000),
});
const urlPath = z.string().regex(/^\//, "Start with /.").max(200);

const http = z.strictObject({
  ...plan,
  app: z.strictObject({ name: z.string().min(1).max(60), origin: z.string().max(200) }),
  session: z.strictObject({ name: z.string().min(1).max(64), value: z.string().min(1).max(200) }),
  captured: z
    .array(
      z.strictObject({
        request: z.strictObject({
          method,
          path: urlPath,
          headers: strings.optional(),
          body: z.string().max(2000).optional(),
        }),
        response,
      }),
    )
    .max(20)
    .optional(),
  routes: z
    .array(
      z.strictObject({
        id,
        method,
        path: urlPath,
        cookie: z.strictObject({ name: z.string(), value: z.string() }).optional(),
        response,
        unauthorized: response.optional(),
      }),
    )
    .min(1)
    .max(40),
  not_found: response.optional(),
  checkpoints: checkpoints(z.strictObject({ ...task, kind: z.literal("request"), route: id })),
});

const evidence = z.strictObject({
  ...plan,
  artifacts: z
    .array(
      z.strictObject({
        id,
        title: z.string().min(1).max(100),
        max_marks: z.number().int().min(1).max(200),
        views: z
          .array(
            z.strictObject({
              id,
              label: z.string().min(1).max(60),
              mono: z.boolean().optional(),
              lines: z.array(z.string().max(300)).min(1).max(200),
            }),
          )
          .min(1)
          .max(4),
      }),
    )
    .min(1)
    .max(6),
  indicators: z
    .array(
      z.strictObject({
        id,
        title: z.string().min(1).max(200),
        explanation: z.string().min(1).max(600),
        lines: z
          .array(z.strictObject({ artifact: id, view: id, line: z.number().int().min(1).max(200) }))
          .min(1)
          .max(10),
      }),
    )
    .min(1)
    .max(20),
  checkpoints: checkpoints(
    z.strictObject({ ...task, kind: z.literal("findings"), indicators: z.array(id).min(1).max(20) }),
  ),
});

const conditions = z
  .record(id, id)
  .refine((c) => Object.keys(c).length >= 1 && Object.keys(c).length <= 8, "Use 1 to 8 conditions.");
// An empty object reaches the server as an empty list in data stored earlier.
const assignments = z.union([
  z.record(id, id).refine((a) => Object.keys(a).length <= 8, "Use at most 8."),
  z.array(z.never()).max(0),
]);

const incident = z.strictObject({
  ...plan,
  variables: z
    .array(
      z.strictObject({
        id,
        label: z.string().min(1).max(80),
        initial: id,
        values: z
          .array(z.strictObject({ id, label: z.string().min(1).max(80) }))
          .min(2)
          .max(5),
      }),
    )
    .min(1)
    .max(8),
  start: id,
  nodes: z
    .array(
      z.strictObject({
        id,
        event: z.string().min(1).max(600),
        ending: z.boolean().optional(),
        choices: z
          .array(
            z.strictObject({
              id,
              label: z.string().min(1).max(200),
              requires: z.array(conditions).max(6).optional(),
              effects: assignments.optional(),
              consequence: z.string().min(1).max(400),
              attacker: z.string().min(1).max(400),
              tradeoff: z.string().min(1).max(600),
              next: id,
            }),
          )
          .max(10)
          .optional(),
      }),
    )
    .min(1)
    .max(40),
  checkpoints: checkpoints(
    z.strictObject({ ...task, kind: z.literal("outcome"), when: conditions, ending: z.boolean().optional() }),
  ),
});

export const scenarioSchemas: Record<Engine, z.ZodType> = {
  "linux-shell": shell,
  "firewall-rules": firewall,
  "http-inspector": http,
  "evidence-review": evidence,
  "incident-response": incident,
};

/** The schema problems of a scenario, keyed by path in the definition (`scenario.checkpoints.0.kind`). */
export function checkScenario(engine: Engine, scenario: unknown): PathMessages {
  const result = scenarioSchemas[engine].safeParse(scenario);
  if (result.success) return {};
  const out: PathMessages = {};
  for (const issue of result.error.issues) {
    const where = ["scenario", ...issue.path.map(String)].join(".");
    (out[where] ??= []).push(issue.message);
  }
  return out;
}
