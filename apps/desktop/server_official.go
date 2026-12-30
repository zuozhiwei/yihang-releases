//go:build official

package main

// All distributed student builds use the same origin for content, accounts
// and submissions. This value cannot be replaced by a file or an environment
// variable on the student's computer.
const (
	officialBuild = true
	defaultServer = "https://s.somecoder.cn"
)
