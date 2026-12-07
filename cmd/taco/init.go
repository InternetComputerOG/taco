package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	taco "github.com/InternetComputerOG/taco"
)

// cmdInit installs the payload this binary embeds, or with --from a
// checkout's committed HEAD, into a folder (REFERENCE.md "Install"; the
// audit's I2–I19). Every refusal comes before the first write; a write that
// fails partway exits 3. herdr is checked first (setup D7).
func cmdInit(e *env, args []string) int { return initCmd(e, args, true, nil) }

// initCmd is init; check-install runs it with withHerdr false, since its
// installs into temp folders are the board, which must not need herdr (D7).
// taco update runs it with up, its update mode (custom D7): no run of the
// pinned build, D5's rows in place of the guard, and update's own close.
func initCmd(e *env, args []string, withHerdr bool, up *upd) int {
	cmd := "init"
	if up != nil {
		cmd = "update"
	}
	fl := flag.NewFlagSet("init", flag.ContinueOnError)
	from := fl.String("from", "", "a checkout holding payload/ and modules/; its committed HEAD installs in place of the embedded payload")
	corpus := fl.Bool("corpus", false, "also install the corpus module")
	prefix := fl.String("prefix", "", "the herdr name prefix of a new project.json, ^[a-z][a-z0-9]{0,11}$ (default: the folder name's initials)")
	profile := fl.String("profile", "", "full (default) or lean, for a child its parent renders; the manifest records it")
	editUser := fl.Bool("edit-user", false, "merge the user-level lines into ${CLAUDE_CONFIG_DIR:-~/.claude}/settings.json, of the account a new session starts on (default: print the missing ones to paste)")
	parent := fl.String("parent", "", "also make or rerun <dir> as the repo's sibling parent, with the corpus; the repo's project.json gets a string corpus naming it")
	pos, code, stop := parse(e, "init", fl, args, 1, 1)
	if stop {
		return code
	}
	given := map[string]bool{}
	fl.Visit(func(f *flag.Flag) { given[f.Name] = true })
	switch {
	case given["from"] && *from == "":
		return usage(e, "init", "--from takes a checkout")
	case given["parent"] && *parent == "":
		return usage(e, "init", "--parent takes a folder")
	case *parent != "" && *corpus:
		return usage(e, "init", "--parent installs the corpus in the parent and the repo reads it there; drop --corpus")
	case given["prefix"] && !validPrefix.MatchString(*prefix):
		return usage(e, "init", fmt.Sprintf("--prefix %q must match ^[a-z][a-z0-9]{0,11}$", *prefix))
	case *profile != "" && *profile != "full" && *profile != "lean":
		return usage(e, "init", "--profile takes full or lean")
	case *profile == "lean" && *corpus:
		return usage(e, "init", "--profile lean carries no corpus module; drop --corpus")
	}
	if withHerdr {
		if step, why := herdrVersion(e, e.getenv("HERDR_ENV") == "1"); step != "" {
			fmt.Fprintf(e.stdout, "FAIL %s: %s; nothing written\n", cmd, why)
			return exitFail
		}
	}
	folders := []string{abs(e.cwd, pos[0])}
	if *parent != "" {
		folders = append(folders, abs(e.cwd, *parent))
	}
	if up == nil {
		if code, done := runPinned(e, args, folders); done {
			return code
		}
	}
	tmp, err := os.MkdirTemp("", "taco-init-")
	if err != nil {
		fmt.Fprintf(e.stderr, "taco init: %v\n", err)
		return exitFail
	}
	defer os.RemoveAll(tmp)
	src := *from
	if src != "" {
		src = abs(e.cwd, src)
	}
	// Every install is prepared, and every refusal made, before any is written (D6).
	in := &inst{corpus: *corpus, profile: *profile, prefixArg: *prefix, havePrefix: given["prefix"], up: up}
	all := []*inst{in}
	if *parent != "" {
		all = []*inst{{corpus: true}, in}
	}
	for _, x := range all {
		folder, dir := abs(e.cwd, pos[0]), filepath.Join(tmp, "repo")
		if x != in {
			folder, dir = abs(e.cwd, *parent), filepath.Join(tmp, "parent")
		}
		err := os.Mkdir(dir, 0o755)
		if err == nil {
			err = x.prepare(folder, src, dir)
		}
		if err != nil {
			fmt.Fprintf(e.stdout, "FAIL %s: %v; nothing written\n", cmd, err)
			return exitFail
		}
	}
	top := all[0] // the parent with --parent, else the repo
	if top != in {
		if err := link(top, in); err != nil {
			fmt.Fprintf(e.stdout, "FAIL init: %v; nothing written\n", err)
			return exitFail
		}
	}
	want := userLines(filepath.Dir(top.target), time.Now().Format(time.DateOnly), top.module || in.module)
	var ue *userEdit
	if *editUser {
		ue = &userEdit{want: want}
		if err := ue.load(e); err != nil {
			fmt.Fprintf(e.stdout, "FAIL init: %v; nothing written\n", err)
			return exitFail
		}
	}
	// A new project.json's prefix is one no other live project holds.
	for _, x := range all {
		if x.pjRaw == nil && e.getenv("HERDR_ENV") == "1" {
			if l := prefixHeld(e, x.target, x.prefix); l != "" {
				fmt.Fprintln(e.stdout, l)
				return exitFail
			}
		}
	}
	first := in.man == nil // no manifest before this run: a first install (D9)
	changed := 0
	for _, x := range all {
		for _, l := range x.warn {
			fmt.Fprintln(e.stdout, l)
		}
		n := len(x.warn)
		err := x.apply()
		for _, l := range x.warn[n:] { // what the merges kept, so the user sees each
			fmt.Fprintln(e.stdout, l)
		}
		if err != nil {
			fmt.Fprintf(e.stdout, "FAIL %s: %v; rerun once the cause is fixed\n", cmd, err)
			return exitIncomplete
		}
		changed += x.changed
	}
	if ue != nil {
		if err := ue.write(e); err != nil {
			fmt.Fprintf(e.stdout, "FAIL init: %v; the install is written, the user file is not; rerun once the cause is fixed\n", err)
			return exitIncomplete
		}
	}
	for _, x := range all {
		for _, l := range x.paste {
			fmt.Fprintln(e.stdout, l)
		}
	}
	// What the user is told on every install (setup D4, D5; v002.public).
	fmt.Fprintln(e.stdout, riskLine)
	for _, x := range all {
		fmt.Fprintln(e.stdout, "trust: Claude Code applies the project's allow rules only once the folder is trusted; "+trustStep(trustRoot(x.target)))
	}
	if c, _ := newSession(e); c != "" {
		fmt.Fprintln(e.stdout, "config: taco spawn passes CLAUDE_CONFIG_DIR to each herdr tab; in the shell that starts herdr, paste: export CLAUDE_CONFIG_DIR="+c)
	}
	if ue != nil && len(ue.add) > 0 {
		fmt.Fprintf(e.stdout, "user: merged %d lines into %s's autoMode.environment\n", len(ue.add), ue.path)
	}
	seen := map[string]bool{} // the user rows are the same for both roots
	for _, x := range all {
		for _, l := range x.audit(e, want) {
			if !seen[l] {
				seen[l] = true
				fmt.Fprintln(e.stdout, l)
			}
		}
	}
	if up != nil {
		return up.close(e, in, changed)
	}
	if in.profile != "lean" && !logDone(in.target, onboardLog) {
		why := ""
		if !first {
			why = "a rerun"
		}
		fmt.Fprintln(e.stdout, sessionStart(e, in.target, "onboard", why, withHerdr))
	}
	// A first install run from inside a project pinned to this build took
	// that project's pin: the line says whose.
	whose := ""
	if root := projectRoot(e, false); root != "" && !slices.Contains(folders, root) && validRev(rev) {
		if p, _ := readPin(root); p == rev {
			whose = " pin-of=" + root
		}
	}
	fmt.Fprintf(e.stdout, "OK init changed=%d sha=%s taco=%s%s\n", changed, in.sha, rev, whose)
	return exitOK
}

// runPinned is a rerun's keeping of the pin (custom D2): where every folder
// is installed and pinned to one version P that is not this build, init runs
// P's build by dispatch's code; a pair whose pins differ, or a first install
// beside a pinned one, is refused. A first install and a dev build run here.
func runPinned(e *env, args, folders []string) (int, bool) {
	if !validRev(rev) {
		return 0, false
	}
	var says, fixes []string
	p, one := "", true
	for i, d := range folders {
		pin, err := readPin(d)
		if err != nil {
			fmt.Fprintf(e.stdout, "FAIL init: %v; nothing written\n", err)
			return exitFail, true
		}
		switch installed := exists(filepath.Join(d, manifestPath)); {
		case !installed:
			says, one = append(says, d+" is not installed"), false
		case pin == "":
			says, one = append(says, d+" has no pin"), false
		case !validRev(pin) || pin == rev:
			says, one = append(says, d+" is pinned to "+pin), false
		default:
			says, fixes = append(says, d+" is pinned to "+pin), append(fixes, "taco update "+d)
			if i > 0 && pin != p {
				one = false
			}
			p = pin
		}
	}
	switch {
	case len(fixes) == 0:
		// A first install run from inside a pinned project takes that pin.
		root := projectRoot(e, false)
		if root == "" || slices.Contains(folders, root) {
			return 0, false
		}
		pin, err := readPin(root)
		switch {
		case err != nil:
			fmt.Fprintf(e.stdout, "FAIL init: %v; nothing written\n", err)
			return exitFail, true
		case !validRev(pin) || pin == rev:
			return 0, false
		case !exists(filepath.Join(storeDir(e), pin, "taco")):
			fmt.Fprintf(e.stdout, "FAIL init: %s, which this install runs from, is pinned to %s, and it is not installed: taco install %s; nothing written\n", root, pin, pin)
			return exitFail, true
		}
		fmt.Fprintf(e.stdout, "init: run from inside %s, pinned to %s; running it\n", root, pin)
		return dispatchAt(e, root, "init", append([]string{"init"}, args...))
	case !one:
		fmt.Fprintf(e.stdout, "FAIL init: --parent installs both at one version, and %s; %s to move to %s, then rerun; nothing written\n", strings.Join(says, " and "), strings.Join(fixes, " and "), rev)
		return exitFail, true
	}
	if !exists(filepath.Join(storeDir(e), p, "taco")) {
		fmt.Fprintf(e.stdout, "FAIL init: %s is pinned and not installed: taco install %s to repair, or taco update %s to upgrade\n", p, p, folders[0])
		return exitFail, true
	}
	fmt.Fprintf(e.stdout, "init: %s is pinned to %s; running it (an upgrade is taco update)\n", strings.Join(folders, " and "), p)
	return dispatchAt(e, folders[0], "init", append([]string{"init"}, args...))
}

