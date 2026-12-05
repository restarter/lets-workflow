// Package wtcreator records who created a linked worktree (lets-t5nom): a
// `lets-creator` file in the worktree's own git dir, so the record lives and dies
// with the worktree and never collides across repositories.
//
// Leaf package: standard library only.
package wtcreator

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Creator values.
const (
	Go      = "go"
	Orca    = "orca"
	Unknown = "unknown" // no record (reported value; never written)
	file    = "lets-creator"
)

// ErrNotLinked: path is not a linked worktree (no `.git` file with a gitdir).
var ErrNotLinked = errors.New("not a linked worktree")

// ErrInvalid: a record file exists but holds neither go nor orca (empty, torn,
// hand-edited). It is never overwritten - the caller reports creator_unreadable.
var ErrInvalid = errors.New("creator record is not go or orca")

// ConflictError: a record with another value exists; it is never overwritten.
type ConflictError struct{ Have, Want string }

func (e *ConflictError) Error() string {
	return fmt.Sprintf("worktree already recorded as created by %s, not %s", e.Have, e.Want)
}

// Valid reports a writable value.
func Valid(v string) bool { return v == Go || v == Orca }

// gitDir resolves the worktree's own git dir from its `.git` file.
func gitDir(wt string) (string, error) {
	fi, err := os.Lstat(filepath.Join(wt, ".git"))
	if err != nil || !fi.Mode().IsRegular() {
		return "", ErrNotLinked
	}
	data, err := os.ReadFile(filepath.Join(wt, ".git"))
	if err != nil {
		return "", err
	}
	for _, l := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "gitdir:"); ok {
			d := strings.TrimSpace(v)
			if !filepath.IsAbs(d) {
				d = filepath.Join(wt, d)
			}
			if _, err := os.Stat(filepath.Join(filepath.Clean(d), "commondir")); err != nil {
				return "", ErrNotLinked // a submodule's .git file, not a linked worktree
			}
			return filepath.Clean(d), nil
		}
	}
	return "", ErrNotLinked
}

// File is the record's path for the worktree at wt (for messages); "" when wt is not
// a linked worktree.
func File(wt string) string {
	d, err := gitDir(wt)
	if err != nil {
		return ""
	}
	return filepath.Join(d, file)
}

// Of returns go | orca | unknown for the worktree at wt.
func Of(wt string) (string, error) {
	d, err := gitDir(wt)
	if err != nil {
		return Unknown, err
	}
	data, err := os.ReadFile(filepath.Join(d, file))
	if errors.Is(err, os.ErrNotExist) {
		return Unknown, nil
	}
	if err != nil {
		return Unknown, err
	}
	if v := strings.TrimSpace(string(data)); Valid(v) {
		return v, nil
	}
	return Unknown, ErrInvalid // present but not go/orca: routes treat it as unknown, Record refuses to overwrite
}

// Record writes v when no record exists; the same value is a no-op; another value
// is a *ConflictError; an invalid existing file is ErrInvalid (never overwritten).
// A record is never visible half-written: v is written and synced to a temp file in
// the same git dir, then hard-linked to the record path - os.Link fails with
// ErrExist when another writer won, and that complete record is judged instead.
// The temp file is always removed; any other failure leaves nothing behind.
func Record(wt, v string) error {
	if !Valid(v) {
		return fmt.Errorf("creator %q is not go or orca", v)
	}
	judge := func() (bool, error) { // done?, err
		have, err := Of(wt)
		switch {
		case err != nil:
			return true, err
		case have == v:
			return true, nil
		case have == Go || have == Orca:
			return true, &ConflictError{Have: have, Want: v}
		}
		return false, nil // absent
	}
	if done, err := judge(); done {
		return err
	}
	d, err := gitDir(wt)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(d, "."+file+"-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, werr := tmp.WriteString(v + "\n")
	if werr == nil {
		werr = tmp.Sync()
	}
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return werr
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	if err := os.Link(tmp.Name(), filepath.Join(d, file)); err != nil {
		if errors.Is(err, os.ErrExist) {
			if done, jerr := judge(); done {
				return jerr
			}
			return ErrInvalid // a record appeared but reads as absent: never overwritten
		}
		return err
	}
	return nil
}
