package wtcreator_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/restarter/lets-workflow/cli/internal/wtcreator"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// repoWithWorktree is a main checkout and one linked worktree of it.
func repoWithWorktree(t *testing.T) (main, wt string) {
	t.Helper()
	main, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git(t, main, "-c", "init.defaultBranch=main", "init", "-q")
	git(t, main, "-c", "user.email=t@e", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "base")
	wt = filepath.Join(t.TempDir(), "wt")
	git(t, main, "worktree", "add", "-q", "-b", "wt", wt)
	return main, wt
}

func TestRecordAndOf(t *testing.T) {
	_, wt := repoWithWorktree(t)
	if v, err := wtcreator.Of(wt); err != nil || v != wtcreator.Unknown {
		t.Fatalf("no record: %q, %v", v, err)
	}
	if err := wtcreator.Record(wt, wtcreator.Go); err != nil {
		t.Fatal(err)
	}
	if v, err := wtcreator.Of(wt); err != nil || v != wtcreator.Go {
		t.Errorf("recorded: %q, %v", v, err)
	}
	f := wtcreator.File(wt)
	if b, _ := os.ReadFile(f); string(b) != "go\n" || filepath.Base(f) != "lets-creator" {
		t.Errorf("file %s = %q", f, b)
	}
	if err := wtcreator.Record(wt, wtcreator.Go); err != nil {
		t.Errorf("same value is a no-op: %v", err)
	}
	var ce *wtcreator.ConflictError
	if err := wtcreator.Record(wt, wtcreator.Orca); !errors.As(err, &ce) || ce.Have != "go" || ce.Want != "orca" {
		t.Errorf("conflict: %v", err)
	}
	if v, _ := wtcreator.Of(wt); v != wtcreator.Go {
		t.Errorf("a conflict never overwrites: %q", v)
	}
	if err := wtcreator.Record(wt, "unknown"); err == nil {
		t.Error("unknown is never written")
	}
}

func TestRecord_RaceOneWinner(t *testing.T) {
	_, wt := repoWithWorktree(t)
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			v := wtcreator.Go
			if i%2 == 1 {
				v = wtcreator.Orca
			}
			errs[i] = wtcreator.Record(wt, v)
		}(i)
	}
	wg.Wait()
	have, err := wtcreator.Of(wt)
	if err != nil || !wtcreator.Valid(have) {
		t.Fatalf("after the race: %q, %v", have, err)
	}
	for i, e := range errs {
		want := wtcreator.Go
		if i%2 == 1 {
			want = wtcreator.Orca
		}
		var ce *wtcreator.ConflictError
		switch {
		case want == have && e != nil:
			t.Errorf("writer %d (%s, the winner's value): %v", i, want, e)
		case want != have && !errors.As(e, &ce):
			t.Errorf("writer %d (%s, lost): want a conflict, got %v", i, want, e)
		}
	}
}

func TestInvalidRecordNeverOverwritten(t *testing.T) {
	for _, body := range []string{"", "garbage\n"} {
		_, wt := repoWithWorktree(t)
		f := wtcreator.File(wt)
		if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if v, err := wtcreator.Of(wt); v != wtcreator.Unknown || !errors.Is(err, wtcreator.ErrInvalid) {
			t.Errorf("%q: Of = %q, %v", body, v, err)
		}
		if err := wtcreator.Record(wt, wtcreator.Go); !errors.Is(err, wtcreator.ErrInvalid) {
			t.Errorf("%q: Record = %v", body, err)
		}
		if b, _ := os.ReadFile(f); string(b) != body {
			t.Errorf("%q: the file changed to %q", body, b)
		}
	}
}

// A leftover temp from an interrupted Record never counts as a record, and Record
// leaves no temp behind.
func TestLeftoverTempIsNoRecord(t *testing.T) {
	_, wt := repoWithWorktree(t)
	d := filepath.Dir(wtcreator.File(wt))
	if err := os.WriteFile(filepath.Join(d, ".lets-creator-123"), []byte("orca\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if v, err := wtcreator.Of(wt); err != nil || v != wtcreator.Unknown {
		t.Errorf("a temp is not a record: %q, %v", v, err)
	}
	if err := wtcreator.Record(wt, wtcreator.Go); err != nil {
		t.Fatal(err)
	}
	if v, _ := wtcreator.Of(wt); v != wtcreator.Go {
		t.Errorf("recorded: %q", v)
	}
	fi, err := os.Stat(wtcreator.File(wt))
	if err != nil || fi.Mode().Perm() != 0o644 {
		t.Errorf("record mode: %v, %v", fi, err)
	}
	left, _ := filepath.Glob(filepath.Join(d, ".lets-creator-*"))
	if len(left) != 1 || filepath.Base(left[0]) != ".lets-creator-123" {
		t.Errorf("Record must remove its own temp: %v", left)
	}
}

func TestNotLinked(t *testing.T) {
	main, _ := repoWithWorktree(t)
	if _, err := wtcreator.Of(main); !errors.Is(err, wtcreator.ErrNotLinked) {
		t.Errorf("main checkout: %v", err)
	}
	if err := wtcreator.Record(main, wtcreator.Go); !errors.Is(err, wtcreator.ErrNotLinked) {
		t.Errorf("main checkout record: %v", err)
	}
	if _, err := os.Stat(filepath.Join(main, ".git", "lets-creator")); err == nil {
		t.Error("nothing is written in a main checkout")
	}
	// A submodule's .git file: its gitdir has no commondir.
	sub := t.TempDir()
	mod := filepath.Join(t.TempDir(), "modules", "sub")
	if err := os.MkdirAll(mod, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, ".git"), []byte("gitdir: "+mod+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := wtcreator.Of(sub); !errors.Is(err, wtcreator.ErrNotLinked) {
		t.Errorf("submodule: %v", err)
	}
	if wtcreator.File(sub) != "" {
		t.Error("no record file for a submodule")
	}
	if _, err := wtcreator.Of(t.TempDir()); !errors.Is(err, wtcreator.ErrNotLinked) {
		t.Errorf("no .git: %v", err)
	}
}
