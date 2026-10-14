package eaa

import "regexp"

// maxPageSize is the largest page the EAA list endpoints accept. Their paginator
// clamps any larger request down to this value, so it is also the stride every
// EAA list data source advances `offset` by.
const maxPageSize int64 = 1000

// notBlank matches any non-whitespace character, so a string validated against it
// cannot be whitespace-only.
var notBlank = regexp.MustCompile(`\S`)
