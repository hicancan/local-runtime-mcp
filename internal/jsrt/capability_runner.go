package jsrt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/dop251/goja"
	"github.com/hicancan/local-runtime-mcp/internal/browser"
	"github.com/hicancan/local-runtime-mcp/internal/capability"
)

type scopePolicy struct {
	scopes     map[string]bool
	origins    []string
	programs   []string
	readOnly   bool
	boundTabID string
	browserID  string
	targetURL  string
}

func newScopePolicy(req capability.RunRequest) *scopePolicy {
	scopes := make(map[string]bool, len(req.Scopes))
	for _, s := range req.Scopes {
		scopes[s] = true
	}
	return &scopePolicy{
		scopes:     scopes,
		origins:    append([]string(nil), req.Origins...),
		programs:   append([]string(nil), req.Programs...),
		readOnly:   req.ReadOnly,
		boundTabID: req.TabID,
		browserID:  req.BrowserID,
		targetURL:  req.TargetURL,
	}
}

func (p *scopePolicy) has(scope string) bool {
	return p != nil && p.scopes[scope]
}

func (p *scopePolicy) allowsOrigin(origin string) bool {
	if p == nil || len(p.origins) == 0 {
		return true
	}
	for _, allowed := range p.origins {
		if allowed == origin {
			return true
		}
	}
	return false
}

func (p *scopePolicy) allowsURL(raw string) error {
	if p == nil || len(p.origins) == 0 {
		return nil
	}
	trimmed := strings.TrimSpace(raw)
	if strings.EqualFold(trimmed, "about:blank") {
		return nil
	}
	origin, err := capability.OriginOf(trimmed)
	if err != nil || !p.allowsOrigin(origin) {
		return fmt.Errorf("capability origin policy forbids URL %q", raw)
	}
	return nil
}

func (p *scopePolicy) allowsProgram(program string, usedShell bool) error {
	if p == nil || len(p.programs) == 0 {
		return nil
	}
	if usedShell {
		return errors.New("capability programs allowlist forbids shell cmd execution; pass explicit program and args")
	}
	cleanTarget := filepath.Clean(strings.TrimSpace(program))
	for _, allowed := range p.programs {
		cleanAllowed := filepath.Clean(strings.TrimSpace(allowed))
		if runtime.GOOS == "windows" {
			if strings.EqualFold(cleanTarget, cleanAllowed) {
				return nil
			}
		} else if cleanTarget == cleanAllowed {
			return nil
		}
	}
	return fmt.Errorf("capability programs allowlist forbids executable %q", program)
}

func (p *scopePolicy) guardPageEval(script string) string {
	if p == nil || (len(p.origins) == 0 && p.targetURL == "") {
		return script
	}
	originsJSON, _ := json.Marshal(p.origins)
	targetJSON, _ := json.Marshal(p.targetURL)
	return fmt.Sprintf(
		`(async () => { const __origins = %s; const __target = %s; if (__origins.length > 0 && !__origins.includes(location.origin)) throw new Error('capability target origin changed: ' + location.origin); if (__target && location.href !== __target) throw new Error('capability target changed'); return await (%s); })()`,
		originsJSON, targetJSON, script,
	)
}

// RunCapability executes one saved workflow inside an isolated,
// scope-restricted jsrt VM with outputSchema validation and optional async yield.
func (e *Engine) RunCapability(ctx context.Context, req capability.RunRequest) (capability.RunResult, error) {
	if e == nil {
		return capability.RunResult{}, errors.New("runtime engine is unavailable")
	}
	e.mu.Lock()
	closed := e.closed
	e.mu.Unlock()
	if closed {
		return capability.RunResult{}, errors.New("runtime engine is closed")
	}

	title := req.Title
	if title == "" {
		title = req.Name
	}
	cell := newCellRun(e.ctx, RunOptions{
		SessionID:       req.SessionID,
		Title:           title,
		DoneTitle:       title,
		ReadOnly:        req.ReadOnly,
		RemoteBrowser:   req.RemoteBrowser,
		BrowserProfiles: req.BrowserProfiles,
	})
	capSessionID := "cap:" + cell.id
	policy := newScopePolicy(req)
	vm := newScopedSessionVM(e.ctx, capSessionID, e.deps, e, policy)

	e.mu.Lock()
	e.cells[cell.id] = &cellEntry{cell: cell, vm: vm}
	e.mu.Unlock()

	go func() {
		<-cell.done
		vm.close()
		if policy.has("browser") && e.deps.Browser != nil {
			cleanCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = e.deps.Browser.CleanupSessionTabs(cleanCtx, capSessionID)
			cancel()
		}
	}()

	if err := vm.startCapabilityCell(cell, req); err != nil {
		cell.finish("error", nil, err.Error())
		return cellToRunResult(cell.snapshot(false)), nil
	}

	if req.YieldMS > 0 {
		yieldMS := req.YieldMS
		if yieldMS > maxYieldMS {
			yieldMS = maxYieldMS
		}
		timer := time.NewTimer(time.Duration(yieldMS) * time.Millisecond)
		defer timer.Stop()
		select {
		case <-cell.done:
			return cellToRunResult(cell.snapshot(false)), nil
		case <-timer.C:
			return cellToRunResult(cell.snapshot(true)), nil
		case <-ctx.Done():
			cell.finish("canceled", nil, ctx.Err().Error())
			return cellToRunResult(cell.snapshot(false)), ctx.Err()
		}
	}

	select {
	case <-cell.done:
		return cellToRunResult(cell.snapshot(false)), nil
	case <-ctx.Done():
		cell.finish("canceled", nil, ctx.Err().Error())
		return cellToRunResult(cell.snapshot(false)), ctx.Err()
	}
}

