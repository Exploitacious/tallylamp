//go:build !linux

package catalog

import "math"

// memory is only known on Linux, where the server runs.
func memory() int64 { return math.MaxInt64 }
