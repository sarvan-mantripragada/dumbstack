// Package install bundles the files used during host and guest setup.
package install

import "embed"

//go:embed systemd/*.service systemd/*.socket dumbstack.nft guest/*.sh
var Files embed.FS
