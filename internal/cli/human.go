package cli

import (
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/andreac998/Git-SySpec/internal/drift"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/propose"
	"github.com/andreac998/Git-SySpec/internal/specs"
)

const (
	ansiReset  = "\x1b[0m"
	ansiBold   = "\x1b[1m"
	ansiDim    = "\x1b[2m"
	ansiRed    = "\x1b[31m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"
	ansiCyan   = "\x1b[36m"
)

// supportsColor returns true only when w is an interactive TTY and NO_COLOR is unset.
func supportsColor(w io.Writer) bool {
	if strings.TrimSpace(os.Getenv("NO_COLOR")) != "" {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb") {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

type styler struct {
	color bool
}

func (s styler) wrap(code, text string) string {
	if !s.color || text == "" {
		return text
	}
	return code + text + ansiReset
}

func (s styler) status(st string) string {
	switch st {
	case errs.StatusAligned:
		return s.wrap(ansiGreen, "✓ "+st)
	case errs.StatusUnknown:
		return s.wrap(ansiCyan, "? "+st)
	case errs.StatusBuilding:
		return s.wrap(ansiYellow, "⚙ "+st)
	case errs.StatusSpecDrift, errs.StatusSpecRemoved, errs.StatusCommitOrphaned, errs.StatusCaseMismatch:
		return s.wrap(ansiRed, "✗ "+st)
	case errs.StatusSpecMoved, errs.StatusFilterChanged, errs.StatusShallowHistory:
		return s.wrap(ansiYellow, "! "+st)
	default:
		return s.wrap(ansiCyan, st)
	}
}

func renderHuman(stdout, stderr io.Writer, env Envelope) int {
	st := styler{color: supportsColor(stdout)}
	errSt := styler{color: supportsColor(stderr)}

	for _, w := range env.Warnings {
		fmt.Fprintf(stderr, "%s %s\n", errSt.wrap(ansiYellow, "warning ["+w.Code+"]:"), w.Message)
	}
	if env.Error != nil {
		fmt.Fprintf(stderr, "%s %s\n", errSt.wrap(ansiRed, "error ["+env.Error.Code+"]:"), env.Error.Message)
		return env.ExitCode
	}

	switch env.Command {
	case "version":
		fmt.Fprintf(stdout, "git-syspec %s (MIT License)\n", env.Version)
		return env.ExitCode
	case "drift":
		if rep, ok := env.Data.(*drift.Report); ok && rep != nil {
			renderHumanDrift(stdout, st, rep)
			return env.ExitCode
		}
	case "start":
		if res, ok := env.Data.(*drift.StartResult); ok && res != nil {
			renderHumanStart(stdout, st, res)
			return env.ExitCode
		}
	case "propose":
		if res, ok := env.Data.(*propose.Result); ok && res != nil {
			renderHumanPropose(stdout, st, res)
			return env.ExitCode
		}
	case "sync":
		if res, ok := env.Data.(*SyncResult); ok && res != nil {
			renderHumanSync(stdout, st, res)
			return env.ExitCode
		}
	case "prune":
		if res, ok := env.Data.(*drift.PruneResult); ok && res != nil {
			renderHumanPrune(stdout, st, res)
			return env.ExitCode
		}
	case "show":
		if res, ok := env.Data.(*specs.ShowResult); ok && res != nil {
			renderHumanShow(stdout, st, res)
			return env.ExitCode
		}
	case "diff":
		if res, ok := env.Data.(*specs.MultiDiffResult); ok && res != nil {
			renderHumanMultiDiff(stdout, st, res)
			return env.ExitCode
		}
		if res, ok := env.Data.(*specs.DiffResult); ok && res != nil {
			renderHumanDiff(stdout, st, res)
			return env.ExitCode
		}
	case "doctor":
		if res, ok := env.Data.(*drift.DoctorReport); ok && res != nil {
			renderHumanDoctor(stdout, st, res)
			return env.ExitCode
		}
	case "init":
		if m, ok := env.Data.(map[string]any); ok {
			renderHumanInit(stdout, st, m)
			return env.ExitCode
		}
	case "mark":
		if res, ok := env.Data.(*drift.UnmarkResult); ok && res != nil {
			renderHumanUnmarkResult(stdout, st, res)
			return env.ExitCode
		}
		if res, ok := env.Data.(*drift.BatchMarkResult); ok && res != nil {
			renderHumanBatchMarkResult(stdout, st, res)
			return env.ExitCode
		}
		if res, ok := env.Data.(*drift.MarkResult); ok && res != nil {
			renderHumanMarkResult(stdout, st, res)
			return env.ExitCode
		}
	}

	fmt.Fprintf(stdout, "git-syspec %s: ok\n", env.Command)
	return env.ExitCode
}

func renderHumanDrift(w io.Writer, st styler, rep *drift.Report) {
	refPart := rep.PinnedRef
	if refPart == "" {
		refPart = "(local)"
	}
	fmt.Fprintf(w, "%s  mode=%s  ref=%s  commit=%s\n",
		st.wrap(ansiBold, "git-syspec drift"),
		rep.Mode,
		refPart,
		shortSHA(rep.ResolvedCommit),
	)
	if rep.UpdateAvailable {
		flag := st.wrap(ansiYellow, "update available")
		if rep.RefDiverged {
			flag = st.wrap(ansiRed, "REF_DIVERGED (non-fast-forward)")
		}
		fmt.Fprintf(w, "  upstream: %s (%s)\n", shortSHA(rep.UpstreamLatest), flag)
	}

	dirtySummary := "clean"
	if rep.CodeRepoDirty.Dirty {
		dirtySummary = st.wrap(ansiYellow, formatDirtyFlags(rep.CodeRepoDirty.HasStaged, rep.CodeRepoDirty.HasUnstaged, rep.CodeRepoDirty.HasUntracked))
	}
	if rep.SpecsDirty != nil {
		specsSum := "clean"
		if rep.SpecsDirty.Dirty {
			specsSum = st.wrap(ansiYellow, formatDirtyFlags(rep.SpecsDirty.HasStaged, rep.SpecsDirty.HasUnstaged, rep.SpecsDirty.HasUntracked))
		}
		fmt.Fprintf(w, "  working trees: code=%s  specs=%s\n", dirtySummary, specsSum)
	} else {
		fmt.Fprintf(w, "  code repo: %s\n", dirtySummary)
	}
	if rep.SkippedOtherRepos > 0 {
		noun := "specs"
		if rep.SkippedOtherRepos == 1 {
			noun = "spec"
		}
		fmt.Fprintf(w, "  scope:     this-repo (skipped %d %s targeting other repos; pass --all-repos to view all)\n", rep.SkippedOtherRepos, noun)
	}

	fmt.Fprintln(w)
	if len(rep.Specs) == 0 {
		fmt.Fprintln(w, "  (no specifications indexed)")
	} else {
		tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n",
			st.wrap(ansiBold, "SPEC PATH"),
			st.wrap(ansiBold, "STATUS"),
			st.wrap(ansiBold, "COMMIT"),
			st.wrap(ansiBold, "SIGNALS / DETAILS"),
		)
		for _, item := range rep.Specs {
			var details []string
			if item.Building != nil {
				var bParts []string
				if item.Building.Assignee != "" {
					bParts = append(bParts, "by "+item.Building.Assignee)
				}
				if item.Building.Branch != "" {
					bParts = append(bParts, "branch "+item.Building.Branch)
				}
				if item.Building.Note != "" {
					bParts = append(bParts, item.Building.Note)
				}
				if len(bParts) > 0 {
					details = append(details, strings.Join(bParts, ", "))
				}
			} else if item.Branch != "" {
				details = append(details, "branch "+item.Branch)
			}
			if len(item.Signals) > 0 {
				details = append(details, strings.Join(item.Signals, ", "))
			}
			if item.ToPath != "" {
				details = append(details, "-> "+item.ToPath)
			}
			if item.ActualCasePath != "" {
				details = append(details, "disk: "+item.ActualCasePath)
			}
			if len(item.ShiftedFiles) > 0 {
				details = append(details, "shifted: "+strings.Join(item.ShiftedFiles, ", "))
			}
			if item.RevertingCommit != "" {
				details = append(details, "reverted by "+shortSHA(item.RevertingCommit))
			}
			detailStr := "-"
			if len(details) > 0 {
				detailStr = strings.Join(details, " | ")
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n",
				item.SpecPath,
				st.status(item.Status),
				shortSHA(item.CommitSHA),
				detailStr,
			)
		}
		_ = tw.Flush()
	}

	if len(rep.OpenProposals) > 0 {
		fmt.Fprintf(w, "\n%s (%d)\n", st.wrap(ansiBold, "Open Proposals:"), len(rep.OpenProposals))
		for _, op := range rep.OpenProposals {
			label := op.Branch
			if op.SpecPath != "" {
				label = op.SpecPath + " -> " + op.Branch
			}
			fmt.Fprintf(w, "  - %s [%s]\n", label, op.Source)
		}
	}

	if st.color && len(rep.Specs) > 0 {
		hasActionable := false
		for _, item := range rep.Specs {
			if item.Status != errs.StatusAligned {
				hasActionable = true
				break
			}
		}
		if hasActionable {
			fmt.Fprintf(w, "\n%s\n", st.wrap(ansiDim, "Tip: run 'git syspec diff' to inspect drift or 'git syspec view' to browse specs."))
		}
	}
}

func renderHumanInit(w io.Writer, st styler, data map[string]any) {
	fmt.Fprintf(w, "%s\n", st.wrap(ansiGreen, "✓ git-syspec initialized"))
	fmt.Fprintf(w, "  config:   %v\n", data["configPath"])
	fmt.Fprintf(w, "  mode:     %v\n", data["mode"])
	if url, _ := data["url"].(string); url != "" {
		fmt.Fprintf(w, "  remote:   %s (ref=%v, commit=%s)\n", url, data["pinnedRef"], shortSHA(fmt.Sprint(data["resolvedCommit"])))
	}
	if dir, _ := data["embeddedDir"].(string); dir != "" {
		fmt.Fprintf(w, "  embedded: %s\n", dir)
	}
	fmt.Fprintf(w, "  preserved mappings: %v\n", data["preservedMappings"])
	if dir, _ := data["embeddedDir"].(string); dir != "" {
		fmt.Fprintf(w, "\n%s\n  1. Add a spec inside %s/ and commit it (git -C %s add . && git -C %s commit -m \"docs: add spec\")\n  2. Run 'git syspec drift' (or 'git syspec view') to inspect your specs\n",
			st.wrap(ansiBold, "Next:"), dir, dir, dir)
	} else {
		fmt.Fprintf(w, "\n%s\n  1. Run 'git syspec drift' to inspect specifications for this repository\n  2. Run 'git syspec view' to browse specs in your browser\n",
			st.wrap(ansiBold, "Next:"))
	}
}

func renderHumanMarkResult(w io.Writer, st styler, res *drift.MarkResult) {
	fmt.Fprintf(w, "%s %s -> %s\n",
		st.wrap(ansiGreen, "✓ marked"),
		res.SpecPath,
		shortSHA(res.CommitSHA),
	)
	fmt.Fprintf(w, "  specSha256:  %s\n", shortSHA(res.SpecSHA256))
	if res.Branch != "" {
		fmt.Fprintf(w, "  branch:      %s\n", res.Branch)
	}
	if res.Committed {
		fmt.Fprintf(w, "  committed:   %s\n", shortSHA(res.ConfigCommitSHA))
	} else {
		fmt.Fprintf(w, "  staged:      %v  (configDirty=%v)\n", res.Staged, res.ConfigDirty)
	}
}

func renderHumanBatchMarkResult(w io.Writer, st styler, res *drift.BatchMarkResult) {
	noun := "specs"
	if res.Count == 1 {
		noun = "spec"
	}
	fmt.Fprintf(w, "%s %d %s -> %s\n",
		st.wrap(ansiGreen, "✓ marked"),
		res.Count,
		noun,
		shortSHA(res.CommitSHA),
	)
	if res.Branch != "" {
		fmt.Fprintf(w, "  branch:      %s\n", res.Branch)
	}
	for _, r := range res.Results {
		fmt.Fprintf(w, "  - %s (sha256=%s)\n", r.SpecPath, shortSHA(r.SpecSHA256))
	}
	if res.Committed {
		fmt.Fprintf(w, "  committed:   %s\n", shortSHA(res.ConfigCommitSHA))
	} else {
		fmt.Fprintf(w, "  staged:      %v  (configDirty=%v)\n", res.Staged, res.ConfigDirty)
	}
}

func renderHumanUnmarkResult(w io.Writer, st styler, res *drift.UnmarkResult) {
	if res.Count == 0 {
		fmt.Fprintf(w, "%s\n", st.wrap(ansiGreen, "✓ no missing mappings to remove"))
		return
	}
	noun := "mappings"
	if res.Count == 1 {
		noun = "mapping"
	}
	fmt.Fprintf(w, "%s %d %s\n",
		st.wrap(ansiGreen, "✓ removed"),
		res.Count,
		noun,
	)
	for _, p := range res.Removed {
		fmt.Fprintf(w, "  - %s\n", p)
	}
	if res.Committed {
		fmt.Fprintf(w, "  committed:   %s\n", shortSHA(res.ConfigCommitSHA))
	} else {
		fmt.Fprintf(w, "  staged:      %v  (configDirty=%v)\n", res.Staged, res.ConfigDirty)
	}
}

func renderHumanStart(w io.Writer, st styler, res *drift.StartResult) {
	icon := "⚙ " + res.Action
	color := ansiYellow
	if res.Action == "cancelled" {
		icon = "✓ cancelled"
		color = ansiGreen
	} else if res.Action == "unchanged" {
		icon = "• unchanged"
		color = ansiCyan
	}
	fmt.Fprintf(w, "%s %s (%s)\n", st.wrap(color, icon+":"), res.SpecPath, res.Status)
	if res.Building != nil {
		if res.Building.Assignee != "" {
			fmt.Fprintf(w, "  assignee:  %s\n", res.Building.Assignee)
		}
		if res.Building.Branch != "" {
			fmt.Fprintf(w, "  branch:    %s\n", res.Building.Branch)
		}
		if res.Building.Note != "" {
			fmt.Fprintf(w, "  note:      %s\n", res.Building.Note)
		}
		if res.Building.StartedAt != "" {
			fmt.Fprintf(w, "  startedAt: %s\n", res.Building.StartedAt)
		}
	}
	if res.Committed {
		fmt.Fprintf(w, "  committed: %s\n", shortSHA(res.ConfigCommitSHA))
	} else {
		fmt.Fprintf(w, "  staged:    %v  (configDirty=%v)\n", res.Staged, res.ConfigDirty)
	}
}

func renderHumanPropose(w io.Writer, st styler, res *propose.Result) {
	fmt.Fprintf(w, "%s %s (%s)\n",
		st.wrap(ansiGreen, "✓ proposal "+res.Action+":"),
		res.SpecPath,
		res.Mode,
	)
	fmt.Fprintf(w, "  branch:  %s (%s)\n", res.Branch, shortSHA(res.CommitSHA))
	if res.PatchPath != "" {
		fmt.Fprintf(w, "  patch:   %s\n", res.PatchPath)
	}
	fmt.Fprintf(w, "  pushed:  %v\n", res.Pushed)
	if res.PRURL != "" {
		state := "created"
		if res.PRUpdated {
			state = "updated"
		}
		fmt.Fprintf(w, "  PR (%s): %s (%s)\n", res.PRProvider, res.PRURL, state)
	} else if res.ManualPRURL != "" {
		fmt.Fprintf(w, "  manual PR: %s\n", res.ManualPRURL)
	}
	if res.DegradedCode != "" {
		fmt.Fprintf(w, "  %s %s\n", st.wrap(ansiYellow, "degraded ["+res.DegradedCode+"]:"), res.DegradedMessage)
	}
}

func renderHumanSync(w io.Writer, st styler, res *SyncResult) {
	status := "up-to-date"
	if res.Updated {
		status = "updated"
	}
	fmt.Fprintf(w, "%s (%s, %s)\n", st.wrap(ansiGreen, "✓ git-syspec sync:"), res.Mode, status)
	if res.PinnedRef != "" {
		fmt.Fprintf(w, "  ref:     %s\n", res.PinnedRef)
	}
	fmt.Fprintf(w, "  commit:  %s -> %s\n", shortSHA(res.PreviousCommit), shortSHA(res.ResolvedCommit))
	if res.RefDiverged {
		fmt.Fprintf(w, "  %s\n", st.wrap(ansiYellow, "warning: non-fast-forward ref divergence accepted (--allow-diverged)"))
	}
	if res.Committed {
		fmt.Fprintf(w, "  committed: %s\n", shortSHA(res.ConfigCommitSHA))
	} else {
		fmt.Fprintf(w, "  staged:  %v  (configDirty=%v)\n", res.Staged, res.ConfigDirty)
	}
	if res.Pruned != nil {
		fmt.Fprintf(w, "  pruned:  %d removed, %d kept\n", len(res.Pruned.Removed), len(res.Pruned.Kept))
	}
}

func renderHumanPrune(w io.Writer, st styler, res *drift.PruneResult) {
	prefix := "✓ git-syspec prune:"
	if res.DryRun {
		prefix = "! git-syspec prune (dry-run):"
	}
	fmt.Fprintf(w, "%s %d removed, %d kept\n", st.wrap(ansiGreen, prefix), len(res.Removed), len(res.Kept))
	for _, r := range res.Removed {
		label := r.Branch
		if label == "" {
			label = r.PatchPath
		}
		if label == "" {
			label = r.MetaPath
		}
		fmt.Fprintf(w, "  - remove %s [%s]\n", label, r.Reason)
	}
	for _, k := range res.Kept {
		label := k.Branch
		if label == "" {
			label = k.PatchPath
		}
		fmt.Fprintf(w, "  - keep   %s [%s]\n", label, k.Reason)
	}
}

func renderHumanShow(w io.Writer, st styler, res *specs.ShowResult) {
	if res.Kind == "directory" {
		fmt.Fprintf(w, "%s %s (sha256=%s, commit=%s, files=%d)\n\n",
			st.wrap(ansiBold, "spec directory:"),
			res.SpecPath,
			shortSHA(res.SpecSHA256),
			shortSHA(res.ResolvedCommit),
			len(res.Entries),
		)
		tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", "REL PATH", "SHA256", "BYTES", "BINARY")
		for _, e := range res.Entries {
			fmt.Fprintf(tw, "%s\t%s\t%d\t%v\n", e.RelPath, shortSHA(e.SHA256), e.Size, e.IsBinary)
		}
		_ = tw.Flush()
		return
	}
	if res.IsBinary {
		fmt.Fprintf(w, "[binary specification: %s, size=%d bytes, sha256=%s]\n", res.SpecPath, res.Size, shortSHA(res.SpecSHA256))
		return
	}
	if res.Truncated {
		fmt.Fprintf(w, "[truncated specification: %s, size=%d bytes exceeds --max-bytes, sha256=%s]\n", res.SpecPath, res.Size, shortSHA(res.SpecSHA256))
		return
	}
	fmt.Fprint(w, res.Content)
	if len(res.Content) > 0 && !strings.HasSuffix(res.Content, "\n") {
		fmt.Fprintln(w)
	}
}

func renderHumanMultiDiff(w io.Writer, st styler, res *specs.MultiDiffResult) {
	if res.Count == 0 {
		fmt.Fprintf(w, "%s all specifications are aligned (no spec drift).\n", st.wrap(ansiGreen, "✓ git-syspec diff:"))
		return
	}
	for i, d := range res.Diffs {
		if i > 0 {
			fmt.Fprintln(w)
		}
		renderHumanDiff(w, st, d)
	}
}

func renderHumanDiff(w io.Writer, st styler, res *specs.DiffResult) {
	fmt.Fprintf(w, "%s %s [%s] (%s -> %s)\n",
		st.wrap(ansiBold, "git-syspec diff:"),
		res.SpecPath,
		st.status(res.Status),
		shortSHA(res.BaseCommit),
		shortSHA(res.TargetCommit),
	)
	if !res.HasChanges {
		fmt.Fprintln(w, "  (no changes)")
		return
	}
	if res.IsBinary {
		fmt.Fprintln(w, "  [binary specification differs]")
		return
	}
	for _, line := range strings.Split(strings.TrimSuffix(res.UnifiedDiff, "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---"):
			fmt.Fprintln(w, st.wrap(ansiBold, line))
		case strings.HasPrefix(line, "@@"):
			fmt.Fprintln(w, st.wrap(ansiCyan, line))
		case strings.HasPrefix(line, "+"):
			fmt.Fprintln(w, st.wrap(ansiGreen, line))
		case strings.HasPrefix(line, "-"):
			fmt.Fprintln(w, st.wrap(ansiRed, line))
		default:
			fmt.Fprintln(w, line)
		}
	}
}

