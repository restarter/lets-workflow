//go:build unix

package worktreecmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/fsutil"
	"github.com/restarter/lets-workflow/cli/internal/gitutil"
	"github.com/restarter/lets-workflow/cli/internal/wtcreator"
)

// CreatorOptions configures Creator.
type CreatorOptions struct {
	Path string // --path: the linked worktree (required)
	Set  string // --set go|orca: record the owner's answer; "" only reads
}

// Creator reports - or, with Set, records - who created the linked worktree at
// o.Path (lets-t5nom). The path must be a worktree git registers for the main
// checkout of the repository containing dir, and not that main checkout. A record is
// never overwritten: another value is creator_conflict, a file holding neither go nor
// orca is creator_unreadable.
func Creator(ctx context.Context, dir string, o CreatorOptions) (*CreatorResult, error) {
	res := &CreatorResult{Envelope: Envelope{SchemaVersion: SchemaVersion, Subcommand: "creator", Steps: []Step{}}}
	add := func(status, msg string) { res.Steps = append(res.Steps, Step{Status: status, Message: msg}) }
	fail := func(e *Error) (*CreatorResult, error) {
		res.OK = false
		res.Error = &ErrorInfo{Kind: e.Kind, Message: e.Message, Remediation: e.Remediation}
		return res, e
	}
	if o.Path == "" {
		return fail(&Error{Code: ExitUsage, Kind: "usage", Message: "--path is required"})
	}
	if o.Set != "" && !wtcreator.Valid(o.Set) {
		return fail(&Error{Code: ExitUsage, Kind: "usage", Message: fmt.Sprintf("--set %q is not go or orca", o.Set)})
	}
	path, err := filepath.Abs(o.Path)
	if err != nil {
		return fail(&Error{Code: ExitUsage, Kind: "usage", Message: err.Error()})
	}
	_, mainRoot := gitutil.DetectInsideWorktreeAt(dir)
	if mainRoot == "" {
		return fail(&Error{Code: ExitNotInRepo, Kind: "not_in_repo", Message: "not inside a git repository"})
	}
	if real, rerr := filepath.EvalSymlinks(mainRoot); rerr == nil {
		mainRoot = real
	}
	res.ProjectRoot = mainRoot
	notLinked := func(why string) (*CreatorResult, error) {
		return fail(&Error{Code: ExitUsage, Kind: "not_a_linked_worktree", Message: path + " " + why,
			Remediation: "pass --path of a linked worktree of this repository (`lets worktree list`)"})
	}
	if fsutil.SameDir(path, mainRoot) {
		return notLinked("is the main checkout - it has no creator")
	}
	gctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	paths := worktreePaths(gctx, mainRoot)
	cancel()
	if !slices.ContainsFunc(paths, func(p string) bool { return fsutil.SameDir(p, path) }) {
		return notLinked("is not a worktree git registers for " + mainRoot)
	}
	if real, rerr := filepath.EvalSymlinks(path); rerr == nil {
		path = real
	}
	info := &CreatorInfo{Path: path, Creator: wtcreator.Unknown}
	res.Creator = info

	if o.Set != "" {
		var ce *wtcreator.ConflictError
		switch err := wtcreator.Record(path, o.Set); {
		case errors.As(err, &ce):
			info.Creator, info.Recorded = ce.Have, true
			return fail(&Error{Code: ExitCreatorConflict, Kind: "creator_conflict", Message: err.Error() + "; nothing was written",
				Remediation: "the record is never overwritten - remove the worktree through its " + ce.Have + " route"})
		case errors.Is(err, wtcreator.ErrInvalid):
			return fail(&Error{Code: ExitCreatorUnreadable, Kind: "creator_unreadable",
				Message:     wtcreator.File(path) + " holds neither go nor orca; nothing was overwritten",
				Remediation: "fix or delete that file by hand, then --set again"})
		case errors.Is(err, wtcreator.ErrNotLinked):
			return notLinked("has no linked git dir")
		case err != nil:
			return fail(&Error{Code: ExitFilesystem, Kind: "creator_write_failed", Message: err.Error(), Cause: err})
		}
		info.Creator, info.Recorded = o.Set, true
		res.OK = true
		add(StepOK, "creator recorded: "+o.Set)
		return res, nil
	}

	v, err := wtcreator.Of(path)
	switch {
	case errors.Is(err, wtcreator.ErrInvalid):
		add(StepWarn, wtcreator.File(path)+" holds neither go nor orca - reported as unknown")
	case errors.Is(err, wtcreator.ErrNotLinked):
		return notLinked("has no linked git dir")
	case err != nil:
		add(StepWarn, "creator record unreadable ("+err.Error()+") - reported as unknown")
	}
	info.Creator, info.Recorded = v, wtcreator.Valid(v)
	res.OK = true
	add(StepOK, "creator: "+v)
	return res, nil
}

// RenderCreator writes the creator line (or the steps on an error).
func RenderCreator(w io.Writer, res *CreatorResult) {
	if res.Error != nil || res.Creator == nil {
		RenderSteps(w, res.Envelope)
		return
	}
	for _, s := range res.Steps {
		if s.Status == StepWarn {
			fmt.Fprintf(w, "[%s] %s\n", s.Status, s.Message)
		}
	}
	fmt.Fprintln(w, res.Creator.Creator)
}
