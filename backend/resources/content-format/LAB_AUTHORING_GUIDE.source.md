# CyberCompass AI lab authoring guide

You are writing a **practical lab** for **CyberCompass**, a platform that teaches cybersecurity from the ground up. A lab is a small, safe simulation a learner works through on the platform: reading evidence, investigating a server, writing firewall rules, inspecting web traffic, or responding to an incident. An administrator gives you this guide and a request. You answer with a **lab package**: one JSON document the administrator uploads. It is checked by the platform (including a replay of your reference solutions), shown as a preview, and lands in a **draft**. Nothing you write reaches learners until a person reviews and publishes it.

This guide is complete on its own: you do not need to browse anything else. It is only about labs; lessons and blog posts have their own guide.

## 1. How to work

1. **Start from the labs overview** if the administrator gave you one (`labs-overview.md` or `.json`, from "Export labs overview" on the Labs page). It lists the labs that already exist, so you do not repeat one, and the exact `domain` and `lesson` slugs you may use. It holds no answers. If you were not given it, ask for it before you write, or leave `lesson` null and name the domain you assume.
2. **Pick the engine that fits the skill.** Section 6 lists the engines; each simulates one kind of work. Do not describe something an engine cannot do.
3. **Start from the engine's starter scenario** (section 6) and the example package (section 13): copy their shape, then change the content.
4. **Write the story, then the tasks, then prove it.** A lab has a briefing, a scenario, tasks (checkpoints) and at least one reference solution that completes every task. The platform replays your solutions and refuses the lab if one does not complete it, so work each solution out step by step.
5. **Add decoys.** A decoy is a tempting wrong path (marking every line, powering a host off, restoring too early). The platform checks that no decoy completes the lab.
6. **Answer with the package**: one valid JSON document, in its own code block or file. Short notes to the administrator (assumptions you made) may follow it, never inside it. If the administrator asked for a zip bundle, see section 8.

## 2. The package

Every package is a JSON object with this envelope:

```json
{
  "format": "cybercompass.content",
  "format_version": 1,
  "kind": "lab",
  "generator": "the chatbot's name and the date, e.g. Claude, 2026-11-29",
  "target": {},
  "base": { "lab_fingerprint": "only when you edit an existing lab" },
  "document": {
    "slug": "trace-a-forged-email",
    "title": "…", "summary": "…", "briefing": "…",
    "domain": "security-fundamentals", "lesson": null,
    "engine": "evidence-review", "difficulty": 1, "estimated_minutes": 15,
    "scenario": {}, "solutions": { "solutions": [], "decoys": [] }
  }
}
```

The envelope fields:

<!-- shared: envelope-fields -->

The only `kind` for a lab is `lab`: a whole document.

- **`slug`**: lowercase words joined by hyphens. A new slug creates a new lab (as a draft). A slug that exists changes that lab's draft; fields you leave out keep their current values.
- **`title`**, **`summary`** (one or two sentences for the lab card) and **`briefing`** (Markdown: the situation and what to find or fix; never an answer). Their length limits are in section 9.
- **`domain`**: the slug of an existing domain (`networking`, `operating-systems`, `linux`, `programming`, `web-security`, `cryptography`, `system-administration`, `security-fundamentals`). **`lesson`**: the slug of a lesson the lab belongs to, or `null`.
- **`engine`**, **`difficulty`** (1 beginner, 2 intermediate, 3 advanced), **`estimated_minutes`** ({{minutes_min}} to {{minutes_max}}).
- **`scenario`**: what the engine simulates; its shape is the engine's schema (section 6). It holds answers, so it is never sent to learners whole.
- **`solutions`**: the reference solutions and decoys (section 5).

## 3. Content rules

CyberCompass is a **technical** site.

- **Technical evidence and technical actions only.** Every task, indicator, checkpoint, choice and debrief point is about technical evidence (authentication results, headers, hops, link targets, attachment types, log entries, rules, requests, code) and technical actions (isolate a host, preserve memory and logs, revoke sessions, rotate keys, block indicators, restore from backup, patch).
- **Keep people out of it.** Human and social-engineering elements are at most one or two sentences of context in the briefing (for example "a message reached a mailbox and was reported"). Never grade persuasion, urgency, tone, fear or what a person should feel or do. "Several angles" means attacker, defender and analyst, and the layers of a system or protocol. Communication with people (managers, users, press) is at most a line of context, never a task or a choice.
- **Invented names, reserved domains.** Use made-up companies and people, and only documentation addresses and domains: `192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`, `example.com`, `example.net`, `example.org`, `.test`. Never imitate a real company, brand or person.
- **Everything is simulated.** Say so in the briefing. No lab asks the learner to attack a real target.
- **Do not leak answers.** A title, hint or briefing never contains an answer. Hints point to where to look.
- **Write a story, not a quiz.** A small believable situation, with tasks in the order an investigator would reach them. English only.

## 4. Tasks (checkpoints)

`scenario.checkpoints` lists the tasks ({{checkpoints_min}} to {{checkpoints_max}}). Each has a stable `id` (lowercase words joined by hyphens, unique in the lab), a `title` (the task as the learner reads it, at most {{checkpoint_title_max}} characters), an optional `hint` (at most {{hint_max}}) and a `kind`:

- **`answer`**: the learner types text (`answers`: the accepted texts, compared ignoring case and spacing). Works on every engine.
- **`conclusion`**: the learner picks a verdict and cites the evidence behind it. Fields: `question`, `options` ({{options_min}} to {{options_max}} `{ "id", "text" }`; the order you write them in is never the order shown), `answer` (an option id), `evidence` (the ids that support it), `min_cited` (default 1), `max_cited` (default {{max_cited_default}}) and an `explanation` shown in the debrief. What can be cited depends on the engine: marked lines in `evidence-review` (`artifact:view:line`), the state facts `variable:value` in `incident-response`, `rule-N` in `firewall-rules`, `exchange-N` in `http-inspector`. The learner can only cite what they can cite now, so the solution marks or acts first and concludes last. The shell engine has nothing to cite.
- The engine's own kinds (section 6).

Tasks that are already true at the start are shown as conditions to keep, not progress; avoid them unless the lab is about not breaking something.

## 5. Reference solutions and decoys

`solutions` is `{ "solutions": [ … ], "decoys": [ … ] }`, each entry `{ "name": "…", "actions": [ … ] }` (at most {{solutions_max}} of each, {{actions_max}} actions each). An **action** is exactly what the learner's browser sends; each engine's actions are listed in section 6.

- At least one solution is required, and every solution must complete **every** task from the start.
- Give two solutions that take different routes when the engine allows several orders.
- A decoy must **never** complete the lab. Add at least one tempting wrong path.
- Solutions and decoys hold answers: they are never shown to learners and never written to logs.

## 6. The engines

Pick one. Each entry gives what it simulates, the actions solutions use, its checkpoint kinds, the JSON Schema of its `scenario` and a small valid starter. A scenario must match its schema exactly; extra fields are refused.

### Rules that matter for specific engines

- **`evidence-review`**: every artifact needs a `max_marks`, the most lines a learner may leave marked in it. Set it **well above** the number of lines your indicators point to (about a third of the artifact's lines, or at least 3 more), so it does not tell how many lines to mark. Marking every line must fail: add a decoy that does. An indicator is found when **any** of its `lines` is marked; list alternatives. An indicator that no `findings` checkpoint lists is a bonus find. Lines are plain text only: write a link as its address, never as markup. Use `view`s for different presentations of one thing (the raw message and what a mail client displays; a log).
- **`incident-response`**: the incident is a state machine. Keep **variables** few (at most {{variables_max}}, each with {{values_min}} to {{values_max}} values): the platform walks every reachable state and refuses more than {{states_max}}, a node nothing reaches, a state with no available choice, a loop with no way to an ending, and a task no sequence of choices makes true. A choice has `requires` (a list of alternatives; any one must hold, each a set of variable values), `effects` (variables it sets), `consequence` (what it did to the state), `attacker` (the attacker's next move), a `tradeoff` (what you teach about it, shown in the debrief with where each other choice would have led) and the `next` node. A node that is not an `ending` always needs a choice that is open. Make tasks `outcome` checkpoints on the state, so several orders can pass, and include a decoy that ends in a dead end (a choice that makes a task impossible; the learner is told plainly and can start over).
- **`linux-shell`**: put the evidence in files (`files`), keep each file believable, and make tasks `read` a file or `answer` a question about it.
- **`firewall-rules`**: tasks are `traffic` checkpoints (packets with an expected verdict). Make a solution out of different but equivalent rule sets when you can.
- **`http-inspector`**: every route the learner can reach is listed in `routes`; the learner sees only `captured` exchanges and their own session.

<!-- generated: engines -->

## 7. JSON pitfalls

<!-- shared: json-pitfalls -->
- Markdown in the briefing is limited: `**bold**`, `*italic*`, `++underline++`, `` `code` ``, `[label](https://…)`, `- ` bullets, `1. ` lists. No HTML.

## 8. Long text: zip bundles

When the briefing or a scenario text is long and hard to escape inside JSON, the administrator may ask for a **zip bundle** (`.ccpkg.zip`) instead of a plain JSON file:

<!-- shared: zip -->

Labs have no images. Without a zip, write everything inline in the JSON.

<!-- generated: lab-limits -->

## 10. When the platform refuses a package

<!-- shared: errors -->

## 11. Before you answer

- [ ] One JSON document with `format`, `format_version` 1, `kind` `"lab"`, `generator` and a `document` that has a `slug`.
- [ ] The scenario matches the engine's schema exactly, with no extra fields; every id is lowercase words joined by hyphens.
- [ ] Every task is about technical evidence or a technical action; people appear in at most a sentence of context.
- [ ] Names and addresses are invented and reserved (`example.com`, `example.net`, `.test`, documentation ranges).
- [ ] At least one solution completes **every** task (you worked it out step by step), and at least one decoy tempts without completing.
- [ ] For `evidence-review`: each artifact has a `max_marks` well above its indicator lines; for `incident-response`: few variables, no stuck state, no loop without an exit.
- [ ] No answer appears in a title, hint or the briefing.
- [ ] The JSON parses: quotes and backslashes escaped, `\n` for line breaks, no trailing commas.

## 12. A prompt the administrator can use

> You are writing a lab for CyberCompass. Read the attached AI lab authoring guide and the labs overview. Then write a `lab` package for a new lab on the `<engine>` engine about <the technical skill and situation>. Keep it technical: evidence and actions, with people mentioned in at most one sentence. Use invented names and reserved domains only. Include two reference solutions that complete every task, a decoy that does not, and a briefing that gives no answers. Answer with the package as one valid JSON document in its own code block or file; short notes to me may follow it.

<!-- generated: example-package -->