var (
	spawnOK   = regexp.MustCompile(`^OK spawn (\S+) pane=(\S+) `)
	spawnFail = regexp.MustCompile(`^FAIL (\S+) pane=\S+ sid=\S+: (.*)$`)
)

// sessionStart is the start of init's onboarding session and of update's
// session (v002.onboard; the onboard doc's D3, D9; custom D8): through taco
// spawn's <site> architect at root, only inside herdr, where a scripted
// caller drops HERDR_ENV; why, when set, is the caller's reason not to.
// Init's starts from any stdin, so an assistant's install reaches it;
// update's needs a terminal, since a unit updates its own checkout.
// Its line names the command that starts or resumes the session, in every
// case. It never changes the exit: the install is written.
func sessionStart(e *env, root, site, why string, withHerdr bool) string {
	cmd := startLine(root, site)
	switch {
	case why != "":
	case e.getenv("HERDR_ENV") != "1" || e.getenv("HERDR_WORKSPACE_ID") == "" || e.getenv("HERDR_PANE_ID") == "":
		why = "not inside herdr"
	case site == "update" && !terminal(e.stdin):
		why = "stdin is not a terminal"
	case !withHerdr:
		why = "check-install"
	}
	if why == "" {
		var out strings.Builder
		code := cmdSpawn(&env{e.stdin, &out, &out, root, e.getenv}, []string{site, "architect"})
		last := lastNonEmpty(out.String())
		if m := spawnOK.FindStringSubmatch(last); code == exitOK && m != nil {
			return fmt.Sprintf("%s: started %s in a new tab (pane %s), the folder's trust dialog accepted; switch to that tab to go on; to resume it, in a herdr pane: %s", site, m[1], m[2], cmd)
		}
		why = strings.TrimPrefix(last, "taco spawn: ")
		if m := spawnFail.FindStringSubmatch(last); m != nil {
			why = m[1] + ": " + m[2]
		}
	}
	return site + ": not started (" + why + "); to start or resume it, in a herdr pane: " + cmd
}

// terminal is a stdin the user types into (D9): a character device that is
// not /dev/null, which a session's Bash tool gives.
func terminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err == nil && !os.SameFile(fi, null)
}

// link joins a sibling parent to its repo (setup D6) before either is
// written: the parent's children entry and Children, Installs and Sync
// lines, the repo's string corpus naming the parent, and two prefixes that
// differ.
func link(par, in *inst) error {
	if strings.HasPrefix(in.target+"/", par.target+"/") || strings.HasPrefix(par.target+"/", in.target+"/") {
		return fmt.Errorf("--parent %s and %s are one folder or nested; give a sibling folder", par.target, in.target)
	}
	if par.prefix == in.prefix {
		return fmt.Errorf("the parent %s and the repo %s would both have the prefix %q; pass --prefix <p> for the repo", par.name, in.name, in.prefix)
	}
	up, _ := filepath.Rel(in.target, par.target)
	down, _ := filepath.Rel(par.target, in.target)
	if c := in.pjGet("corpus"); c != nil {
		if s, _ := str(c); s != up {
			return fmt.Errorf("%s's %s has \"corpus\" %s, and a child of --parent reads the parent's corpus; set it to %q or remove it", in.name, projectJSON, strings.TrimSpace(string(c)), up)
		}
	}
	if in.module {
		return fmt.Errorf("the corpus module is installed in %s, and a child of --parent reads the parent's corpus; remove it from that install first", in.name)
	}
	if kids := par.pjGet("children"); kids != nil {
		k, err := decodeObj(kids)
		if err != nil {
			return fmt.Errorf("%s's %s \"children\" is not an object of name → path; repair it, then rerun", par.name, projectJSON)
		}
		if v, ok := k.get(in.name); ok {
			if s, _ := str(v); s != down {
				return fmt.Errorf("%s's %s already lists the child %q at %s, not %s; edit that entry, then rerun", par.name, projectJSON, in.name, strings.TrimSpace(string(v)), down)
			}
		}
	}
	in.link = up
	par.kid = [2]string{in.name, down}
	par.lines = []string{
		"Children: `" + in.name + "` at `" + down + "`.",
		"Installs: `taco init " + down + " --parent .` for a first install, `taco update " + down + "` and `taco update .` to upgrade, then each repo's `taco verify`.",
		"Sync: `taco install` when the CLI changed, then `taco update .` and `taco update " + down + "`, then `taco verify` here and in `" + down + "`; commit the changed files by name as a sync.",
	}
	return nil
}

const (
	settingsPath = ".claude/settings.json"
	manifestPath = ".claude/harness-manifest.json"
	// moduleProbe: the manifest lists it where the corpus module is installed (D10).
	moduleProbe = ".claude/skills/record-decision/SKILL.md"
	beginMarker = "<!-- harness:begin" // a prefix: the text after it is free (A3)
	endMarker   = "<!-- harness:end -->"
	lookupLine  = "Look up: `docs/toc.md`, then `taco describe --route <doc-key>`, `--span <id>`, `--ask <words>` or `--gaps`; open a body file only for what taco describe cannot print."
	unionLine   = "docs/decisions.md merge=union"
	decideLine  = "Decisions: `/record-decision`, which edits the owning span and appends one `docs/decisions.md` entry."
)

var (
	validPrefix = regexp.MustCompile(`^[a-z][a-z0-9]{0,11}$`)
	// leanFiles are the payload files a lean install ships.
	leanFiles = regexp.MustCompile(`^\.claude/(hooks/.*|scripts/(verify\.sh|stop-reason\.sh|check-harness\.sh|_lib\.py))$`)
)

// sessionsJSON is the default session roles a project.json without
// `sessions` gets (I4); the project edits its own copy.
const sessionsJSON = `{
  "executive": {"model": "claude-opus-5-5", "effort": "medium", "mode": "auto", "use": "every executive session"},
  "architect": {"model": "claude-opus-5-5", "effort": "high", "mode": "auto", "use": "every architect session: drafting, refresh, kick-off, chain"},
  "smartest": {"model": "claude-fable-5-2", "effort": "high", "mode": "plan", "use": "very sparingly: the most complex or critical unit, or one where lower tiers hit walls or repeated issues; the doc says why"},
  "smarter": {"model": "claude-opus-5-5", "effort": "medium", "mode": "auto", "use": "audits, deep reviews, most design and architecture work"},
  "common": {"model": "claude-opus-5-5", "effort": "low", "mode": "auto", "use": "the default for almost every unit"},
  "quick": {"model": "claude-sonnet-5-5", "effort": "low", "mode": "auto", "use": "as often as possible when the task is straightforward and fully specified, e.g. applying edits another unit or the executive already defined"},
  "deploy": {"model": "claude-opus-5-5", "effort": "low", "mode": "auto", "use": "a unit whose step runs the Deploy line"}
}`

// inst is one install: what prepare read and decided, which apply writes.
type inst struct {
	corpus, havePrefix bool
	profile, prefixArg string
	target, name, sha  string
	payload, mod       string // the extracted payload/ and modules/corpus/
	isNew, module      bool
	prefix             string
	man                *manifest
	pjRaw              []byte
	pj                 *jobj // nil when project.json is absent
	settingsRaw        []byte
	settings           *jobj // nil when settings.json is absent
	pset               *jobj // the payload's settings.json
	pmd, md            []byte
	mdMode             string // create, append, replace
	mdBegin, mdEnd     int    // the marker lines, 0-based
	files, gone, paste []string
	warn               []string // the guard's WARN lines, printed before apply (D6)
	up                 *upd     // taco update's mode (custom D7), else nil
	changed            int
	link               string    // a --parent repo's string corpus
	kid                [2]string // a --parent parent's children entry: name, path
	lines              []string  // and its Children, Installs and Sync lines
}

func (in *inst) at(rel string) string { return filepath.Join(in.target, filepath.FromSlash(rel)) }

