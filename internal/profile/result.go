package profile

// Result is what a profile would produce for one folder: the sections
// files land in (in rule order, only non-empty ones) and the files that
// matched no rule.
type Result struct {
	Sections  []Section
	Unmatched []string
}

// Grouped counts the files the profile grouped into sections.
func (r Result) Grouped() int {
	n := 0
	for _, s := range r.Sections {
		n += len(s.Files)
	}
	return n
}
