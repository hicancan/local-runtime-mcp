package runtimehost

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hicancan/local-runtime-mcp/internal/config"
	"github.com/hicancan/local-runtime-mcp/internal/transport"
)

type AddRemoteCaller struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type AddRemoteBinding struct {
	CallerID string `json:"caller_id"`
	Kind     string `json:"kind"`
	Subject  string `json:"subject,omitempty"`
	Channel  string `json:"channel,omitempty"`
}

func grantState(disabled bool, expiry, now int64) string {
	if disabled {
		return "stopped"
	}
	if expiry > 0 && now >= expiry {
		return "expired"
	}
	return "active"
}

func cloneRemoteGrants(r config.RemoteGrants) config.RemoteGrants {
	r.Callers = slices.Clone(r.Callers)
	for i := range r.Callers {
		r.Callers[i].Tools = slices.Clone(r.Callers[i].Tools)
	}
	r.Bindings = slices.Clone(r.Bindings)
	return r
}

func persistedRemoteGrants(r config.RemoteGrants) config.RemoteGrants {
	r = cloneRemoteGrants(r)
	for i := range r.Bindings {
		r.Bindings[i].EffectiveDigest = ""
	}
	return r
}

func callerIndex(r config.RemoteGrants, id string) int {
	return slices.IndexFunc(r.Callers, func(c config.RemoteCaller) bool { return c.ID == id })
}

func bindingIndex(r config.RemoteGrants, id string) int {
	return slices.IndexFunc(r.Bindings, func(b config.RemoteBinding) bool { return b.ID == id })
}

func (s *grantStore) saveRemoteLocked(next config.RemoteGrants) error {
	if s.path != "" {
		raw, err := config.Load(s.path)
		if err != nil {
			return err
		}
		raw.Grants.Remote = persistedRemoteGrants(next)
		if _, err := config.Save(s.path, raw); err != nil {
			return fmt.Errorf("save remote callers: %w", err)
		}
	}
	s.remote = next
	return nil
}

func (s *grantStore) addRemoteCaller(req AddRemoteCaller) error {
	req.ID, req.Label = strings.TrimSpace(req.ID), strings.TrimSpace(req.Label)
	if !config.ValidClientID(req.ID) || len(req.Label) > 200 {
		return errors.New("caller requires a lowercase identifier and a label of at most 200 bytes")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if callerIndex(s.remote, req.ID) >= 0 {
		return fmt.Errorf("caller %q already exists", req.ID)
	}
	next := cloneRemoteGrants(s.remote)
	next.Callers = append(next.Callers, config.RemoteCaller{
		ID: req.ID, Label: req.Label, RemoteGrant: config.RemoteGrant{Mode: "workflows"},
	})
	if err := s.saveRemoteLocked(next); err != nil {
		return err
	}
	s.audit.RecordSystem("access", "Added remote caller "+req.ID, nil)
	return nil
}

func (s *grantStore) addRemoteBinding(req AddRemoteBinding) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if callerIndex(s.remote, req.CallerID) < 0 {
		return "", fmt.Errorf("caller %q does not exist", req.CallerID)
	}
	b := config.RemoteBinding{CallerID: req.CallerID, Kind: req.Kind, Channel: req.Channel, Subject: strings.TrimSpace(req.Subject)}
	token := ""
	switch b.Kind {
	case config.RemoteOpenAI:
		if (b.Channel != "" && b.Channel != "openai") || (b.Subject != "" && b.Subject != "openai") {
			return "", errors.New("OpenAI binding requires the OpenAI tunnel endpoint")
		}
		b.Channel, b.Subject = "openai", "openai"
	case config.RemoteOAuth:
		if _, exists := s.oauthClients[b.Subject]; !exists {
			return "", fmt.Errorf("OAuth client %q has not been registered", b.Subject)
		}
		b.ValidAfter = time.Now().UnixNano()
	case config.RemoteBearer:
		if b.Subject == "" {
			for i := 1; ; i++ {
				b.Subject = strings.TrimRight(req.CallerID[:min(55, len(req.CallerID))], "-_") + "-" + strconv.Itoa(i)
				if bindingIndex(s.remote, b.Kind+":"+b.Subject) < 0 {
					break
				}
			}
		}
		if !config.ValidClientID(b.Subject) || b.Subject == config.PublicBearer {
			return "", errors.New("bearer binding requires an available lowercase token identifier")
		}
		key := make([]byte, 32)
		rand.Read(key)
		token = "lrmcp_" + base64.RawURLEncoding.EncodeToString(key)
		b.CredentialDigest = config.RemoteTokenDigest(token)
	default:
		return "", errors.New("binding kind must be bearer, oauth, or openai")
	}
	if b.Kind != config.RemoteOpenAI {
		if b.Channel == "" {
			b.Channel = s.httpChannel
		}
		if b.Channel != s.httpChannel {
			return "", fmt.Errorf("binding requires the configured %s HTTP ingress", s.httpChannel)
		}
	}
	b.ID = b.Kind + ":" + b.Subject
	if bindingIndex(s.remote, b.ID) >= 0 {
		return "", fmt.Errorf("binding %q already exists", b.ID)
	}
	next := cloneRemoteGrants(s.remote)
	next.Bindings = append(next.Bindings, b)
	if err := s.saveRemoteLocked(next); err != nil {
		return "", err
	}
	s.audit.RecordSystem("access", "Added remote binding "+b.ID, nil)
	return token, nil
}

