# Organic Implementation Trigger Rules

> [!NOTE]
> These docs track `main`, which may include unreleased changes. For the latest release, see the [v4.0.0 docs](https://github.com/Gentleman-Programming/gentle-ai/tree/v4.0.0/docs).

<- [Back to README](../README.md)

Ask for the outcome. Gentle AI™ keeps already-understood work inline, delegates only
the actions that benefit from fresh context, and uses [Organic Driven Development
(ODD)](usage.md#organic-driven-development-odd) for every implementation request.
Ordinary repository policy owns delivery.

> **Since v4.0.0:** SDD (Spec-Driven Development) is retired. ODD is
> the only implementation workflow; there is no optional alternative route.

## Quick path

1. Describe the outcome in natural language.
2. Gentle AI uses the smallest useful implementation route: direct inline or
   delegated direct.
3. The normal interaction reports **Working**, **Checking**, and **Ready**.
   Work through failures with a permitted route left; report failures without
   one as incomplete. Close only when no runnable authorized step remains.
   A tracked task may end the turn pending for launched work still running, a
   real human decision, explicit user stop, denial, missing consent, or an
   exhausted limit. These boundaries do not stop independent authorized work.

The user does not choose internals, hashes, or lifecycle
transitions. A question is necessary only when the answer changes requested
scope, destructive or irreversible impact, permission or security exposure,
verification cost or external side effects, accepted residual risk, or delivery.

### Asking for a decision

ODD step 3 routes every decision before Gentle AI asks, so a question exists only
when the answer belongs to you:

| Situation | What happens |
|---|---|
| No genuine human decision remains | The authorized work continues; nothing is asked. |
| A genuine human decision remains that an available compatible tool can represent | That tool asks. No runtime is handed a tool name another runtime owns. |
| A genuinely open clarification, or no usable compatible interface | One focused text question, then wait. |
| A missing tool on its own | Never creates a question: the decision, not the interface, decides that an ask exists. |
| Independent ordinary decisions | Batched together only when the interface supports it, never a question that changes nothing. |
| Provider-owned consent | Keeps its own closed lossless protocol, and text is never its approval. |

The single focused open clarification, research for a named uncertainty only, the
one scoped assumption challenge, and every explicit stop are unchanged. The
consent prohibition is scoped to provider-owned consent: ordinary contextual
approval of an action the human already understands stays the continuity rule it
was, never a consent answer.

## Implementation routes

| Route | Use it when | What happens |
|---|---|---|
| **Direct inline** | The task is **small**: understood within the inline evidence budget, risk contained, and resumable from the request plus `git diff`, whatever the number of files. | Read, edit, and run the focused test and suite inline. |
| **Delegated direct** | Understanding exceeds the inline evidence budget; or a writer has a named reason (two or more independent units of behavior with disjoint edit surfaces launched together in one turn, each with its code, tests, and docs and several minutes of work, or the long-session context backstop), so reading that prepares that write delegates with it; or the change names a **high-risk** item and needs an independent verifier. Size, a large task alone, file count, or a price ratio never decides it. | Delegate the narrow exploration, one bounded writer per unit with a reason, and/or the verifier needed for that action. |

File count never decides the route or the task size. High risk takes a task
out of the small path; a named high-risk item adds an independent verifier
after the change's own checks. The verifier runs as rarely as possible: a native
risk tier, an unclear or failed assessment, and the writer's model or effort
never add one by themselves. The feature document still comes only from a failed resume test; a
large task without a writer reason stays inline, following its logbook.

Pi measures two of these limits itself, so its routing names the measured
values: a one-shot exploration notice past 3 lookups or 40,000 output bytes,
and a context backstop at the lower of approximately 150k parent-context tokens
or 15% of the context window. Every other runtime keeps the approximate,
unmeasured wording; no threshold changes.

A delegation trigger holds only when its condition truly holds; none holds by
default, and when in doubt the parent works inline. A writer unit is one
independent piece of behavior with its code, tests, and docs together: one
behavior is never split into test, docs, and code writers, a delivery that
depends on another is not independent, and several small independent changes
run inline, one after another, because a subagent spends one to two minutes
reading before it writes.

Delegation also applies per action. Tests, builds, installs, and verification
actors may use fresh workers without changing the implementation route.

If work reveals uncertainty, use optional scoped research or clarify the affected
decision within ODD. Substantial work needs no separate planning phase or
artifact handoff.

## Native progress and authority

| Public state | Meaning |
|---|---|
| **Working** | The implementation can still change. |
| **Checking** | Gentle AI is performing the applicable functional proof. |
| **Ready** | The exact candidate has sufficient evidence for the selected delivery route. |
| **Needs your decision** | A real human decision, the user's explicit stop, a denial, missing consent, or an exhausted limit blocks the affected work; Gentle AI presents the exact blocker, its impact, and the concrete choice the human owns, and independent authorized work continues. |

The user still asks only for the outcome. Repository identity, route, policy,
candidate, delivery mechanism, and authority references remain owner-derived.
Adapters do not reconstruct recovery policy or infer success from prose.

## Installation and refresh

`gentle-ai install` and `gentle-ai sync` project the same canonical rules into
every supported adapter:

- Standard adapters receive the managed `agent-routing` marker in their
  adapter-owned system-prompt file.
- OpenCode and Kilocode receive it inside
  `agent.gentle-orchestrator.prompt` in their adapter-owned `opencode.json`.
- Jinja-backed adapters receive an `agent-routing.md` module included by their
  managed router template.

```bash
gentle-ai install   # full install
gentle-ai sync      # refresh managed content
```

Refresh is idempotent: the managed projection is replaced without duplication.

## Source of truth

The rendered projection comes from
[`internal/components/agentguidance/routing.go`](../internal/components/agentguidance/routing.go),
and its adapter delivery is owned by
[`internal/components/agentguidance/inject.go`](../internal/components/agentguidance/inject.go).
Canonical route facts come from
[`internal/agents/capabilitymanifest/manifest.go`](../internal/agents/capabilitymanifest/manifest.go).
Pi is the one runtime whose ODD steps differ: it renders Gentle Shell's own
steps (the visible `todo` projection, routing through its orchestrator's
Mechanisms, phase reporting, and its asset pointers) in place of the canonical
ones, and the rest of its block stays canonical. Gentle AI installs nothing
into Pi's prompt; it publishes the rendered Pi block as `routing/pi.md` in the
provider contract bundle (contract 1.4.0), for gentle-pi to mirror in a follow-up change.
