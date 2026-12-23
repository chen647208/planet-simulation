//go:build embedsidecar

package main

import _ "embed"

//go:embed sidecar/planet-server.bin
var embeddedServer []byte
