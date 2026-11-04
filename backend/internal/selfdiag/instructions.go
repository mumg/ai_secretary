package selfdiag

import _ "embed"

// Instructions is included only in the discovered diagnostic tool. Its source
// is tools/support/prompts/self-diagnosis.ru.md; a test checks synchronization.
//
//go:embed instructions.ru.md
var Instructions string
