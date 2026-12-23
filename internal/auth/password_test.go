package auth

import (
	"context"
	"testing"
)

// Whoever runs the server can set another household password.
func TestUsePassword(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newService(t)
	for _, step := range []struct {
		password     string
		changed, bad bool
	}{{"house password", false, false}, {"short", false, true}, {"another one", true, false}, {"another one", false, false}} {
		if changed, err := s.UsePassword(ctx, step.password); changed != step.changed || (err != nil) != step.bad {
			t.Errorf("%q: %v, %v", step.password, changed, err)
		}
	}
	if _, _, err := s.SignIn(ctx, addr("10.0.0.5"), "another one", "Desk", "desktop"); err != nil {
		t.Error(err)
	}
	if _, _, err := s.SignIn(ctx, addr("10.0.0.5"), "house password", "Desk", "desktop"); err == nil {
		t.Error("the old password still works")
	}
}
