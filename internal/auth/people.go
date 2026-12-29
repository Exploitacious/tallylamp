package auth

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"net/http"
	"slices"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// The rules here:
//   - there is always at least one adult profile;
//   - while there is a child's profile or a child's screen, every adult profile
//     has a PIN, so a child can't switch to one;
//   - while the house locked something, or a screen asks for a PIN, some adult has one (locks.go);
//   - which screen asks for a PIN depends on its trust (see needsPIN);
//   - five wrong tries lock the PIN on that screen, longer each time. Other screens
//     go on working, or a child could lock a grown-up out of the whole house;
//   - whoever knows the house password makes new screens without end, so all the screens
//     where somebody's PIN was never right share ten tries at it. That can keep the person
//     out of a new screen too: nothing tells the two apart. The screens where it was
//     right don't notice, and saving a PIN on one of them ends it.
const (
	pinTries      = 5
	strangerTries = 10
	strangerWeek  = 7 * 24 * time.Hour // without a wrong one, and what strangers did is forgotten
	pinLockBase   = 15 * time.Minute
	pinLockMax    = 24 * time.Hour
)

var hues = []model.Hue{model.HueNews, model.HueSport, model.HueFilm, model.HueKids, model.HueDocs, model.HueMusic, model.HueGeneral}

var (
	errNoProfile = refuse(http.StatusNotFound, "no_such_profile", "This profile no longer exists. Choose another profile.")
	errNeedPINs  = refuse(http.StatusConflict, "adults_need_pins",
		"Every adult profile needs a PIN while a child profile or device exists.")
	errLocks = refuse(http.StatusConflict, "locks_need_pin",
		"This is the last adult PIN. Turn off PIN protection or set a PIN for another adult first.")
	errLastAdult = refuse(http.StatusConflict, "last_adult", "Keep at least one adult profile.")
	errKidFirst  = refuse(http.StatusConflict, "kids_screen", "A child's device can't have streaming priority.")
)

// ProfileEdit is a create or change. A nil PIN keeps the current one; an empty
// one removes it.
type ProfileEdit struct {
	Name  string
	Kind  string
	Color string
	PIN   *string
	Sees  string // a kid's reach; empty keeps it
}

func profileName(n string) (string, error) {
	if n = cleanName(n, 32); n == "" {
		return "", refuse(http.StatusBadRequest, "name_needed", "Enter a profile name.")
	}
	return n, nil
}

func (s *Service) apply(ctx context.Context, p *store.Profile, e ProfileEdit, others []store.Profile) error {
	// A name or kind left out of a change stays; a new profile has neither, so it needs both.
	name, err := profileName(cmp.Or(e.Name, p.Name))
	if err != nil {
		return err
	}
	p.Name = name
	kind := cmp.Or(e.Kind, p.Kind)
	if kind != store.Adult && kind != store.Kid {
		return refuse(http.StatusBadRequest, "bad_kind", "Choose Adult or Child.")
	}
	p.Kind = kind
	switch {
	case p.Kind == store.Adult:
		p.Sees = ""
	case e.Sees == store.SeesKids || e.Sees == store.SeesFamily:
		p.Sees = e.Sees
	case e.Sees != "":
		return refuse(http.StatusBadRequest, "bad_sees", "Choose Kids and family titles or All except adult content.")
	case p.Sees == "":
		p.Sees = store.SeesKids // the narrow one until an adult widens it
	}
	switch {
	case e.Color != "":
		if !slices.Contains(hues, model.Hue(e.Color)) {
			return refuse(http.StatusBadRequest, "bad_color", "Choose one of the profile colors.")
		}
		p.Color = e.Color
	case p.Color == "": // a color nobody has, so faces differ
		p.Color = string(model.HueGeneral)
		for _, h := range hues {
			if !slices.ContainsFunc(others, func(o store.Profile) bool { return o.Color == string(h) }) {
				p.Color = string(h)
				break
			}
		}
	}
	if e.PIN != nil {
		pin := *e.PIN
		p.PINHash = ""
		if pin != "" {
			if len(pin) < 4 || len(pin) > 8 || slices.ContainsFunc([]byte(pin), func(b byte) bool { return b < '0' || b > '9' }) {
				return refuse(http.StatusBadRequest, "bad_pin", "Enter a PIN with 4 to 8 digits.")
			}
			if p.PINHash, err = s.Hash(ctx, pin); err != nil {
				return err
			}
		}
	}
	return nil
}

