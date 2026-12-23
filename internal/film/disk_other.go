//go:build !linux

package film

import "math"

// diskFree is only known on Linux, where the server runs. Elsewhere the byte
// budget alone limits the store.
func diskFree(string) (int64, error) { return math.MaxInt64 / 2, nil }
