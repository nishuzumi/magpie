package library

// Hermes Agent files a skill it makes under a category,
// skills/<category>/<name> (tools/skill_manager_tool.py,
// _resolve_skill_dir), and reads its skills folder all the way down
// (agent/skill_utils.py, iter_skill_index_files). So its own are looked
// for below the folder's top too. What Hermes manages there itself is left
// out: its built-ins, named in .bundled_manifest (tools/skills_sync.py),
// and those from its skills hub, in .hub/lock.json (tools/skills_hub.py).

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func isHermes(id string) bool {
	id, _, _ = strings.Cut(id, "@")
	id, _, _ = strings.Cut(id, "#")
	return id == "hermes"
}

// hermesNotSkills are the folders Hermes never looks for skills in, besides
// those whose names start with "." (EXCLUDED_SKILL_DIRS).
var hermesNotSkills = []string{"venv", "node_modules", "site-packages", "__pycache__"}

// hermesNested are the user's own skill folders below the top of a Hermes
// skills folder, those under a category. A folder with a SKILL.md is a
// skill and isn't looked into. A linked category isn't followed: what is in
// it is a folder elsewhere, not Hermes's to be moved out of. When what
// Hermes manages can't be read, none is returned: any might be its own.
func hermesNested(root string) []string {
	// in ~/.agents/skills a folder is linked to where it is, not moved, and
	// Hermes would have it twice
	if within(realDir(root), realDir(sharedSkillsDir())) {
		return nil
	}
	names, paths, err := hermesManaged(root)
	if err != nil {
		return nil
	}
	var out []string
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		es, _ := os.ReadDir(dir)
		for _, e := range es {
			name := e.Name()
			if strings.HasPrefix(name, ".") || slices.Contains(hermesNotSkills, name) {
				continue
			}
			p := filepath.Join(dir, name)
			rel, err := filepath.Rel(root, p)
			if err != nil || paths[filepath.ToSlash(rel)] {
				continue
			}
			if _, err := os.Lstat(filepath.Join(p, "SKILL.md")); err == nil {
				if depth == 0 {
					continue // at the top: listed as any agent's is
				}
				m, ok := readMeta(p)
				if !ok {
					continue
				}
				called := m.Name
				if called == "" {
					called = name
				}
				if !names[called] {
					out = append(out, p)
				}
				continue
			}
			if e.IsDir() && !linked(p) {
				walk(p, depth+1)
			}
		}
	}
	walk(root, 0)
	return out
}

// hermesManaged is what Hermes put in its skills folder itself: the names
// of its built-ins and hub installs, and the hub installs' places, relative
// to the folder. A file that isn't there lists nothing.
func hermesManaged(root string) (names, paths map[string]bool, err error) {
	names, paths = map[string]bool{}, map[string]bool{}
	read := func(elem ...string) ([]byte, error) {
		b, err := os.ReadFile(filepath.Join(append([]string{root}, elem...)...))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return bytes.TrimPrefix(b, []byte("\ufeff")), err
	}
	b, err := read(".bundled_manifest")
	if err != nil {
		return nil, nil, err
	}
	// "name:hash" a line, or the name alone as older Hermes wrote it
	for _, line := range strings.Split(string(b), "\n") {
		name, _, _ := strings.Cut(line, ":")
		if name = strings.TrimSpace(name); name != "" {
			names[name] = true
		}
	}
	b, err = read(".hub", "lock.json")
	if err != nil || len(bytes.TrimSpace(b)) == 0 {
		return names, paths, err
	}
	var lock struct {
		Installed map[string]struct {
			InstallPath string `json:"install_path"`
		} `json:"installed"`
	}
	if err := json.Unmarshal(b, &lock); err != nil {
		return nil, nil, err
	}
	for name, e := range lock.Installed {
		names[name] = true
		if p := strings.Trim(strings.ReplaceAll(e.InstallPath, `\`, "/"), "/"); p != "" {
			paths[p] = true
		}
	}
	return names, paths, nil
}

// hermesUnder is whether the folder dir is a skill under a category of t's
// Hermes skills folder, which Hermes reads there. A library skill that
// links to such a folder (the user's own link to it led there) is Hermes's
// already: one at the top too would be the skill twice.
func hermesUnder(t *Target, dir string) bool {
	if !isHermes(t.Agent.ID) || t.Skills == "" {
		return false
	}
	root, r := realDir(t.Skills), realDir(dir)
	rel, err := filepath.Rel(root, r)
	if err != nil || !within(r, root) {
		return false
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) < 2 || slices.ContainsFunc(parts, func(p string) bool {
		return strings.HasPrefix(p, ".") || slices.Contains(hermesNotSkills, p)
	}) {
		return false
	}
	_, ok := readMeta(r)
	return ok
}

// entry is where the agent of t has the found skill: by its name at the top
// of its skills folder, or under a category in Hermes's.
func (f *FoundSkill) entry(t *Target) string {
	if p := f.nested[t.Agent.ID]; p != "" {
		return p
	}
	return filepath.Join(t.Skills, f.Name)
}

// roomAtTop refuses to bring in a skill an agent keeps under a category
// when something else is at the top of its skills folder by that name (a
// category called as the skill is): the library gives the agent its skill
// there, so the agent would be left without it.
func (f *FoundSkill) roomAtTop() error {
	for _, id := range slices.Concat(f.Agents, f.Copies) {
		if f.nested[id] == "" {
			continue
		}
		t := targetByID(id)
		// linked to where it is, it stays under its category and nothing
		// goes at the top (hermesUnder)
		if t == nil || f.Link != "" && hermesUnder(t, f.real) {
			continue
		}
		p := filepath.Join(t.Skills, f.Name)
		if _, err := os.Lstat(p); err != nil || ours(p, f.Name) {
			continue
		}
		if _, ok := readMeta(p); !ok {
			return fmt.Errorf("%s has a folder called %s at %s, where magpie would put the skill; rename the skill or that folder first", t.Agent.Name, f.Name, p)
		}
	}
	return nil
}
