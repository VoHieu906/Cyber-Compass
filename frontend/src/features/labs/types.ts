/**
 * Shapes of the labs API (docs/API_SPECIFICATION.md#labs, ARCHITECTURE §7). The scenario is
 * only what the learner may see; answers, hidden packets and routes stay on the server.
 */

import type { components } from "@/lib/api/schema";

type Schemas = components["schemas"];

export type Engine = "linux-shell" | "firewall-rules" | "http-inspector" | "evidence-review" | "incident-response";

/** `passed` and `total` count tasks only; `holds` counts conditions already true at the start (to keep, not earn). */
export type LabProgress = Schemas["LabProgress"];

export type LabSummary = Schemas["LabSummary"];

/** A `conclusion` checkpoint also carries its question, the options (already in this attempt's own order) and what can be cited now. */
export type Checkpoint = Schemas["LabCheckpoint"];

/** An output read as rows (D120): a table, or a chart of the numbers against the first column. */
export type ShellTable = { as: "table" | "chart"; unit: string; columns: string[]; rows: string[][] };
/** One part of a pipe: how many lines it received and passed on, and the start of them. */
export type ShellStage = { command: string; received: number | null; passed: number; preview: string };
export type ShellEntry = {
  command: string;
  output: string;
  error: boolean;
  /** What the command did to the system; `harm` when it made something worse. */
  consequence?: string;
  harm?: boolean;
  stages?: ShellStage[];
  table?: ShellTable | null;
};
/** A command this lab runs, explained for the helper and for Tab completion. */
export type ShellTool = {
  tool: string;
  usage: string[];
  goal: string;
  about: string;
  parts: { text: string; means: string }[];
  flags: { names: string[]; value: string; means: string }[];
  root: boolean;
};
export type ShellScenario = {
  hostname: string;
  user: string;
  commands: string[];
  toolbox?: ShellTool[];
  /** Commands can change this system. */
  changes?: boolean;
  sudo?: boolean;
};
export type PictureStatus = "unknown" | "plain" | "ok" | "warn" | "bad" | "off";
/** The system as the learner knows it: a part without a label has not been found yet. */
export type ShellPicture = {
  title: string;
  nodes: { id: string; label: string | null; icon: string | null; status: PictureStatus; text: string | null }[];
  links: { from: string; to: string; status: PictureStatus; text: string | null }[];
};
export type ShellState = {
  cwd: string;
  prompt: string;
  history: ShellEntry[];
  picture?: ShellPicture;
  known?: string[];
};
export type ShellEdit = { path: string; text: string; sudo: boolean; read_only: boolean };

export type FirewallRule = { action: "allow" | "deny"; proto: "tcp" | "udp" | "any"; port: number | null; source: string };
export type Packet = { proto: "tcp" | "udp"; port: number; source: string };
export type PacketTest = Packet & { verdict: "allow" | "deny"; rule: number | null };
export type FirewallScenario = { server: { name: string; ip: string }; max_rules: number };
export type FirewallState = { rules: FirewallRule[]; default: "allow" | "deny"; tests: PacketTest[] };

export type HttpMessage = { status: number; headers: Record<string, string>; body: string };
export type HttpRequest = { method: string; path: string; headers?: Record<string, string>; cookies?: Record<string, string>; body?: string };
export type HttpScenario = {
  app: { name: string; origin: string };
  session: { name: string; value: string };
  captured: { request: HttpRequest; response: HttpMessage }[];
  methods: string[];
};
export type HttpState = { sent: { request: HttpRequest; status: number }[] };

/** Evidence review: artifacts of plain text lines. `max_marks` is the most lines one artifact may hold marked. */
export type EvidenceScenario = {
  artifacts: {
    id: string;
    title: string;
    max_marks: number;
    views: { id: string; label: string; lines: string[]; mono: boolean }[];
  }[];
};
/** Marks are `artifact:view:line` keys (line from 1). */
export type EvidenceState = { marks: string[] };

/** Incident response: the scenario shows only the variables; everything else arrives through the view as the learner plays. */
export type IncidentScenario = { variables: { id: string; label: string; values: { id: string; label: string }[] }[] };
export type IncidentChange = { label: string; from: string; to: string };
export type IncidentState = {
  situation: string;
  ended: boolean;
  vars: { id: string; label: string; value: string; value_label: string }[];
  choices: { id: string; label: string; available: boolean }[];
  timeline: { decision: string; consequence: string; attacker: string; changes: IncidentChange[] }[];
  /** Tasks no sequence of choices can pass from here, said only when the lab can no longer be completed. */
  dead_end: { unreachable: string[] } | null;
};

/** How a task was solved and why it mattered (D118), for the tasks solved so far. */
export type TaskReview = { checkpoint: string; how: { by: LabAction["type"]; text: string } | null; why: string | null };

type DebriefLine = { artifact: string; view: string; line: number; text: string };
/** What a learner may read once the lab is complete (D80). Never present during play. */
export type Debrief = {
  indicators?: { id: string; title: string; explanation: string; required: boolean; found: boolean; lines: DebriefLine[] }[];
  wrong?: DebriefLine[];
  /** Incident response: the learner's path, each decision with its trade-off and where another choice would have led. */
  path?: { decision: string; tradeoff: string; alternatives: { label: string; tradeoff: string; keeps_open: boolean }[] }[];
  final?: { label: string; value: string }[];
  review?: TaskReview[];
  /** `tries` counts the submissions up to the right one. */
  conclusions: { checkpoint: string; title: string; explanation: string | null; tries: number | null }[];
};

/** The state is the engine's view of it (ARCHITECTURE §7); the contract leaves it open, each console knows its own. */
export type LabAttempt<S = unknown> = Omit<Schemas["LabAttempt"], "state" | "debrief"> & { state: S; debrief: Debrief | null };

export type LabDetail = Omit<Schemas["LabDetail"], "scenario" | "attempt"> & {
  scenario: ShellScenario | FirewallScenario | HttpScenario | EvidenceScenario | IncidentScenario;
  attempt: LabAttempt | null;
};

export type LabAction =
  | { type: "command"; command: string }
  | { type: "write"; path: string; text: string; sudo: boolean }
  | { type: "answer"; checkpoint: string; value: string }
  | { type: "add_rule"; rule: FirewallRule; position?: number }
  | { type: "remove_rule"; index: number }
  | { type: "move_rule"; from: number; to: number }
  | { type: "set_default"; policy: "allow" | "deny" }
  | { type: "test"; packet: Packet }
  | { type: "send"; request: HttpRequest }
  | { type: "mark"; artifact: string; view: string; line: number; on: boolean }
  | { type: "conclude"; checkpoint: string; option: string; cited: string[] }
  | { type: "choose"; choice: string };

export type LabActionResult = {
  output: {
    text?: string;
    error?: boolean;
    clear?: boolean;
    edit?: ShellEdit;
    verdict?: "allow" | "deny";
    rule?: number | null;
    response?: HttpMessage;
    checkpoint?: string;
    correct?: boolean;
    consequence?: string;
    attacker?: string;
    changes?: IncidentChange[];
  };
  newly_passed: string[];
  checkpoints: Checkpoint[];
  attempt: LabAttempt;
};
