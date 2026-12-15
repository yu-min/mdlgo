package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Read-only: never create directories, acquire a lock, read a Vault file or use HTTP.
func completionApp() (App, error) {
	h, e := os.UserHomeDir()
	if e != nil {
		return App{}, e
	}
	h, e = filepath.EvalSymlinks(h)
	if e != nil {
		return App{}, e
	}
	a, e := resolveAppPaths(h)
	if e != nil {
		return a, e
	}
	for _, d := range []string{a.Root, filepath.Join(a.Root, "profiles")} {
		fi, e := os.Lstat(d)
		if e != nil {
			return a, e
		}
		if !fi.IsDir() || !own(fi) || fi.Mode().Perm()&0077 != 0 {
			return a, errors.New("unsafe completion directory")
		}
		if e = safeParents(d); e != nil {
			return a, e
		}
	}
	return a, nil
}
func completionProfiles(a App) map[string]Profile {
	result := map[string]Profile{}
	p, _ := preset("official")
	result["official"] = p
	entries, e := os.ReadDir(filepath.Join(a.Root, "profiles"))
	if e != nil {
		return result
	}
	for _, f := range entries {
		if !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(f.Name(), ".json")
		if reservedProfile(id) || validID(id) != nil {
			continue
		}
		if p, e := a.load(id); e == nil {
			result[id] = p
		}
	}
	if _, ok := result["ark"]; !ok {
		if p, ok := result["ark-coding"]; ok && isArkCoding(p) {
			result["ark"] = p
		}
	}
	return result
}
func completeWords(words []string, profiles map[string]Profile) []string {
	if len(words) == 0 {
		return nil
	}
	prefix := words[len(words)-1]
	prev := words[:len(words)-1]
	var list []string
	var ids []string
	for id := range profiles {
		ids = append(ids, id)
	}
	var presets []string
	for _, p := range registry() {
		if p.Auth != "native" {
			presets = append(presets, p.ID)
		}
	}
	presets = append(presets, "glm", "minimax", "kimi", "mimo", "ark")
	getModels := func(id string) []string {
		if p, ok := profiles[id]; ok {
			return modelCandidates(p)
		}
		return nil
	}
	runFlags := []string{"--model", "--context", "--compact", "--accept-extended", "--ephemeral", "--no-update-check", "--no-model-check", "--"}
	for _, s := range prev {
		if s == "--" {
			return nil
		}
	}
	if len(prev) == 0 {
		for _, c := range commands {
			if c != "test" {
				list = append(list, c)
			}
		}
		list = append(list, ids...)
	} else {
		cmd := prev[0]
		rest := prev[1:]
		n := len(rest)
		switch cmd {
		case "completion":
			if n == 0 {
				list = []string{"bash", "zsh"}
			}
		case "add":
			if n == 0 {
				list = presets
			} else if rest[n-1] == "--model" {
				id := rest[0]
				if p, ok := preset(id); ok {
					list = modelCandidates(p)
				}
			} else if strings.HasPrefix(prefix, "-") {
				list = []string{"--id", "--model", "--endpoint", "--auth", "--context", "--compact", "--effort", "--ephemeral"}
			}
		case "providers":
			if n == 0 {
				list = append(presets, "official")
			}
		case "context":
			if n == 0 {
				list = []string{"show", "preview", "set"}
			} else if n == 1 {
				list = ids
			} else if n == 2 && rest[0] != "show" {
				if p, ok := profiles[rest[1]]; ok && p.Auth != "native" {
					list = append(contextOptions(p, p.Model), "keep", "reset")
				}
			} else if n >= 3 && rest[0] != "show" {
				if rest[n-1] == "--compact" {
					list = []string{"default", "128k", "200k", "256k", "512k", "1m"}
				} else if strings.HasPrefix(prefix, "-") {
					list = []string{"--compact", "--accept-extended"}
				}
			}
		case "show", "use", "del", "remove":
			if n == 0 {
				list = ids
			}
		case "onboarding":
			if n == 0 {
				list = []string{"status", "fix", "restore"}
			} else if n == 1 && rest[0] != "status" {
				list = []string{"--yes"}
			}
		case "key":
			if n == 0 {
				list = []string{"set", "rotate", "upgrade", "del"}
			} else if n == 1 {
				list = ids
			}
		case "alias":
			if n == 0 {
				list = []string{"list", "set", "del"}
			} else if n == 1 {
				list = ids
			} else if n == 2 && (rest[0] == "del" || rest[0] == "remove") {
				if p, ok := profiles[rest[1]]; ok {
					for k := range p.Aliases {
						list = append(list, k)
					}
				}
			} else if n == 3 && rest[0] == "set" {
				if p, ok := profiles[rest[1]]; ok {
					for _, m := range modelCandidates(p) {
						if _, isCustom := p.Aliases[m]; !isCustom {
							list = append(list, m)
						}
					}
				}
			}
		case "model":
			if n == 0 {
				list = []string{"set", "map", "add", "update", "list", "del", "history", "rollback"}
			} else if n == 1 {
				list = ids
			} else if n == 2 && (rest[0] == "update" || rest[0] == "del") {
				if p, ok := profiles[rest[1]]; ok {
					list = customModelIDs(p)
				}
			} else if n == 2 && rest[0] == "rollback" {
				if p, ok := profiles[rest[1]]; ok && p.CustomModels != nil {
					for _, rev := range p.CustomModels.History {
						list = append(list, fmt.Sprint(rev.Version))
					}
				}
			} else if n >= 3 && (rest[0] == "add" || rest[0] == "update") && strings.HasPrefix(prefix, "-") {
				list = []string{"--context", "--output"}
			} else if n == 2 && rest[0] == "map" {
				list = []string{"opus", "sonnet", "haiku", "fable", "subagent"}
			} else if (n == 2 && rest[0] == "set") || (n == 3 && rest[0] == "map") {
				list = getModels(rest[1])
			}
		case "models":
			if n == 0 {
				list = append([]string{"check", "status", "history", "verify", "sources", "catalog", "official"}, presets...)
			} else if n == 1 {
				if rest[0] == "catalog" {
					list = []string{"export", "verify", "install", "history", "rollback"}
				} else if rest[0] == "sources" {
					list = append(presets, "official")
				} else {
					list = ids
				}
			} else if n == 2 && rest[0] == "verify" {
				list = getModels(rest[1])
			}
		case "run":
			if n == 0 {
				list = append(ids, runFlags...)
			} else if n == 1 || rest[n-1] == "--model" {
				list = append(getModels(rest[0]), runFlags...)
			} else if strings.HasPrefix(prefix, "-") {
				list = runFlags
			}
		default:
			if _, ok := profiles[cmd]; ok {
				if n == 0 || rest[n-1] == "--model" {
					list = append(getModels(cmd), runFlags...)
				} else if strings.HasPrefix(prefix, "-") {
					list = runFlags
				}
			}
		}
	}
	// Context flags on explicit run or direct profile shorthand. Only offer
	// known exact-scope choices; compact candidates are checked at execution.
	if len(prev) > 1 && (prev[0] == "run" || profiles[prev[0]].ID != "") {
		id := prev[0]
		rest := prev[1:]
		if id == "run" && len(rest) > 0 {
			id = rest[0]
			rest = rest[1:]
		}
		if p, ok := profiles[id]; ok && p.Auth != "native" && len(rest) > 0 {
			model := p.Model
			if len(rest) > 1 && !strings.HasPrefix(rest[0], "-") {
				model = modelAlias(p, rest[0])
			}
			for i := 0; i+1 < len(rest); i++ {
				if rest[i] == "--model" {
					model = modelAlias(p, rest[i+1])
				}
			}
			if rest[len(rest)-1] == "--context" {
				list = contextOptions(p, model)
			} else if rest[len(rest)-1] == "--compact" {
				list = []string{"default", "128k", "200k", "256k", "512k", "1m"}
			}
		}
	}
	seen := map[string]bool{}
	out := []string{}
	for _, s := range list {
		if strings.HasPrefix(s, prefix) && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}
func completeCLI(words []string) error {
	profiles := map[string]Profile{}
	p, _ := preset("official")
	profiles["official"] = p
	if a, e := completionApp(); e == nil {
		profiles = completionProfiles(a)
	}
	for _, s := range completeWords(words, profiles) {
		fmt.Println(s)
	}
	return nil
}

const bashCompletion = `# MDLGo Bash completion (source explicitly; no startup files modified)
_mdlgo_complete() {
    local item
    COMPREPLY=()
    # Short aliases avoid shell word-break and globbing issues with full model IDs.
    while IFS= read -r item; do
        if [[ "$item" == *"["* || "$item" == *"]"* ]]; then
            printf -v item '%q' "$item"
        fi
        COMPREPLY+=("$item")
    done < <(command mdlgo _complete "${COMP_WORDS[@]:1:COMP_CWORD}" 2>/dev/null)
}
complete -F _mdlgo_complete mdlgo
`
const zshCompletion = `# MDLGo Zsh completion (run compinit first, then source explicitly)
_mdlgo_complete() {
    local -a items args
    args=("${words[2,CURRENT]}")
    items=("${(@f)$(command mdlgo _complete "${args[@]}" 2>/dev/null)}")
    (( ${#items} )) && [[ -n "${items[1]}" ]] && compadd -- "${items[@]}"
}
compdef _mdlgo_complete mdlgo
`

func printCompletion(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: mdlgo completion bash|zsh")
	}
	switch args[0] {
	case "bash":
		_, err := io.WriteString(os.Stdout, bashCompletion)
		return err
	case "zsh":
		_, err := io.WriteString(os.Stdout, zshCompletion)
		return err
	default:
		return errors.New("unsupported shell; choose bash or zsh")
	}
}
