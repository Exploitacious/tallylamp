package app

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
)

// comesFirst has a grown-up say of a screen that it always comes first.
func (s *screen) comesFirst() {
	s.h.t.Helper()
	var list []api.Screen
	s.do(http.MethodGet, "/api/screens", nil, &list, http.StatusOK)
	i := slices.IndexFunc(list, func(x api.Screen) bool { return x.This })
	yes := true
	s.do(http.MethodPut, "/api/screens/"+list[i].ID, api.ScreenEdit{First: &yes}, nil, http.StatusOK)
}

// docs/LINE.md, "A screen that comes first", over real connections: the TV of the living room and a
// phone, both with our app, on a provider that counts.
func TestAFirstScreenOverRealConnections(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	tv, phone := h.signIn("Living room TV", h.sam), h.signIn("Phone", h.sam)
	tv.comesFirst()
	ch := h.cat.plain(t, 3, nil)

	one := phone.play(ch[0].Key)
	phone.toFirst(one)
	phone.beat(one.Session.ID, api.Beat{Pos: float64(time.Now().Unix()), State: "playing", Played: 5})
	// It wakes up, and shows who has the line. Then somebody presses.
	c := tv.sheet(ch[1].Key, func(r *api.PlayRequest) { r.Again = true })
	if len(c.Holder.Viewers) != 1 || c.Holder.Viewers[0].Where != "Phone" {
		t.Errorf("it is told %+v", c)
	}
	two := tv.play(ch[1].Key)
	tv.toFirst(two)
	h.until(5*time.Second, "the phone hears of it", func() bool { return len(heard[api.Stopped](phone, "stopped")) > 0 })
	st := heard[api.Stopped](phone, "stopped")[0]
	if st.Title != "Living room TV switched to "+ch[1].Name || !st.Saved || len(st.Options) != 2 || st.Options[1].Confirm != "Stop the living room TV now" {
		t.Errorf("the phone was told %+v", st)
	}

	// Two presses on the phone, and it is the TV that has to wait.
	three := phone.play(st.Options[1].Target.Key, choose(st.Options[1].ID))
	phone.toFirst(three)
	h.until(5*time.Second, "the TV hears of it", func() bool { return len(heard[api.Stopped](tv, "stopped")) > 0 })
	tv.sheet(ch[1].Key)
	var line api.Line
	h.until(5*time.Second, "everybody sees that the TV waits", func() bool {
		phone.do(http.MethodGet, "/api/line", nil, &line, http.StatusOK)
		return line.Taken != nil && line.Taken.Waiting && line.Taken.Say == "Living room TV is waiting"
	})
	phone.do(http.MethodPost, "/api/line/back", api.LineStop{Holder: line.Holder}, nil, http.StatusOK)
	tv.toFirst(tv.play(ch[1].Key))
	h.noTwo()
}
