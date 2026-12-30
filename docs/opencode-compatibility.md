# OpenCode compatibility

> [!NOTE]
> These docs track `main`, which may include unreleased changes. For the latest release, see the [v4.0.0 docs](https://github.com/Gentleman-Programming/gentle-ai/tree/v4.0.0/docs).

Gentle AI selects integrations from the detected OpenCode major version. It does
not silently migrate an existing installation. Unknown, unsupported or ambiguous
version evidence refuses incompatible writes rather than assuming V2.

| Surface | V1 | V2 (tested release: 2.0.4) |
| --- | --- | --- |
| Config, model references and permissions | Existing behavior retained | Native config/profile/MCP handling and permission-preserving merges tested |
| Managed plugins | Existing assets retained | Two assets: model catalog and skill registry |
| Gentle logo | Existing placement unchanged | Explicitly skipped; no equivalent `home_logo` slot, no relocation or config writes |
| Community TUI plugins | Existing integration retained | Compatibility unproven; installation/update refuses, not silently omitted |

## What has actually been checked

The current V2 managed assets target released `@opencode/plugin@2.0.4`
declarations. Earlier isolated actual-host fixtures checked global and project scopes.
A scripted loopback provider proved foreground subagent dispatch, hook ordering,
structured completed output and exact raw child bytes. It also proved inherited
project/child-agent instructions and an empty deny-all child tool inventory.

That ordinary child is **not an isolated reviewer**. Scripted output is transport
proof, not model quality.

V1 regression coverage and V2 fixture checks are recorded in
[`odd/tasks/opencode-v2-support.md`](../odd/tasks/opencode-v2-support.md). Integrated functional checks passed through the scoped follow-ups recorded there;
the initial full-suite command failed on its CLI timeout and legacy Bash. Complete
runtime certification remains a separate pending gate.

## Installation and verification boundaries

New CLI installation advice uses `@opencode/cli`; its required install scripts must
not be disabled. Plugin dependencies differ: V1 uses `@opencode-ai/plugin`, while
V2 uses `@opencode/plugin`. Existing user-owned incompatible assets are preserved.
The accepted temporary logo omission does not authorize dropping other features.

Install and global sync converge the managed plugins identically on both runtime
majors: they rewrite them from the running binary, recreate missing ones, and
retire legacy plugins. Retired plugins are `background-agents.ts` and
`review-result-artifacts.ts` (OpenCode and Kilocode) and
`sdd-task-result-artifacts.ts` (OpenCode only). A plugin path counts as Gentle
AI-owned only when it is a regular file whose bytes match a plugin some Gentle AI
release shipped for that name (the digest registry in
`internal/components/opencoderuntimeplugins/`, regenerated with `go generate`
from the release tags; the generator refuses an incomplete local tag set, so run
`git fetch --tags` first). Anything else, including a `plugins` path that is a
symlink or not a directory, stops the operation before any plugin changes and
names the path to move or delete. A symlinked config root is followed. Install,
sync, and upgrade snapshot every plugin path install can write or remove, and
post-sync verification checks that every retired plugin is gone for OpenCode and
Kilocode. Uninstall removes only bytes the same registry recognizes and leaves a
symlinked `plugins` directory and its contents untouched.

Install and sync also remove the retired agents earlier releases wrote to the
settings file, on both runtime majors: `sdd-orchestrator` and `sdd-<phase>`
entries, their profile-suffixed copies (`sdd-apply-fallback`), every entry of
the plural `agents` map 3.7.0 left in some configs (OpenCode 1.x refuses that
map, #5182), and the orchestrator `task` permissions that named a removed
agent. The old `sdd-*` wildcard permission stays while any agent it matches
remains, in the settings or as a markdown agent in an `agent/` or `agents/`
directory OpenCode loads. An entry counts as Gentle AI's when it carries the 3.x
`__managed_by: gentle-ai/sdd` marker or every field holds a value some release
wrote (the registry in `internal/components/legacyassets/`, generated with the
native agent registry). Global runs also remove the `prompts/sdd/*.md` files
those agents loaded when their bytes match a release; a `prompts/sdd` that is
a symlink is left untouched, like a symlinked `plugins` directory. Only the
removed members are edited, so JSONC comments elsewhere survive; an entry with
a comment inside it or directly above it, any other same-name entry, and an
edited prompt are preserved and listed under manual actions. In a plain
`.json` file Gentle AI's writers do not keep comments, so a commented entry is
removed by a later sync. A workspace sync edits only the project settings
file. The settings file and prompts are in the install, sync, and upgrade
snapshots.

The managed `gentle-orchestrator` relays blocking prompts through the native
`question` tool, which OpenCode 1.x denies to custom agents, so install and sync
set its `permission.question` to `"allow"` on both majors (OpenCode and Kilo,
#4816). They write nothing when the user already set a question rule for it, or
has a deny that covers the tool, globally or on the orchestrator (`agent` or
native `agents` entry):

- `permission` set to `"deny"`, or a `"*"` or `question` rule of `"deny"`;
- a `question` pattern map with `"*": "deny"`;
- `tools` with `question: false`;
- a native `permissions` rule with action `"*"` or `question`, effect `"deny"`,
  and resource `"*"` or no resource.

Agent rules are evaluated after global ones and the last match wins, so an
agent-level `"allow"` would override that deny. Uninstall removes the `"allow"`
only when the
orchestrator's permission object still has the shape install wrote, `question`
beside a `task` map of Gentle AI delegation grants. Otherwise it keeps the
value and lists it under manual actions.

The orchestrator delegates only to Gentle AI agents. Install and sync write its
`permission.task` as `"*": "deny"` followed by an `"allow"` for every Gentle AI
agent; the wildcard comes first because the last matching rule wins. Without it,
OpenCode 2 can route delegation to its built-in `explore` or `general` subagent,
which has no skill tool. A wildcard task rule the user already set is kept, and
uninstall removes the wildcard deny once the Gentle AI grants are gone.

Every install and sync writer of `opencode.jsonc` rewrites only the top-level
values it owns (the managed agents, `default_agent`, `share`, `mcp`,
`permission`, `theme`), so comments and trailing commas elsewhere survive on
both runtime majors. Before any file changes, install and sync refuse a document
those writers cannot edit that way: malformed JSONC, duplicate keys, or an
escaped key spelling or a comment inside a value a selected writer touches. Move
the comment outside that value, or spell the key plainly, and retry. Kilocode
goes through the same writers, but its `opencode.json` is strict JSON.

Stable OpenCode **2.x hosts from 2.0.25 onward**, including 2.3.0, provide
`@opencode/plugin` through their runtime. Install and sync therefore do not require
a local SDK or propose installing one on these hosts, even when the configuration
has Bun ownership markers. A local SDK remains optional for plugin development,
type-checking and local tests; Gentle AI does not change that package tree.

Older V2 hosts still require a stable local SDK from **2.0.4 onward within 2.x**.
A missing SDK, an older release, a prerelease or another SDK major is refused,
and the refusal names the version it found. `gentle-ai sync --dry-run` reports it
as a `Would stop:` line without installing anything. The manual command pins
`@opencode/plugin@2.0.4` exactly; Bun-owned packages are never provisioned
automatically. Unknown, unsupported or prerelease host versions retain their
existing refusal rather than assuming host module availability.

The host capability threshold is not a claim that every managed-plugin API has
been certified on every later release or operating system. Released SDK type
contracts and actual host activation remain separate verification boundaries.

A config directory that predates V2 can still hold the V1 SDK
`@opencode-ai/plugin` and its peer-installed `@opentui` packages. Those conflict
with the optional `@opentui/core` peer of `@opencode/plugin`, so npm stops with
`ERESOLVE`. When the V1 SDK is present, the npm refusal says so and prints the
same exact install with `--force`, which accepts that optional peer mismatch
and, in the #5208 report, removed no packages. Do not use `--legacy-peer-deps`
or uninstall `@opencode-ai/plugin`: both prune the peer-installed `@opentui`
and `solid-js` packages that existing OpenCode TUI plugins load.

The local conformance harness uses disposable configuration, an allowlisted
environment, fixture authentication and process cleanup. Its loopback mode requires
a supported per-process network guard and never uses an external model. CI checks
released SDK types and fixture unit tests; it does not imply that the Darwin-only
organic host fixture ran on every supported operating system. The broader runtime
matrix (other V2 releases, operating systems, and real reviewer models) remains
unproven.

The opt-in real-host Go tests (`GENTLE_AI_REAL_OPENCODE`, `GENTLE_AI_REAL_PYTHON`,
`GENTLE_AI_REAL_OPENCODE_SDK`, and the real-npm fixtures) require
`GENTLE_AI_APPROVED_TMPDIR` to name the approved absolute temporary root, with
`TMPDIR` equal to it; they fail with that message when it is absent.

### Generic-only host check

Select the host release independently of the existing SDK 2.0.4 fixture:

```sh
python3 -B scripts/test-opencode-v2-host.py /path/to/opencode /path/to/node_modules \
  --host-version 2.0.18 --temp-root "$TMPDIR" --generic-task-only
```

The temporary root must already exist and be writable; an explicitly provided
`TMPDIR` also works without `--temp-root`. Both version and server subprocesses
run under the Darwin loopback-only network sandbox, with isolated HOME/XDG/TMPDIR
and explicit config/test-home directories. No dependencies are installed.

This mode checks only generic foreground dispatch, raw output, hooks, inherited
instructions and tool inventory. It does not copy a native binary or call a shell.
The harness has 66 fixture unit tests (`python3 -m unittest test_opencode_v2_host_test`
from `scripts/`). An isolated OpenCode 2.0.18 run with SDK 2.0.4
also passed in both global and project scopes: four managed plugins activated,
the foreground child returned the expected raw output, hook ordering and
instruction inheritance matched expectations, and the deny-all child exposed
no tools. External network access was blocked. This does not prove the TUI
installation path.