// check applies the household rules to a proposed set of profiles.
func check(profiles []store.Profile, kidScreen, locks bool) error {
	adults, open, kids := 0, 0, 0
	for _, p := range profiles {
		switch {
		case p.Kind == store.Kid:
			kids++
		default:
			adults++
			if p.PINHash == "" {
				open++
			}
		}
	}
	if adults == 0 {
		return errLastAdult
	}
	if open > 0 && (kids > 0 || kidScreen) {
		return errNeedPINs
	}
	if locks && open == adults {
		return errLocks
	}
	return nil
}

// household reads what the rules look at. Callers hold s.people.
func (s *Service) household(ctx context.Context) (profiles []store.Profile, kidScreen bool, err error) {
	profiles, err = s.st.Profiles(ctx)
	if err != nil {
		return nil, false, err
	}
	devices, err := s.st.Devices(ctx)
	if err != nil {
		return nil, false, err
	}
	return profiles, slices.ContainsFunc(devices, func(d store.Device) bool { return d.Trust == store.TrustKid }), nil
}

// SaveProfile creates (empty id) or changes a profile.
func (s *Service) SaveProfile(ctx context.Context, id string, e ProfileEdit) (store.Profile, error) {
	s.people.Lock()
	defer s.people.Unlock()
	profiles, kidScreen, err := s.household(ctx)
	if err != nil {
		return store.Profile{}, err
	}
	at := slices.IndexFunc(profiles, func(p store.Profile) bool { return p.ID == id })
	p := store.Profile{ID: newID()}
	if id != "" {
		if at < 0 {
			return p, errNoProfile
		}
		p = profiles[at]
	} else if len(profiles) >= 24 {
		return p, refuse(http.StatusConflict, "too_many_profiles", "Profile limit reached. Delete a profile to add another.")
	}
	if err := s.apply(ctx, &p, e, profiles); err != nil {
		return p, err
	}
	if at < 0 {
		profiles = append(profiles, p)
	} else {
		profiles[at] = p
	}
	locks, err := s.st.AsksPIN(ctx)
	if err != nil {
		return p, err
	}
	if err := check(profiles, kidScreen, locks); err != nil {
		return p, err
	}
	if id == "" {
		return p, s.st.CreateProfile(ctx, p)
	}
	return p, s.st.UpdateProfile(ctx, p)
}

