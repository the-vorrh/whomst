package whomst

import (
	"fmt"
	"strings"
)

// FormatResolution renders one resolution as a single text line.
func FormatResolution(r Resolution) string {
	base := fmt.Sprintf("%s -> %s", r.Name, r.Ref)
	switch {
	case r.Status == Stale:
		return base + " (stale)"
	case r.Status == Unverified:
		return base + " (unverified)"
	case r.Harness == "":
		return base
	default:
		return base + " (" + r.Harness + ")"
	}
}

// FormatList renders resolutions one per line, or says there are none.
func FormatList(list []Resolution) string {
	if len(list) == 0 {
		return "no bindings"
	}
	lines := make([]string, len(list))
	for i, one := range list {
		lines[i] = FormatResolution(one)
	}
	return strings.Join(lines, "\n")
}
