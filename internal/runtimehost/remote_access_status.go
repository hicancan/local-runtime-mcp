package runtimehost

import "time"

// RemoteAccessStatus summarizes bindings and the next authorization expiry.
type RemoteAccessStatus struct {
	BindingCounts map[string]int
	NextExpiry    time.Time
}

func (h *Host) RemoteAccessStatus(now time.Time) RemoteAccessStatus {
	s := h.grants
	s.mu.RLock()
	defer s.mu.RUnlock()
	d := RemoteAccessStatus{BindingCounts: make(map[string]int, 3)}
	unix := now.Unix()
	considerExpiry := func(expiresAt int64) {
		if expiresAt > unix && (d.NextExpiry.IsZero() || expiresAt < d.NextExpiry.Unix()) {
			d.NextExpiry = time.Unix(expiresAt, 0)
		}
	}
	for _, b := range s.remote.Bindings {
		if grantState(b.Disabled, b.ExpiresAt, unix) != "active" {
			continue
		}
		i := callerIndex(s.remote, b.CallerID)
		if i < 0 {
			continue
		}
		c := s.remote.Callers[i]
		if grantState(c.Disabled, c.ExpiresAt, unix) != "active" {
			continue
		}
		d.BindingCounts[b.Channel]++
		considerExpiry(b.ExpiresAt)
		considerExpiry(c.ExpiresAt)
	}
	return d
}

func (h *Host) RemoteAccessChanges() <-chan struct{} { return h.grants.remoteAccessChanges }

// Reschedule grant expiry notifications after a committed access change.
func (s *grantStore) signalRemoteAccessLocked() {
	select {
	case s.remoteAccessChanges <- struct{}{}:
	default:
	}
}
