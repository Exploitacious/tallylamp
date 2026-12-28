package model

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// Stamp is a short word for what a person can change of a thing (api.Recording, Series, Scope, Group). A deletion that
// carries the one it was pressed on is refused once the thing has another. of: strings, numbers and booleans; a list is
// joined first, so that an empty one and none are the same.
func Stamp(of ...any) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%#v", of))
	return hex.EncodeToString(sum[:8])
}
