package browser

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/net/websocket"
)

// The extension in each profile serves that profile as a CDP endpoint over
// /v1/cdp. Installing the extension (with its "debugger" permission) was the
// owner's consent, so nothing waits for the browser's remote debugging prompt, and
// the endpoint reaches only its own profile's tabs.
//
// Which profile is it? The extension cannot know its directory, and the browser
// never maps a browserContextId to one. So lrmcp asks for evidence: it hands the
// extension a fresh nonce, the extension writes it to its own chrome.storage.local,
// and the one profile directory whose extension storage log now holds the nonce is
// the profile. Storage writes are appended to the log as they happen, so the proof
// is immediate and exact; nothing is remembered or guessed between connections.

type extensionHello struct {
	Type       string `json:"type"`
	Token      string `json:"token"`
	InstanceID string `json:"instance_id"`
	BootID     string `json:"boot_id"`
}

type extensionHandshake struct {
	Type    string `json:"type"`
	Nonce   string `json:"nonce,omitempty"`
	Profile string `json:"profile,omitempty"`
	Error   string `json:"error,omitempty"`
}

func (b *Bridge) serveExtensionCDP(socket *websocket.Conn) {
	b.mu.Lock()
	if b.ctx.Err() != nil || len(b.sockets) >= 64 {
		b.mu.Unlock()
		return
	}
	b.sockets[socket] = struct{}{}
	b.socketWG.Add(1)
	b.mu.Unlock()
	defer func() { b.mu.Lock(); delete(b.sockets, socket); b.mu.Unlock(); b.socketWG.Done() }()

	socket.MaxPayloadBytes = 4096
	_ = socket.SetReadDeadline(time.Now().Add(5 * time.Second))
	var hello extensionHello
	if err := websocket.JSON.Receive(socket, &hello); err != nil {
		return
	}
	if hello.Type != "authenticate" || len(hello.Token) != len(b.token) || subtle.ConstantTimeCompare([]byte(hello.Token), []byte(b.token)) != 1 {
		_ = sendConnection(socket, extensionHandshake{Type: "error", Error: "unauthorized"})
		return
	}
	// The control stream already checked this peer (version, metadata); the CDP
	// endpoint belongs to that same live extension boot.
	b.mu.Lock()
	inst := b.instances[hello.InstanceID]
	live := inst != nil && inst.socket != nil && inst.peer.BootID == hello.BootID
	label := ""
	if live {
		label = inst.peer.Label
	}
	b.mu.Unlock()
	if !live {
		_ = sendConnection(socket, extensionHandshake{Type: "error", Error: "no live control connection for this extension"})
		return
	}
	origin, err := url.Parse(socket.Request().Header.Get("Origin"))
	if err != nil {
		return
	}
	install, profile, err := b.identifyProfile(socket, origin.Host)
	if err != nil {
		slog.Warn("browser extension profile not identified", "instance_id", hello.InstanceID, "error", err)
		_ = sendConnection(socket, extensionHandshake{Type: "error", Error: err.Error()})
		return
	}
	if err := sendConnection(socket, extensionHandshake{Type: "ready", Profile: profile}); err != nil {
		return
	}
	_ = socket.SetDeadline(time.Time{})

	if label == "" {
		label = profile
	}
	cl, err := startCDPClient(b.ctx, socket, profile, label, "", "")
	if err != nil {
		slog.Warn("browser extension CDP endpoint failed", "profile", profile, "error", err)
		return
	}
	cl.ext, cl.install = true, install
	b.mu.Lock()
	if b.instances[hello.InstanceID] != inst || inst.socket == nil {
		b.mu.Unlock()
		cl.Close()
		return
	}
	var replaced *cdpClient
	if old := b.cdpConns[profile]; old != nil && old.extension {
		replaced = old.client
	}
	entry := &cdpEntry{extension: true, install: install, route: tabRoute{hello.InstanceID, hello.BootID}, state: "connected", client: cl, lastSeen: time.Now()}
	b.cdpConns[profile] = entry
	b.mu.Unlock()
	if replaced != nil {
		replaced.Close()
	}
	slog.Info("browser profile connected through its extension", "profile", profile)
	go cl.detachIdleTabs()
	select {
	case <-cl.done:
	case <-b.ctx.Done():
		cl.Close()
	}
	b.mu.Lock()
	if b.cdpConns[profile] == entry {
		delete(b.cdpConns, profile)
	}
	b.mu.Unlock()
}

// identifyProfile proves which profile the extension on socket runs in, returning
// its install id and profile id ("<install>/<dir>").
func (b *Bridge) identifyProfile(socket *websocket.Conn, extensionID string) (string, string, error) {
	if len(b.installs) == 0 {
		return "", "", errors.New("no local browser installs to identify the profile in")
	}
	// A nonce can, rarely, straddle a log block boundary; a fresh one lands elsewhere.
	for range 3 {
		nonce := rand.Text()
		if err := sendConnection(socket, extensionHandshake{Type: "probe", Nonce: nonce}); err != nil {
			return "", "", err
		}
		_ = socket.SetReadDeadline(time.Now().Add(5 * time.Second))
		var reply extensionHandshake
		if err := websocket.JSON.Receive(socket, &reply); err != nil {
			return "", "", err
		}
		if reply.Type != "probed" {
			return "", "", fmt.Errorf("unexpected %q during profile probe", reply.Type)
		}
		var found []string
		var install string
		for _, in := range b.installs {
			for _, dir := range profilesHolding(in.userDataDir, extensionID, nonce) {
				found = append(found, profileID(in.id, dir))
				install = in.id
			}
		}
		switch len(found) {
		case 1:
			return install, found[0], nil
		case 0:
			continue
		default:
			return "", "", fmt.Errorf("profile probe matched several profiles: %s", strings.Join(found, ", "))
		}
	}
	return "", "", errors.New("could not find this extension's profile directory in any known browser install")
}

// profilesHolding lists the profile directories of userDataDir whose storage for
// extensionID has recorded nonce.
func profilesHolding(userDataDir, extensionID, nonce string) []string {
	entries, err := os.ReadDir(userDataDir)
	if err != nil {
		return nil
	}
	needle := []byte(nonce)
	var out []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		logs, _ := filepath.Glob(filepath.Join(userDataDir, entry.Name(), "Local Extension Settings", extensionID, "*.log"))
		for _, log := range logs {
			if data, err := readShared(log); err == nil && bytes.Contains(data, needle) {
				out = append(out, entry.Name())
				break
			}
		}
	}
	return out
}
