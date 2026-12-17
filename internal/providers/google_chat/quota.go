package google_chat

import (
	"net/http"
	"strings"
	"sync"
	"time"

	retryablehttp "github.com/hashicorp/go-retryablehttp"
)

// Chat shares the write quota across all webhooks in a space. The keys
// come from configured endpoints, never from individual alert labels.
var spaceQuotas sync.Map

type spaceQuota struct {
	mu   sync.Mutex
	next time.Time
}

// waitForSpace runs before each attempt (including retries), outside the
// HTTP timeout. Dispatch already runs in background goroutines.
func waitForSpace(_ retryablehttp.Logger, req *http.Request, _ int) {
	path, _, _ := strings.Cut(req.URL.Path, "/messages")
	key := req.URL.Host + path
	value, _ := spaceQuotas.LoadOrStore(key, &spaceQuota{})
	q := value.(*spaceQuota)
	q.mu.Lock()
	defer q.mu.Unlock()
	time.Sleep(time.Until(q.next))
	q.next = time.Now().Add(time.Second)
}