func (s *grantStore) removeRemoteAccess(kind, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := cloneRemoteGrants(s.remote)
	switch kind {
	case "binding":
		idx := bindingIndex(next, id)
		if idx < 0 {
			return fmt.Errorf("binding %q does not exist", id)
		}
		next.Bindings = slices.Delete(next.Bindings, idx, idx+1)
	case "remote":
		idx := callerIndex(next, id)
		if idx < 0 {
			return fmt.Errorf("caller %q does not exist", id)
		}
		if slices.ContainsFunc(next.Bindings, func(b config.RemoteBinding) bool { return b.CallerID == id }) {
			return errors.New("remove or reassign the caller's bindings first")
		}
		next.Callers = slices.Delete(next.Callers, idx, idx+1)
	default:
		return errors.New("invalid remote access type")
	}
	if err := s.saveRemoteLocked(next); err != nil {
		return err
	}
	s.audit.RecordSystem("access", "Removed remote "+kind+" "+id, nil)
	return nil
}

func (s *grantStore) updateRemoteAccess(upd AccessUpdate) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := cloneRemoteGrants(s.remote)
	if upd.Kind == "binding" {
		idx := bindingIndex(next, upd.ID)
		if idx < 0 {
			return fmt.Errorf("binding %q does not exist", upd.ID)
		}
		if upd.Mode != "" || upd.SetFlows || upd.Label != nil {
			return errors.New("set permissions on the caller")
		}
		b := &next.Bindings[idx]
		if upd.CallerID != "" {
			if callerIndex(next, upd.CallerID) < 0 {
				return fmt.Errorf("caller %q does not exist", upd.CallerID)
			}
			b.CallerID = upd.CallerID
		}
		if upd.Enabled != nil {
			b.Disabled = !*upd.Enabled
		}
		b.ExpiresAt = computeExpiresAt(upd.TTLSeconds, b.ExpiresAt)
	} else {
		idx := callerIndex(next, upd.ID)
		if idx < 0 {
			return fmt.Errorf("caller %q does not exist", upd.ID)
		}
		c := &next.Callers[idx]
		if upd.Label != nil {
			label := strings.TrimSpace(*upd.Label)
			if len(label) > 200 {
				return errors.New("caller label must contain at most 200 bytes")
			}
			c.Label = label
		}
		if upd.Enabled != nil {
			c.Disabled = !*upd.Enabled
		}
		c.ExpiresAt = computeExpiresAt(upd.TTLSeconds, c.ExpiresAt)
		if upd.Mode != "" {
			c.Mode, c.ReadOnly = upd.Mode, false
		}
		if upd.SetFlows {
			c.Tools = slices.Clone(upd.Workflows)
			slices.Sort(c.Tools)
			c.Tools = slices.Compact(c.Tools)
		} else if upd.Mode != "" && upd.Mode != "workflows" {
			c.Tools = nil
		}
		if err := s.checkRemote(c.RemoteGrant); err != nil {
			return err
		}
	}
	if err := s.saveRemoteLocked(next); err != nil {
		return err
	}
	s.audit.RecordSystem("access", "Updated remote "+upd.Kind+" "+upd.ID, nil)
	return nil
}

