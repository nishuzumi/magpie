package library

import (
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

// The user's own link to a skill Hermes keeps under a category, in Claude
// Code's folder or in ~/.agents/skills: brought in, the library links to it
// where it is, and Hermes isn't given a second one at the top.
func TestHermesCategorySkillLinkedByTheUser(t *testing.T) {
	for _, at := range []string{".claude/skills/mine", ".agents/skills/mine"} {
		for _, how := range []string{"import", "take over"} {
			t.Run(at+" "+how, func(t *testing.T) {
				h, dir := hermesSkills(t)
				made, link, top := filepath.Join(dir, "devops/mine"), filepath.Join(h, at), filepath.Join(dir, "mine")
				skill(t, made, "mine", "Mine")
				if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(made, link); err != nil {
					t.Fatal(err)
				}
				once := func(when string) {
					t.Helper()
					if fi, err := os.Lstat(made); err != nil || !fi.IsDir() {
						t.Fatalf("%s: Hermes's folder: %v", when, err)
					}
					if _, err := os.Lstat(top); !os.IsNotExist(err) {
						t.Fatalf("%s: Hermes has it twice: %v", when, err)
					}
				}
				if how == "import" {
					ok(t)(ImportSkill("mine"))
				} else {
					ok(t)(TakeOverSkills([]string{"mine"}))
				}
				once(how)
				ok(t)(SkillAgents("mine", []string{"claude", "hermes"}))
				once("ticked")
				if read(t, filepath.Join(h, ".claude/skills/mine/SKILL.md")) == "" {
					t.Error("Claude Code hasn't it")
				}
				ok(t)(SetSkillRouter(true))
				once("with the router")
				// nor is it listed to Hermes in the router's skill, as it
				// is to Claude Code
				l, err := load()
				if err != nil {
					t.Fatal(err)
				}
				listed := func(folder string) bool {
					return strings.Contains(read(t, filepath.Join(folder, l.routerName(), "SKILL.md")), "mine")
				}
				if !listed(filepath.Join(h, ".claude/skills")) || listed(dir) {
					t.Error("the router lists it to the wrong agents")
				}
				ok(t)(SetSkillRouter(false))
				once("router off")

				ok(t)(RemoveSkill("mine"))
				once("removed")
				claude := filepath.Join(h, ".claude/skills/mine")
				if at == ".claude/skills/mine" {
					if to, err := os.Readlink(claude); err != nil || to != made {
						t.Errorf("the user's link: %q %v", to, err)
					}
				} else if _, err := os.Lstat(claude); !os.IsNotExist(err) {
					t.Errorf("Claude Code keeps magpie's link: %v", err)
				}
				// Take over takes the entry out of ~/.agents/skills, as it
				// does one linking anywhere else; Import leaves it
				if at == ".agents/skills/mine" && how == "import" {
					if to, err := os.Readlink(link); err != nil || to != made {
						t.Errorf("the shared link: %q %v", to, err)
					}
				}
				if got := foundNames(t); !slices.Equal(got, []string{"mine"}) {
					t.Errorf("found again %v", got)
				}
			})
		}
	}
}

// Another Hermes profile doesn't read the folder, so it is given the skill.
func TestHermesCategorySkillGivenToAnotherProfile(t *testing.T) {
	h, dir := hermesSkills(t)
	write(t, filepath.Join(h, ".hermes/profiles/work/config.yaml"), "model:\n  default: x\n")
	made, link := filepath.Join(dir, "plan/plan"), filepath.Join(h, ".claude/skills/plan")
	skill(t, made, "plan", "Mine")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(made, link); err != nil {
		t.Fatal(err)
	}
	// a category by its name is no bar: nothing goes at the top
	ok(t)(ImportSkill("plan"))
	ok(t)(SkillAgents("plan", []string{"claude", "hermes", "hermes#work"}))
	if !ours(filepath.Join(h, ".hermes/profiles/work/skills/plan"), "plan") {
		t.Error("the other profile hasn't it")
	}
	if read(t, filepath.Join(made, "SKILL.md")) == "" {
		t.Error("it moved")
	}
}
