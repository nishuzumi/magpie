package library

import (
	"os"
	"path/filepath"
	"testing"
)

// A link of the user's in ~/.agents/skills is Goose's own folder's entry
// too. Import took it away as Goose's, so Take over then found the skill
// "isn't kept in" that folder and failed with the link already gone.
func TestTakeOverALinkInTheSharedFolder(t *testing.T) {
	h := sandbox(t)
	src, link := filepath.Join(h, "src/mine"), filepath.Join(h, ".agents/skills/mine")
	skill(t, src, "mine", "Mine")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(src, link); err != nil {
		t.Fatal(err)
	}

	ok(t)(ImportSkill("mine"))
	if to, err := os.Readlink(link); err != nil || to != src {
		t.Errorf("Import changed the user's link: %q %v", to, err)
	}
	ok(t)(RemoveSkill("mine"))
	if to, err := os.Readlink(link); err != nil || to != src {
		t.Errorf("removed, the user's link: %q %v", to, err)
	}

	ok(t)(TakeOverSkills([]string{"mine"}))
	l, err := load()
	if err != nil {
		t.Fatal(err)
	}
	if l.skill("mine") == nil || read(t, filepath.Join(skillDir("mine"), "SKILL.md")) == "" {
		t.Fatal("not taken over")
	}
	ok(t)(RemoveSkill("mine"))
	if read(t, filepath.Join(src, "SKILL.md")) == "" {
		t.Error("the folder linked to is gone")
	}
}
