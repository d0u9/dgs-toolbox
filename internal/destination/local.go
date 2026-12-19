package destination

import rcli "github.com/d0u9/rhumb/cli"

func openLocal(raw string) (rcli.Destination, bool, error) {
	return rcli.LocalTarget(raw), !qualified(raw), nil
}
