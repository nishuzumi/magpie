package library

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// hermesSkills is a Hermes home with a built-in, one from before its
// manifest had hashes, one from its hub and its own bookkeeping, each laid
// out under a category as Hermes does.
func hermesSkills(t *testing.T) (h, dir string) {
	t.Helper()
	h = sandbox(t)
	t.Setenv("HERMES_HOME", "")
	holdCLI(t, h, "hermes")
	write(t, filepath.Join(h, ".hermes/config.yaml"), "model:\n  default: x\n")
	dir = filepath.Join(h, ".hermes/skills")
	skill(t, filepath.Join(dir, "productivity/google-workspace"), "google-workspace", "Built in")
	skill(t, filepath.Join(dir, "mlops/training/axolotl-dir"), "axolotl", "Built in, called otherwise")
	skill(t, filepath.Join(dir, "research/arxiv"), "arxiv", "Built in, old manifest")
	skill(t, filepath.Join(dir, "devops/from-hub"), "hub-called-otherwise", "From the hub")
	skill(t, filepath.Join(dir, ".archive/old-one"), "old-one", "Archived")
	skill(t, filepath.Join(dir, "devops/node_modules/dep"), "dep", "A dependency's")
	write(t, filepath.Join(dir, ".bundled_manifest"), "\ufeffgoogle-workspace:0123abcd\r\naxolotl:4567\r\narxiv\r\n")
	write(t, filepath.Join(dir, ".hub/lock.json"), `{"version":1,"installed":{"from-hub":{"source":"github","install_path":"devops/from-hub"}}}`)
	write(t, filepath.Join(dir, "devops/DESCRIPTION.md"), "---\ndescription: DevOps\n---\n")
	return h, dir
}

func foundNames(t *testing.T) []string {
	t.Helper()
	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range v.FoundSkills {
		out = append(out, f.Name)
	}
	return out
}

// A skill Hermes made under a category was in no list, so it couldn't be
// given to another agent (a user on X).
func TestHermesCategorySkill(t *testing.T) {
	h, dir := hermesSkills(t)
	made := filepath.Join(dir, "devops/deploy-notes")
	skill(t, made, "deploy-notes", "Mine")
	if got := foundNames(t); !slices.Equal(got, []string{"deploy-notes"}) {
		t.Fatalf("found %v", got)
	}

	ok(t)(ImportSkill("deploy-notes"))
	ok(t)(SkillAgents("deploy-notes", []string{"claude", "hermes"}))
	for _, p := range []string{filepath.Join(h, ".claude/skills/deploy-notes"), filepath.Join(dir, "deploy-notes")} {
		if read(t, filepath.Join(p, "SKILL.md")) == "" {
			t.Errorf("no skill at %s", p)
		}
	}
	if _, err := os.Lstat(made); !os.IsNotExist(err) {
		t.Errorf("Hermes has it twice: %v", err)
	}

	ok(t)(RemoveSkill("deploy-notes"))
	if fi, err := os.Lstat(made); err != nil || !fi.IsDir() {
		t.Fatalf("not put back: %v", err)
	}
	for _, p := range []string{filepath.Join(h, ".claude/skills/deploy-notes"), filepath.Join(dir, "deploy-notes")} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", p, err)
		}
	}
	if got := foundNames(t); !slices.Equal(got, []string{"deploy-notes"}) {
		t.Errorf("found again %v", got)
	}

	ok(t)(RemoveFoundSkill("deploy-notes"))
	if _, err := os.Lstat(made); !os.IsNotExist(err) {
		t.Errorf("not removed: %v", err)
	}
	if m, _ := filepath.Glob(filepath.Join(BackupDir(), "*/hermes/skills/deploy-notes/SKILL.md")); len(m) != 1 {
		t.Errorf("backups: %v", m)
	}
	// what Hermes manages is where it was
	for _, p := range []string{"productivity/google-workspace", "mlops/training/axolotl-dir", "research/arxiv", "devops/from-hub"} {
		if read(t, filepath.Join(dir, p, "SKILL.md")) == "" {
			t.Errorf("%s is gone", p)
		}
	}
}

