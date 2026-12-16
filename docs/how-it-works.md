# How `git-syspec` Works

`git-syspec` is a Git-native synchronization layer that binds canonical specifications to exact code commits — without cloud services, daemons, or extra runtimes.

## 1. The `1:N` Topology

A single canonical `specs-repo` can drive any number of independent code repositories, CI pipelines, and coding agents:

```mermaid
flowchart LR
    Specs["Canonical specs-repo<br/>(specs/*.md, OpenAPI, ADRs)"]

    subgraph CodeRepos["Code Repositories (each with .syspec.json)"]
        Backend["backend-api<br/>(Go / Java)"]
        Frontend["web-frontend<br/>(TypeScript)"]
        Mobile["mobile-app<br/>(Swift / Kotlin)"]
        Infra["infra-terraform<br/>(HCL)"]
    end

    CI["CI / PR Gate<br/>(git-syspec-action / GitLab CI)"]
    Agents["AI Coding Agents<br/>(AGENTS.md / Presets / MCP)"]

    Specs -->|zero-checkout bare cache| Backend
    Specs -->|zero-checkout bare cache| Frontend
    Specs -->|zero-checkout bare cache| Mobile
    Specs -->|zero-checkout bare cache| Infra
    Backend -->|propose PR| Specs
    Frontend -->|propose PR| Specs
    CI -.->|drift --fail-on-drift| CodeRepos
    Agents -.->|drift / show / diff / start / mark| CodeRepos
```

Each code repository tracks its own pinned commit (`resolvedCommit`) and its own commit-level implementation bindings (`mappings`) inside `.syspec.json`. Repositories never share release cadences or pollute each other with Git submodules.

### Declaring Target Repositories in Specs (`repo` / `repos` Frontmatter)

In a `1:N` topology, each specification can explicitly declare the canonical Git URL(s) of the code repository (or repositories) it applies to using YAML frontmatter:

```markdown
---
repos:
  - https://github.com/org/backend-api
  - https://github.com/org/web-frontend
---
# Authentication Specification
```

*(Single repository shorthand `repo: https://github.com/org/backend-api` is also supported. HTTPS, `.git`, and SSH forms like `git@github.com:org/backend-api.git` are normalized to the same canonical repository URL, with embedded credentials strictly rejected.)*
`git syspec drift --json`, MCP, and `git syspec view` expose these canonical URLs so teams and agents can filter specifications cleanly by target repository.

## 2. Specification Lifecycle

```mermaid
flowchart LR
    Init["git syspec init"] --> Drift["git syspec drift"]
    Drift -->|UNKNOWN / SPEC_DRIFT| Inspect["git syspec show / diff"]
    Inspect --> Start["git syspec start<br/>(BUILDING)"]
    Start --> Code["Implement & git commit"]
    Code --> Mark["git syspec mark --stage"]
    Mark --> CommitCfg["git commit .syspec.json<br/>(ALIGNED)"]
    Code -.->|spec needs clarification| Propose["git syspec propose<br/>(--push --create-pr)"]
    Propose -.->|PR merged upstream| Sync["git syspec sync --prune"]
    Sync --> Drift
```

- **`UNKNOWN`**: Newly discovered specification with no mapped implementation yet (non-blocking by default; optional `--fail-on-unknown` for strict CI).
- **`BUILDING`**: Claimed by a developer or agent via `git syspec start` (`assignee`, `branch`, `startedAt`, `note`) so teammates avoid duplicate work.
- **`ALIGNED`**: Bound to a reachable code `commitSha` whose `specSha256` matches the pinned specification.
- **`SPEC_DRIFT`**: An already-implemented specification changed upstream compared to the marked revision (`exit code 2` under `--fail-on-drift`).

## 3. `embedded` vs `remote` Mode

| Dimension | `embedded` Mode | `remote` Mode *(Recommended for teams)* |
| :--- | :--- | :--- |
| Where specs live | Isolated `.specs/` Git repo inside your code repo (auto-added to `.gitignore`) | Dedicated remote Git repository (`https://` or SSH) |
| Checkout footprint | Local working directory inside `.specs/` | **Zero-checkout** shared bare cache inside `git-common-dir` |
| Best for | Solo projects, prototypes, offline demos, quickstart | Multi-repo `1:N` architectures, team reviews, CI gating |
| Migration | Seamless `git syspec init --mode remote --remote <url>` preserves all `mappings` & `history` | Can also migrate back to `embedded` without data loss |

## 4. Why Hashing Is Deterministic Across OSes

Teams mix Windows (`CRLF`), macOS (Unicode NFD filenames), and Linux (`LF`) machines. Naive file hashing would produce false drift across operating systems. `git-syspec` computes canonical streaming SHA-256 in constant O(1) memory:

- **Paths:** Always normalized to Unicode **NFC** with POSIX `/` separators.
- **Text vs Binary:** Sniffs the first 8 KB for NUL (`0x00`) bytes and validates full UTF-8 across streaming chunk boundaries.
  - **Text files:** Strips leading UTF-8 BOM (`\uFEFF`) and normalizes `CRLF` → `LF` before hashing — so Windows and Linux compute the **exact same SHA-256**.
  - **Binary files:** Hashed over raw bytes untouched.
- **Git LFS pointers:** Recognized deterministically from pointer metadata (`LFS_POINTER_DETECTED`) without downloading large blobs.
- **Directory specs (`kind: "directory"`):** Applies `include`/`exclude` filters, sorts lexicographically by UTF-8 bytes, and hashes the canonical framing `<relPath_NFC_POSIX>\0<fileSha256>\n`.
