package index

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// The real SDK speaks to a loopback-only test broker. A status request must
// use the last result even when a new file exists by the time it arrives.
func TestWatchPyeonjeonRoundTrip(t *testing.T) {
	t.Chdir(t.TempDir())
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("LOCALAPPDATA", cache)
	root := t.TempDir()
	for _, key := range []string{"PYEONJEON_CLIENT_CA_FILE", "PYEONJEON_CLIENT_CERT_FILE", "PYEONJEON_CLIENT_KEY_FILE", "MDMAN_OCR_MODEL", "MDMAN_IMAGE_MODEL"} {
		t.Setenv(key, "")
	}
	instance := "mdman-test"
	token := strings.Repeat("a", 64)
	key := filepath.Join(t.TempDir(), "synthetic")
	if err := os.WriteFile(key, []byte(token), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PYEONJEON_CLIENT_TOKEN_FILE", key)
	t.Setenv("PYEONJEON_CLIENT_INSTANCE", instance)
	if err := os.WriteFile(filepath.Join(root, "private-name.txt"), []byte("private-body"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := initialize(root); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	result := make(chan error, 1)
	broker := func(w http.ResponseWriter, r *http.Request) error {
		if r.Header.Get("Authorization") != "Bearer "+token {
			return fmt.Errorf("missing synthetic token")
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return err
		}
		defer conn.CloseNow()
		for _, kind := range []string{"register", "result", "status", "ack"} {
			var msg map[string]any
			if err := wsjson.Read(ctx, conn, &msg); err != nil {
				return fmt.Errorf("%s: %w", kind, err)
			}
			raw, _ := json.Marshal(msg)
			for _, secret := range []string{"private-name", "private-body", token, filepath.Base(root)} {
				if strings.Contains(string(raw), secret) {
					return fmt.Errorf("private value in %s", kind)
				}
			}
			send := func(v map[string]any) error { v["version"] = 1; return wsjson.Write(ctx, conn, v) }
			switch kind {
			case "register":
				if msg["type"] != "register" || msg["instance"] != instance {
					return fmt.Errorf("bad registration")
				}
				if err := send(map[string]any{"type": "registered", "instance": instance}); err != nil {
					return err
				}
			case "result", "status":
				p, _ := msg["payload"].(map[string]any)
				counts, _ := p["counts"].(map[string]any)
				if msg["type"] != "publish" || msg["topic"] != instance+"."+kind || p["app"] != "mdman" || p["operation"] != "watch" || p["outcome"] != "success" || counts["active"] != float64(1) {
					return fmt.Errorf("unexpected %s result", kind)
				}
				if kind == "status" && p["request_id"] != "query-1" {
					return fmt.Errorf("request not correlated")
				}
				if err := send(map[string]any{"type": "accepted", "publisher": instance, "instance": instance, "id": msg["id"]}); err != nil {
					return err
				}
				if kind == "result" {
					if err := os.WriteFile(filepath.Join(root, "next.txt"), []byte("pending"), 0600); err != nil {
						return err
					}
					if err := send(map[string]any{"type": "delivery", "publisher": "dashboard", "id": "query-1", "topic": instance + ".status.requested", "subject": instance, "occurred_at": time.Now().UTC(), "payload": map[string]any{}}); err != nil {
						return err
					}
				}
			case "ack":
				if msg["type"] != "ack" || msg["publisher"] != "dashboard" || msg["id"] != "query-1" {
					return fmt.Errorf("missing ack")
				}
				return send(map[string]any{"type": "acked", "publisher": "dashboard", "id": "query-1"})
			}
		}
		return nil
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case result <- broker(w, r):
		default:
		}
		cancel()
	}))
	defer server.Close()
	t.Setenv("PYEONJEON_CLIENT_URL", "ws"+strings.TrimPrefix(server.URL, "http")+"/ws")
	if err := watch(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("no broker response")
	}
	if entries, err := os.ReadDir("docs"); err != nil || len(entries) != 1 {
		t.Fatal("status must not run sync", err)
	}
}
