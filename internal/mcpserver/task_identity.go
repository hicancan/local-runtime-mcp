package mcpserver

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/hicancan/local-runtime-mcp/internal/audit"
)

// IDs travel back through clients and headers limited to 64 ASCII bytes.
// The prefix identifies the verified grant, not a display label or a route.
// Hashing only the principal keeps even 64-byte caller IDs within the limit.
func remoteTaskID(caller, wire, raw string, delegated *audit.Store) (string, error) {
	h := sha256.Sum256([]byte(caller))
	prefix := "remote:" + hex.EncodeToString(h[:12]) + ":"
	label := audit.SanitizeID(raw)
	if strings.HasPrefix(label, prefix) && len(label) > len(prefix) {
		return label, nil
	}
	if delegated != nil && label != "" {
		// The owner can explicitly assign a task to a verified caller (never
		// to a shared display alias). Preserve that coordination channel.
		if task, err := delegated.GetSession(label); err == nil && task.Assignee == caller {
			return task.ID, nil
		}
	}
	if strings.HasPrefix(label, "remote:") {
		return "", errors.New("task belongs to another caller")
	}
	label = strings.TrimPrefix(label, wire+":")
	if label == "" {
		return prefix + "inbox", nil
	}
	label = "t-" + label // reserve inbox for unlabelled traffic
	room := 64 - len(prefix)
	if len(label) > room {
		id := sha256.Sum256([]byte(label))
		tail := "-" + hex.EncodeToString(id[:10])
		label = label[:room-len(tail)] + tail
	}
	return prefix + label, nil
}

func runTaskID(caller, wire, explicit string, store *audit.Store) (string, error) {
	if caller != "" {
		return remoteTaskID(caller, wire, explicit, store)
	}
	if strings.Contains(explicit, ":") {
		return explicit, nil
	}
	return wire + ":" + explicit, nil
}