// A copy of the same files under a category, and a link there to a folder
// elsewhere, go back as they were; a new one is offered, taken over and
// reaches the agents picked.
func TestHermesCategoryCopyAndLink(t *testing.T) {
	h, dir := hermesSkills(t)
	skill(t, filepath.Join(h, "src/seed"), "seed", "Already here")
	p, err := ProbeSkills(filepath.Join(h, "src/seed"))
	if err != nil {
		t.Fatal(err)
	}
	ok(t)(InstallSkills(p.Source, []string{p.Candidates[0].Path}, []string{"claude"}))

	mine, copied := filepath.Join(h, ".claude/skills/notes"), filepath.Join(dir, "writing/notes")
	skill(t, mine, "notes", "Same")
	skill(t, copied, "notes", "Same")
	dev, link := filepath.Join(h, "src/dev"), filepath.Join(dir, "software/dev")
	skill(t, dev, "dev", "Linked")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dev, link); err != nil {
		t.Fatal(err)
	}
	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(v.NewFoundSkills, []string{"dev", "notes"}) {
		t.Fatalf("new: %v", v.NewFoundSkills)
	}

	ok(t)(TakeOverSkills([]string{"dev", "notes"}))
	for _, p := range []string{copied, link} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", p, err)
		}
	}
	for _, n := range []string{"dev", "notes"} {
		for _, d := range []string{dir, filepath.Join(h, ".claude/skills")} {
			if !ours(filepath.Join(d, n), n) {
				t.Errorf("%s hasn't the library's %s", d, n)
			}
		}
	}

	ok(t)(RemoveSkills([]string{"dev", "notes"}))
	if fi, err := os.Lstat(copied); err != nil || !fi.IsDir() {
		t.Errorf("copy not put back: %v", err)
	}
	if to, err := os.Readlink(link); err != nil || to != dev {
		t.Errorf("link not made again: %q %v", to, err)
	}
	ok(t)(RemoveFoundSkills([]string{"dev", "notes"}))
	for _, p := range []string{mine, copied, link} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", p, err)
		}
	}
	if read(t, filepath.Join(dev, "SKILL.md")) == "" {
		t.Error("the folder linked to is gone")
	}
}

// With what Hermes manages unreadable, nothing under a category is offered:
// any of it might be Hermes's own. A linked category isn't looked into, and
// a category by the skill's own name keeps it where it is.
func TestHermesCategoryLeftAlone(t *testing.T) {
	h, dir := hermesSkills(t)
	made := filepath.Join(dir, "plan/plan")
	skill(t, made, "plan", "Mine")
	skill(t, filepath.Join(h, "repo/theirs"), "theirs", "In a linked category")
	if err := os.Symlink(filepath.Join(h, "repo"), filepath.Join(dir, "linked")); err != nil {
		t.Fatal(err)
	}
	if got := foundNames(t); !slices.Equal(got, []string{"plan"}) {
		t.Fatalf("found %v", got)
	}
	if _, err := ImportSkill("plan"); err == nil {
		t.Error("brought in with no place for Hermes to have it")
	}
	if read(t, filepath.Join(made, "SKILL.md")) == "" {
		t.Error("it moved")
	}
	for _, bad := range []string{"{", `{"installed":[]}`} {
		write(t, filepath.Join(dir, ".hub/lock.json"), bad)
		if got := foundNames(t); len(got) != 0 {
			t.Errorf("lock %q: found %v", bad, got)
		}
	}
	if err := os.Remove(filepath.Join(dir, ".hub/lock.json")); err != nil {
		t.Fatal(err)
	}
	// a manifest that is there and can't be read
	manifest := filepath.Join(dir, ".bundled_manifest")
	if err := os.Remove(manifest); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(manifest, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := foundNames(t); len(got) != 0 {
		t.Errorf("unreadable manifest: found %v", got)
	}
}

// Another Hermes profile files its skills the same way.
func TestHermesProfileCategorySkill(t *testing.T) {
	h, _ := hermesSkills(t)
	write(t, filepath.Join(h, ".hermes/profiles/work/config.yaml"), "model:\n  default: x\n")
	made := filepath.Join(h, ".hermes/profiles/work/skills/ops/rollback")
	skill(t, made, "rollback", "Mine")
	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.FoundSkills) != 1 || v.FoundSkills[0].Name != "rollback" || !slices.Equal(v.FoundSkills[0].Agents, []string{"hermes#work"}) {
		t.Fatalf("found %+v", v.FoundSkills)
	}
	ok(t)(ImportSkill("rollback"))
	ok(t)(RemoveSkill("rollback"))
	if read(t, filepath.Join(made, "SKILL.md")) == "" {
		t.Error("not put back")
	}
}