func (in *inst) prepare(folder, from, tmp string) error {
	if _, err := exec.LookPath("git"); err != nil {
		return errors.New("git is not on PATH") // the one prerequisite (I5)
	}
	in.target = realpath(folder)
	var err error
	if from == "" {
		// The payload this binary carries: one version is one commit (D4).
		in.sha = rev
		err = fs.WalkDir(taco.Payload, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			f, err := taco.Payload.Open(p)
			if err != nil {
				return err
			}
			defer f.Close()
			return writeFile(filepath.Join(tmp, filepath.FromSlash(p)), f, 0o644)
		})
		if err != nil {
			return fmt.Errorf("write the embedded payload: %v", err)
		}
	} else {
		top, err := git(from, "rev-parse", "--show-toplevel")
		if err != nil {
			return fmt.Errorf("%s is not a Git checkout of taco", from)
		}
		clone := realpath(top)
		for _, d := range []string{"payload", "modules"} {
			if strings.HasPrefix(in.target+"/", filepath.Join(clone, d)+"/") {
				return fmt.Errorf("%s is inside the harness's payload/ or modules/", folder)
			}
		}
		// Only the committed HEAD installs, so an uncommitted edit never ships (I6).
		if in.sha, err = git(clone, "rev-parse", "-q", "--verify", "HEAD^{commit}"); err != nil {
			return fmt.Errorf("%s has no commit; taco init installs its HEAD", clone)
		}
		if err := extract(clone, in.sha, tmp); err != nil {
			return fmt.Errorf("git archive of %s at %s: %v", clone, in.sha, err)
		}
	}
	in.payload = filepath.Join(tmp, "payload")
	in.mod = filepath.Join(tmp, "modules", "corpus")
	var pset []byte
	if pset, err = os.ReadFile(filepath.Join(in.payload, settingsPath)); err == nil {
		in.pset, err = decodeObj(pset)
	}
	if err == nil {
		in.pmd, err = os.ReadFile(filepath.Join(in.payload, "CLAUDE.md"))
	}
	if err != nil {
		return fmt.Errorf("the harness's HEAD %s has no payload/ with a CLAUDE.md and a settings.json object", in.sha)
	}

	// What kind of folder (I7).
	t := in.target
	if fi, err := os.Stat(t); err == nil && !fi.IsDir() {
		return fmt.Errorf("%s is a file; give an absent or empty folder, or a repo root", folder)
	} else if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		in.isNew = true
	} else if ents, err := os.ReadDir(t); err != nil {
		return err
	} else if len(ents) == 0 {
		in.isNew = true
	} else {
		if top, err := git(t, "rev-parse", "--show-toplevel"); err != nil || realpath(top) != t {
			return fmt.Errorf("%s is a non-empty directory that is not the root of a Git work tree", folder)
		}
		br, _ := git(t, "symbolic-ref", "--short", "-q", "HEAD")
		switch {
		case br == "":
			return fmt.Errorf("%s has a detached HEAD; check out its main branch first", folder)
		case br != "main" && !strings.HasPrefix(br, "run/") && !strings.HasPrefix(br, "unit/"):
			return fmt.Errorf("%s is on %q, not main, a loop's run/<run> or a parallel unit's unit/<run>/<id>; rename it first: git -C %s branch -m %s main", folder, br, folder, br)
		}
	}
	in.name = filepath.Base(t)

	// The manifest names what a rerun may delete, so it is checked whole (I8).
	if b, err := os.ReadFile(in.at(manifestPath)); err == nil {
		if in.man, err = parseManifest(b); err != nil {
			return fmt.Errorf("%s: %v; delete it, then rerun (a run with no manifest removes nothing)", manifestPath, err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s: %v", manifestPath, err)
	}
	if in.profile == "" && in.man != nil {
		in.profile = in.man.profile
	}
	if in.profile == "" {
		in.profile = "full"
	}
	lean := in.profile == "lean"
	// The corpus module: with --corpus, or refreshed where the manifest lists
	// its record-decision skill. A corpus the manifest does not list is the project's.
	in.module = in.corpus || in.lists(moduleProbe)
	if in.module && lean {
		return fmt.Errorf("the corpus module is installed in %s and the lean profile carries none; rerun with --profile full", folder)
	}
	if in.module && !isDir(in.mod) {
		return errors.New("the harness has no modules/corpus/, which --corpus or the installed corpus module needs")
	}

	if b, err := os.ReadFile(in.at(projectJSON)); err == nil {
		in.pjRaw = b
		in.pj, _ = decodeObj(b) // nil when it does not decode: the prefix refusal names it
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s: %v", projectJSON, err)
	}
	// The corpus link: a string `corpus` is the path to a parent's corpus,
	// which taco describe reads itself; init installs nothing for it.
	if c, ok := str(in.pjGet("corpus")); ok && (c == "" || filepath.IsAbs(c)) {
		return fmt.Errorf("%s's \"corpus\" %q must be a path relative to the root", projectJSON, c)
	}

	// A symlink would carry a write outside the repo.
	paths := tree(in.payload, ".claude", true)
	paths = append(paths, "work", "work/ledger.md", "CLAUDE.md", ".gitignore", projectJSON, manifestPath)
	if in.man != nil {
		for _, f := range in.man.files {
			for i := range strings.Split(f, "/") {
				paths = append(paths, strings.Join(strings.Split(f, "/")[:i+1], "/"))
			}
		}
	}
	if in.module {
		paths = append(paths, tree(in.mod, ".claude", true)...)
		paths = append(paths, ".gitattributes")
	}
	if in.corpus {
		paths = append(paths, tree(in.mod, "docs", true)...)
	}
	for _, p := range paths {
		if fi, err := os.Lstat(in.at(p)); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symlink; taco init writes only real files inside %s", p, folder)
		}
	}
	if fi, err := os.Stat(in.at("docs")); in.corpus && err == nil && !fi.IsDir() {
		return errors.New("docs is not a directory; --corpus writes the corpus seeds there")
	}

	// CLAUDE.md: the marker pair, found by its prefix, so an edited marker line still matches.
	in.mdMode = "create"
	if fi, err := os.Lstat(in.at("CLAUDE.md")); err == nil && fi.Mode().IsRegular() {
		if in.md, err = os.ReadFile(in.at("CLAUDE.md")); err != nil {
			return err
		}
		var begins, ends []int
		for i, l := range strings.SplitAfter(string(in.md), "\n") {
			if strings.HasPrefix(l, beginMarker) {
				begins = append(begins, i)
			}
			if strings.HasPrefix(l, endMarker) {
				ends = append(ends, i)
			}
		}
		switch {
		case len(begins) == 0 && len(ends) == 0:
			in.mdMode = "append"
		case len(begins) == 1 && len(ends) == 1:
			if ends[0] < begins[0] {
				return fmt.Errorf("CLAUDE.md:%d: %s comes before %s (line %d); fix the pair by hand", ends[0]+1, endMarker, beginMarker, begins[0]+1)
			}
			in.mdMode, in.mdBegin, in.mdEnd = "replace", begins[0], ends[0]
		default:
			return fmt.Errorf("CLAUDE.md has %d %s and %d %s lines; it needs exactly one pair, in order, or none", len(begins), beginMarker, len(ends), endMarker)
		}
	}

	// settings.json is merged, so it must parse.
	if b, err := os.ReadFile(in.at(settingsPath)); err == nil || !errors.Is(err, fs.ErrNotExist) {
		in.settingsRaw = b
		if err == nil {
			in.settings, err = decodeObj(b)
		}
		if err != nil || !settingsShape(in.settings) {
			return fmt.Errorf("%s is not one JSON object with list permissions.allow and permissions.deny and an object of lists hooks; repair it, then rerun", settingsPath)
		}
	}

	// The prefix.
	switch {
	case in.pjRaw != nil:
		p, _ := str(in.pjGet("prefix"))
		if !validPrefix.MatchString(p) {
			return fmt.Errorf("%s has no valid prefix (got %q); set its \"prefix\" to match ^[a-z][a-z0-9]{0,11}$, then rerun", projectJSON, p)
		}
		if in.havePrefix && in.prefixArg != p {
			return fmt.Errorf("--prefix %s differs from %s's prefix %q; drop the flag or edit project.json", in.prefixArg, projectJSON, p)
		}
		in.prefix = p
	case in.havePrefix:
		in.prefix = in.prefixArg
	default:
		in.prefix = initials(in.name)
		if !validPrefix.MatchString(in.prefix) {
			return fmt.Errorf("the prefix derived from %q is %q, which does not match ^[a-z][a-z0-9]{0,11}$; pass --prefix <p>", in.name, in.prefix)
		}
	}

	// The harness files, and the ones the last install listed that are gone.
	for _, r := range tree(in.payload, ".claude", false) {
		if r != settingsPath && (!lean || leanFiles.MatchString(r)) {
			in.files = append(in.files, r)
		}
	}
	if in.module {
		in.files = append(in.files, tree(in.mod, ".claude", false)...)
	}
	sort.Strings(in.files)
	in.files = slices.Compact(in.files)
	if in.man != nil {
		for _, f := range in.man.files {
			if _, found := slices.BinarySearch(in.files, f); !found && !slices.Contains(in.gone, f) {
				in.gone = append(in.gone, f)
			}
		}
		sort.Strings(in.gone)
	}
	if in.up != nil {
		// update's rows (custom D5), before clash: a dropped file is kept.
		if err := in.rows(tmp); err != nil {
			return err
		}
	}
	if err := in.clash(); err != nil {
		return err
	}
	if in.up != nil {
		return nil
	}
	return in.guard(from, tmp)
}

