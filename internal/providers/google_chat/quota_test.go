package google_chat

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	chatv1 "google.golang.org/api/chat/v1"
)

func TestSpaceQuota(t *testing.T) {
	var mu sync.Mutex
	hits := map[string][]time.Time{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		path := r.URL.Path
		hits[path] = append(hits[path], time.Now())
		if path == "/v1/spaces/A/messages" && len(hits[path]) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
		}
	}))
	defer server.Close()
	var wg sync.WaitGroup
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	for _, endpoint := range []string{"A/messages?key=one", "A/messages?key=two", "B/messages?key=three"} {
		manager, err := NewGoogleChat(GoogleChatOpts{
			Endpoint:     server.URL + "/v1/spaces/" + endpoint,
			Log:          logger,
			Template:     "../../../static/message.tmpl",
			Timeout:      500 * time.Millisecond,
			RetryMax:     1,
			RetryWaitMin: time.Millisecond,
			RetryWaitMax: time.Millisecond,
		})
		if err != nil {
			t.Fatal(err)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := manager.sendMessage(chatv1.Message{Text: "test"}, ""); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if !strings.Contains(logs.String(), "status=429") || strings.Contains(logs.String(), "key=") {
		t.Error("expected HTTP status without webhook credentials")
	}
	mu.Lock()
	defer mu.Unlock()
	a, b := hits["/v1/spaces/A/messages"], hits["/v1/spaces/B/messages"]
	if len(a) != 3 || len(b) != 1 {
		t.Fatalf("unexpected requests: %v", hits)
	}
	for i := 1; i < len(a); i++ {
		// Allow for small variations in loopback latency.
		if gap := a[i].Sub(a[i-1]); gap < 980*time.Millisecond {
			t.Errorf("attempts only %v apart", gap)
		}
	}
	if delta := b[0].Sub(a[0]).Abs(); delta > 500*time.Millisecond {
		t.Errorf("independent spaces delayed by %v", delta)
	}
}
