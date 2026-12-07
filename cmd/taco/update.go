package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// updateLog is taco update's record (custom D8): the versions, one line per
// path in a D5 state, and `done` once nothing is left for its session.
const updateLog = "work/scratch/update.md"

// prePack is the line a build from before the embedded payload prints when
// its init runs without --from (custom A3): such a pin gives no base.
const prePack = "taco init: --from <harness> is required"

var okInitSha = regexp.MustCompile(`(?m)^OK init changed=\d+ sha=(\S+) `)

// upd is taco update's mode of an install (custom D7): the installed version
// and its payload, the base (D4); and D5's state per path, which apply writes.
type upd struct {
	old      string            // the installed version V
	pay, mod string            // the base's payload and corpus module; "" for no base
	why      string            // why there is no base
	state    map[string]string // path (CLAUDE.md: the block) → its D5 state
	write    map[string][]byte // what apply writes in place of the payload's; nil: left as it is
}

// cmdUpdate is taco update (custom D4, D5, D7): the base is the installed
// version's own payload, by a temp init of its store build or, with --from,
// by git archive of its commit; then init's own path in the update mode.
func cmdUpdate(e *env, args []string) int {
	fl := flag.NewFlagSet("update", flag.ContinueOnError)
	from := fl.String("from", "", "a checkout holding payload/ and modules/: its committed HEAD is the new payload, and the installed version's commit there the base (no store build needed)")
	done := fl.Bool("done", false, "clear the manifest's pending paths once none holds a conflict marker, and append done to "+updateLog)
	pos, code, stop := parse(e, "update", fl, args, 0, 1)
	if stop {
		return code
	}
	given := map[string]bool{}
	fl.Visit(func(f *flag.Flag) { given[f.Name] = true })
	switch {
	case given["from"] && *from == "":
		return usage(e, "update", "--from takes a checkout")
	case *done && given["from"]:
		return usage(e, "update", "--done takes no --from")
	}
	folder := "."
	if len(pos) == 1 {
		folder = pos[0]
	}
	root := realpath(abs(e.cwd, folder))
	fail := func(format string, a ...any) int {
		fmt.Fprintf(e.stdout, "FAIL update: "+format+"; nothing written\n", a...)
		return exitFail
	}
	raw, err := os.ReadFile(filepath.Join(root, manifestPath))
	if errors.Is(err, os.ErrNotExist) {
		return fail("%s has no %s, so nothing is installed to update: taco init %s first", root, manifestPath, root)
	}
	var m *manifest
	if err == nil {
		m, err = parseManifest(raw)
	}
	if err != nil {
		return fail("%s: %v", manifestPath, err)
	}
	if *done {
		return updateDone(e, root, raw, m)
	}
	if len(m.pending) > 0 {
		return fail("the last update is not done: %s pending; resolve them in its session (in a herdr pane: %s), which ends with taco update %s --done", strings.Join(m.pending, ", "), startLine(root, "update"), root)
	}
	pin, err := readPin(root)
	if err != nil {
		return fail("%v", err)
	}
	up := &upd{old: m.payload}
	if up.old == "" {
		up.old = pin // a manifest from before the record: the pin's payload
	}
	tmp, err := os.MkdirTemp("", "taco-update-")
	if err != nil {
		fmt.Fprintf(e.stderr, "taco update: %v\n", err)
		return exitFail
	}
	defer os.RemoveAll(tmp)
	initArgs := []string{root}
	if *from != "" {
		src := abs(e.cwd, *from)
		if err := up.fromBase(src, tmp); err != nil {
			return fail("%v", err)
		}
		initArgs = append(initArgs, "--from", src)
	} else {
		bin := filepath.Join(storeDir(e), pin, "taco")
		switch {
		case !validRev(rev):
			return fail("this build is %s, with no version to move the pin to: run a store build (taco install), or pass --from <checkout>", rev)
		case !validRev(pin):
			return fail("%s has no valid pin (%q), so no store build holds its payload: pass --from <a checkout holding it>", root, pin)
		case m.payload != "" && m.payload != pin:
			return fail("the manifest's payload %s is not the pin %s, so the pin's build would give the wrong base: pass --from <a checkout holding %s>", m.payload, pin, m.payload)
		case !exists(bin):
			return fail("%s is pinned and not installed, and its payload is the base: taco install %s, then rerun", pin, pin)
		}
		if err := up.storeBase(bin, m, tmp); err != nil {
			return fail("%v", err)
		}
	}
	return initCmd(e, initArgs, true, up)
}

