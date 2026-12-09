package usageapi

import (
	"strings"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
)

// modelNames names a model of the usage log as the Providers page shows
// it (provider.ShownNames), at the time the page is read: the log and the
// caches built from it keep the ids, so a name the user gives a model, or
// one a provider's list gives it, shows on the calls made before too
// (lcy257 on X: Qoder's jmodel read as jmodel, Step-5 on the Providers
// page). A model with no name but its id is named by its id.
type modelNames struct {
	at map[string]string // "provider/model": its name there
	// any is the name every provider naming the model gives it, for the
	// split by model alone; a model they name apart isn't in it
	any map[string]string
	// ids is Model IDs as names: the user wants every model by its id, so
	// the catalog's name isn't put in for one the providers don't name
	ids bool
}

func newModelNames() modelNames {
	at := provider.ShownNames()
	n := modelNames{at: at, any: map[string]string{}, ids: provider.HeldSettings().IDNames}
	apart := map[string]bool{}
	for ref, name := range at {
		_, model, _ := strings.Cut(ref, "/")
		if had, ok := n.any[model]; ok && had != name {
			apart[model] = true
		}
		n.any[model] = name
	}
	for model := range apart {
		delete(n.any, model)
	}
	return n
}

// of is provider pid's model's name, "" for one called by its id. A model
// that provider doesn't name (a call from Claude Code's or Codex's own
// session has no provider of magpie's, and a list may give a model by its
// id alone) is named as models.dev names it, claude-mythos-5-2 Claude
// Mythos 5.2, gpt-6.2-sol GPT-6.2 Sol, as every provider that lists it does.
func (n modelNames) of(pid, model string) string {
	if model == "" {
		return ""
	}
	if pid != "" {
		if name := n.at[pid+"/"+model]; name != "" {
			return name
		}
	}
	if n.ids {
		return ""
	}
	if name := catalog.NameOf(model); name != model {
		return name
	}
	return ""
}

// anyOf is the name every provider naming the model gives it, else the
// one models.dev gives it, "" for none.
func (n modelNames) anyOf(model string) string {
	if name := n.any[model]; name != "" {
		return name
	}
	return n.of("", model)
}

// or is of, or model itself.
func (n modelNames) or(pid, model string) string {
	if name := n.of(pid, model); name != "" {
		return name
	}
	return model
}

// asked is the name of the model an agent asked for, when it named a
// model of a provider (provider/model, through magpie/ or not) or this
// call's model by its bare id; "" for a routing group, or one with no name.
func (n modelNames) asked(req, pid, model string) string {
	req = strings.TrimPrefix(req, "magpie/")
	if req == "" {
		return ""
	}
	if name := n.at[req]; name != "" {
		return name
	}
	if req == model {
		return n.of(pid, model)
	}
	return ""
}
