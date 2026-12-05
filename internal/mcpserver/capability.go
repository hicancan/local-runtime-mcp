package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/hicancan/local-runtime-mcp/internal/audit"
	"github.com/hicancan/local-runtime-mcp/internal/browser"
	"github.com/hicancan/local-runtime-mcp/internal/capability"
	"github.com/hicancan/local-runtime-mcp/internal/jsrt"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const capabilityDefaultYieldMS = 45_000

func addCapabilityTool(m *Managed, server *mcp.Server, registry *capability.Registry, definition capability.Definition) {
	annotations := definition.Annotations
	registered := tool(definition.Name, definition.Title, definition.Description,
		annotations.ReadOnlyHint, annotations.DestructiveHint, annotations.IdempotentHint, annotations.OpenWorldHint)

	if definition.IsTabScoped() {
		registered.InputSchema = capabilityInputSchema(definition.InputSchema)
		registered.OutputSchema = definition.OutputSchema
		server.AddTool(registered, func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var input struct {
				BrowserID string         `json:"browser_id"`
				TabID     string         `json:"tab_id"`
				Arguments map[string]any `json:"arguments"`
			}
			decoder := json.NewDecoder(strings.NewReader(string(request.Params.Arguments)))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&input); err != nil || input.Arguments == nil {
				return capabilityFailure(errors.New("tab-scoped capability input requires browser_id, tab_id and arguments")), nil
			}
			sid, _, _, _, _ := resolveCaller(ctx, m, request.Session, m.wire, "")
			if meta := audit.CallMetaFromContext(ctx); meta.Remote {
				ctx = browser.WithScope(ctx, meta.Browser)
			}
			res, err := registry.Invoke(ctx, capability.CallOptions{
				Name:            definition.Name,
				Input:           input.Arguments,
				BrowserID:       input.BrowserID,
				TabID:           input.TabID,
				SessionID:       jsrt.CallerSessionID(audit.CallMetaFromContext(ctx).CallerID, sid),
				ReadOnly:        m.isReadOnlyCall(ctx),
				AllowLocalOnly:  m.localApps,
				Runner:          m.runtime,
				RemoteBrowser:   audit.CallMetaFromContext(ctx).Remote,
				BrowserProfiles: audit.CallMetaFromContext(ctx).Browser,
			})
			if err != nil {
				return capabilityFailure(err), nil
			}
			return capabilityRunResult(res), nil
		})
		return
	}

	// Non-tab reusable run capability: takes its inputSchema directly and supports async yield -> wait(cell_id).
	registered.InputSchema = definition.InputSchema
	server.AddTool(registered, func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := map[string]any{}
		if len(request.Params.Arguments) > 0 {
			if err := json.Unmarshal(request.Params.Arguments, &args); err != nil || args == nil {
				return capabilityFailure(errors.New("capability arguments must be a JSON object")), nil
			}
		}
		sid, _, _, _, _ := resolveCaller(ctx, m, request.Session, m.wire, "")
		res, err := registry.Invoke(ctx, capability.CallOptions{
			Name:            definition.Name,
			Input:           args,
			SessionID:       jsrt.CallerSessionID(audit.CallMetaFromContext(ctx).CallerID, sid),
			YieldMS:         capabilityDefaultYieldMS,
			ReadOnly:        m.isReadOnlyCall(ctx),
			AllowLocalOnly:  m.localApps,
			Runner:          m.runtime,
			RemoteBrowser:   audit.CallMetaFromContext(ctx).Remote,
			BrowserProfiles: audit.CallMetaFromContext(ctx).Browser,
		})
		if err != nil {
			return capabilityFailure(err), nil
		}
		return capabilityRunResult(res), nil
	})
}

func capabilityRunResult(res capability.RunResult) *mcp.CallToolResult {
	switch res.Status {
	case "running":
		payload, _ := json.Marshal(map[string]any{
			"cell_id":     res.CellID,
			"status":      "running",
			"title":       res.Title,
			"output":      res.Output,
			"duration_ms": res.DurationMS,
			"hint":        "Call wait({ cell_id }) to await completion or cancel.",
		})
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(payload)}}}
	case "error", "canceled":
		msg := res.Error
		if msg == "" {
			msg = "capability execution " + res.Status
		}
		return capabilityFailure(errors.New(msg))
	default:
		var content []mcp.Content
		for _, img := range res.Images {
			if len(img.Data) > 0 && img.MIMEType != "" {
				content = append(content, &mcp.ImageContent{Data: img.Data, MIMEType: img.MIMEType})
			}
		}
		text, err := json.Marshal(res.Value)
		if err != nil {
			return capabilityFailure(errors.New("capability result is not JSON"))
		}
		content = append(content, &mcp.TextContent{Text: string(text)})
		return &mcp.CallToolResult{StructuredContent: res.Value, Content: content}
	}
}

func capabilityFailure(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
}

func capabilityInputSchema(raw json.RawMessage) map[string]any {
	var arguments map[string]any
	_ = json.Unmarshal(raw, &arguments)
	prefixSchemaRefs(arguments)
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"browser_id": map[string]any{"type": "string", "minLength": 1, "description": "Browser instance ID from browser.status() (e.g. edge or chrome)"},
			"tab_id":     map[string]any{"type": "string", "minLength": 1, "description": "Opaque tab ID from browser.tabs() or browser.open()"},
			"arguments":  arguments,
		},
		"required":             []string{"browser_id", "tab_id", "arguments"},
		"additionalProperties": false,
	}
}

func prefixSchemaRefs(value any) {
	schema, ok := value.(map[string]any)
	if !ok {
		return
	}
	if id, _ := schema["$id"].(string); id != "" {
		return
	}
	for _, keyword := range []string{"$ref", "$dynamicRef"} {
		if ref, ok := schema[keyword].(string); ok && (ref == "#" || strings.HasPrefix(ref, "#/")) {
			schema[keyword] = "#/properties/arguments" + strings.TrimPrefix(ref, "#")
		}
	}
	for _, keyword := range []string{"properties", "patternProperties", "$defs", "definitions", "dependentSchemas"} {
		if children, ok := schema[keyword].(map[string]any); ok {
			for _, child := range children {
				prefixSchemaRefs(child)
			}
		}
	}
	for _, keyword := range []string{"additionalProperties", "unevaluatedProperties", "propertyNames", "items", "contains", "unevaluatedItems", "not", "if", "then", "else", "contentSchema"} {
		prefixSchemaRefs(schema[keyword])
	}
	for _, keyword := range []string{"allOf", "anyOf", "oneOf", "prefixItems"} {
		if children, ok := schema[keyword].([]any); ok {
			for _, child := range children {
				prefixSchemaRefs(child)
			}
		}
	}
}
