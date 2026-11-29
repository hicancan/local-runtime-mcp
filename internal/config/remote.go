package config

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
)

const (
	RemoteOAuth  = "oauth"
	RemoteBearer = "bearer"
	RemoteOpenAI = "openai"
	PublicBearer = "remote-bearer"
)

type RemoteCaller struct {
	ID          string `yaml:"id" json:"id"`
	Label       string `yaml:"label,omitempty" json:"label,omitempty"`
	Disabled    bool   `yaml:"disabled,omitempty" json:"disabled,omitempty"`
	RemoteGrant `yaml:",inline"`
}

// RemoteBinding maps a verified credential or provider endpoint to one caller.
// Transport settings and caller permissions have independent lifetimes.
type RemoteBinding struct {
	ID               string `yaml:"id" json:"id"`
	CallerID         string `yaml:"caller_id" json:"caller_id"`
	Kind             string `yaml:"kind" json:"kind"`
	Channel          string `yaml:"channel" json:"channel"`
	Subject          string `yaml:"subject" json:"subject"`
	Disabled         bool   `yaml:"disabled,omitempty" json:"disabled,omitempty"`
	ExpiresAt        int64  `yaml:"expires_at,omitempty" json:"expires_at,omitempty"`
	ValidAfter       int64  `yaml:"valid_after,omitempty" json:"-"` // OAuth grant family issuance time, Unix nanoseconds.
	CredentialDigest string `yaml:"credential_sha256,omitempty" json:"-"`
	EffectiveDigest  string `yaml:"-" json:"-"`
}

func RemoteTokenDigest(token string) string {
	if token == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (b RemoteBinding) Digest() string {
	if b.EffectiveDigest != "" {
		return b.EffectiveDigest
	}
	return strings.ToLower(b.CredentialDigest)
}

func ValidRemoteToken(token string) bool {
	return len(token) >= 32 && !strings.ContainsAny(token, " \t\r\n")
}

func (g RemoteGrant) EffectiveMode() string {
	if g.Mode != "" {
		return g.Mode
	}
	if g.ReadOnly {
		return "read_only"
	}
	if len(g.Tools) > 0 {
		return "workflows"
	}
	return "full"
}

func (cfg *Config) RemoteChannel() string {
	if cfg.HTTP.PublicHost != "" && cfg.Cloudflare.TunnelToken != "" {
		return "cloudflare"
	}
	return "http"
}

// RegisterRemoteBinding creates a separate caller for a new authentication
// identity. Explicit grouping happens later through the caller catalog.
func (r *RemoteGrants) RegisterRemoteBinding(id, label string, policy RemoteGrant, binding RemoteBinding) {
	base := id
	if !ValidClientID(id) {
		base = binding.Kind
	}
	id = base
	for i := 2; slices.ContainsFunc(r.Callers, func(c RemoteCaller) bool { return c.ID == id }); i++ {
		id = strings.TrimRight(base[:min(55, len(base))], "-_") + "-" + strconv.Itoa(i)
	}
	policy.Mode = policy.EffectiveMode()
	binding.ID = binding.Kind + ":" + binding.Subject
	binding.CallerID = id
	r.Callers = append(r.Callers, RemoteCaller{ID: id, Label: label, RemoteGrant: policy})
	r.Bindings = append(r.Bindings, binding)
}

// NormalizeRemoteGrants converts an existing installation's separate HTTP,
// OpenAI and named bearer policies without merging identities or broadening
// their permissions. The legacy schema did not persist an enabled route.
// Saving after conversion writes inactive bindings for the operator to enable.
func (cfg *Config) NormalizeRemoteGrants() {
	remote := &cfg.Grants.Remote
	if remote.Schema != 0 || len(remote.Callers) != 0 || len(remote.Bindings) != 0 {
		remote.Schema = 1
		remote.OpenAI, remote.HTTP, remote.Tokens = RemoteGrant{}, RemoteGrant{}, nil
		for i := range remote.Callers {
			c := &remote.Callers[i]
			if c.Mode == "" {
				c.Mode = "workflows"
				if c.ReadOnly {
					c.Mode = "read_only"
				}
			}
		}
		return
	}
	channel := cfg.RemoteChannel()
	next := RemoteGrants{Schema: 1}
	if cfg.OpenAI.TunnelID != "" || cfg.OpenAI.APIKey != "" || remote.OpenAI.ReadOnly || len(remote.OpenAI.Tools) > 0 || remote.OpenAI.Mode != "" {
		next.RegisterRemoteBinding("openai", "OpenAI Tunnel", remote.OpenAI, RemoteBinding{Kind: RemoteOpenAI, Channel: "openai", Subject: "openai", Disabled: true})
	}
	if cfg.HTTP.Auth == "oauth" {
		for _, client := range cfg.HTTP.OAuth.Clients {
			next.RegisterRemoteBinding(strings.ToLower(client.ID), client.ID, remote.HTTP, RemoteBinding{Kind: RemoteOAuth, Channel: channel, Subject: client.ID, Disabled: true})
		}
	} else if cfg.HTTP.BearerToken != "" {
		next.RegisterRemoteBinding("http", "HTTP bearer", remote.HTTP, RemoteBinding{Kind: RemoteBearer, Channel: channel, Subject: PublicBearer, Disabled: true})
	}
	for _, token := range remote.Tokens {
		// The old gateway policy and token policy were both enforced.
		gateway, policy := remote.HTTP, RemoteGrant{ReadOnly: token.ReadOnly, Tools: token.Tools}
		if len(gateway.Tools) > 0 || gateway.Mode == "workflows" {
			if len(policy.Tools) > 0 {
				policy.Tools = slices.DeleteFunc(slices.Clone(policy.Tools), func(name string) bool { return !slices.Contains(gateway.Tools, name) })
			} else {
				policy.Tools = slices.Clone(gateway.Tools)
			}
			policy.Mode = "workflows"
		}
		policy.ReadOnly = policy.ReadOnly || gateway.ReadOnly || gateway.Mode == "read_only"
		digest := ""
		if ValidRemoteToken(token.Token) {
			digest = RemoteTokenDigest(token.Token)
		}
		next.RegisterRemoteBinding(token.ID, token.ID, policy, RemoteBinding{
			Kind: RemoteBearer, Channel: channel, Subject: token.ID, CredentialDigest: digest,
			Disabled: true, ExpiresAt: token.ExpiresAt,
		})
	}
	*remote = next
}
