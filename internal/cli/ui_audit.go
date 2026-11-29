package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hicancan/local-runtime-mcp/internal/audit"
	"github.com/hicancan/local-runtime-mcp/internal/config"
	"github.com/hicancan/local-runtime-mcp/internal/connection"
	"github.com/hicancan/local-runtime-mcp/internal/transport"
)

func uiCmd(ctx context.Context, args []string, stdout, stderr io.Writer, executable, configPath string) error {
	flags := flagSet("lrmcp ui", stderr)
	noOpen := flags.Bool("no-open", false, "print the one-time Studio launch URL without opening a browser")
	localFlags := addLocalFlags(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	var overrides config.Overrides
	localFlags.apply(&overrides)
	cfg, err := config.Resolve(configPath, overrides)
	if err != nil {
		return err
	}
	if _, err := connection.EnsureDaemon(ctx, executable, cfg, overrides); err != nil {
		return err
	}
	var resp struct {
		URL string `json:"url"`
	}
	if err := transport.AdminRequest(ctx, cfg.Local.Listen, cfg.Local.Token, http.MethodPost, "/admin/ui/bootstrap", nil, &resp); err != nil {
		return err
	}
	if resp.URL == "" {
		return errors.New("daemon returned an empty studio URL")
	}
	opened := false
	if !*noOpen {
		if err := openBrowserURL(resp.URL); err == nil {
			opened = true
		}
	}
	out := map[string]any{
		"opened":    opened,
		"studio":    "http://" + cfg.Local.Listen + "/ui/",
		"expires_s": 60,
	}
	if *noOpen || !opened {
		out["bootstrap_url"] = resp.URL
	}
	return writeJSON(stdout, out)
}

func openBrowserURL(target string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", target).Start()
	case "darwin":
		return exec.Command("open", target).Start()
	default:
		return exec.Command("xdg-open", target).Start()
	}
}

