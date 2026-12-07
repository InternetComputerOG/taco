package main

// taco tidy (REFERENCE.md Run): TACO's temp folders older than tidyDays
// removed, run by hand, within dropTmp's bounds.

import (
	"flag"
	"time"
)

const tidyUsage = "tidy: remove the session temp folders under ${XDG_CACHE_HOME:-~/.cache}/taco/tmp with nothing in them newer than 10 days, each only when TACO made it, no process uses it, no inventory its log's project knows holds its sid, and no doc under that project's work/ names it (a folder no log names goes only empty); prints one line naming what went and what was kept and why; exit 0, 2 usage"

func cmdTidy(e *env, args []string) int {
	fs := flag.NewFlagSet("tidy", flag.ContinueOnError)
	if _, code, stop := parse(e, "tidy", fs, args, 0, 0); stop {
		return code
	}
	dropTmp(e, tmpOwners(e), tidyDays*24*time.Hour)
	return exitOK
}
