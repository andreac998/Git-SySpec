package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/drift"
	"github.com/andreac998/Git-SySpec/internal/errs"
)

func renderMarkdownDrift(w io.Writer, rep *drift.Report, warnings []errs.Warning) {
	statusBadge := "All specifications aligned"
	if rep.HasBlockingDrift {
		statusBadge = "Blocking specification drift detected"
	}
	fmt.Fprintf(w, "### `git-syspec` Drift Report — %s\n\n", statusBadge)
	fmt.Fprintf(w, "- **Mode:** `%s` | **Ref:** `%s` | **Commit:** `%s`\n", rep.Mode, emptyDash(rep.PinnedRef), shortSHA(rep.ResolvedCommit))
	if rep.UpdateAvailable {
		fmt.Fprintf(w, "- **Upstream update available:** `%s` (diverged=%v)\n", shortSHA(rep.UpstreamLatest), rep.RefDiverged)
	}
	if rep.SkippedOtherRepos > 0 {
		fmt.Fprintf(w, "- **Scope:** `this-repo` (skipped `%d` specs targeting other repositories)\n", rep.SkippedOtherRepos)
	}
	fmt.Fprintln(w)

	if len(rep.Specs) == 0 {
		fmt.Fprintln(w, "_No specifications matched._")
	} else {
		fmt.Fprintln(w, "| Specification | Status | Expected SHA | Current SHA | Commit | Details |")
		fmt.Fprintln(w, "| :--- | :--- | :--- | :--- | :--- | :--- |")
		for _, item := range rep.Specs {
			fmt.Fprintf(w, "| `%s` | `%s` | `%s` | `%s` | `%s` | %s |\n",
				item.SpecPath,
				item.Status,
				shortSHA(item.ExpectedSHA256),
				shortSHA(item.CurrentSHA256),
				shortSHA(item.CommitSHA),
				formatSpecDetailsPlain(item),
			)
		}
	}

	if len(rep.OpenProposals) > 0 {
		fmt.Fprintf(w, "\n#### Open Proposals (%d)\n\n", len(rep.OpenProposals))
		for _, op := range rep.OpenProposals {
			fmt.Fprintf(w, "- `%s` → `%s` (%s)\n", emptyDash(op.SpecPath), op.Branch, op.Source)
		}
	}

	if len(warnings) > 0 {
		fmt.Fprintf(w, "\n#### Warnings (%d)\n\n", len(warnings))
		for _, wn := range warnings {
			fmt.Fprintf(w, "- **%s:** %s\n", wn.Code, wn.Message)
		}
	}

	if rep.HasBlockingDrift {
		fmt.Fprintln(w, "\n> **Next step:** Inspect drifted specs with `git syspec diff --spec <specPath>`, implement required changes, commit code, and run `git syspec mark --spec <specPath> --commit HEAD --files-mode merge --stage`.")
	}
}

func renderGitHubDrift(w io.Writer, rep *drift.Report, warnings []errs.Warning) {
	for _, wn := range warnings {
		fmt.Fprintf(w, "::warning title=git-syspec %s::%s\n", wn.Code, escapeGitHubProp(wn.Message))
	}
	if rep.RefDiverged {
		fmt.Fprintf(w, "::error file=.syspec.json,title=REF_DIVERGED::Upstream ref %s diverged non-fast-forward to %s\n",
			escapeGitHubProp(rep.PinnedRef), shortSHA(rep.UpstreamLatest))
	}
	for _, item := range rep.Specs {
		if errs.IsBlockingDriftStatus(item.Status) {
			fmt.Fprintf(w, "::error file=.syspec.json,title=%s::%s (expected=%s current=%s)\n",
				item.Status,
				escapeGitHubProp(item.SpecPath),
				shortSHA(item.ExpectedSHA256),
				shortSHA(item.CurrentSHA256),
			)
			continue
		}
		if item.Status == errs.StatusUnknown && rep.HasBlockingDrift {
			fmt.Fprintf(w, "::error file=.syspec.json,title=UNKNOWN::Specification %s has no mapped implementation\n", escapeGitHubProp(item.SpecPath))
			continue
		}
		if len(item.Signals) > 0 {
			fmt.Fprintf(w, "::warning file=.syspec.json,title=%s::%s (%s)\n",
				strings.Join(item.Signals, ","),
				escapeGitHubProp(item.SpecPath),
				escapeGitHubProp(formatSpecDetailsPlain(item)),
			)
		}
	}
}

func formatSpecDetailsPlain(item drift.SpecDriftItem) string {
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
	if len(details) == 0 {
		return "-"
	}
	return strings.Join(details, " | ")
}

func escapeGitHubProp(s string) string {
	r := strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
	return r.Replace(s)
}

func emptyDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