func auditCmd(ctx context.Context, args []string, stdout, stderr io.Writer, configPath string) error {
	if len(args) < 1 {
		return errors.New("audit requires list, events, show, search, tail, wait, export, or delete")
	}
	switch args[0] {
	case "list", "sessions":
		flags := flagSet("lrmcp audit list", stderr)
		limit := flags.Int("limit", 40, "maximum sessions to return")
		agentID := flags.String("agent", "", "filter by agent ID")
		assignee := flags.String("assignee", "", "filter by task assignee")
		parentID := flags.String("parent", "", "filter by parent session ID")
		status := flags.String("status", "", "filter by status")
		localFlags := addLocalFlags(flags)
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return fmt.Errorf("unexpected argument %q", flags.Arg(0))
		}
		var overrides config.Overrides
		localFlags.apply(&overrides)
		cfg, err := config.Resolve(configPath, overrides)
		if err != nil {
			return err
		}
		q := url.Values{}
		q.Set("limit", fmt.Sprintf("%d", *limit))
		if *agentID != "" {
			q.Set("agent_id", *agentID)
		}
		if *assignee != "" {
			q.Set("assignee", *assignee)
		}
		if *parentID != "" {
			q.Set("parent_id", *parentID)
		}
		if *status != "" {
			q.Set("status", *status)
		}
		var resp struct {
			Sessions []audit.Session `json:"sessions"`
		}
		if err := transport.AdminRequest(ctx, cfg.Local.Listen, cfg.Local.Token, http.MethodGet, "/admin/audit/sessions?"+q.Encode(), nil, &resp); err != nil {
			return err
		}
		return writeJSON(stdout, resp)

	case "events":
		flags := flagSet("lrmcp audit events", stderr)
		sessionID := flags.String("session", "", "filter by session ID")
		agentID := flags.String("agent", "", "filter by agent ID")
		wire := flags.String("wire", "", "filter by wire (local, cloudflare, openai, http, web)")
		limit := flags.Int("limit", 100, "maximum events to return")
		compact := flags.Bool("compact", false, "omit bulky args_json and result_json payloads")
		localFlags := addLocalFlags(flags)
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return fmt.Errorf("unexpected argument %q", flags.Arg(0))
		}
		var overrides config.Overrides
		localFlags.apply(&overrides)
		cfg, err := config.Resolve(configPath, overrides)
		if err != nil {
			return err
		}
		q := url.Values{}
		q.Set("limit", fmt.Sprintf("%d", *limit))
		if *sessionID != "" {
			q.Set("session_id", *sessionID)
		}
		if *agentID != "" {
			q.Set("agent_id", *agentID)
		}
		if *wire != "" {
			q.Set("wire", *wire)
		}
		if *compact {
			q.Set("compact", "1")
		}
		var resp struct {
			Events []audit.Event `json:"events"`
		}
		if err := transport.AdminRequest(ctx, cfg.Local.Listen, cfg.Local.Token, http.MethodGet, "/admin/audit/events?"+q.Encode(), nil, &resp); err != nil {
			return err
		}
		return writeJSON(stdout, resp)

	case "show":
		flags := flagSet("lrmcp audit show", stderr)
		localFlags := addLocalFlags(flags)
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 1 {
			return errors.New("audit show requires one integer event ID")
		}
		id, err := strconv.ParseInt(flags.Arg(0), 10, 64)
		if err != nil || id <= 0 {
			return fmt.Errorf("invalid event ID %q", flags.Arg(0))
		}
		var overrides config.Overrides
		localFlags.apply(&overrides)
		cfg, err := config.Resolve(configPath, overrides)
		if err != nil {
			return err
		}
		var resp struct {
			Event    audit.Event `json:"event"`
			BlobPath string      `json:"blob_path,omitempty"`
		}
		if err := transport.AdminRequest(ctx, cfg.Local.Listen, cfg.Local.Token, http.MethodGet, fmt.Sprintf("/admin/audit/events/%d", id), nil, &resp); err != nil {
			return err
		}
		return writeJSON(stdout, resp)

	case "search":
		flags := flagSet("lrmcp audit search", stderr)
		limit := flags.Int("limit", 40, "maximum matches to return")
		compact := flags.Bool("compact", false, "omit bulky args_json and result_json payloads")
		localFlags := addLocalFlags(flags)
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		query := strings.TrimSpace(strings.Join(flags.Args(), " "))
		if query == "" {
			return errors.New("audit search requires a query string")
		}
		var overrides config.Overrides
		localFlags.apply(&overrides)
		cfg, err := config.Resolve(configPath, overrides)
		if err != nil {
			return err
		}
		q := url.Values{}
		q.Set("q", query)
		q.Set("limit", fmt.Sprintf("%d", *limit))
		if *compact {
			q.Set("compact", "1")
		}
		var resp struct {
			Query  string        `json:"query"`
			Events []audit.Event `json:"events"`
		}
		if err := transport.AdminRequest(ctx, cfg.Local.Listen, cfg.Local.Token, http.MethodGet, "/admin/audit/search?"+q.Encode(), nil, &resp); err != nil {
			return err
		}
		return writeJSON(stdout, resp)

	case "tail":
		flags := flagSet("lrmcp audit tail", stderr)
		agentID := flags.String("agent", "", "only show events for this agent ID")
		sessionID := flags.String("session", "", "only show events for this session ID")
		localFlags := addLocalFlags(flags)
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return fmt.Errorf("unexpected argument %q", flags.Arg(0))
		}
		var overrides config.Overrides
		localFlags.apply(&overrides)
		cfg, err := config.Resolve(configPath, overrides)
		if err != nil {
			return err
		}
		resp, err := transport.AdminStream(ctx, cfg.Local.Listen, cfg.Local.Token, "/admin/audit/stream")
		if err != nil {
			return err
		}
		defer resp.Body.Close()

		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 0, 64<<10), 2<<20)
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			var pkt audit.LivePacket
			if json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &pkt) != nil || pkt.Event == nil {
				continue
			}
			ev := pkt.Event
			if *agentID != "" && ev.AgentID != *agentID {
				continue
			}
			if *sessionID != "" && ev.SessionID != *sessionID {
				continue
			}
			ts := time.UnixMilli(ev.CreatedAt).Format("15:04:05")
			fmt.Fprintf(stdout, "[%s] [%s/%s] %-8s %-20s %s\n", ts, ev.Wire, ev.AgentID, ev.Status, ev.ToolName, ev.Summary)
		}
		if err := scanner.Err(); err != nil && !errors.Is(err, context.Canceled) {
			return err
		}
		return nil

	case "wait":
		flags := flagSet("lrmcp audit wait", stderr)
		sessionID := flags.String("session", "", "wait for this exact session/task ID")
		agentID := flags.String("agent", "", "wait for any session belonging to this agent ID")
		assignee := flags.String("assignee", "", "wait for any task assigned to this agent ID")
		parentID := flags.String("parent", "", "wait for any child task under this parent session ID")
		until := flags.String("until", "waiting,done,error,closed", "comma-separated target statuses")
		afterEventID := flags.Int64("after-event-id", 0, "only match transitions after this event ID")
		onErrorInc := flags.Bool("on-error-increase", false, "also wake when error_count increases")
		timeout := flags.Duration("timeout", 0, "optional wait timeout (0 = wait indefinitely until matched)")
		localFlags := addLocalFlags(flags)
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return fmt.Errorf("unexpected argument %q", flags.Arg(0))
		}
		if *sessionID == "" && *agentID == "" && *assignee == "" && *parentID == "" {
			return errors.New("audit wait requires --session, --agent, --assignee, or --parent")
		}
		var overrides config.Overrides
		localFlags.apply(&overrides)
		cfg, err := config.Resolve(configPath, overrides)
		if err != nil {
			return err
		}
		q := url.Values{}
		if *sessionID != "" {
			q.Set("session_id", *sessionID)
		}
		if *agentID != "" {
			q.Set("agent_id", *agentID)
		}
		if *assignee != "" {
			q.Set("assignee", *assignee)
		}
		if *parentID != "" {
			q.Set("parent_id", *parentID)
		}
		if strings.TrimSpace(*until) != "" {
			q.Set("until", strings.TrimSpace(*until))
		}
		if *afterEventID > 0 {
			q.Set("after_event_id", strconv.FormatInt(*afterEventID, 10))
		}
		if *onErrorInc {
			q.Set("on_error_increase", "1")
		}
		if *timeout > 0 {
			q.Set("timeout_ms", strconv.FormatInt(timeout.Milliseconds(), 10))
		}
		resp, err := transport.AdminStream(ctx, cfg.Local.Listen, cfg.Local.Token, "/admin/audit/wait?"+q.Encode())
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		var out audit.WaitSessionResult
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			return fmt.Errorf("decode wait response: %w", err)
		}
		return writeJSON(stdout, out)

	case "export":
		flags := flagSet("lrmcp audit export", stderr)
		sessionID := flags.String("session", "", "export only one session ID")
		outputPath := flags.String("output", "", "write JSONL to file instead of stdout")
		localFlags := addLocalFlags(flags)
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return fmt.Errorf("unexpected argument %q", flags.Arg(0))
		}
		var overrides config.Overrides
		localFlags.apply(&overrides)
		cfg, err := config.Resolve(configPath, overrides)
		if err != nil {
			return err
		}
		path := "/admin/audit/export"
		if *sessionID != "" {
			path += "?session_id=" + url.QueryEscape(*sessionID)
		}
		resp, err := transport.AdminStream(ctx, cfg.Local.Listen, cfg.Local.Token, path)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		target := stdout
		if *outputPath != "" {
			f, err := os.Create(*outputPath)
			if err != nil {
				return err
			}
			defer f.Close()
			target = f
		}
		_, err = io.Copy(target, resp.Body)
		return err

	case "delete":
		flags := flagSet("lrmcp audit delete", stderr)
		var agents stringList
		flags.Var(&agents, "agent", "agent ID to delete permanently (repeatable)")
		var sessions stringList
		flags.Var(&sessions, "session", "session ID to delete permanently (repeatable)")
		vacuum := flags.Bool("vacuum", false, "compact SQLite database and truncate WAL after deletion")
		localFlags := addLocalFlags(flags)
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return fmt.Errorf("unexpected argument %q", flags.Arg(0))
		}
		if len(agents) == 0 && len(sessions) == 0 {
			return errors.New("audit delete requires at least one --agent or --session")
		}
		var overrides config.Overrides
		localFlags.apply(&overrides)
		cfg, err := config.Resolve(configPath, overrides)
		if err != nil {
			return err
		}
		req := audit.DeleteRequest{
			AgentIDs:   agents,
			SessionIDs: sessions,
			Vacuum:     *vacuum,
		}
		if cfg.Local.Token != "" && transport.ProbeLocal(ctx, cfg.Local.Listen, cfg.Local.Token) {
			var resp struct {
				Deleted audit.DeleteResult `json:"deleted"`
				Stats   audit.Stats        `json:"stats"`
			}
			if err := transport.AdminRequest(ctx, cfg.Local.Listen, cfg.Local.Token, http.MethodPost, "/admin/audit/delete", req, &resp); err != nil {
				return err
			}
			return writeJSON(stdout, map[string]any{"live": true, "deleted": resp.Deleted, "stats": resp.Stats})
		}
		baseDir := filepath.Dir(configPath)
		if cfg.Path != "" {
			baseDir = filepath.Dir(cfg.Path)
		}
		auditPath := filepath.Join(baseDir, "lrmcp-audit.db")
		if _, err := os.Stat(auditPath); errors.Is(err, os.ErrNotExist) {
			return writeJSON(stdout, map[string]any{"live": false, "deleted": audit.DeleteResult{}, "stats": audit.Stats{}})
		}
		store, err := audit.Open(auditPath)
		if err != nil {
			return err
		}
		deleted, delErr := store.Delete(req)
		stats, _ := store.Stats()
		closeErr := store.Close()
		if delErr != nil {
			return delErr
		}
		if closeErr != nil {
			return closeErr
		}
		return writeJSON(stdout, map[string]any{"live": false, "deleted": deleted, "stats": stats})

	default:
		return errors.New("audit requires list, events, show, search, tail, wait, export, or delete")
	}
}

