package memory

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	TitleMin         = 3
	TitleMax         = 140
	BodyMax          = 2000
	PublicSummaryMax = 280
	SourceExcerptMax = 500
	TagMax           = 40
	TagsPerNoteMax   = 12
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

func checkRange(field, v string, min, max int) error {
	n := utf8.RuneCountInString(strings.TrimSpace(v))
	if n < min || utf8.RuneCountInString(v) > max {
		return invalid("%s must be %d..%d characters", field, min, max)
	}
	return nil
}

func checkTags(field string, tags []string) error {
	if len(tags) > TagsPerNoteMax {
		return invalid("%s has more than %d entries", field, TagsPerNoteMax)
	}
	for _, t := range tags {
		if strings.TrimSpace(t) == "" || utf8.RuneCountInString(t) > TagMax {
			return invalid("%s entries must be 1..%d characters", field, TagMax)
		}
	}
	return nil
}
