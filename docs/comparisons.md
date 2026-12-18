# How `git-syspec` Compares

`git-syspec` solves a focused, Git-native problem: **deterministic, cryptographic synchronization between canonical specifications and one or more code repositories (`1:N`)**. Below is an honest comparison with adjacent tools — most of which complement `git-syspec` rather than replace it.

## Comparison Matrix

| Tool / Approach | Primary Strength | What It Does **Not** Do | How `git-syspec` Fits |
| :--- | :--- | :--- | :--- |
| **ADRs** *(Architecture Decision Records)* | Capture immutable architectural context and *why* a decision was made | Do not track cryptographic `1:N` drift against code commits or gate PRs | Keep ADRs inside your `specs-repo` and track implementation alignment across repos with `git-syspec` |
| **OpenAPI / AsyncAPI / Protobuf** | Formal machine-readable interface schemas and code generation | Cover only wire interfaces; do not track behavioral Markdown specs or multi-repo rollout status | Store OpenAPI/Protobuf files alongside Markdown specs in `specs-repo`; `git-syspec` tracks drift on both |
| **GitHub Spec Kit / Kiro / BMAD** | Structured spec *authoring* methodologies and agent prompt workflows | Do not provide a standalone Git-native cryptographic drift engine, zero-checkout `1:N` bare cache, or CI exit-code gate | Author specs with your preferred methodology, then enforce versioning, drift detection, `BUILDING` coordination, and CI gates with `git-syspec` |
| **Linear / Jira / Task Master** | Sprint planning, issue tracking, and ephemeral work item management | Ephemeral tickets are not versioned canonical truth bound to Git commits | Link tickets in PRs/commit notes while keeping durable requirements in Git with `git-syspec` |
| **Git Submodules / Subtrees** | Embed another Git repository directly in the working tree | Dirty checkout trees, fragile submodule pointer updates, no semantic drift/proposal/anti-loop workflow | `git-syspec` uses a zero-checkout shared bare cache in `git-common-dir`, isolated proposals (`propose`), and structured `--json` / MCP output |

## Better Together

### 1. OpenAPI + Markdown Behavioral Specs + `git-syspec`
Keep `specs/orders-openapi.yaml` and `specs/orders-rules.md` in a single `specs-repo`. When the API contract changes, both `service-api` and `web-client` detect `SPEC_DRIFT` independently, inspect exact changes with `git syspec diff`, and align at their own pace.

### 2. ADRs + `git-syspec`
Store ADRs in `specs/adr/*.md`. When a cross-cutting architectural decision is adopted, every affected service repository tracks the ADR commit via `.syspec.json` so leadership can see which services are `ALIGNED`, `BUILDING`, or still `UNKNOWN`.

### 3. Coding Agents (Antigravity, Pi, OMP, VS Code, Claude Code, Copilot, Cursor, Windsurf) + `git-syspec`
Pair your preferred coding agent with `git syspec init --agent-preset auto --mcp`, `skills/git-syspec/SKILL.md` (`npx skills add andreac998/Git-SySpec`), and `git syspec mcp`. Agents read live specifications zero-checkout, respect teammates' `BUILDING` specs, avoid duplicate PRs via `openProposals`, and leave clean, auditable commit histories.
