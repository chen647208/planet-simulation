//go:build !embedsidecar

package main

// 未带 embedsidecar 标签的开发构建不内嵌服务端，必须用 PLANET_SERVER_BIN 指定。
var embeddedServer []byte
