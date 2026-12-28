package app

import (
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/api"
)

// What a page leaves out of a profile stays as it is by then.
func TestWhatIsLeftOutOfAProfileStays(t *testing.T) {
	h := newKidsHouse(t)
	var p api.Profile
	h.want(200, "PUT", "/api/profiles/"+h.ids["mila"], "sam", `{"color":"music"}`, &p)
	if !strings.EqualFold(p.Name, "mila") || p.Kind != "kid" || p.Color != "music" {
		t.Errorf("only the color was sent: %+v", p)
	}
	h.want(400, "PUT", "/api/profiles/"+h.ids["mila"], "sam", `{"name":"  "}`, nil)
	h.want(400, "POST", "/api/profiles", "sam", `{"color":"music"}`, nil)
}
