package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// resolveStdioCommand makes a stdio MCP server's command robust to how artex was
// launched. exec.Command resolves a bare command name ("npx") against the artex
// PROCESS PATH at spawn time; when artex is started without the user's Node on
// PATH — common with nvm, launchd, or a double-clicked binary — that lookup fails
// even though Node is installed, and the browser MCP (npx @playwright/mcp) never
// starts. We resolve the command to an absolute path by also searching common
// Node install dirs, and prepend the chosen bin dir to the child's PATH so a
// launcher like npx can still find `node` at runtime (npx is a Node script whose
// shebang resolves `node` via PATH).
//
// A command that already contains a path separator, or that is found on the
// current PATH, is returned unchanged (PATH is only augmented for the fallback
// Node case). When nothing is found the original command is returned so the spawn
// fails with its normal, legible "executable file not found" error.
func resolveStdioCommand(command string, env map[string]string) (string, map[string]string) {
	if command == "" || strings.ContainsRune(command, os.PathSeparator) {
		return command, env
	}
	if p, err := exec.LookPath(command); err == nil {
		return p, env
	}
	for _, dir := range nodeBinDirs() {
		cand := filepath.Join(dir, command)
		if isExecutableFile(cand) {
			return cand, withPathPrepended(env, dir)
		}
	}
	return command, env
}

func isExecutableFile(p string) bool {
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() {
		return false
	}
	return fi.Mode()&0o111 != 0
}

// nodeBinDirs returns likely directories holding node/npx/npm, most-preferred
// first: the active nvm bin, the newest ~/.nvm node install, then other version
// managers, Homebrew, and the usual system locations. Nonexistent dirs are
// harmless — isExecutableFile filters them via Stat.
func nodeBinDirs() []string {
	var dirs []string
	if v := strings.TrimSpace(os.Getenv("NVM_BIN")); v != "" {
		dirs = append(dirs, v)
	}
	if home, _ := os.UserHomeDir(); home != "" {
		dirs = append(dirs, newestNvmBin(filepath.Join(home, ".nvm", "versions", "node"))...)
		dirs = append(dirs,
			filepath.Join(home, ".volta", "bin"),
			filepath.Join(home, ".asdf", "shims"),
			filepath.Join(home, "n", "bin"),
			filepath.Join(home, ".local", "bin"),
		)
	}
	dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin")
	return dirs
}

// newestNvmBin lists <root>/<version>/bin dirs, newest Node version first, so a
// recent install (v24) is preferred over an old one (v9) regardless of string
// ordering.
func newestNvmBin(root string) []string {
	ents, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var vers []string
	for _, e := range ents {
		if e.IsDir() {
			vers = append(vers, e.Name())
		}
	}
	sort.Slice(vers, func(i, j int) bool { return nodeVerLess(vers[j], vers[i]) }) // descending
	out := make([]string, 0, len(vers))
	for _, v := range vers {
		out = append(out, filepath.Join(root, v, "bin"))
	}
	return out
}

// nodeVerLess compares "vX.Y.Z" numerically (missing/garbage segments count as 0),
// falling back to a plain string compare so ordering is always total and stable.
func nodeVerLess(a, b string) bool {
	av, bv := parseNodeVer(a), parseNodeVer(b)
	for k := 0; k < len(av); k++ {
		if av[k] != bv[k] {
			return av[k] < bv[k]
		}
	}
	return a < b
}

func parseNodeVer(s string) [3]int {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	parts := strings.SplitN(s, ".", 3)
	var out [3]int
	for i := 0; i < len(parts) && i < 3; i++ {
		n, seen := 0, false
		for _, r := range parts[i] {
			if r < '0' || r > '9' {
				break
			}
			n, seen = n*10+int(r-'0'), true
		}
		if seen {
			out[i] = n
		}
	}
	return out
}

// withPathPrepended returns a copy of env with dir at the front of PATH (seeded
// from the existing PATH entry or the process PATH). NewStdioClient layers env
// over os.Environ() and Go's exec dedups by keeping the last value for a key, so
// this PATH is the one the child actually sees.
func withPathPrepended(env map[string]string, dir string) map[string]string {
	out := make(map[string]string, len(env)+1)
	for k, v := range env {
		out[k] = v
	}
	cur := out["PATH"]
	if cur == "" {
		cur = os.Getenv("PATH")
	}
	switch {
	case cur == "":
		out["PATH"] = dir
	case pathListContains(cur, dir):
		out["PATH"] = cur
	default:
		out["PATH"] = dir + string(os.PathListSeparator) + cur
	}
	return out
}

func pathListContains(list, dir string) bool {
	for _, p := range filepath.SplitList(list) {
		if p == dir {
			return true
		}
	}
	return false
}