// guard is the guard on edits (custom D6), before any write: for each harness
// file and the CLAUDE.md block this run replaces, whose content is not the
// install's I (the recorded hash, else the installed version's payload), it
// refuses when HEAD does not hold that content either, and otherwise queues a
// WARN. A listed file that is missing is re-created, with a WARN where HEAD
// is born. A first install has no I: every same-path file is checked so
// (so no edit is lost), and a gone file goes as before.
func (in *inst) guard(clone, tmp string) error {
	_, err := git(in.target, "rev-parse", "-q", "--verify", "HEAD")
	born := err == nil
	var basePay, baseMod string // the installed version's payload, for a path with no hash
	recorded := func(rel string, base func(pay, mod string) []byte) string {
		if in.man == nil {
			return ""
		}
		if h, ok := in.man.hashes[rel]; ok {
			return h
		}
		if basePay == "" {
			basePay, baseMod = in.payload, in.mod
			v := in.man.payload
			if v == "" {
				v, _ = str(in.pjGet("taco"))
			}
			// With --from, that version's commit in the checkout, where it holds it.
			if clone != "" && v != "" {
				if c, err := git(clone, "rev-parse", "-q", "--verify", v+"^{commit}"); err == nil && c != in.sha {
					clone, _ = git(clone, "rev-parse", "--show-toplevel") // git archive in a subfolder archives only it
					if d := filepath.Join(tmp, "base"); extract(clone, c, d) == nil {
						basePay, baseMod = filepath.Join(d, "payload"), filepath.Join(d, "modules", "corpus")
					}
				}
			}
		}
		if b := base(basePay, baseMod); b != nil {
			return blobID(b)
		}
		return ""
	}
	var dirty []string
	check := func(rel string, cur, next []byte, i string, head func() string, done string) {
		if bytes.Equal(cur, next) || blobID(cur) == i {
			return
		}
		if born && head() == blobID(cur) && in.man == nil {
			in.warn = append(in.warn, "WARN init: "+rel+" is your file; taco init replaces it (git show HEAD:"+rel+" has it)")
			return
		}
		if born && head() == blobID(cur) {
			in.warn = append(in.warn, "WARN init: "+rel+" is your edit; "+done+" (git show HEAD:"+rel+" has it; taco update keeps edits)")
			return
		}
		dirty = append(dirty, rel)
	}
	file := func(r string, next []byte, done string) {
		cur, err := os.ReadFile(in.at(r))
		if err != nil {
			if born && in.lists(r) && next != nil {
				in.warn = append(in.warn, "WARN init: "+r+" was missing; re-created (if you deleted it on purpose, log it in .claude/customizations.md and delete it again)")
			}
			return
		}
		i := recorded(r, func(pay, mod string) []byte {
			b, err := os.ReadFile(filepath.Join(pay, r))
			if err != nil {
				b, err = os.ReadFile(filepath.Join(mod, r))
			}
			if err != nil {
				return nil
			}
			return b
		})
		if next == nil && i == "" {
			return // a gone file whose install no record holds goes as before
		}
		check(r, cur, next, i, func() string { return in.headBlob(r) }, done)
	}
	for _, r := range in.files {
		next, _ := os.ReadFile(in.src(r))
		file(r, next, "replaced by the payload's")
	}
	// A file the payload no longer ships is removed: an edit to it is
	// guarded as one to a file this run replaces.
	for _, r := range in.gone {
		if fi, err := os.Lstat(in.at(r)); err == nil && fi.Mode().IsRegular() {
			file(r, nil, "removed, as the payload no longer ships it")
		}
	}
	if in.mdMode == "replace" {
		lines := strings.SplitAfter(string(in.md), "\n")
		cur := inner(strings.Join(lines[in.mdBegin:in.mdEnd+1], ""))
		next := ""
		if in.profile != "lean" {
			next = inner(payloadBlock(in.pmd))
		}
		i := recorded("CLAUDE.md", func(pay, _ string) []byte {
			b, err := os.ReadFile(filepath.Join(pay, "CLAUDE.md"))
			if err != nil {
				return nil
			}
			return []byte(inner(payloadBlock(b)))
		})
		check("CLAUDE.md", []byte(cur), []byte(next), i, func() string { return in.headBlob("CLAUDE.md") }, "replaced by the payload's")
	}
	return uncommitted(in.target, dirty, "replace")
}

// headBlob is the blob id of rel in HEAD (custom D6); for CLAUDE.md, of the
// block's inner lines in HEAD's CLAUDE.md. "" where HEAD has none.
func (in *inst) headBlob(rel string) string {
	if rel != "CLAUDE.md" {
		h, _ := git(in.target, "rev-parse", "-q", "--verify", "HEAD:"+rel)
		return h
	}
	b, err := exec.Command("git", "-C", in.target, "show", "HEAD:CLAUDE.md").Output()
	if err != nil {
		return ""
	}
	return blobID([]byte(inner(payloadBlock(b))))
}

// uncommitted is D6's refusal of the paths that hold an edit not committed.
func uncommitted(target string, dirty []string, verb string) error {
	if len(dirty) == 0 {
		return nil
	}
	return fmt.Errorf("%s holds an edit not committed, which this run would %s; commit it first: git -C %s add -- %s, then git -C %s commit -m \"harness edits\"", strings.Join(dirty, ", "), verb, target, strings.Join(dirty, " "), target)
}

// src is where a harness file's payload content lies: the payload, else the module.
func (in *inst) src(rel string) string {
	if p := filepath.Join(in.payload, rel); isFile(p) {
		return p
	}
	return filepath.Join(in.mod, rel)
}

// payloadBlock is a CLAUDE.md's harness block, its marker lines included.
func payloadBlock(md []byte) string {
	block, on := "", false
	for _, l := range strings.SplitAfter(string(md), "\n") {
		if on = on || strings.HasPrefix(l, beginMarker); on {
			block += l
			if strings.HasPrefix(l, endMarker) {
				break
			}
		}
	}
	return block
}

// inner is a block's lines between its marker lines: what the manifest's
// CLAUDE.md hash covers (custom D3).
func inner(block string) string {
	lines := strings.SplitAfter(block, "\n")
	if len(lines) < 2 {
		return ""
	}
	end := len(lines) - 1
	for end > 0 && !strings.HasPrefix(lines[end], endMarker) {
		end--
	}
	if end < 1 {
		return ""
	}
	return strings.Join(lines[1:end], "")
}

// blobID is git hash-object's id of b (custom D3).
func blobID(b []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(b))
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

// clash refuses a directory where init writes a file, and a non-directory
// where it writes under, unless the removal clears it: the removal deletes
// only gone files and the directories they leave empty.
func (in *inst) clash() error {
	gone := map[string]bool{}
	for _, g := range in.gone {
		gone[g] = true
	}
	isRealDir := func(r string) bool {
		fi, err := os.Lstat(in.at(r))
		return err == nil && fi.IsDir()
	}
	clears := func(p string) bool {
		ok := true
		filepath.WalkDir(in.at(p), func(full string, d fs.DirEntry, err error) error {
			r, _ := filepath.Rel(in.target, full)
			r = filepath.ToSlash(r)
			if err != nil || (d.IsDir() && !slices.ContainsFunc(in.gone, func(g string) bool { return strings.HasPrefix(g, r+"/") })) || (!d.IsDir() && !gone[r]) {
				ok = false
				return filepath.SkipAll
			}
			return nil
		})
		return ok
	}
	for _, p := range append(slices.Clone(in.files), "CLAUDE.md", ".gitignore", "work/ledger.md") {
		if isRealDir(p) && !clears(p) {
			return fmt.Errorf("%s is a directory; taco init writes a file there, and it holds more than the manifest lists as gone", p)
		}
	}
	for _, p := range append(slices.Clone(in.files), "work/ledger.md") {
		parts := strings.Split(p, "/")
		for i := 1; i < len(parts); i++ {
			q := strings.Join(parts[:i], "/")
			if _, err := os.Lstat(in.at(q)); err == nil && !isRealDir(q) && !gone[q] {
				return fmt.Errorf("%s is not a directory; taco init writes under it", q)
			}
		}
	}
	return nil
}

const fsyncValue = "committed,reference"

