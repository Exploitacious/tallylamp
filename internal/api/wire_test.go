package api

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// wireTypes is every type of types.go. A new one belongs here, which the test below sees to.
var wireTypes = []any{
	Error{}, ErrorBody{}, Boot{}, AppOffer{}, Features{}, Catalog{}, DetailsWork{}, Work{}, Profile{}, Prefs{}, ProfileRequest{}, Screen{},
	ScreenConfig{}, ScreenConfigWrite{}, ScreenSetup{}, SetupRequest{}, SourceSettings{}, SignInRequest{}, PairStart{}, PairState{}, SelectProfile{},
	PairApprove{}, ScreenEdit{}, Card{}, OnAir{}, Progress{}, Target{}, Home{}, Lead{}, Row{}, Scope{}, ScopeChoice{}, ChannelEdit{}, ChannelWas{},
	ChannelChange{}, ChannelsChange{}, ChannelFilter{}, ChannelsChanged{}, Renumbered{}, ChannelEdits{}, EditedChannel{}, Groups{}, Group{},
	GroupRules{}, GroupName{}, GroupChange{}, HideRequest{}, Locks{}, LockRules{}, Unlock{}, BringRequest{}, BringMatch{}, BroughtSet{},
	BroughtRow{}, Brought{}, GuideSync{}, Hidden{}, HiddenGroup{}, GuideWindow{}, GuidePlace{}, GuideChannel{}, ProgramDetail{}, Action{},
	ChannelDetail{}, ChannelGuide{}, GuideOption{}, GuideChoice{}, Events{}, EventCounts{}, EventCard{}, Browse{}, Jump{}, Facet{}, TitlePage{},
	TasteChoice{}, Taste{}, CopyNote{}, CopyChoice{}, Season{}, EpisodeLine{}, CopyLine{}, Results{}, ResultGroup{}, ScreenLogRequest{},
	ScreenLog{}, SeenRequest{}, Undoable{}, Library{}, SavedProgram{}, WatchlistEmptied{}, WatchlistRemove{}, WatchlistRemoved{}, Team{}, History{}, HistoryItem{}, Recording{}, KeepRequest{},
	GoesRequest{}, SeriesRule{}, SeriesShowing{}, SeriesTry{}, SeriesRecord{}, SeriesFind{}, SeriesShow{}, Series{}, RecordRequest{}, KeyOrder{},
	ListRequest{}, Reminder{}, ReminderRequest{}, Caps{}, PlayRequest{}, Session{}, TracksChoice{}, TextTrack{}, LiveInfo{}, Onward{}, Comes{},
	Beat{}, SeekRequest{}, PromptAnswer{}, LineStop{}, BeatReply{}, Conflict{}, ConflictOption{}, Line{}, LineTaken{}, LineBack{}, Unnamed{},
	FetchLine{}, Prompt{}, PromptOption{}, Hello{}, Gone{}, Stage{}, Notice{}, Stopped{}, Changed{}, Command{}, LineLog{}, LineEntry{},
	PasswordChange{}, PasswordChanged{}, DeviceAnswer{}, FirstVariant{}, Regroup{}, House{}, Guides{}, GuideSource{}, GuideOffer{},
	GuideRequest{}, DeviceName{}, Disk{}, PushState{}, PushRequest{}, AccessToken{}, HouseState{}, StateCard{}, StateRecording{}, StateScreen{},
	Do{}, Health{}, Beside{}, PrivateRequest{}, Subtitle{}, Subtitles{}, SubtitleUpload{}, SubtitleEdit{}, SubtitleOffers{}, SubtitleOffer{},
	SubtitleFetch{}, Services{}, SubtitleService{}, SubtitleServiceEdit{}, TraktHouse{}, TraktHouseEdit{}, Trakt{}, TraktCode{}, TraktEdit{},
	TraktGone{},
}

func TestEveryWireTypeIsWalked(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "types.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, v := range wireTypes {
		listed = append(listed, reflect.TypeOf(v).Name())
	}
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.TYPE {
			continue
		}
		for _, s := range g.Specs {
			spec := s.(*ast.TypeSpec)
			if _, isStruct := spec.Type.(*ast.StructType); isStruct && spec.Name.IsExported() && !slices.Contains(listed, spec.Name.Name) {
				t.Errorf("%s is not walked: add it to wireTypes", spec.Name.Name)
			}
		}
	}
}

// fill makes every pointer of a value and puts one element in every list that lies less than lists
// deep; the ones below stay as nobody filled them, which is what a handler with nothing to say has.
func fill(v reflect.Value, lists, depth int) {
	if depth > 8 {
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(v.Elem(), lists, depth+1)
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Field(i).CanSet() {
				fill(v.Field(i), lists, depth+1)
			}
		}
	case reflect.Slice:
		if lists > 0 && v.Type().Elem().Kind() != reflect.Uint8 {
			v.Set(reflect.MakeSlice(v.Type(), 1, 1))
			fill(v.Index(0), lists-1, depth+1)
		}
	}
}

// nulls names the places where a list of this type is null in what was written.
func nulls(t reflect.Type, j any, at string, found func(string)) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			return // bytes, and JSON somebody else wrote
		}
		list, ok := j.([]any)
		if !ok {
			found(at)
			return
		}
		for _, e := range list {
			nulls(t.Elem(), e, at+"[]", found)
		}
	case reflect.Struct:
		m, ok := j.(map[string]any)
		if !ok {
			return // a time, or a pointer that is not there
		}
		for i := range t.NumField() {
			f := t.Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if f.Anonymous && name == "" {
				nulls(f.Type, j, at, found)
				continue
			}
			if v, there := m[name]; there {
				nulls(f.Type, v, at+"."+name, found)
			}
		}
	}
}

// Every list of everything that is sent is [] and never null, however little there is to say.
func TestNoListIsEverNull(t *testing.T) {
	said := func(v any) any {
		w := httptest.NewRecorder()
		if err := WriteJSON(w, httptest.NewRequest("GET", "/", nil), http.StatusOK, v); err != nil {
			t.Fatal(err)
		}
		var out any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	for _, of := range wireTypes {
		typ := reflect.TypeOf(of)
		for lists := range 4 {
			v := reflect.New(typ).Elem()
			fill(v, lists, 0)
			nulls(typ, said(v.Interface()), typ.Name(), func(at string) { t.Errorf("%s is null", at) })
		}
		// and a route that answers with a list of them
		if got := said(reflect.Zero(reflect.SliceOf(typ)).Interface()); got == nil {
			t.Errorf("[]%s is null", typ.Name())
		}
	}
	// What broke the web player: a channel with no listings.
	live := said(Session{Live: &LiveInfo{}}).(map[string]any)["live"].(map[string]any)
	if p, ok := live["programs"].([]any); !ok || len(p) != 0 {
		t.Errorf("live.programs is %v", live["programs"])
	}
}

// What the event stream says goes by the same rule.
func TestNoListIsNullInAnEvent(t *testing.T) {
	b, err := encode(Beside{})
	if err != nil || string(b) != `{"rows":[]}` {
		t.Errorf("%s %v", b, err)
	}
}