func (v *sessionVM) startCapabilityCell(cell *cellRun, req capability.RunRequest) error {
	compiled, err := capability.CompileScript(req.Name, req.Script)
	if err != nil {
		return fmt.Errorf("capability JavaScript syntax error: %w", err)
	}

	v.mu.Lock()
	if v.closed {
		v.mu.Unlock()
		return errors.New("capability VM is closed")
	}
	v.activeCells++
	v.lastUsed = time.Now()
	v.mu.Unlock()

	ok := v.post(func() {
		prev := v.activeCell
		v.activeCell = cell
		v.mu.Lock()
		v.runningCell = cell
		v.mu.Unlock()
		defer func() {
			v.activeCell = prev
			v.mu.Lock()
			if v.runningCell == cell {
				v.runningCell = nil
			}
			v.mu.Unlock()
			v.vm.ClearInterrupt()
		}()

		ctxObj := v.vm.NewObject()
		if v.policy.has("tab") {
			tabHandle := v.makeTabHandle(browser.Tab{
				ID:        req.TabID,
				BrowserID: req.BrowserID,
				URL:       req.TargetURL,
			})
			_ = ctxObj.Set("tab", tabHandle)
			_ = v.vm.Set("tab", tabHandle)
		}

		val, runErr := v.vm.RunProgram(compiled)
		if runErr != nil {
			cell.finish("error", nil, runErr.Error())
			return
		}
		fn, callable := goja.AssertFunction(val)
		if !callable {
			cell.finish("error", nil, "capability implementation must be a function")
			return
		}

		res, callErr := fn(goja.Undefined(), v.vm.ToValue(req.Input), ctxObj)
		if callErr != nil {
			if cell.ctx.Err() != nil {
				cell.finish("canceled", nil, "terminated by caller")
			} else {
				cell.finish("error", nil, callErr.Error())
			}
			return
		}

		finishWithValidation := func(raw any) {
			if req.ValidateOutput != nil {
				validated, valErr := req.ValidateOutput(raw)
				if valErr != nil {
					cell.finish("error", nil, valErr.Error())
					return
				}
				cell.finish("done", validated, "")
				return
			}
			cell.finish("done", raw, "")
		}

		if obj := res.ToObject(v.vm); obj != nil {
			if thenVal := obj.Get("then"); thenVal != nil {
				if thenFn, ok := goja.AssertFunction(thenVal); ok {
					onFulfilled := v.vm.ToValue(func(fc goja.FunctionCall) goja.Value {
						var out any
						if len(fc.Arguments) > 0 && !goja.IsUndefined(fc.Arguments[0]) {
							out = safeExportValue(fc.Arguments[0])
						}
						finishWithValidation(out)
						return goja.Undefined()
					})
					onRejected := v.vm.ToValue(func(fc goja.FunctionCall) goja.Value {
						msg := "unhandled promise rejection"
						if len(fc.Arguments) > 0 && !goja.IsUndefined(fc.Arguments[0]) {
							msg = fc.Arguments[0].String()
						}
						cell.finish("error", nil, msg)
						return goja.Undefined()
					})
					_, _ = thenFn(obj, onFulfilled, onRejected)
					return
				}
			}
		}
		finishWithValidation(safeExportValue(res))
	})
	if !ok {
		return errors.New("capability VM is closed")
	}
	return nil
}

func cellToRunResult(res CellResult) capability.RunResult {
	out := capability.RunResult{
		CellID:     res.CellID,
		Status:     res.Status,
		Title:      res.Title,
		Output:     res.Output,
		Error:      res.Error,
		DurationMS: res.DurationMS,
	}
	if m, ok := res.Value.(map[string]any); ok {
		out.Value = m
	}
	for _, im := range res.Images {
		out.Images = append(out.Images, capability.RunImage{
			Data:     im.Data,
			MIMEType: im.MIMEType,
			Label:    im.Label,
			Width:    im.Width,
			Height:   im.Height,
		})
	}
	return out
}
