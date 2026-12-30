package geminimodules

import (
	"regexp"
	"strings"
)

var openMarkerPattern = regexp.MustCompile(`<!-- gentle-ai:([A-Za-z0-9_.-]+) -->`)

// Section is one complete gentle-ai marker section: content[Start:End] spans
// both markers, and Body is the text between them without the newline that
// follows the opening marker.
type Section struct {
	ID         string
	Start, End int
	Body       string
}

// Sections returns every complete gentle-ai marker section of content in
// order. An opening marker without its closing marker is skipped.
func Sections(content string) []Section {
	var sections []Section
	for search := 0; ; {
		loc := openMarkerPattern.FindStringSubmatchIndex(content[search:])
		if loc == nil {
			return sections
		}
		id := content[search+loc[2] : search+loc[3]]
		bodyStart := search + loc[1]
		closeMarker := "<!-- /gentle-ai:" + id + " -->"
		closeOffset := strings.Index(content[bodyStart:], closeMarker)
		if closeOffset < 0 {
			search = bodyStart
			continue
		}
		end := bodyStart + closeOffset + len(closeMarker)
		sections = append(sections, Section{
			ID:    id,
			Start: search + loc[0],
			End:   end,
			Body:  strings.TrimPrefix(content[bodyStart:bodyStart+closeOffset], "\n"),
		})
		search = end
	}
}
