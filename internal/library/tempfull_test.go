package library

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// fullDisk makes every file a fetch writes fail as a full disk does, after
// its open: os.File's own error, the file's path in it.
func fullDisk(t *testing.T) {
	t.Helper()
	old := createOut
	createOut = func(name string, mode os.FileMode) (io.WriteCloser, error) {
		return fullFile{name}, nil
	}
	t.Cleanup(func() { createOut = old })
}

type fullFile struct{ name string }

func (f fullFile) Write([]byte) (int, error) {
	return 0, &os.PathError{Op: "write", Path: f.name, Err: syscall.ENOSPC}
}
func (fullFile) Close() error { return nil }

// saysTempFull checks err names the temp folder's room, not the file a
// fetch was writing.
func saysTempFull(t *testing.T, what string, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: no error", what)
	}
	msg := err.Error()
	if !strings.Contains(msg, "temp folder") || !strings.Contains(msg, "ran out of space") || !strings.Contains(msg, os.TempDir()) {
		t.Errorf("%s: %q doesn't say the temp folder ran out of space", what, msg)
	}
	if strings.Contains(msg, "crates/live") || strings.Contains(msg, skillTemp) || strings.Contains(msg, "no space left on device") {
		t.Errorf("%s: %q gives the file being written", what, msg)
	}
}

// atongrun on X: a temp dir smaller than a repository's files, with the
// disk itself far from full, failed the install halfway with the raw
// write error of a file inside the tarball, which read as a full disk.
func TestTempFolderFullSaidPlainly(t *testing.T) {
	sandbox(t)
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GH_TOKEN", "")
	forgetProbes()
	files := map[string]string{
		"skills/live/SKILL.md":            "---\nname: live\ndescription: Live\n---\n",
		"crates/live/assets/fonts/a.woff": strings.Repeat("x", 4096),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(tarball(t, files))
	}))
	defer srv.Close()
	old := tarballURL
	tarballURL = func(repo, ref string) string { return srv.URL + "/tar/" + repo }
	t.Cleanup(func() { tarballURL = old })
	fullDisk(t)

	_, err := ProbeSkills("o/full")
	saysTempFull(t, "whole download", err)

	// the same for a repository too big to download whole, whose skills'
	// folders are fetched one file at a time
	newFakeBigRepo(t)
	_, err = fetchSkillFiles(Source{Kind: "github", Repo: "vectorize-io/hindsight"}, "")
	saysTempFull(t, "skills' folders", err)
}

// Any other write error is left as it is.
func TestOnlyAFullDiskIsTempFull(t *testing.T) {
	if outOfRoom(&os.PathError{Op: "write", Path: "x", Err: syscall.EACCES}) || outOfRoom(io.ErrUnexpectedEOF) || outOfRoom(nil) {
		t.Error("outOfRoom took another error for a full disk")
	}
	if !outOfRoom(&os.PathError{Op: "write", Path: "x", Err: syscall.ENOSPC}) {
		t.Error("ENOSPC not taken for a full disk")
	}
	if e := (&os.PathError{Op: "open", Path: "x", Err: syscall.EACCES}); roomErr(e, "o/r") != error(e) {
		t.Error("roomErr changed an error that isn't a full disk")
	}
}

// git's own words for a full temp folder, as it prints them under LC_ALL=C:
// the first as git 2.43 printed it fetching into a full 256 KB tmpfs.
func TestGitTempFolderFull(t *testing.T) {
	src := Source{Kind: "git", Repo: "https://git.corp.example/team/skills.git"}
	for _, msg := range []string{
		"error: unable to write file crates/live/assets/fonts/a.woff\nerror: unable to write file skills/live/SKILL.md\nfatal: sha1 file '/tmp/magpie-skill-2287542285/.git/index.lock' write error. Out of diskspace\n",
		"fatal: write error: No space left on device\nfatal: fetch-pack: invalid index-pack output\n",
	} {
		saysTempFull(t, msg, gitError(src, msg))
	}
	// the server's own disk full, passed on, is not this temp folder
	msg := "remote: fatal: write error: No space left on device\nfatal: early EOF\n"
	if err := gitError(src, msg); strings.Contains(err.Error(), "temp folder") {
		t.Errorf("%q said as %q", msg, err)
	}
}

// On Windows the temp folder is TMP's before TEMP's (GetTempPath), so
// setting TEMP alone moves nothing: the advice names both.
func TestTempFullNamesTheVariable(t *testing.T) {
	msg := tempFull("o/r").Error()
	want := "TMPDIR"
	if runtime.GOOS == "windows" {
		want = "TMP and TEMP"
	}
	if !strings.Contains(msg, want) {
		t.Errorf("%q doesn't name %s", msg, want)
	}
}
