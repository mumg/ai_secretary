// Package windowsassets shares the Unicode shortcut reader with recovery tools.
package windowsassets

import "embed"

//go:embed shortcut-utils.ps1
var ShortcutReader string

//go:embed third_party/Go-LICENSE third_party/golang.org_x_sys/LICENSE third_party/golang.org_x_crypto/LICENSE third_party/software.sslmate.com_src_go-pkcs12/LICENSE
var LicenseFiles embed.FS
