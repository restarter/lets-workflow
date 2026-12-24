//go:build unix

package peerscmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const handoffMax = 8 << 10

// Handoff files: only the reader side is left. A v0.10.0 hub's `ask-ro --msgid` names a
// handoff under .lets/cache/peer-msg that its own earlier step wrote; AskRO still reads
// and consumes it. Nothing here writes one.

// peerMsgDir creates <root>/.lets/cache/peer-msg through os.OpenRoot and accepts it
// only as a real directory with mode 0700 (a planted symlink is refused).
func peerMsgDir(root string) (string, error) {
	cache := filepath.Join(root, ".lets", "cache")
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return "", err
	}
	r, err := os.OpenRoot(cache)
	if err != nil {
		return "", err
	}
	defer func() { _ = r.Close() }()
	if err := r.Mkdir("peer-msg", 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	fi, err := r.Lstat("peer-msg")
	if err != nil {
		return "", err
	}
	if !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("%s/peer-msg is not a real directory", cache)
	}
	if fi.Mode().Perm() != 0o700 {
		if err := r.Chmod("peer-msg", 0o700); err != nil {
			return "", err
		}
	}
	return filepath.Join(cache, "peer-msg"), nil
}

// readHandoff opens <peer-msg>/<msgid>.txt without following a symlink and requires
// a regular file of at most 8 KiB that starts with the header a v0.10.0 hub issued. It never
// deletes: the caller decides, via consumeHandoff, once it knows whether anything was
// typed.
func readHandoff(root, msgid string) (string, *Error) {
	if !msgIDRe.MatchString(msgid) {
		return "", &Error{Code: ExitUsage, Kind: "usage", Message: "--msgid is not a msgid"}
	}
	dir, err := peerMsgDir(root)
	if err != nil {
		return "", &Error{Code: ExitGeneric, Kind: "handoff_refused", Message: err.Error()}
	}
	issued, err := os.ReadFile(filepath.Join(dir, msgid+".issued"))
	if errors.Is(err, os.ErrNotExist) {
		// consumed by an earlier tell, or never issued: never a resend
		return "", &Error{Code: ExitGeneric, Kind: "handoff_missing", Message: "no handoff for this msgid - it was already sent, or never issued; nothing is sent twice"}
	}
	if err != nil {
		return "", &Error{Code: ExitGeneric, Kind: "handoff_refused", Message: "the issued header is unreadable"}
	}
	path := filepath.Join(dir, msgid+".txt")
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if errors.Is(err, os.ErrNotExist) {
		return "", &Error{Code: ExitGeneric, Kind: "handoff_missing", Message: "the handoff file was never written"}
	}
	if err != nil {
		return "", &Error{Code: ExitGeneric, Kind: "handoff_refused", Message: "handoff unreadable or a symlink"}
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > handoffMax {
		return "", &Error{Code: ExitGeneric, Kind: "handoff_refused", Message: "handoff is not a regular file of at most 8 KiB"}
	}
	b, err := io.ReadAll(io.LimitReader(f, handoffMax+1))
	if err != nil || len(b) > handoffMax {
		return "", &Error{Code: ExitGeneric, Kind: "handoff_refused", Message: "handoff over 8 KiB"}
	}
	text := string(b)
	if !strings.HasPrefix(text, string(issued)) {
		return "", &Error{Code: ExitGeneric, Kind: "handoff_refused", Message: "handoff does not start with the issued header"}
	}
	return text, nil
}

// consumeHandoff removes a handoff and its issued header. Called only once the
// message was delivered, handed to the skill, or typed into the peer: a message
// that was never typed keeps its file so the SAME msgid can be retried.
func consumeHandoff(root, msgid string) {
	dir, err := peerMsgDir(root)
	if err != nil {
		return
	}
	_ = os.Remove(filepath.Join(dir, msgid+".txt"))
	_ = os.Remove(filepath.Join(dir, msgid+".issued"))
}
