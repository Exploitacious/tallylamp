package opensubtitles

import (
	"encoding/binary"
	"fmt"
	"io"
)

const (
	hashPart  = 64 << 10
	hashLeast = 128<<10 + 1
	hashMost  = 9_000_000_000 - 1
)

// Hashable says whether a file of this size has a hash the service knows it by.
func Hashable(size int64) bool { return size >= hashLeast && size <= hashMost }

// Hash is the service's name for a video file: its size plus the sum of the little-endian 64-bit
// words of its first and last 64 KB (their "Hash Source Codes" page).
func Hash(f io.ReaderAt, size int64) (string, error) {
	if !Hashable(size) {
		return "", fmt.Errorf("opensubtitles: a file of %d bytes has no hash", size)
	}
	sum := uint64(size)
	buf := make([]byte, hashPart)
	for _, at := range []int64{0, size - hashPart} {
		if _, err := f.ReadAt(buf, at); err != nil {
			return "", fmt.Errorf("opensubtitles: reading the file: %w", err)
		}
		for i := 0; i < len(buf); i += 8 {
			sum += binary.LittleEndian.Uint64(buf[i:])
		}
	}
	return fmt.Sprintf("%016x", sum), nil
}
