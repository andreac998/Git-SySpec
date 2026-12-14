# Claude Code Integration

Combine the `claude` preset (`CLAUDE.md`) with the portable Agent Skill (`skills/git-syspec/SKILL.md`) for full specification awareness in Claude Code.

## 1. Enable the `CLAUDE.md` Preset

```bash
git syspec init --agent-preset claude
```

This creates or updates `CLAUDE.md` with a compact adapter referencing `AGENTS.md` inside `<!-- syspec:start -->` / `<!-- syspec:end -->` markers.

## 2. Install the Portable Skill

Copy `skills/git-syspec/SKILL.md` into your repository or user Claude skills directory:

```bash
mkdir -p .claude/skills/git-syspec
cp skills/git-syspec/SKILL.md .claude/skills/git-syspec/SKILL.md
```

## 3. Optional Hook Guard Against `--amend` on Marked Commits

To prevent accidental `COMMIT_ORPHANED` anomalies, you can add a `PreToolUse` hook in `.claude/settings.json` that blocks `git commit --amend` when `HEAD` is already referenced in `.syspec.json`:

```json
{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [
          {
            "type": "command",
            "command": "python3 -c 'import json,sys,subprocess; d=json.load(sys.stdin); cmd=d.get(\"tool_input\",{}).get(\"command\",\"\"); head=subprocess.check_output([\"git\",\"rev-parse\",\"HEAD\"],text=True).strip() if \"--amend\" in cmd else \"\"; cfg=open(\".syspec.json\").read() if head else \"\"; sys.exit(2 if head and head in cfg else 0)'"
          }
        ]
      }
    ]
  }
}
```

## 4. Native MCP Integration

Claude Code can also invoke `git-syspec` tools natively via `git syspec mcp` — see [docs/mcp.md](../mcp.md).
