package selfdiag

import _ "embed"

// Instructions is the standalone diagnostic guide shared with Windows Support.
//
//go:embed instructions.ru.md
var Instructions string