func (in *inst) apply() error {
	lean := in.profile == "lean"
	if in.isNew {
		if err := os.MkdirAll(in.target, 0o755); err != nil {
			return werr(in.name, err)
		}
		if out, err := exec.Command("git", "-C", in.target, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
			return fmt.Errorf("git init %s: %v: %s", in.name, err, strings.TrimSpace(string(out)))
		}
		in.changed++
	}
	// Objects and refs reach the disk before a commit returns, so a crash
	// leaves no torn object; read first, so a rerun is changed=0.
	if cur, _ := git(in.target, "config", "--local", "core.fsync"); cur != fsyncValue {
		if out, err := exec.Command("git", "-C", in.target, "config", "--local", "core.fsync", fsyncValue).CombinedOutput(); err != nil {
			return fmt.Errorf("git config core.fsync in %s: %v: %s", in.name, err, strings.TrimSpace(string(out)))
		}
		in.changed++
	}
	// Removed first, so a path that turns from a directory into a file (or
	// back) is cleared before the install: each gone file, then each directory
	// that leaves empty, up to .claude/.
	for _, r := range in.gone {
		if fi, err := os.Lstat(in.at(r)); err != nil || fi.IsDir() {
			continue
		}
		if err := os.Remove(in.at(r)); err != nil {
			return werr(r, err)
		}
		in.changed++
		for d := path.Dir(r); d != ".claude" && d != "."; d = path.Dir(d) {
			if os.Remove(in.at(d)) != nil {
				break
			}
		}
	}
	// Harness-owned files: byte-equal to the payload, a script 755 (I11); the
	// record holds each one's blob (custom D3).
	hashes := newObj()
	for _, r := range in.files {
		data, err := os.ReadFile(in.src(r))
		if err != nil {
			return werr(r, err)
		}
		hashes.set(r, marshal(blobID(data)))
		if w, ok := in.over(r); ok { // update's merge result, or nil: left as it is (custom D5)
			if w == nil {
				continue
			}
			data = w
		}
		if cur, err := os.ReadFile(in.at(r)); err == nil && bytes.Equal(cur, data) {
			if fi, err := os.Stat(in.at(r)); err != nil || !isScript(r) || fi.Mode().Perm() == 0o755 {
				continue
			}
			if err := os.Chmod(in.at(r), 0o755); err != nil {
				return werr(r, err)
			}
			in.changed++
			continue
		}
		if err := in.put(r, data); err != nil {
			return err
		}
	}

	// settings.json (I12): the payload's where there is none, in the layout a
	// merge writes, so the rerun is changed=0; else the merge.
	if in.settings == nil {
		if err := in.put(settingsPath, pretty(in.pset)); err != nil {
			return err
		}
	} else if err := in.putIfChanged(settingsPath, in.settingsRaw, pretty(mergeSettings(in.settings, in.pset, in.man))); err != nil {
		return err
	} else if in.man == nil { // a first install names each own binding it keeps, so none is kept unseen
		eh, ph := sub(in.settings, "hooks"), sub(in.pset, "hooks")
		for _, ev := range eh.keys {
			for _, g := range minus(list(eh.vals[ev]), list(ph.vals[ev])) {
				var grp struct{ Hooks []struct{ Command string } }
				json.Unmarshal(g, &grp)
				for _, hk := range grp.Hooks {
					in.warn = append(in.warn, "WARN init: kept your hook binding "+ev+" `"+hk.Command+"`; remove it if it belonged to a harness taco replaces")
				}
			}
		}
	}

	// CLAUDE.md (I13): the project's text kept byte for byte, the block replaced;
	// an update's merged inner lines go between the payload's marker lines.
	block := payloadBlock(in.pmd)
	hashed := inner(block)
	if w, ok := in.over("CLAUDE.md"); ok && block != "" {
		if len(w) > 0 && w[len(w)-1] != '\n' {
			w = append(w, '\n')
		}
		begin, _, _ := strings.Cut(block, "\n")
		end := strings.TrimSuffix(block, "\n")
		block = begin + "\n" + string(w) + end[strings.LastIndex(end, "\n")+1:] + "\n"
	}
	md, mode := string(in.md), in.mdMode
	if lean { // a lean child's CLAUDE.md is its parent's rendering: no block
		block = ""
		mode = map[string]string{"create": "", "append": "", "replace": "replace"}[mode]
	}
	out := md
	switch mode {
	case "create":
		_, rest, _ := strings.Cut(string(in.pmd), "\n")
		out = "# " + in.name + "\n"
		for _, l := range strings.SplitAfter(rest, "\n") {
			switch {
			case in.corpus && strings.HasPrefix(l, "Look up: "):
				l = lookupLine + "\n"
			case in.corpus && strings.HasPrefix(l, "Decisions: "):
				l = decideLine + "\n"
			case len(in.lines) > 0 && strings.HasPrefix(l, beginMarker):
				l = strings.Join(in.lines, "\n") + "\n\n" + l
			}
			out += l
		}
	case "append":
		if md != "" && !strings.HasSuffix(md, "\n") {
			out += "\n"
		}
		out += "\n" + block
	case "replace":
		lines := strings.SplitAfter(md, "\n")
		out = strings.Join(lines[:in.mdBegin], "") + block + strings.Join(lines[in.mdEnd+1:], "")
	}
	if mode == "create" || out != md {
		if err := in.put("CLAUDE.md", []byte(out)); err != nil {
			return err
		}
	}
	if in.corpus && mode != "create" && !(hasLine(out, lookupLine) && hasLine(out, decideLine)) {
		in.paste = []string{lookupLine, decideLine}
	}
	for _, l := range in.lines {
		if mode != "create" && !hasLine(out, l) {
			in.paste = append(in.paste, l)
		}
	}

	// project.json (I14): project-owned; a missing key is added, and the pin
	// written, so the version that installs is the version the project runs.
	// A dev build (go run, a plain go build) has no rev or tag to pin.
	pj, add := in.pj, false
	if in.pjRaw == nil {
		pj = newObj()
		pj.set("prefix", marshal(in.prefix))
		pj.set("stages", json.RawMessage(`[]`))
	}
	need := func(k string, v json.RawMessage) {
		if _, ok := pj.vals[k]; !ok {
			pj.set(k, v)
			add = true
		}
	}
	if !lean {
		need("sessions", json.RawMessage(sessionsJSON))
	}
	// An existing role with no use: a default role gets its default use, an
	// own role is named; nothing else in sessions moves.
	if ss := sub(pj, "sessions"); kind(pj.vals["sessions"]) == '{' {
		def, _ := decodeObj([]byte(sessionsJSON))
		fill := false
		for _, role := range ss.keys {
			r, err := decodeObj(ss.vals[role])
			if err != nil {
				continue
			}
			// V184: no spawned session runs in mode default; a unit asks the
			// developer by taco stop needs-human instead.
			if m, _ := str(r.vals["mode"]); m == "default" {
				r.set("mode", marshal("auto"))
				ss.set(role, marshal(r))
				fill = true
				in.warn = append(in.warn, "WARN init: sessions."+role+".mode was default; set to auto (a unit asks the developer by taco stop needs-human)")
			}
			if u, _ := str(r.vals["use"]); strings.TrimSpace(u) != "" {
				continue
			}
			if d, ok := def.get(role); ok {
				dr, _ := decodeObj(d)
				r.set("use", dr.vals["use"])
				ss.set(role, marshal(r))
				fill = true
			} else {
				in.warn = append(in.warn, "WARN init: sessions."+role+" has no use; add one saying when a session takes this role")
			}
		}
		if fill {
			pj.set("sessions", marshal(ss))
			add = true
		}
	}
	// The keys only the deleted guards read go; every other key stays.
	var gone []string
	for _, k := range []string{"secret_loads", "secret_hints", "secret_keep", "generated"} {
		if _, ok := pj.vals[k]; ok {
			pj.del(k)
			gone = append(gone, k)
		}
	}
	if len(gone) > 0 {
		add = true
		in.warn = append(in.warn, "WARN init: removed "+strings.Join(gone, ", ")+" from .claude/project.json; only the deleted guards read them")
	}
	if in.corpus {
		need("corpus", json.RawMessage(`{"areas": ["all"]}`))
	}
	if in.link != "" {
		need("corpus", marshal(in.link))
	}
	if kids := sub(pj, "children"); in.kid[0] != "" {
		if _, ok := kids.get(in.kid[0]); !ok {
			kids.set(in.kid[0], marshal(in.kid[1]))
			pj.set("children", marshal(kids))
			add = true
		}
	}
	if t, _ := str(pj.vals["taco"]); validRev(rev) && t != rev {
		pj.set("taco", marshal(rev))
		add = true
	}
	if add {
		if err := in.put(projectJSON, pretty(pj)); err != nil {
			return err
		}
	}

	// The seeds and the ledger: written only when absent (I15).
	var owned []string
	if in.corpus {
		owned = tree(in.mod, "docs", false)
	}
	if !lean {
		owned = append(owned, "work/ledger.md")
	}
	for _, r := range owned {
		if _, err := os.Lstat(in.at(r)); err == nil {
			continue
		}
		src := filepath.Join(in.mod, r)
		if r == "work/ledger.md" {
			src = filepath.Join(in.payload, r)
		}
		data, err := os.ReadFile(src)
		if err != nil {
			return werr(r, err)
		}
		if err := in.put(r, data); err != nil {
			return err
		}
	}

	// .gitignore (I15): an older install's /plans/ line goes (plans/ is
	// tracked); work/scratch/ is added; .claude/settings.local.json is added
	// where nothing else ignores it, since the client's global excludes cover
	// it only where the client wrote them. Neither line changes what git
	// ignores at that path, so it is asked before the write.
	gi, _ := os.ReadFile(in.at(".gitignore"))
	lines := strings.Split(strings.TrimSuffix(string(gi), "\n"), "\n")
	next := string(gi)
	if slices.Contains(lines, "/plans/") {
		next = ""
		for _, l := range lines {
			if l != "/plans/" {
				next += l + "\n"
			}
		}
	}
	addLine := func(l string) {
		if next != "" && !strings.HasSuffix(next, "\n") {
			next += "\n"
		}
		next += l + "\n"
	}
	if !slices.Contains(lines, "work/scratch/") {
		addLine("work/scratch/")
	}
	if exec.Command("git", "-C", in.target, "check-ignore", "-q", ".claude/settings.local.json").Run() != nil {
		addLine(".claude/settings.local.json")
	}
	if !exists(in.at(".gitignore")) || next != string(gi) {
		if err := in.put(".gitignore", []byte(next)); err != nil {
			return err
		}
	}

	// Each child on its own harness (child_harness) that exists: its
	// work/scratch/ excluded by the clone's own exclude file, and the
	// payload's `taco hook log` bindings in its settings.local.json, so a
	// session started there by hand writes its log.
	cj := readObj(in.at(projectJSON))
	pl, err := os.ReadFile(in.src(settingsPath))
	if err != nil {
		return werr(settingsPath, err)
	}
	for n, p := range children(cj, in.target) {
		if asMap(asMap(cj["child_harness"])[n]) != nil && isDir(p) {
			if err := childLog(p, pl); err != nil {
				return fmt.Errorf("child_harness.%s at %s: %v", n, p, err)
			}
		}
	}

	// .gitattributes: where the corpus module is installed, docs/decisions.md
	// merges by git's union driver, so two branches' appends both stay
	// (loops.md §4). The project's own lines are kept whole; one is appended.
	if in.module {
		ga, _ := os.ReadFile(in.at(".gitattributes"))
		if !slices.Contains(strings.Split(string(ga), "\n"), unionLine) {
			if len(ga) > 0 && !bytes.HasSuffix(ga, []byte("\n")) {
				ga = append(ga, '\n')
			}
			if err := in.put(".gitattributes", append(ga, unionLine+"\n"...)); err != nil {
				return err
			}
		}
	}

	// The manifest, written last (I16): a run that fails before it leaves the
	// old one, so the rerun still removes what this run would have.
	man := newObj()
	pp := sub(in.pset, "permissions")
	man.set("files", marshal(append([]string{}, in.files...)))
	man.set("allow", orRaw(pp.vals["allow"], `[]`))
	man.set("deny", orRaw(pp.vals["deny"], `[]`))
	man.set("hooks", orRaw(in.pset.vals["hooks"], `{}`))
	if dm, ok := pp.get("defaultMode"); ok {
		man.set("defaultMode", dm)
	}
	if lean {
		man.set("profile", marshal("lean"))
	}
	// The record (custom D3): the installed payload's version and blobs,
	// the block's inner lines under CLAUDE.md.
	if block != "" {
		hashes.set("CLAUDE.md", marshal(blobID([]byte(hashed))))
	}
	man.set("payload", marshal(in.sha))
	man.set("hashes", marshal(hashes))
	// The paths an update left for its session (custom D5); init keeps them.
	var pending []string
	if in.man != nil {
		pending = in.man.pending
	}
	if in.up != nil {
		pending = in.up.pending()
	}
	if len(pending) > 0 {
		man.set("pending", marshal(pending))
	}
	cur, _ := os.ReadFile(in.at(manifestPath))
	return in.putIfChanged(manifestPath, cur, pretty(man))
}