func (s *grantStore) updateTunnel(upd AccessUpdate) error {
	if upd.Mode != "" || upd.SetFlows || upd.CallerID != "" || upd.Label != nil {
		return errors.New("set permissions on the caller, independently of the tunnel")
	}
	s.mu.RLock()
	ctrl := s.tunnels
	s.mu.RUnlock()
	if ctrl == nil {
		return errors.New("tunnel control is unavailable")
	}
	if upd.ID != "openai" && upd.ID != "cloudflare" && upd.ID != "http" {
		return fmt.Errorf("unknown tunnel %q", upd.ID)
	}
	ttl := time.Duration(0)
	if upd.TTLSeconds != nil {
		ttl = time.Duration(*upd.TTLSeconds) * time.Second
	}
	if upd.Enabled != nil {
		if *upd.Enabled {
			_, err := ctrl.Up(upd.ID, ttl)
			return err
		}
		_, err := ctrl.Down(upd.ID)
		return err
	}
	for _, st := range ctrl.Status() {
		if upd.TTLSeconds != nil && st.Name == upd.ID && st.State == "active" {
			_, err := ctrl.Up(upd.ID, ttl)
			return err
		}
	}
	return nil
}

func (s *grantStore) authorizeRemote(identity transport.RemoteIdentity) (transport.RemoteAuthorization, bool) {
	now := time.Now().Unix()
	s.mu.RLock()
	defer s.mu.RUnlock()
	credential := ""
	if identity.Kind == config.RemoteBearer {
		if len(identity.Subject) < 32 {
			return transport.RemoteAuthorization{}, false
		}
		credential = config.RemoteTokenDigest(identity.Subject)
	}
	for _, b := range s.remote.Bindings {
		if b.Kind != identity.Kind || b.Channel != identity.Channel {
			continue
		}
		if b.Kind == config.RemoteBearer {
			expected := b.Digest()
			if b.Subject == config.PublicBearer {
				expected = s.publicBearerDigest
			}
			if subtle.ConstantTimeCompare([]byte(expected), []byte(credential)) != 1 {
				continue
			}
		} else if b.Subject != identity.Subject || b.ValidAfter > 0 && (identity.IssuedAt.IsZero() || identity.IssuedAt.UnixNano() < b.ValidAfter) {
			continue
		}
		if grantState(b.Disabled, b.ExpiresAt, now) != "active" {
			return transport.RemoteAuthorization{}, false
		}
		idx := callerIndex(s.remote, b.CallerID)
		if idx < 0 {
			return transport.RemoteAuthorization{}, false
		}
		c := s.remote.Callers[idx]
		if grantState(c.Disabled, c.ExpiresAt, now) != "active" {
			return transport.RemoteAuthorization{}, false
		}
		return transport.RemoteAuthorization{
			CallerID: c.ID,
			ReadOnly: c.ReadOnly || c.Mode == "read_only",
			Policy:   remoteFilter(c.RemoteGrant),
		}, true
	}
	return transport.RemoteAuthorization{}, false
}
