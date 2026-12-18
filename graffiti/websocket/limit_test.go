// SPDX-License-Identifier: Apache-2.0

package websocket

import (
	"context"
	"errors"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	shttp "github.com/skydive-project/skydive/graffiti/http"
)

type limitEchoHandler struct {
	DefaultSpeakerEventHandler
}

func (h *limitEchoHandler) OnMessage(c Speaker, m Message) {
	c.SendMessage(m)
}

func TestDefaultMessageReadLimit(t *testing.T) {
	for _, size := range []int64{0, -1} {
		if got := messageReadLimit(size); got != 64<<20 {
			t.Errorf("messageReadLimit(%d) = %d, want 64 MiB", size, got)
		}
	}
}

func TestWebSocketMessageReadLimit(t *testing.T) {
	for _, tc := range []struct {
		name        string
		serverLimit int64
		clientLimit int64
	}{
		{"server", 4, 5},
		{"client", 5, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			httpServer := shttp.NewServer("server", "server", "127.0.0.1", 0, nil, nil)
			opts := newServerOpts()
			opts.MaxMessageSize = tc.serverLimit
			server := NewServer(httpServer, "/test", opts)
			server.AddEventHandler(&limitEchoHandler{})
			server.Start()
			defer server.Stop()

			ts := httptest.NewServer(httpServer.Router)
			defer ts.Close()
			u, err := url.Parse("ws" + strings.TrimPrefix(ts.URL, "http") + "/test")
			if err != nil {
				t.Fatal(err)
			}
			client := NewClient("client", "agent", u, ClientOpts{MaxMessageSize: tc.clientLimit})
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := client.Connect(ctx); err != nil {
				t.Fatal(err)
			}
			defer client.conn.Close()
			client.conn.SetReadDeadline(time.Now().Add(5 * time.Second))

			// The stricter peer accepts a message exactly at its limit.
			if err := client.conn.WriteMessage(websocket.BinaryMessage, []byte("1234")); err != nil {
				t.Fatal(err)
			}
			if _, msg, err := client.conn.ReadMessage(); err != nil || string(msg) != "1234" {
				t.Fatalf("boundary echo = %q, err = %v", msg, err)
			}

			if err := client.conn.WriteMessage(websocket.BinaryMessage, []byte("12345")); err != nil {
				t.Fatal(err)
			}
			_, _, err = client.conn.ReadMessage()
			if tc.serverLimit < tc.clientLimit {
				if !websocket.IsCloseError(err, websocket.CloseMessageTooBig) {
					t.Fatalf("expected server to close with message too big, got %v", err)
				}
			} else if !errors.Is(err, websocket.ErrReadLimit) {
				t.Fatalf("expected local read limit error, got %v", err)
			}
		})
	}
}