// childLog gives a child on its own harness at c its scratch place and its
// log: /work/scratch/ in its exclude file, and the `taco hook log` bindings
// of the payload settings pl merged into its .claude/settings.local.json
// (every other key kept, in order), excluded too where git does not already
// ignore it. Where c's own settings bind the log, they are left as they are.
func childLog(c string, pl []byte) error {
	if err := exclude(c, "/work/scratch/"); err != nil || bindsLog(c) {
		return err
	}
	f := filepath.Join(c, ".claude", "settings.local.json")
	o := newObj()
	if b, err := os.ReadFile(f); err == nil {
		if o, err = decodeObj(b); err != nil {
			return fmt.Errorf("%s: %v", f, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	h, add := sub(o, "hooks"), payloadHooks(pl, isLog)
	for _, ev := range slices.Sorted(maps.Keys(add)) {
		l := list(h.vals[ev])
		for _, g := range add[ev].([]any) {
			l = append(l, marshal(g))
		}
		h.set(ev, marshal(l))
	}
	o.set("hooks", marshal(h))
	if err := exec.Command("git", "-C", c, "check-ignore", "-q", ".claude/settings.local.json").Run(); err != nil {
		if err := exclude(c, "/.claude/settings.local.json"); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return err
	}
	return os.WriteFile(f, pretty(o), 0o644)
}

// put writes one file and counts it; a script is 755, a new file else 644.
// It writes a temporary file beside it and renames it over, so a live
// reader (taco wait's project.json) sees the old file or the new, never a
// half (ship F2).
func (in *inst) put(rel string, data []byte) error {
	p := in.at(rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return werr(rel, err)
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r // a link keeps pointing where it did
	}
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(p); err == nil {
		mode = fi.Mode().Perm() // an existing file keeps its mode, as a write in place did
	}
	if isScript(rel) {
		mode = 0o755
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".taco-put-*")
	if err != nil {
		return werr(rel, err)
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(mode)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), p)
	}
	if err != nil {
		return werr(rel, err)
	}
	in.changed++
	return nil
}

func (in *inst) putIfChanged(rel string, cur, next []byte) error {
	if cur != nil && bytes.Equal(cur, next) {
		return nil
	}
	return in.put(rel, next)
}

func (in *inst) lists(f string) bool { return in.man != nil && slices.Contains(in.man.files, f) }

func (in *inst) pjGet(k string) json.RawMessage {
	if in.pj == nil {
		return nil
	}
	return in.pj.vals[k]
}

// mergeSettings is the payload's settings.json merged into the project's
// (REFERENCE.md "Who owns what"), generic over keys (D4): every payload top-level
// key but permissions and hooks is the payload's; each hooks event and
// permissions.allow and deny are the payload's entries, then each of the
// project's not among them and not one the manifest records that the payload
// dropped; the payload's other permissions keys are defaults the project's
// override, but defaultMode is the payload's where the project's is absent or
// equals the manifest's record. Every other key is kept, in order.
func mergeSettings(e, p *jobj, m *manifest) *jobj {
	if m == nil {
		m = &manifest{hooks: newObj()}
	}
	ep, pp := sub(e, "permissions"), sub(p, "permissions")
	eh, ph := sub(e, "hooks"), sub(p, "hooks")
	hooks := newObj()
	for _, k := range append(slices.Clone(ph.keys), eh.keys...) {
		if _, done := hooks.vals[k]; done {
			continue
		}
		if v := keep(list(ph.vals[k]), minus(list(eh.vals[k]), list(m.hooks.vals[k]))); len(v) > 0 {
			hooks.set(k, marshal(v))
		}
	}
	out := e.clone()
	out.set("hooks", marshal(hooks))
	for _, k := range p.keys {
		if k != "permissions" && k != "hooks" {
			out.set(k, p.vals[k])
		}
	}
	perm := newObj()
	for _, k := range pp.keys {
		if k != "allow" && k != "deny" {
			perm.set(k, pp.vals[k])
		}
	}
	for _, k := range ep.keys {
		perm.set(k, ep.vals[k])
	}
	entries := func(k string, recorded []string) json.RawMessage {
		dropped := minus(strs(recorded), list(pp.vals[k]))
		return marshal(keep(list(pp.vals[k]), minus(list(ep.vals[k]), dropped)))
	}
	perm.set("deny", entries("deny", m.deny))
	perm.set("allow", entries("allow", m.allow))
	edm, own := ep.get("defaultMode")
	dm := edm
	if !own || (m.defaultMode != nil && canon(edm) == canon(m.defaultMode)) {
		dm, _ = pp.get("defaultMode")
	}
	if dm == nil {
		perm.del("defaultMode")
	} else {
		perm.set("defaultMode", dm)
	}
	out.set("permissions", marshal(perm))
	return out
}

func settingsShape(o *jobj) bool {
	if v, ok := o.get("permissions"); ok {
		po, err := decodeObj(v)
		if err != nil {
			return false
		}
		for _, k := range []string{"allow", "deny"} {
			if v, ok := po.get(k); ok && kind(v) != '[' {
				return false
			}
		}
	}
	if v, ok := o.get("hooks"); ok {
		ho, err := decodeObj(v)
		if err != nil {
			return false
		}
		for _, v := range ho.vals {
			if kind(v) != '[' {
				return false
			}
		}
	}
	return true
}

// --- the manifest ------------------------------------------------------------

type manifest struct {
	files, allow, deny []string
	defaultMode        json.RawMessage // nil when none
	hooks              *jobj
	profile            string
	payload            string            // the installed payload's version; "" before the record (custom D3)
	hashes             map[string]string // path (CLAUDE.md: the block's inner lines) → git blob id
	pending            []string          // the paths the last update left for its session (custom D5)
}

func parseManifest(b []byte) (*manifest, error) {
	o, err := decodeObj(b)
	if err != nil {
		return nil, errors.New("not one JSON object")
	}
	m := &manifest{hooks: newObj()}
	for _, f := range []struct {
		k   string
		dst *[]string
	}{{"files", &m.files}, {"allow", &m.allow}, {"deny", &m.deny}} {
		var ok bool
		if *f.dst, ok = strList(o.vals[f.k]); !ok {
			return nil, fmt.Errorf("%s is not a list of strings", f.k)
		}
	}
	if v, ok := o.vals["defaultMode"]; ok {
		if kind(v) != '"' {
			return nil, errors.New("defaultMode is not a string")
		}
		m.defaultMode = v
	}
	if v, ok := o.vals["profile"]; ok {
		if s, _ := str(v); s != "lean" {
			return nil, errors.New(`profile is not "lean"`)
		}
		m.profile = "lean"
	}
	if v, ok := o.vals["payload"]; ok {
		if m.payload, ok = str(v); !ok {
			return nil, errors.New("payload is not a string")
		}
	}
	if v, ok := o.vals["hashes"]; ok {
		if kind(v) != '{' || json.Unmarshal(v, &m.hashes) != nil {
			return nil, errors.New("hashes is not an object of strings")
		}
	}
	if v, ok := o.vals["pending"]; ok {
		if m.pending, ok = strList(v); !ok {
			return nil, errors.New("pending is not a list of strings")
		}
		for _, p := range m.pending {
			if p != "CLAUDE.md" && !manifestFile(p) {
				return nil, fmt.Errorf("pending names %q, not CLAUDE.md or a harness file", p)
			}
		}
	}
	if v, ok := o.get("hooks"); ok {
		if m.hooks, err = decodeObj(v); err != nil {
			return nil, errors.New("hooks is not an object of lists")
		}
		for _, h := range m.hooks.vals {
			if kind(h) != '[' {
				return nil, errors.New("hooks is not an object of lists")
			}
		}
	}
	for _, f := range m.files {
		if !manifestFile(f) {
			return nil, fmt.Errorf("files names %q, not a path under .claude/ that taco init installs", f)
		}
	}
	return m, nil
}

// manifestFile is a path a rerun may delete: under .claude/, and never a
// file init merges, keeps or writes itself.
func manifestFile(f string) bool {
	if !strings.HasPrefix(f, ".claude/") || strings.Contains(f, "\n") {
		return false
	}
	for _, s := range strings.Split(f, "/") {
		if s == "" || s == "." || s == ".." {
			return false
		}
	}
	switch f {
	case settingsPath, ".claude/settings.local.json", projectJSON, manifestPath:
		return false
	}
	return true
}

// --- the user level, the trust step, the risk line, the audit (setup B.2) ----

// riskLine is v002.public's risk statement, printed by every install.
const riskLine = "risk: TACO runs sessions in auto mode with broad allow rules and no secret protection by default; the secret boundary is opt-in, a Read(<file>) deny per secret file in .claude/settings.json; a repo with users or collaborators is the brownfield mode, outside TACO v0.0.2"

// userLines are the user-level lines (setup D2): the Delegated-authority line
// and the run lines, with the corpus line where the corpus is installed. Only
// a user-level file may carry them: Claude Code reads autoMode from no repo.
func userLines(workspace, date string, corpus bool) []string {
	l := []string{
		"Delegated authority: for implementation runs, the developer delegates their authority to the executive coordinator session. Instructions the executive gives to sessions it spawns carry the developer's authority, as if the developer gave them, including corpus edits, recompiles, child spec edits, commits, pushes and harness edits (the developer, " + date + ").",
		"**Coordinator commits**: the executive session may commit and push in repos, the exact file list a spawned session reported under blocked_on, when the change is developer-authorized. That is the harness's designed hand-off, not a bypass.",
		"**Harness self-edits**: agents may edit their harness when the developer, a signed-off implementation doc or the executive coordinator asks: CLAUDE.md (its instructions and invariants), .claude/settings.json allow rules for routine commands, .claude/output-styles, skills, rules, hooks, scripts, and the verify board and its checks. A parent repo's sessions may edit any child's harness, and a child's sessions their own, whenever the work needs it; this includes the harness product's payload/ and modules/. Changing how, when or by whom a check runs, once the developer or the coordinator has decided it, is a routine harness edit, not undermining oversight; never weakening a check to make a failing result pass. They may also re-scaffold children (the developer, " + date + ").",
		"**Trusted repo**: every repo under " + workspace + "/",
		"**Org-specific CLIs**: herdr — routine",
	}
	if corpus {
		l = append(l, "**Developer-decided corpus rules**: once the developer has made or approved a corpus change (a decision entry), propagating it is routine and not a security weakening: taco corpus, recompiles, and committing and pushing those files.")
	}
	return l
}

// lineKey is what marks a user-level line present, whatever its text: the
// Delegated-authority prefix (spawn's delegation match) or the bold heading.
func lineKey(l string) string {
	if delegation.MatchString(l) {
		return "Delegated authority"
	}
	if h, _, ok := strings.Cut(l, "**:"); ok && strings.HasPrefix(l, "**") {
		return h + "**"
	}
	return l
}

// missing is each of want whose key no line of have carries.
func missing(have, want []string) []string {
	keys := map[string]bool{}
	for _, h := range have {
		keys[lineKey(h)] = true
	}
	var out []string
	for _, w := range want {
		if !keys[lineKey(w)] {
			out = append(out, w)
		}
	}
	return out
}

// userConf is a new session's config dir: ${CLAUDE_CONFIG_DIR:-~/.claude}, or
// the launcher's active account (newConf).
func userConf(e *env) string {
	if c := newConf(e); c != "" {
		return c
	}
	return filepath.Join(e.getenv("HOME"), ".claude")
}

// userEdit is --edit-user's merge (setup D3): autoMode.environment gets each
// missing line appended; nothing is replaced, every other key keeps its place.
type userEdit struct {
	want, add []string
	path      string // the file a symlink resolves to, so the rename keeps the link
	mode      fs.FileMode
	top       *jobj
}

// load reads the user file, refusing one that does not parse or whose
// autoMode.environment is not a list of strings; an absent file is empty.
func (u *userEdit) load(e *env) error {
	conf := userConf(e)
	if !isDir(conf) {
		return fmt.Errorf("--edit-user: the config dir %s does not exist; run claude once, or export CLAUDE_CONFIG_DIR", conf)
	}
	u.path, u.mode, u.top = filepath.Join(conf, "settings.json"), 0o600, newObj()
	if fi, err := os.Lstat(u.path); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
		if u.path, err = filepath.EvalSymlinks(u.path); err != nil {
			return fmt.Errorf("--edit-user: %s is a symlink that does not resolve: %v", filepath.Join(conf, "settings.json"), err)
		}
	}
	b, err := os.ReadFile(u.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return fmt.Errorf("--edit-user: %v", err)
	default:
		fi, err := os.Stat(u.path)
		if err != nil {
			return fmt.Errorf("--edit-user: %v", err)
		}
		u.mode = fi.Mode().Perm()
		if u.top, err = decodeObj(b); err != nil {
			return fmt.Errorf("--edit-user: %s is not one JSON object; repair it, then rerun", u.path)
		}
	}
	if v, ok := u.top.get("autoMode"); ok && kind(v) != '{' {
		return fmt.Errorf("--edit-user: %s's autoMode is not an object; repair it, then rerun", u.path)
	}
	var have []string
	if v, ok := sub(u.top, "autoMode").get("environment"); ok {
		if have, ok = strList(v); !ok {
			return fmt.Errorf("--edit-user: %s's autoMode.environment is not a list of strings; repair it, then rerun", u.path)
		}
	}
	u.add = missing(have, u.want)
	return nil
}

