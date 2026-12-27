package server

// notifyStaff sends a staff-only chat notice for an action that requires the
// given visibility right. The hub applies the effective-access threshold.
func (s *Server) notifyStaff(right, text string) {
	if s == nil || s.hub == nil || text == "" {
		return
	}
	s.hub.NotifyStaff(s.set.Get().AccessLevel(right), text)
}