// onDisk is every file, folder and link under dir, with what each holds.
func onDisk(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.Type()&fs.ModeSymlink != 0:
			to, err := os.Readlink(p)
			out[p] = "-> " + to
			return err
		case d.IsDir():
			out[p] = "dir"
		default:
			out[p] = read(t, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func linkAt(t *testing.T, to, at string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(to, at); err != nil {
		t.Fatal(err)
	}
}

// A link from elsewhere to a skill Hermes keeps under a category: brought
// in, Hermes would go on reading it there, ticked or not, so Import and
// Take over refuse it before anything is touched.
func TestHermesCategorySkillLinkedElsewhere(t *testing.T) {
	for name, at := range map[string]string{
		"Claude Code":      ".claude/skills/mine",
		"~/.agents/skills": ".agents/skills/mine",
		"another name":     ".claude/skills/alias",
		// Hermes's own folder is found first, then the link
		"another profile": ".hermes/profiles/work/skills/mine",
		"under its own":   ".hermes/skills/writing/mine-too",
	} {
		for _, how := range []string{"import", "take over"} {
			t.Run(name+" "+how, func(t *testing.T) {
				h, dir := hermesSkills(t)
				write(t, filepath.Join(h, ".hermes/profiles/work/config.yaml"), "model:\n  default: x\n")
				made, link := filepath.Join(dir, "devops/mine"), filepath.Join(h, at)
				skill(t, made, "mine", "Mine")
				linkAt(t, made, link)
				before := onDisk(t, h)
				var err error
				if how == "import" {
					_, err = ImportSkill("mine")
				} else {
					_, err = TakeOverSkills([]string{"mine"})
				}
				if err == nil || !strings.Contains(err.Error(), link+" links to "+made) || !strings.Contains(err.Error(), "Remove") {
					t.Fatalf("error: %v", err)
				}
				if after := onDisk(t, h); !maps.Equal(before, after) {
					for p := range maps.Keys(before) {
						if before[p] != after[p] {
							t.Errorf("changed or gone: %s", p)
						}
					}
					for p := range maps.Keys(after) {
						if _, ok := before[p]; !ok {
							t.Errorf("new: %s", p)
						}
					}
				}
				// with the link gone it comes in
				if err := os.Remove(link); err != nil {
					t.Fatal(err)
				}
				ok(t)(ImportSkill("mine"))
				ok(t)(RemoveSkill("mine"))
				if read(t, filepath.Join(made, "SKILL.md")) == "" {
					t.Error("not put back")
				}
			})
		}
	}
}

// One refused leaves the others of the same Import or Take over to go in.
func TestHermesCategorySkillLinkedElsewhereInABatch(t *testing.T) {
	for _, how := range []string{"import", "take over"} {
		t.Run(how, func(t *testing.T) {
			h, dir := hermesSkills(t)
			mine, other := filepath.Join(dir, "devops/mine"), filepath.Join(dir, "devops/other")
			skill(t, mine, "mine", "Mine")
			skill(t, other, "other", "Other")
			claude, shared := filepath.Join(h, ".claude/skills/mine"), filepath.Join(h, ".agents/skills/mine")
			linkAt(t, mine, claude)
			linkAt(t, mine, shared)
			var res *Result
			var err error
			if how == "import" {
				res, err = ImportSkills([]string{"mine", "other"})
			} else {
				res, err = TakeOverSkills([]string{"mine", "other"})
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Unimported) != 1 || res.Unimported[0].What != "skill:mine" ||
				!strings.Contains(res.Unimported[0].Error, claude+" links to") || !strings.Contains(res.Unimported[0].Error, shared+" links to") {
				t.Errorf("unimported: %+v", res.Unimported)
			}
			l, err := load()
			if err != nil {
				t.Fatal(err)
			}
			if l.skill("mine") != nil || l.skill("other") == nil {
				t.Errorf("library: mine %v, other %v", l.skill("mine") != nil, l.skill("other") != nil)
			}
			for _, p := range []string{claude, shared} {
				if to, err := os.Readlink(p); err != nil || to != mine {
					t.Errorf("%s: %q %v", p, to, err)
				}
			}
			if fi, err := os.Lstat(mine); err != nil || !fi.IsDir() {
				t.Errorf("Hermes's folder: %v", err)
			}
			if _, err := os.Lstat(filepath.Join(dir, "mine")); !os.IsNotExist(err) {
				t.Errorf("a second one at the top: %v", err)
			}
		})
	}
}

// An identical copy under a category is set aside by an import, so a link
// to that copy bars it too.
func TestHermesCategoryCopyLinkedElsewhere(t *testing.T) {
	h, dir := hermesSkills(t)
	mine, copied := filepath.Join(h, ".claude/skills/notes"), filepath.Join(dir, "writing/notes")
	skill(t, mine, "notes", "Same")
	skill(t, copied, "notes", "Same")
	link := filepath.Join(h, ".codex/skills/jot")
	linkAt(t, copied, link)
	before := onDisk(t, h)
	if _, err := ImportSkill("notes"); err == nil || !strings.Contains(err.Error(), link+" links to "+copied) {
		t.Fatalf("error: %v", err)
	}
	if !maps.Equal(before, onDisk(t, h)) {
		t.Error("something changed")
	}
}