// storeBase is the pinned build's init into a temp folder (D4): the
// manifest's profile, --corpus where the module is listed, a unique prefix,
// and no HERDR_ENV, so it starts no session (A9; an older build's init is
// also kept quiet by the null stdin). Its sha=
// must be the installed version; a pre-pack build's refusal is no base; any
// other failure is the update's.
func (u *upd) storeBase(bin string, m *manifest, tmp string) error {
	dir := filepath.Join(tmp, "base")
	args := []string{"init", dir, "--prefix", fmt.Sprintf("tu%010x", rand.Uint64()>>24)}
	if m.profile == "lean" {
		args = append(args, "--profile", "lean")
	}
	if slices.Contains(m.files, moduleProbe) {
		args = append(args, "--corpus")
	}
	null, err := os.Open(os.DevNull)
	if err != nil {
		return err
	}
	defer null.Close()
	var out bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = tmp, null, &out, &out
	cmd.Env = append(os.Environ(), "HERDR_ENV=")
	err = cmd.Run()
	var ee *exec.ExitError
	switch sha := okInitSha.FindStringSubmatch(out.String()); {
	case err == nil && sha != nil && sha[1] == u.old:
		u.pay, u.mod = dir, dir
	case err == nil && sha != nil:
		u.why = fmt.Sprintf("the pinned build's payload is %s, not the installed %s", sha[1], u.old)
	case errors.As(err, &ee) && ee.ExitCode() == exitUsage && hasLine(out.String(), prePack):
		u.why = "the pinned build is from before the embedded payload, and its init wants --from"
	default:
		return fmt.Errorf("the base, %s init in a temp folder, failed: %s", bin, lastNonEmpty(out.String()))
	}
	return nil
}

// fromBase is the installed version's commit in the checkout (D4), by git
// archive; a version the checkout does not hold is no base.
func (u *upd) fromBase(from, tmp string) error {
	top, err := git(from, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil // prepare refuses a checkout that is not one
	}
	c, err := "", errors.New("no installed version")
	if u.old != "" {
		c, err = git(top, "rev-parse", "-q", "--verify", u.old+"^{commit}")
	}
	if err != nil {
		u.why = fmt.Sprintf("%s does not hold the installed version %q", top, u.old)
		return nil
	}
	d := filepath.Join(tmp, "base")
	if err := extract(top, c, d); err != nil {
		return fmt.Errorf("git archive of %s at %s: %v", top, c, err)
	}
	u.pay, u.mod = filepath.Join(d, "payload"), filepath.Join(d, "modules", "corpus")
	return nil
}

// base is the base's content of rel (CLAUDE.md: the block's inner lines), nil
// where there is none.
func (u *upd) base(rel string) []byte {
	if u.pay == "" {
		return nil
	}
	if rel == "CLAUDE.md" {
		b := payloadBlock(readOr(filepath.Join(u.pay, "CLAUDE.md")))
		if b == "" {
			return nil
		}
		return []byte(inner(b))
	}
	if b := readOr(filepath.Join(u.pay, rel)); b != nil {
		return b
	}
	return readOr(filepath.Join(u.mod, rel))
}

// readOr is a file's bytes, never nil where it exists; nil where it does not.
func readOr(p string) []byte {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	if b == nil {
		b = []byte{}
	}
	return b
}