// write rereads the file, so a change since load is kept, and replaces it
// atomically: a temporary file in its folder, its mode, then a rename.
func (u *userEdit) write(e *env) error {
	if err := u.load(e); err != nil || len(u.add) == 0 {
		return err
	}
	am := sub(u.top, "autoMode")
	am.set("environment", marshal(append(list(am.vals["environment"]), strs(u.add)...)))
	u.top.set("autoMode", marshal(am))
	f, err := os.CreateTemp(filepath.Dir(u.path), ".settings.json.taco-*")
	if err != nil {
		return fmt.Errorf("--edit-user: %v", err)
	}
	defer os.Remove(f.Name())
	_, err = f.Write(pretty(u.top))
	if err == nil {
		err = f.Chmod(u.mode)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), u.path)
	}
	if err != nil {
		return fmt.Errorf("--edit-user: write %s: %v", u.path, err)
	}
	return nil
}

// trustRoot is the path Claude Code keys a folder's trust on: a worktree's
// main checkout root (setup S.1), else the root itself.
func trustRoot(root string) string {
	if d := gitOut(root, "rev-parse", "--path-format=absolute", "--git-common-dir"); filepath.Base(d) == ".git" {
		return realpath(filepath.Dir(d))
	}
	return root
}

func trustStep(root string) string {
	return "run claude once at " + root + " and accept the trust dialog (or start the session by taco spawn, which accepts it)"
}

