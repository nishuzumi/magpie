package library

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"syscall"
)

// A repository is fetched into a folder in the temp dir, up to maxFetch of
// it. A temp dir with less room than that (a small tmpfs, with the disk
// itself far from full) failed the install halfway with the file it was
// writing, "write /tmp/magpie-skill-…/crates/live/assets/…: no space left
// on device", which reads as the disk being full (atongrun on X). It is
// said as the temp folder's room instead, with what to do about it.

// createOut opens a file a fetch writes; a variable for tests.
var createOut = func(name string, mode os.FileMode) (io.WriteCloser, error) {
	return os.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
}

// outOfRoom is whether err is a write that found its disk full: ENOSPC,
// or Windows' ERROR_DISK_FULL (112) and ERROR_HANDLE_DISK_FULL (39).
func outOfRoom(err error) bool {
	var e syscall.Errno
	if !errors.As(err, &e) {
		return false
	}
	return e == syscall.ENOSPC || runtime.GOOS == "windows" && (e == 112 || e == 39)
}

// tempFull says that fetching repo ran out of room in the temp folder.
func tempFull(repo string) error {
	v := "TMPDIR"
	if runtime.GOOS == "windows" {
		v = "TMP and TEMP" // GetTempPath reads TMP first, then TEMP
	}
	return fmt.Errorf("the temp folder %s ran out of space fetching %s (a repository's files can take up to %s there): free some space in it, or start magpie with %s set to a folder with more room, and try again",
		os.TempDir(), repo, mb(maxFetch), v)
}

// roomErr is err said as tempFull when it is the temp folder out of room.
func roomErr(err error, repo string) error {
	if err != nil && outOfRoom(err) {
		return tempFull(repo)
	}
	return err
}
