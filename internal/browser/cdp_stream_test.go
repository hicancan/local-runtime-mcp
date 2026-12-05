package browser

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

// writeFragments sends payload as one WebSocket message split over frames of at
// most size bytes, masked as a browser's client does.
func writeFragments(t *testing.T, w *bufio.Writer, payload []byte, size int) {
	t.Helper()
	for first := true; first || len(payload) > 0; first = false {
		n := min(size, len(payload))
		chunk := payload[:n]
		payload = payload[n:]
		op := byte(0x0) // continuation
		if first {
			op = 0x1 // text
		}
		if len(payload) == 0 {
			op |= 0x80 // FIN
		}
		header := []byte{op}
		switch {
		case n < 126:
			header = append(header, 0x80|byte(n))
		case n <= 0xFFFF:
			header = append(header, 0x80|126, byte(n>>8), byte(n))
		default:
			header = append(header, 0x80|127)
			header = binary.BigEndian.AppendUint64(header, uint64(n))
		}
		mask := make([]byte, 4)
		_, _ = rand.Read(mask)
		masked := make([]byte, n)
		for i := range chunk {
			masked[i] = chunk[i] ^ mask[i%4]
		}
		_, _ = w.Write(header)
		_, _ = w.Write(mask)
		_, _ = w.Write(masked)
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
}

// readFrame reads one unmasked server frame's payload.
func readFrame(t *testing.T, r *bufio.Reader) []byte {
	t.Helper()
	var head [2]byte
	if _, err := r.Read(head[:1]); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Read(head[1:]); err != nil {
		t.Fatal(err)
	}
	n := int(head[1] & 0x7F)
	switch n {
	case 126:
		var ext [2]byte
		_, _ = r.Read(ext[:1])
		_, _ = r.Read(ext[1:])
		n = int(binary.BigEndian.Uint16(ext[:]))
	case 127:
		ext := make([]byte, 8)
		for i := range ext {
			ext[i], _ = r.ReadByte()
		}
		n = int(binary.BigEndian.Uint64(ext))
	}
	payload := make([]byte, n)
	for i := range payload {
		payload[i], _ = r.ReadByte()
	}
	return payload
}

func TestCDPMessagesSurviveFragmentedFrames(t *testing.T) {
	got := make(chan string, 1)
	srv := httptest.NewServer(websocket.Handler(func(ws *websocket.Conn) {
		cl, err := startCDPClient(context.Background(), ws, "p", "p", "", "")
		if err != nil {
			got <- "start: " + err.Error()
			return
		}
		defer cl.Close()
		var big struct {
			Data string `json:"data"`
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := cl.Send(ctx, "", "Page.captureScreenshot", nil, &big); err != nil {
			got <- "send: " + err.Error()
			return
		}
		got <- cl.ProductVersion() + " " + big.Data[:8] + " " + string(rune('0'+len(big.Data)/100_000))
	}))
	defer srv.Close()

	conn, err := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	r, w := bufio.NewReader(conn), bufio.NewWriter(conn)
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
	_, _ = w.WriteString("GET / HTTP/1.1\r\nHost: " + conn.RemoteAddr().String() + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: " + key + "\r\nSec-WebSocket-Version: 13\r\nOrigin: http://localhost\r\n\r\n")
	_ = w.Flush()
	resp, err := http.ReadResponse(r, nil)
	if err != nil || resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("handshake: %v %v", resp, err)
	}

	reply := func(result any) {
		var req cdpRequest
		if err := json.Unmarshal(readFrame(t, r), &req); err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(map[string]any{"id": req.ID, "result": result})
		writeFragments(t, w, body, 16<<10)
	}
	reply(map[string]any{"product": "Chrome/150", "userAgent": "Fragmented/1"})
	reply(map[string]any{"data": "iVBORw0K" + strings.Repeat("A", 300_000)})

	select {
	case v := <-got:
		if v != "Fragmented/1 iVBORw0K 3" {
			t.Fatalf("fragmented messages must arrive whole, got %q", v)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a fragmented response never arrived")
	}
}