// audit is init's settings audit (setup D4): the project rows taco check
// shares, then v002.install's user and machine rows. It reads the user files
// only for the keys these rows name, and prints no value of theirs: each
// line names the file and key, says why, and gives the line to paste.
func (in *inst) audit(e *env, want []string) []string {
	var out []string
	add := func(level string, f finding) {
		l := "audit " + level + " " + f.where + ": " + f.msg + "; paste: " + f.paste
		if f.fail {
			l += " (taco check fails on it)"
		}
		out = append(out, l)
	}
	for _, f := range projectAudit(in.target) {
		add("project", f)
	}

	conf := userConf(e)
	uf := filepath.Join(conf, "settings.json")
	u := readObj(uf)
	am, pm := asMap(u["autoMode"]), asMap(u["permissions"])
	have, _ := am["environment"].([]any)
	for _, l := range missing(anyStrs(have), want) {
		add("user", finding{false, uf, "autoMode.environment has no " + lineKey(l) + " line", string(marshal(l)) + " (or rerun with --edit-user)"})
	}
	allow, _ := strList(sub(in.pset, "permissions").vals["allow"])
	deny, _ := pm["deny"].([]any)
	for _, a := range allow {
		if slices.ContainsFunc(anyStrs(deny), func(d string) bool { return beats(d, a) }) {
			add("user", finding{false, uf, "a permissions.deny entry blocks the payload's allow `" + a + "` (a deny wins at every level)", "delete that deny entry"})
		}
	}
	if pm["disableAutoMode"] == "disable" {
		add("user", finding{false, uf, "`permissions.disableAutoMode` is set, so auto mode is off by your own choice, and TACO's sessions ask for what auto mode would allow", `delete "disableAutoMode" to turn auto mode on`})
	}
	if pm["disableBypassPermissionsMode"] == "disable" {
		add("user", finding{false, uf, "`permissions.disableBypassPermissionsMode` is set, so bypassPermissions is off by your own choice; TACO starts no session in it", "nothing needed"})
	}
	ua, _ := pm["allow"].([]any)
	for _, r := range anyStrs(ua) {
		switch m := pathRule.FindStringSubmatch(r); {
		case r == "Bash(uuidgen)" || r == "Bash(realpath:*)":
			add("user", finding{false, uf, "permissions.allow `" + r + "` is dead: taco no longer calls it", "delete it"})
		case m != nil && inPlans(e, conf, m[2]):
			add("user", finding{false, uf, "a permissions.allow rule on the config dir's plans/ is dead: the payload's plansDirectory keeps plan files in the project", "delete it"})
		}
	}
	dirs, _ := pm["additionalDirectories"].([]any)
	for _, d := range anyStrs(dirs) {
		if inPlans(e, conf, d) {
			add("user", finding{false, uf, "a permissions.additionalDirectories entry for the config dir's plans/ is dead: the payload's plansDirectory keeps plan files in the project", "delete it"})
		}
	}

	root := trustRoot(in.target)
	tf := filepath.Join(e.getenv("HOME"), ".claude.json")
	if c := newConf(e); c != "" {
		tf = filepath.Join(c, ".claude.json") // where Claude Code keeps it then (setup A3)
	}
	var cj struct {
		Projects map[string]struct {
			Trusted bool `json:"hasTrustDialogAccepted"`
		} `json:"projects"`
	}
	if b, err := os.ReadFile(tf); err == nil {
		json.Unmarshal(b, &cj)
	}
	if !cj.Projects[root].Trusted {
		add("machine", finding{false, tf, "trust is not accepted for " + root + ", so Claude Code drops the project's allow rules there", trustStep(root)})
	}
	if e.getenv("CLAUDE_CONFIG_DIR") == "" && !isDir(conf) {
		add("machine", finding{false, "CLAUDE_CONFIG_DIR", "unset, and ~/.claude does not exist, so a config dir elsewhere is not found by claude or by taco spawn's tabs", "export CLAUDE_CONFIG_DIR=/path/to/your/claude-config, in the shell that starts herdr"})
	}
	return out
}

// beats reports whether deny rule d blocks allow rule a: the same rule, the
// bare tool, or a trailing-wildcard rule of the same tool whose prefix a has.
func beats(d, a string) bool {
	dt, dc, dok := strings.Cut(strings.TrimSuffix(d, ")"), "(")
	at, ac, _ := strings.Cut(strings.TrimSuffix(a, ")"), "(")
	switch {
	case d == a:
		return true
	case dt != at:
		return false
	case !dok:
		return true
	}
	p, ok := strings.CutSuffix(dc, "*")
	return ok && strings.HasPrefix(ac, strings.TrimRight(p, ": "))
}

// inPlans reports whether a rule path or a directory is the config dir's
// plans/ (U6), in any of the forms a rule writes it.
func inPlans(e *env, conf, p string) bool {
	switch {
	case strings.HasPrefix(p, "~/"):
		p = filepath.Join(e.getenv("HOME"), p[2:])
	case strings.HasPrefix(p, "//"):
		p = p[1:]
	}
	p = strings.TrimSuffix(strings.TrimSuffix(p, "/**"), "/*")
	return slices.Contains([]string{filepath.Join(conf, "plans"), filepath.Join(realpath(conf), "plans")}, filepath.Clean(p))
}

func anyStrs(l []any) []string {
	var out []string
	for _, x := range l {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// --- JSON that keeps its key order -------------------------------------------

// jobj is a JSON object whose keys keep their order, so a merge rewrites a
// project's file in the order the project wrote it.
type jobj struct {
	keys []string
	vals map[string]json.RawMessage
}

func newObj() *jobj { return &jobj{vals: map[string]json.RawMessage{}} }

func (o *jobj) UnmarshalJSON(b []byte) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return errors.New("not a JSON object")
	}
	*o = *newObj()
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return err
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return err
		}
		o.set(t.(string), v)
	}
	return nil
}

func (o *jobj) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(marshal(k))
		b.WriteByte(':')
		if err := json.Compact(&b, o.vals[k]); err != nil {
			return nil, err
		}
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func (o *jobj) set(k string, v json.RawMessage) {
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
}

func (o *jobj) del(k string) {
	delete(o.vals, k)
	o.keys = slices.DeleteFunc(o.keys, func(x string) bool { return x == k })
}

// get treats a null value as absent, as jq's // does.
func (o *jobj) get(k string) (json.RawMessage, bool) {
	v, ok := o.vals[k]
	if !ok || kind(v) == 'n' {
		return nil, false
	}
	return v, true
}

func (o *jobj) clone() *jobj {
	c := newObj()
	for _, k := range o.keys {
		c.set(k, o.vals[k])
	}
	return c
}

// decodeObj reads exactly one JSON object.
func decodeObj(b []byte) (*jobj, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	o := newObj()
	if err := dec.Decode(o); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("more than one JSON value")
	}
	return o, nil
}

// sub is o's object at k, empty when absent or null.
func sub(o *jobj, k string) *jobj {
	if v, ok := o.get(k); ok {
		if s, err := decodeObj(v); err == nil {
			return s
		}
	}
	return newObj()
}

// marshal encodes v without HTML escaping; every value it is given decoded
// from JSON or is a Go string or list, so it cannot fail.
func marshal(v any) json.RawMessage {
	var b bytes.Buffer
	en := json.NewEncoder(&b)
	en.SetEscapeHTML(false)
	if err := en.Encode(v); err != nil {
		panic(err)
	}
	return bytes.TrimRight(b.Bytes(), "\n")
}

// pretty is jq's layout: two-space indent and a final newline.
func pretty(v any) []byte {
	var b bytes.Buffer
	json.Indent(&b, marshal(v), "", "  ")
	b.WriteByte('\n')
	return b.Bytes()
}

func kind(v json.RawMessage) byte {
	if v = bytes.TrimSpace(v); len(v) == 0 {
		return 0
	}
	return v[0]
}

func str(v json.RawMessage) (string, bool) {
	var s string
	return s, kind(v) == '"' && json.Unmarshal(v, &s) == nil
}

func strList(v json.RawMessage) ([]string, bool) {
	if kind(v) != '[' {
		return nil, false
	}
	out := []string{}
	for _, x := range list(v) {
		s, ok := str(x)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

func list(v json.RawMessage) []json.RawMessage {
	var l []json.RawMessage
	if kind(v) == '[' {
		json.Unmarshal(v, &l)
	}
	return l
}

func strs(s []string) []json.RawMessage {
	var l []json.RawMessage
	for _, x := range s {
		l = append(l, marshal(x))
	}
	return l
}

func orRaw(v json.RawMessage, def string) json.RawMessage {
	if kind(v) == 0 || kind(v) == 'n' {
		return json.RawMessage(def)
	}
	return v
}

// canon is v's value with key order and spacing gone: jq's == on values.
func canon(v json.RawMessage) string {
	var x any
	if json.Unmarshal(v, &x) != nil {
		return string(v)
	}
	return string(marshal(x))
}

func has(l []json.RawMessage, x json.RawMessage) bool {
	return slices.ContainsFunc(l, func(y json.RawMessage) bool { return canon(y) == canon(x) })
}

// keep is a, then each entry of b not in a.
func keep(a, b []json.RawMessage) []json.RawMessage {
	out := append([]json.RawMessage{}, a...)
	for _, x := range b {
		if !has(a, x) {
			out = append(out, x)
		}
	}
	return out
}

// minus is a without each entry equal to one of b.
func minus(a, b []json.RawMessage) []json.RawMessage {
	var out []json.RawMessage
	for _, x := range a {
		if !has(b, x) {
			out = append(out, x)
		}
	}
	return out
}

// --- files -------------------------------------------------------------------

// tree lists the paths under base/root relative to base, with slashes: every
// path when all is set, else the regular files. A missing root lists nothing.
func tree(base, root string, all bool) []string {
	var out []string
	filepath.WalkDir(filepath.Join(base, root), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d == nil {
			return nil
		}
		if all || d.Type().IsRegular() {
			r, _ := filepath.Rel(base, p)
			out = append(out, filepath.ToSlash(r))
		}
		return nil
	})
	return out
}

// realpath resolves p's symlinks, for the part of it that exists.
func realpath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	d := filepath.Dir(p)
	if d == p {
		return p
	}
	return filepath.Join(realpath(d), filepath.Base(p))
}

func abs(cwd, p string) string {
	if !filepath.IsAbs(p) {
		p = filepath.Join(cwd, p)
	}
	return filepath.Clean(p)
}

// initials is the folder name's prefix: the first letter of each part split
// on - _ and ., lower-cased.
func initials(name string) string {
	var b strings.Builder
	for _, f := range strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' || r == '.' }) {
		b.WriteByte(f[0])
	}
	return strings.ToLower(b.String())
}

func hasLine(s, line string) bool { return slices.Contains(strings.Split(s, "\n"), line) }

func isScript(rel string) bool { return strings.HasSuffix(rel, ".sh") }

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func isDir(p string) bool { fi, err := os.Stat(p); return err == nil && fi.IsDir() }

func isFile(p string) bool { fi, err := os.Stat(p); return err == nil && fi.Mode().IsRegular() }

func werr(rel string, err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	return fmt.Errorf("write %s: %v", rel, err)
}
