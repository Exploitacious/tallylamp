package store

// Rev changes whenever something a profile decided does: favorites, lists,
// marks, reminders, preferences, the profile itself. A reader that keeps a copy
// in memory asks this first. A place in something is not covered: it moves every
// few seconds and is read when it is needed.
func (s *Store) Rev(profile string) uint64 {
	s.revMu.Lock()
	defer s.revMu.Unlock()
	return s.epoch + s.revs[profile]
}

// touch is called after every write Rev covers.
func (s *Store) touch(profile string) {
	s.revMu.Lock()
	defer s.revMu.Unlock()
	if s.revs == nil {
		s.revs = map[string]uint64{}
	}
	s.revs[profile]++
}

// touchAll is for writes that can reach every profile.
func (s *Store) touchAll() {
	s.revMu.Lock()
	defer s.revMu.Unlock()
	// Past everything handed out so far, so that no old sum comes round again.
	top := uint64(0)
	for _, n := range s.revs {
		top = max(top, n)
	}
	s.epoch += top + 1
	clear(s.revs)
}

// touched marks the profile when a write went well, and passes its error on.
func (s *Store) touched(profile string, err error) error {
	if err == nil {
		s.touch(profile)
	}
	return err
}
