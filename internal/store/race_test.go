//go:build race

package store

// Under the race detector SQLite, which is Go here, takes some ten times as long.
const slowed = 10
