package runtimehost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"time"

	"github.com/hicancan/local-runtime-mcp/internal/audit"
	"github.com/hicancan/local-runtime-mcp/internal/browser"
	"github.com/hicancan/local-runtime-mcp/internal/capability"
	"github.com/hicancan/local-runtime-mcp/internal/config"
)

func validateCapabilities(cfg *config.Config, registry *capability.Registry) error {
	for _, g := range cfg.Grants.Web {
		for name, target := range g.Capabilities {
			if d, ok := registry.Get(name); ok && !d.Disabled && !allowsTarget(d, target) {
				return errors.New("web grant workflow does not allow its target origin")
			}
		}
	}
	for _, c := range cfg.Grants.Clients {
		for name, target := range c.Capabilities {
			if d, ok := registry.Get(name); ok && !d.Disabled && (!localClientWorkflow(d) || !allowsTarget(d, target)) {
				return errors.New("local client grant requires a read-only tab workflow on an allowed target origin")
			}
		}
	}
	return nil
}

func allowsTarget(d capability.Definition, target string) bool {
	if !d.IsTabScoped() {
		return false
	}
	u, err := url.Parse(target)
	if err != nil {
		return false
	}
	for _, origin := range d.Origins {
		if origin == u.Scheme+"://"+u.Host {
			return true
		}
	}
	return false
}

type capabilityRequest struct {
	Name  string         `json:"name"`
	Input map[string]any `json:"input"`
}

func webHandler(grants *grantStore, registry *capability.Registry, store *audit.Store) browser.WebHandler {
	return func(ctx context.Context, source browser.WebSource, request browser.WebRequest, _ func(browser.WebEvent) error) (any, error) {
		grant, ok := grants.get(source.Origin)
		if !ok || !grant.Use {
			return nil, errors.New("this website has no local runtime grant")
		}
		if grant.ExpiresAt > 0 && time.Now().Unix() >= grant.ExpiresAt {
			return nil, errors.New("this website grant has expired")
		}
		mode, _ := webModeAndWorkflows(grant)
		switch request.Method {
		case "capabilities.list":
			result := []capability.Definition{}
			for _, d := range registry.List() {
				if _, ok := webToolTarget(grant, mode, d, false); ok {
					result = append(result, d)
				}
			}
			for _, d := range grants.machine.list() {
				if _, ok := webToolTarget(grant, mode, d, true); ok {
					result = append(result, d)
				}
			}
			return result, nil
		case "capabilities.invoke":
			var p capabilityRequest
			if decodeWeb(request.Params, &p) != nil || p.Input == nil {
				return nil, errors.New("invalid capability input")
			}
			rawInput, _ := json.Marshal(p.Input)
			start := time.Now()
			def, hasDef := registry.Get(p.Name)
			builtin, isBuiltIn := grants.machine.find(p.Name)
			if isBuiltIn {
				def = builtin
			} else if !hasDef {
				return nil, errors.New("this workflow is not granted to this website")
			}
			target, allowed := webToolTarget(grant, mode, def, isBuiltIn)
			if !allowed {
				return nil, errors.New("this workflow is not granted to this website")
			}
			if target == "" {
				evID, sid := store.StartTool(audit.StartToolInput{
					SessionID:  "web:" + source.Origin,
					AgentID:    source.Origin,
					ClientName: source.Origin,
					Wire:       "web",
					ToolName:   p.Name,
					RawArgs:    rawInput,
				})
				var (
					res any
					err error
				)
				if isBuiltIn {
					res, err = grants.machine.call(ctx, p.Name, p.Input)
				} else {
					runRes, invErr := registry.Invoke(ctx, capability.CallOptions{
						Name:           p.Name,
						Input:          p.Input,
						SessionID:      "web:" + source.Origin,
						ReadOnly:       mode == "read_only",
						AllowLocalOnly: false,
					})
					if invErr != nil {
						err = invErr
					} else if runRes.Status != "done" {
						if runRes.Error != "" {
							err = errors.New(runRes.Error)
						} else {
							err = errors.New("workflow did not complete synchronously")
						}
					} else {
						res = runRes.Value
					}
				}
				dur := time.Since(start).Milliseconds()
				if err != nil {
					store.FinishTool(evID, sid, audit.FinishToolInput{Status: "error", ErrorText: err.Error(), DurationMS: dur})
				} else {
					store.FinishTool(evID, sid, audit.FinishToolInput{Status: "ok", Result: res, DurationMS: dur})
				}
				return res, err
			}
			evID, sid := store.StartTool(audit.StartToolInput{
				SessionID:  "web:" + source.Origin,
				AgentID:    source.Origin,
				ClientName: source.Origin,
				Wire:       "web",
				ToolName:   p.Name,
				RawArgs:    rawInput,
			})
			result, err := registry.CallBound(ctx, p.Name, source.BrowserID, target, p.Input)
			dur := time.Since(start).Milliseconds()
			if err != nil {
				store.FinishTool(evID, sid, audit.FinishToolInput{Status: "error", ErrorText: err.Error(), DurationMS: dur})
				if errors.Is(err, capability.ErrTargetMissing) || errors.Is(err, capability.ErrTargetAmbiguous) || errors.Is(err, capability.ErrBrowserTabs) || errors.Is(err, capability.ErrInvalidInput) {
					return nil, err
				}
				return nil, errors.New("capability execution failed; no request was replayed")
			}
			store.FinishTool(evID, sid, audit.FinishToolInput{Status: "ok", Result: result, DurationMS: dur})
			return result, nil
		default:
			return nil, errors.New("unsupported local runtime operation")
		}
	}
}

// A definition is advertised only when this exact invocation route is allowed.
// A tab workflow must have a usable target. Other capabilities run locally.
func webToolTarget(grant config.WebGrant, mode string, def capability.Definition, builtin bool) (string, bool) {
	if builtin {
		if mode == "read_only" {
			return "", def.Name == "wait" || (def.Annotations.ReadOnlyHint && !def.Annotations.DestructiveHint && contains(grant.Tools, def.Name))
		}
		return "", mode == "full" || contains(grant.Tools, def.Name)
	}
	if def.IsLocalOnly() || (mode == "read_only" && (!def.Annotations.ReadOnlyHint || def.Annotations.DestructiveHint)) {
		return "", false
	}
	implicit := mode == "full" || mode == "read_only"
	if !def.IsTabScoped() {
		return "", implicit || contains(grant.Tools, def.Name)
	}
	if target := grant.Capabilities[def.Name]; target != "" {
		return target, allowsTarget(def, target)
	}
	if implicit && len(def.Origins) > 0 {
		return def.Origins[0] + "/", true
	}
	return "", false
}

func decodeWeb(data []byte, target any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("expected one request")
	}
	return nil
}

func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
