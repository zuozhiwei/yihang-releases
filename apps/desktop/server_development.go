//go:build !official

package main

// Development and standalone trial builds may target a local test server.
const (
	officialBuild = false
	defaultServer = "http://127.0.0.1:8080"
)