// rows is D5's table for each path in the old manifest's files or the new
// payload, and for the block's inner lines, first match wins; with D6's
// refusal, before any write, of a path it would merge whose edit is not
// committed. A dropped path leaves the gone list: it is the project's now.
func (in *inst) rows(tmp string) error {
	u := in.up
	u.state, u.write = map[string]string{}, map[string][]byte{}
	_, err := git(in.target, "rev-parse", "-q", "--verify", "HEAD")
	born := err == nil
	var dirty []string
	row := func(rel string, cur, n []byte, listed bool) error {
		b := u.base(rel)
		i := "" // the install state: "" is unknown, or absent where not listed
		if h, ok := in.man.hashes[rel]; listed && ok {
			i = h
		} else if listed && b != nil {
			i = blobID(b)
		}
		set := func(s string, w []byte, keep bool) {
			u.state[rel] = s
			if keep {
				u.write[rel] = w
			}
		}
		switch {
		case cur == nil && n == nil, cur != nil && n != nil && bytes.Equal(cur, n):
		case cur == nil && !listed:
			set("added", nil, false)
		case cur == nil:
			set("restored", nil, false)
		case i != "" && blobID(cur) == i && n != nil:
			set("replaced", nil, false)
		case i != "" && blobID(cur) == i: // gone, as init removes it
		case n == nil:
			set("dropped", nil, true)
			in.gone = slices.DeleteFunc(in.gone, func(g string) bool { return g == rel })
		case listed && i != "" && b != nil, !listed:
			if !born || in.headBlob(rel) != blobID(cur) {
				dirty = append(dirty, rel)
				return nil
			}
			if !listed {
				b = []byte{} // a new payload path the user made first
			}
			out, conflicts, err := merge3(filepath.Join(tmp, "merge"), cur, b, n, "taco "+u.old, "taco "+in.sha)
			if err != nil {
				return fmt.Errorf("%s: %v", rel, err)
			}
			// A path not listed before is always the session's (D5's table).
			set(map[bool]string{true: "merged", false: "conflict"}[conflicts == 0 && listed], out, true)
		default:
			w := []byte(nil)
			if rel == "CLAUDE.md" {
				w = cur // the block is always written, between the new marker lines
			}
			set("nobase", w, true)
		}
		return nil
	}
	paths := slices.Clone(in.files)
	for _, f := range in.man.files {
		if _, found := slices.BinarySearch(in.files, f); !found {
			paths = append(paths, f)
		}
	}
	sort.Strings(paths)
	for _, r := range paths {
		var n []byte
		if _, found := slices.BinarySearch(in.files, r); found {
			n = readOr(in.src(r))
		}
		if err := row(r, readOr(in.at(r)), n, in.lists(r)); err != nil {
			return err
		}
	}
	if in.profile != "lean" { // every full install has the block
		var cur []byte
		if in.mdMode == "replace" {
			cur = []byte(inner(strings.Join(strings.SplitAfter(string(in.md), "\n")[in.mdBegin:in.mdEnd+1], "")))
		}
		if err := row("CLAUDE.md", cur, []byte(inner(payloadBlock(in.pmd))), true); err != nil {
			return err
		}
	}
	return uncommitted(in.target, dirty, "merge")
}

// merge3 is git merge-file of cur against base b and the new n (D5, A7): its
// result and the count of conflicts, which the result marks in place; an
// error on git's negative exit, with nothing to write.
func merge3(dir string, cur, b, n []byte, oldL, newL string) ([]byte, int, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, 0, err
	}
	d, err := os.MkdirTemp(dir, "m")
	if err != nil {
		return nil, 0, err
	}
	p := [3]string{filepath.Join(d, "yours"), filepath.Join(d, "base"), filepath.Join(d, "new")}
	for i, c := range [][]byte{cur, b, n} {
		if err := os.WriteFile(p[i], c, 0o644); err != nil {
			return nil, 0, err
		}
	}
	return mergeFile(p, oldL, newL)
}

// mergeFile runs git merge-file -p on the three paths (yours, base, new).
func mergeFile(p [3]string, oldL, newL string) ([]byte, int, error) {
	var stderr bytes.Buffer
	cmd := exec.Command("git", "merge-file", "-p", "-L", "yours", "-L", oldL, "-L", newL, p[0], p[1], p[2])
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return out, 0, nil
	case errors.As(err, &ee) && ee.ExitCode() > 0 && ee.ExitCode() < 128:
		return out, ee.ExitCode(), nil
	}
	return nil, 0, fmt.Errorf("git merge-file failed: %v: %s", err, strings.TrimSpace(stderr.String()))
}

// over is what apply writes at rel in place of the payload's: ok when update
// decided it; nil means left as it is.
func (in *inst) over(rel string) ([]byte, bool) {
	if in.up == nil {
		return nil, false
	}
	w, ok := in.up.write[rel]
	return w, ok
}

// paths is each path in a D5 state, sorted.
func (u *upd) paths() []string {
	var ps []string
	for p := range u.state {
		ps = append(ps, p)
	}
	sort.Strings(ps)
	return ps
}

