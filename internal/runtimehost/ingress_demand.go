package runtimehost

import "time"

// IngressDemand is computed from enabled, unexpired remote bindings and their
// caller grants. The next expiry lets the daemon close unused routes on time.
type IngressDemand struct {
	Channels   map[string]int
	NextExpiry time.Time
}

func (h *Host) IngressDemand(now time.Time) IngressDemand {
	s := h.grants
	s.mu.RLock()
	defer s.mu.RUnlock()
	d := IngressDemand{Channels: make(map[string]int, 3)}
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
		d.Channels[b.Channel]++
		considerExpiry(b.ExpiresAt)
		considerExpiry(c.ExpiresAt)
	}
	return d
}

func (h *Host) IngressChanges() <-chan struct{} { return h.grants.ingressChanges }

// The coalesced signal makes the ingress owner read the authoritative grants
// after their commit, without blocking authorization under the store lock.
func (s *grantStore) signalIngressLocked() {
	select {
	case s.ingressChanges <- struct{}{}:
	default:
	}
}