// DeleteProfile removes a person.
func (s *Service) DeleteProfile(ctx context.Context, id string) error {
	s.people.Lock()
	defer s.people.Unlock()
	profiles, kidScreen, err := s.household(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(profiles, func(p store.Profile) bool { return p.ID == id })
	if at < 0 {
		return errNoProfile
	}
	locks, err := s.st.AsksPIN(ctx)
	if err != nil {
		return err
	}
	if err := check(slices.Delete(profiles, at, at+1), kidScreen, locks); err != nil {
		return err
	}
	return s.st.DeleteProfile(ctx, id)
}

// EditScreen renames a screen, sets its trust and whether it always comes first on the line;
// empty values and nil keep what it has. A screen that becomes a child's drops an adult profile it was on,
// and does not come first any more.
func (s *Service) EditScreen(ctx context.Context, id, name, trust string, first *bool) (store.Device, error) {
	s.people.Lock()
	defer s.people.Unlock()
	d, err := s.st.Device(ctx, id)
	if err != nil {
		return d, err
	}
	if name = cleanName(name, 40); name != "" {
		d.Name = name
	}
	if first != nil && *first && cmp.Or(trust, d.Trust) == store.TrustKid {
		return d, errKidFirst // before anything is changed
	}
	switch trust {
	case "":
	case store.TrustPersonal, store.TrustShared:
		d.Trust = trust
	case store.TrustKid:
		profiles, _, err := s.household(ctx)
		if err != nil {
			return d, err
		}
		if err := check(profiles, true, false); err != nil {
			return d, err
		}
		d.Trust = trust
		if slices.ContainsFunc(profiles, func(p store.Profile) bool { return p.ID == d.Profile && p.Kind == store.Adult }) {
			if err := s.st.SetDeviceProfile(ctx, id, ""); err != nil {
				return d, err
			}
			d.Profile = ""
		}
	default:
		return d, refuse(http.StatusBadRequest, "bad_trust", "Choose Personal, Shared or Child's device.")
	}
	if first != nil {
		d.First = *first
	}
	d.First = d.First && d.Trust != store.TrustKid
	return d, s.st.EditDevice(ctx, id, d.Name, d.Trust, d.First)
}

// needsPIN says whether switching a screen to target asks for a PIN.
//   - Leaving a kid profile for an adult one always does.
//   - A kid's screen asks before any change, and before any adult.
//   - A shared screen asks before a profile that has a PIN, which covers every
//     adult once there is a child in the house.
//   - A personal screen otherwise doesn't ask.
func needsPIN(trust string, current *store.Profile, target store.Profile) bool {
	adult := target.Kind == store.Adult
	switch {
	case current != nil && current.Kind == store.Kid && adult:
		return true
	case trust == store.TrustKid:
		return current != nil || adult || target.PINHash != ""
	case trust == store.TrustShared:
		return target.PINHash != ""
	}
	return false
}

// SelectProfile puts a person on a screen.
func (s *Service) SelectProfile(ctx context.Context, d store.Device, id, pin string) error {
	s.people.Lock()
	defer s.people.Unlock()
	// Read the screen again under the lock: the rules look at who is on it now.
	d, err := s.st.Device(ctx, d.ID)
	if err != nil {
		return err
	}
	profiles, _, err := s.household(ctx)
	if err != nil {
		return err
	}
	var current, target *store.Profile
	for i := range profiles {
		if profiles[i].ID == d.Profile {
			current = &profiles[i]
		}
		if profiles[i].ID == id {
			target = &profiles[i]
		}
	}
	if target == nil {
		return errNoProfile
	}
	// A PIN that is sent is held against theirs, also where none is needed: an app asks for it by itself, at its start or before its settings.
	asked := pin != "" && target.PINHash != ""
	if current == target && !asked {
		return nil
	}
	if asked || needsPIN(d.Trust, current, *target) {
		if err := s.tryPIN(ctx, d.ID, *target, pin, profiles); err != nil {
			return err
		}
	}
	if err := s.st.SetDeviceProfile(ctx, d.ID, target.ID); err != nil {
		return err
	}
	_, err = s.Relock(ctx, d, "") // what a PIN opened was for whoever was here
	return err
}

// locked refuses for a while, on this screen or on all where stranger's PIN was never right.
func locked(wait time.Duration, stranger string) *Error {
	in := text.Length(int(math.Ceil(wait.Minutes())))
	if wait > 2*time.Hour {
		in = text.Length(60 * int(math.Ceil(wait.Hours())))
	}
	say := "Too many incorrect PIN attempts. Try again on this device in " + in + ". Other devices still work."
	if stranger != "" {
		say = "Too many incorrect PIN attempts for " + stranger + ". Try again in " + in + " or use a device where this PIN worked before."
	}
	e := refuse(http.StatusTooManyRequests, "pin_locked", say)
	e.RetryAfter = wait
	return e
}

// missed counts one more wrong PIN: the last of most tries locks, each time for twice as long.
func missed(t store.PINTries, most int, now time.Time) store.PINTries {
	t.Fails++
	t.Until = now.Unix()
	if t.Fails >= most {
		t.Until = now.Add(min(pinLockBase<<min(t.Locks, 10), pinLockMax)).Unix()
		t.Fails, t.Locks = 0, t.Locks+1
	}
	return t
}

// pinCounts are the wrong tries that matter on one screen, by profile.
type pinCounts struct{ here, strangers map[string]store.PINTries }

func (s *Service) pinCounts(ctx context.Context, screen string) (c pinCounts, err error) {
	if c.here, err = s.st.PINTries(ctx, screen); err != nil {
		return c, err
	}
	c.strangers, err = s.st.StrangerPINs(ctx)
	return c, err
}

// open are those of owners whose PIN is looked at for target now. shut is why somebody's is not,
// of whoever is let in again first.
func (c pinCounts) open(target store.Profile, owners []store.Profile, now time.Time) (open []store.Profile, shut *Error) {
	for _, p := range owners {
		until, stranger := max(c.here[target.ID].Until, c.here[p.ID].Until), ""
		if out := c.strangers[p.ID].Until; out > now.Unix() && !c.here[p.ID].Known {
			until, stranger = max(until, out), p.Name
		}
		switch wait := time.Unix(until, 0).Sub(now); {
		case wait <= 0:
			open = append(open, p)
		case shut == nil || wait < shut.RetryAfter:
			shut = locked(wait, stranger)
		}
	}
	return open, shut
}

// tryPIN checks a PIN for switching a screen to target: its own, or any adult's when it
// has none. A wrong one counts against target on that screen, and against everybody it was
// held against who never had theirs right there. Callers hold s.people.
func (s *Service) tryPIN(ctx context.Context, screen string, target store.Profile, pin string, profiles []store.Profile) error {
	owners := []store.Profile{target}
	if target.PINHash == "" {
		owners = withPIN(profiles)
	}
	if len(owners) == 0 {
		return refuse(http.StatusForbidden, "pin_unset", "Set a PIN for an adult profile before switching profiles on this device.")
	}
	return s.checkPIN(ctx, screen, target, owners, pin)
}

// checkPIN holds a PIN against those of owners and counts a wrong one against target.
func (s *Service) checkPIN(ctx context.Context, screen string, target store.Profile, owners []store.Profile, pin string) error {
	now := s.now()
	counts, err := s.pinCounts(ctx, screen)
	if err != nil {
		return err
	}
	open, shut := counts.open(target, owners, now)
	if len(open) == 0 {
		return shut
	}
	if pin == "" || len(pin) > 8 {
		return refuse(http.StatusForbidden, "pin_needed", "Enter the PIN.")
	}
	for _, p := range open {
		ok, err := s.verify(ctx, p.PINHash, pin)
		if err != nil {
			return err
		}
		if ok {
			return s.rightPIN(ctx, screen, target, p, counts)
		}
	}

	ctx = context.WithoutCancel(ctx) // it was judged: hanging up now does not take it back
	had := missed(counts.here[target.ID], pinTries, now)
	counts.here[target.ID] = had
	if err := s.st.SetPINTries(ctx, screen, target.ID, had); err != nil {
		return err
	}
	for _, p := range open {
		if counts.here[p.ID].Known {
			continue
		}
		out := counts.strangers[p.ID]
		if now.Sub(time.Unix(out.Until, 0)) > strangerWeek {
			out = store.PINTries{}
		}
		counts.strangers[p.ID] = missed(out, strangerTries, now)
		if err := s.st.SetStrangerPINs(ctx, p.ID, counts.strangers[p.ID]); err != nil {
			return err
		}
	}
	still, over := counts.open(target, open, now)
	if len(still) == 0 {
		return over
	}
	left := 0
	for _, p := range still {
		if counts.here[p.ID].Known {
			left = pinTries
		} else {
			left = max(left, strangerTries-counts.strangers[p.ID].Fails)
		}
	}
	say := "Incorrect PIN. Try again."
	if shut != nil { // it may well be right, and somebody's we did not look at
		say = "Incorrect PIN or too many attempts. Wait a moment and try again."
	}
	return refuse(http.StatusForbidden, "wrong_pin", fmt.Sprintf("%s Attempts left: %d.", say, min(left, pinTries-had.Fails)))
}

// rightPIN notes that owner's PIN opened target on a screen. The wrong ones just before were the
// same person's, so they are taken back from what strangers did.
func (s *Service) rightPIN(ctx context.Context, screen string, target, owner store.Profile, counts pinCounts) error {
	mine, typos := counts.here[owner.ID], counts.here[target.ID].Fails
	if out := counts.strangers[owner.ID]; !mine.Known && typos > 0 && out.Fails > 0 {
		out.Fails = max(0, out.Fails-typos)
		if err := s.st.SetStrangerPINs(ctx, owner.ID, out); err != nil {
			return err
		}
	}
	if owner.ID == target.ID {
		mine = store.PINTries{}
	} else if err := s.st.SetPINTries(ctx, screen, target.ID, store.PINTries{Known: counts.here[target.ID].Known}); err != nil {
		return err
	}
	mine.Known = true
	return s.st.SetPINTries(ctx, screen, owner.ID, mine)
}