func setupRemoteToken(args []string, stdout, stderr io.Writer, configPath string) error {
	flags := flagSet("lrmcp setup remote-token", stderr)
	id := flags.String("id", "", "named remote client ID")
	readOnly := flags.Bool("read-only", false, "initial caller restricted to read-only tools")
	full := flags.Bool("full", false, "initial caller can use the full remote surface")
	rotate := flags.Bool("rotate", false, "replace an existing bearer credential")
	var tools stringList
	flags.Var(&tools, "tool", "initial tool allowlist entry (repeatable)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if !config.ValidClientID(*id) || *id == config.PublicBearer {
		return errors.New("setup remote-token requires an available lowercase --id")
	}
	if *full && (*readOnly || len(tools) != 0) {
		return errors.New("incompatible remote-token options")
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	remote := &cfg.Grants.Remote
	idx := slices.IndexFunc(remote.Bindings, func(b config.RemoteBinding) bool { return b.ID == config.RemoteBearer+":"+*id })
	if idx >= 0 && !*rotate {
		return errors.New("binding already exists; use --rotate to replace its credential")
	}
	if idx < 0 && *rotate {
		return errors.New("remote token does not exist; remove --rotate to create it")
	}
	if *rotate && (*readOnly || *full || len(tools) != 0) {
		return errors.New("rotation preserves the caller's policy; change it through Studio or grant remote")
	}
	if value := os.Getenv(config.RemoteTokenEnvVar(*id)); value != "" {
		return errors.New("replace the configured environment credential at its source")
	}
	token, err := secret()
	if err != nil {
		return err
	}
	if idx < 0 {
		policy := config.RemoteGrant{Mode: "workflows", ReadOnly: *readOnly, Tools: slices.Clone(tools)}
		if *full {
			policy.Mode = "full"
		} else if *readOnly {
			policy.Mode = "read_only"
		}
		slices.Sort(policy.Tools)
		policy.Tools = slices.Compact(policy.Tools)
		remote.RegisterRemoteBinding(*id, *id, policy, config.RemoteBinding{Kind: config.RemoteBearer, Channel: cfg.RemoteChannel(), Subject: *id, Disabled: true})
		idx = len(remote.Bindings) - 1
	}
	b := &remote.Bindings[idx]
	b.CredentialDigest = config.RemoteTokenDigest(token)
	if _, err := config.Save(configPath, cfg); err != nil {
		return err
	}
	binding := remote.Bindings[idx]
	callerIdx := slices.IndexFunc(remote.Callers, func(c config.RemoteCaller) bool { return c.ID == binding.CallerID })
	if callerIdx < 0 {
		return errors.New("named bearer has no configured caller")
	}
	caller := remote.Callers[callerIdx]
	endpoint := "http://" + cfg.HTTP.Listen + "/mcp"
	if cfg.HTTP.PublicHost != "" {
		endpoint = "https://" + cfg.HTTP.PublicHost + "/mcp"
	}
	nextStep := "Restart a running daemon to load the credential change. Send Authorization: Bearer <token> to the endpoint."
	if binding.Disabled {
		nextStep = "Restart a running daemon to load the credential, then enable the binding in Studio. Keep the one-time token private."
	}
	return writeJSON(stdout, map[string]any{
		"id": *id, "caller_id": binding.CallerID, "token": token, "endpoint": endpoint,
		"mode": caller.EffectiveMode(), "read_only": caller.ReadOnly || caller.Mode == "read_only", "tools": caller.Tools,
		"enabled": !binding.Disabled, "next_step": nextStep,
	})
}