// pending is the paths left for the session (D5): each conflict, nobase,
// dropped and restored one.
func (u *upd) pending() []string {
	var ps []string
	for _, p := range u.paths() {
		if s := u.state[p]; s == "conflict" || s == "nobase" || s == "dropped" || s == "restored" {
			ps = append(ps, p)
		}
	}
	return ps
}

// close is update's end once apply has written (D7, D8): the state lines, the
// record, the session's start where the record has no done line, and its OK
// line. An update that changed nothing writes no record and starts nothing.
func (u *upd) close(e *env, in *inst, changed int) int {
	n := map[string]int{}
	var rec strings.Builder
	fmt.Fprintf(&rec, "taco update from %s to %s\n", u.old, in.sha)
	if u.why != "" {
		fmt.Fprintf(e.stdout, "update: no base (%s); each path you changed is nobase\n", u.why)
	}
	done := true
	for _, p := range u.paths() {
		s := u.state[p]
		n[s]++
		done = done && (s == "replaced" || s == "added")
		fmt.Fprintf(&rec, "%s %s\n", s, p)
		fmt.Fprintf(e.stdout, "update: %s %s\n", s, p)
	}
	if done {
		rec.WriteString("done\n")
	}
	if changed > 0 || len(u.state) > 0 {
		err := os.MkdirAll(filepath.Join(in.target, "work", "scratch"), 0o755)
		if err == nil {
			err = os.WriteFile(filepath.Join(in.target, updateLog), []byte(rec.String()), 0o644)
		}
		if err != nil {
			fmt.Fprintf(e.stdout, "FAIL update: the install is written and its manifest lists what is pending, but %s is not: %v; start its session in a herdr pane: %s\n", updateLog, err, startLine(in.target, "update"))
			return exitIncomplete
		}
		if !done {
			why := ""
			if in.profile == "lean" {
				why = "a lean install"
			}
			fmt.Fprintln(e.stdout, sessionStart(e, in.target, "update", why, true))
		}
	}
	fmt.Fprintf(e.stdout, "OK update changed=%d added=%d merged=%d conflicts=%d nobase=%d dropped=%d restored=%d pending=%d from=%s taco=%s\n",
		changed, n["added"], n["merged"], n["conflict"], n["nobase"], n["dropped"], n["restored"], len(u.pending()), u.old, rev)
	return exitOK
}

// updateDone is taco update --done (D5): refused while a pending path holds
// a line that starts a conflict marker; else the manifest's pending emptied
// and done appended to the record, nothing else changed.
func updateDone(e *env, root string, raw []byte, m *manifest) int {
	var marked []string
	for _, p := range m.pending {
		b, _ := os.ReadFile(filepath.Join(root, p))
		if slices.ContainsFunc(strings.Split(string(b), "\n"), func(l string) bool { return strings.HasPrefix(l, "<<<<<<< ") }) {
			marked = append(marked, p)
		}
	}
	if len(marked) > 0 {
		fmt.Fprintf(e.stdout, "FAIL update: %s still holds a conflict marker (a line starting <<<<<<< ); resolve it, then rerun; nothing written\n", strings.Join(marked, ", "))
		return exitFail
	}
	werr := func(err error) int {
		fmt.Fprintf(e.stdout, "FAIL update: %v; rerun once the cause is fixed\n", err)
		return exitIncomplete
	}
	if len(m.pending) > 0 {
		o, err := decodeObj(raw)
		if err != nil {
			return werr(err)
		}
		o.del("pending")
		if err := os.WriteFile(filepath.Join(root, manifestPath), pretty(o), 0o644); err != nil {
			return werr(err)
		}
	}
	if !logDone(root, updateLog) {
		p := filepath.Join(root, updateLog)
		b, _ := os.ReadFile(p)
		if len(b) > 0 && b[len(b)-1] != '\n' {
			b = append(b, '\n')
		}
		err := os.MkdirAll(filepath.Dir(p), 0o755)
		if err == nil {
			err = os.WriteFile(p, append(b, "done\n"...), 0o644)
		}
		if err != nil {
			return werr(err)
		}
	}
	fmt.Fprintf(e.stdout, "OK update done cleared=%d\n", len(m.pending))
	return exitOK
}

// readManifest is root's manifest, nil where it is absent or does not parse.
func readManifest(root string) *manifest {
	b, err := os.ReadFile(filepath.Join(root, manifestPath))
	if err != nil {
		return nil
	}
	m, _ := parseManifest(b)
	return m
}