func renderHumanDoctor(w io.Writer, st styler, rep *drift.DoctorReport) {
	summary := st.wrap(ansiGreen, "✓ healthy")
	if !rep.Healthy {
		summary = st.wrap(ansiRed, "✗ issues detected")
	}
	fmt.Fprintf(w, "%s  %s\n\n", st.wrap(ansiBold, "git-syspec doctor"), summary)
	for _, c := range rep.Checks {
		badge := st.wrap(ansiGreen, "✓ ok")
		switch c.Status {
		case "warn":
			badge = st.wrap(ansiYellow, "! warn")
		case "fail":
			badge = st.wrap(ansiRed, "✗ fail")
		}
		fmt.Fprintf(w, "  %-20s %-8s %s\n", c.Name, badge, c.Message)
		if c.Remediation != "" {
			fmt.Fprintf(w, "  %-20s          fix: %s\n", "", c.Remediation)
		}
	}
}

func shortSHA(sha string) string {
	s := strings.TrimSpace(sha)
	if s == "" || s == "<nil>" {
		return "-"
	}
	if len(s) > 10 {
		return s[:10]
	}
	return s
}

func formatDirtyFlags(staged, unstaged, untracked bool) string {
	var parts []string
	if staged {
		parts = append(parts, "staged")
	}
	if unstaged {
		parts = append(parts, "unstaged")
	}
	if untracked {
		parts = append(parts, "untracked")
	}
	if len(parts) == 0 {
		return "dirty"
	}
	return "dirty(" + strings.Join(parts, ",") + ")"
}
