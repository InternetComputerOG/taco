package main

import (
	"os"
	"path/filepath"
	"testing"
)

// stubHerdr is negative-tests.sh's stub herdr: a PATH-prepended executable
// in t.TempDir(). It keeps each live agent as a file live/<name> holding
// "<workspace> <pane> [cwd]" (a start's cwd is its tab's), logs every start's argv and every prompt, and
// opens a dialog on /exit while <state>/dialog exists, lists each
// anon/<file> holding "<workspace> <pane> <title> [cwd]" as a nameless agent (a
// herdr restart's) that `agent rename <pane> <name>` names, logged to
// <state>/renames, and runs
// <state>/on-prompt <name> on any other prompt when it is executable. While <state>/trust
// (holding the pane cwd) exists, the pane shows the folder-trust dialog. `pane get` reads
// pane-<pane> ("<workspace> <cwd> <agent|-> <status>"), which `pane close` deletes with
// the pane's live agents (it fails while <state>/close-fail exists, and
// writes <state>/pid-at-close, running or exited, while <state>/pid exists); `pane
// process-info` gives the last start's sid and <state>/pid; `pane run` logs its
// command line to <state>/runs; while <state>/draft exists the
// input box holds its text. `status --json`
// reads <state>/client-version and server-version (0.9.1 each when absent), a
// null server while <state>/server-null exists (A6), and fails unparsed while
// <state>/status-bad exists. It returns the state folder; HERDR_WORKSPACE_ID is w1.
func stubHerdr(t *testing.T) string {
	t.Helper()
	bin, state := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(state, "live"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(bin, "herdr"), stubHerdrScript, 0o755)
	write(t, filepath.Join(bin, "gh"), stubGhScript, 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("LOOPSTATE", state)
	t.Setenv("HERDR_WORKSPACE_ID", "w1")
	return state
}

const stubHerdrScript = `#!/usr/bin/env bash
S=$LOOPSTATE
nf() { echo "{\"error\":{\"code\":\"agent_not_found\",\"message\":\"agent target $1 not found\"}}"; exit 1; }
case "$1 $2" in
  "agent get") [ -f "$S/get-fail-$3" ] && { echo '{"error":{"code":"server_busy"}}'; exit 1; }; [ -f "$S/live/$3" ] || nf "$3"; read -r w p c < "$S/live/$3"
    echo "{\"result\":{\"agent\":{\"name\":\"$3\",\"workspace_id\":\"$w\",\"pane_id\":\"$p\",\"cwd\":\"${c:-}\",\"agent_status\":\"$(cat "$S/status-$3" 2>/dev/null || echo idle)\"}}}" ;;
  "tab create") printf '%s\n' "$@" > "$S/tab.args"; [ "$3" = --workspace ] && echo "$4" > "$S/tab.ws"
    [ "$5" = --cwd ] && echo "$6" > "$S/tab.cwd"
    echo "{\"result\":{\"root_pane\":{\"pane_id\":\"$(cat "$S/tab-pane" 2>/dev/null || echo w1:p7)\"}}}" ;;
  "agent start") printf '%s\n' "$@" > "$S/start.args"
    [ -f "$S/start-fail" ] && { echo '{"error":{"code":"agent_not_ready"}}' >&2; exit 1; }
    [ -f "$S/live/$3" ] && { echo '{"error":{"code":"agent_name_taken"}}' >&2; exit 1; }
    echo "$(cat "$S/tab.ws" 2>/dev/null || echo "$HERDR_WORKSPACE_ID") $(cat "$S/tab-pane" 2>/dev/null || echo w1:p7) $(cat "$S/tab.cwd" 2>/dev/null)" > "$S/live/$3"
    # a start blocked on the trust dialog has already named the agent
    [ -f "$S/trust" ] && { echo '{"error":{"code":"agent_not_ready"}}' >&2; exit 1; }; exit 0 ;;
  "agent list") printf '{"result":{"agents":['; sep=
    for f in "$S"/live/*; do [ -f "$f" ] || continue; read -r w p c < "$f"; n=${f##*/}
      printf '%s{"name":"%s","workspace_id":"%s","pane_id":"%s","cwd":"%s","agent_status":"%s","terminal_title_stripped":"%s"}' "$sep" "$n" "$w" "$p" "${c:-}" "$(cat "$S/status-$n" 2>/dev/null || echo idle)" "$n"; sep=,
    done
    for f in "$S"/anon/*; do [ -f "$f" ] || continue; read -r w p n c < "$f"
      printf '%s{"workspace_id":"%s","pane_id":"%s","cwd":"%s","agent_status":"%s","terminal_title_stripped":"%s"}' "$sep" "$w" "$p" "${c:-}" "$(cat "$S/status-$n" 2>/dev/null || echo idle)" "$n"; sep=,
    done; echo ']}}' ;;
  "agent rename") for f in "$S"/anon/*; do [ -f "$f" ] || continue; read -r w p n c < "$f"
      [ "$p" = "$3" ] && { echo "$w $p ${c:-}" > "$S/live/$4"; rm "$f"; echo "$3 $4" >> "$S/renames"; exit 0; }
    done; nf "$3" ;;
  "worktree create"|"worktree list") # herdr 0.9.5 takes --workspace or --cwd, never both
    [[ " $* " == *" --workspace "* && " $* " == *" --cwd "* ]] && { echo "usage: herdr $1 $2 [--workspace ID | --cwd PATH] ..." >&2; exit 2; } ;;&
  "worktree create") shift 2
    while [ $# -gt 0 ]; do case $1 in --cwd) c=$2 ;; --branch) b=$2 ;; --base) r=$2 ;; --path) p=$2 ;; esac; shift; done
    git -C "$c" worktree add -q -b "$b" "$p" "$r" >&2 || exit 1
    echo "$c $p" > "$S/wt.wL"; echo '{"result":{"workspace":{"workspace_id":"wL"}}}' ;;
  "worktree list") read -r c p < "$S/wt.wL" 2>/dev/null
    echo "{\"result\":{\"worktrees\":[{\"path\":\"${p:-}\",\"open_workspace_id\":\"wL\"}]}}" ;;
  "worktree remove") read -r c p < "$S/wt.wL" || { echo '{"error":{"code":"workspace_not_found"}}'; exit 1; };git -C "$c" worktree remove "$p" >&2 || exit 1; rm -f "$S/wt.wL" ;;
  "pane read") [ -f "$S/draft" ] && { printf ' ───\n \342\235\257 %s\n ───\n  ? for shortcuts\n' "$(cat "$S/draft")"; exit 0; } # an unsent draft in the input box
    if [ -f "$S/box-late" ] && [ ! -f "$S/trust" ]; then n=$(cat "$S/box-late")
      if [ "$n" -gt 0 ]; then echo $((n-1)) > "$S/box-late"; printf 'p4 main \342\235\257 claude --name x\n'; exit 0; fi
      [ -f "$S/stall" ] || { printf '\342\224\200\342\224\200\342\224\200 x \342\224\200\n\342\235\257 Try "x"\n\342\224\200\342\224\200\n'; exit 0; }; fi
    [ -f "$S/stall" ] && { printf ' ───\n \342\235\257 %s\n ───\n  ? for shortcuts\n' "$(tail -n1 "$S/prompts")"; exit 0; }
    [ -f "$S/trust" ] && printf ' Accessing workspace:\n\n %s\n\n Quick safety check: Is this a project you created or one you trust? (Like your own code, a well-known open source project, or work from your team). If not, take a moment to review what\047s in this folder first.\n\n Claude Code\047ll be able to read, edit, and execute files here.\n\n Trusting this folder loads .claude/settings.json (runs commands).\n Security guide\n\n \342\235\257 No, exit\n   Yes, I trust this folder\n\n Enter to confirm \302\267 Esc to cancel\n' "$(cat "$S/trust")"; exit 0 ;;
  "pane get") if [ -f "$S/pane-$3" ]; then read -r w c a st < "$S/pane-$3"
      echo "{\"result\":{\"pane\":{\"pane_id\":\"$3\",\"workspace_id\":\"$w\",\"cwd\":\"$c\",\"agent\":\"${a#-}\",\"agent_status\":\"$st\"}}}"
    elif [ -f "$S/trust" ]; then echo "{\"result\":{\"pane\":{\"pane_id\":\"$3\",\"cwd\":\"$(cat "$S/trust")\"}}}"
    else echo "{\"error\":{\"code\":\"pane_not_found\",\"message\":\"pane $3 not found\"}}"; exit 1; fi ;;
  "pane send-keys") prev=$(tail -n1 "$S/keys" 2>/dev/null); echo "$4" >> "$S/keys"
    # the trust dialog: down, enter trusts; a bare enter is "No, exit"
    [ "$4" = enter ] && [ -f "$S/trust" ] && { rm -f "$S/trust"; [ "$prev" = down ] || rm -f "$S"/live/*; }
    # a stalled prompt: enter submits it, unless the stall is hard
    [ "$4" = enter ] && [ -s "$S/stall-first" ] && { rm "$S/stall-first"; exit 0; } # an enter the command menu takes
    [ "$4" = enter ] && [ -f "$S/stall" ] && [ ! -f "$S/stall-hard" ] && { rm "$S/stall"; touch "$S/submitted"; }; exit 0 ;;
  "agent prompt") [ -f "$S/trust" ] && { echo '{"error":{"code":"agent_blocked"}}'; exit 1; }
    printf '%s\n' "$4" >> "$S/prompts"
    [ "$(cat "$S/box-late" 2>/dev/null || echo 0)" -gt 0 ] && touch "$S/stall" # typed before the input box: its Enter is lost
    [ -f "$S/stall" ] && { echo '{"error":{"code":"agent_prompt_stalled"}}'; exit 1; }
    [ -x "$S/on-prompt" ] && [ "$4" != /exit ] && "$S/on-prompt" "$3"
    [ "$4" = /exit ] && [ ! -f "$S/dialog" ] && rm -f "$S/live/$3"; exit 0 ;;
  "agent wait") [ -f "$S/live/$3" ] || nf "$3"; [ "$(cat "$S/status-$3" 2>/dev/null)" = blocked ] && [[ " $* " == *" --until blocked "* ]] && exit 0; [[ " $* " == *" --until idle "* ]] && [ ! -f "$S/trust" ] && exit 0
    [ -f "$S/dialog" ] || [ -f "$S/submitted" ] && exit 0
    echo '{"error":{"code":"timeout"}}'; exit 1 ;;
  "pane close") [ -f "$S/close-fail" ] && { echo '{"error":{"code":"server_error"}}'; exit 1; }
    [ -f "$S/pid" ] && { kill -0 "$(cat "$S/pid")" 2>/dev/null && echo running || echo exited; } > "$S/pid-at-close"
    echo "$3" >> "$S/closed"; rm -f "$S/pane-$3"
    # a session goes with its pane
    for f in "$S"/live/*; do [ -f "$f" ] || continue; read -r w p c < "$f"; [ "$p" = "$3" ] && rm -f "$f"; done; exit 0 ;;
  "pane run") printf '%s\n' "$4" >> "$S/runs"; exit 0 ;; # a headless start's line, typed into the pane
  "pane process-info") # the last start's sid, as its claude argv holds it
    sid=$(grep -A1 -x -e --session-id -e --resume "$S/start.args" 2>/dev/null | tail -n1)
    echo "{\"result\":{\"process_info\":{\"foreground_processes\":[{\"argv\":[\"claude\",\"--session-id\",\"$sid\"],\"pid\":$(cat "$S/pid" 2>/dev/null || echo 0)}]}}}" ;;
  "status --json") [ -f "$S/status-bad" ] && { echo "error: unknown command status"; exit 2; }
    sv="\"$(cat "$S/server-version" 2>/dev/null || echo 0.9.1)\""; [ -f "$S/server-null" ] && sv=null
    echo "{\"client\":{\"version\":\"$(cat "$S/client-version" 2>/dev/null || echo 0.9.1)\"},\"server\":{\"version\":$sv}}" ;;
  *) echo "stub herdr: $*" >&2; exit 64 ;;
esac
`

// stubGhScript answers `gh pr list --repo <slug>` from <state>/gh/<owner>_<name>,
// [] when that file is absent, and fails while <state>/gh-fail exists; each
// call adds a line to <state>/gh.calls.
const stubGhScript = `#!/usr/bin/env bash
echo "$*" >> "$LOOPSTATE/gh.calls"
[ -f "$LOOPSTATE/gh-fail" ] && { echo "gh: HTTP 502" >&2; exit 1; }
while [ $# -gt 0 ]; do [ "$1" = --repo ] && slug=$2; shift; done
f="$LOOPSTATE/gh/${slug//\//_}"
if [ -f "$f" ]; then cat "$f"; else echo '[]'; fi
`
