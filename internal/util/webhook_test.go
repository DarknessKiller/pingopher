package util_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/DarknessKiller/pingopher/internal/util"
)

func TestSendJSONWebhookDoesNotFollowRedirects(t *testing.T) {
	var delivered atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("POST /redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/deliver", http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("POST /deliver", func(w http.ResponseWriter, _ *http.Request) {
		delivered.Store(true)
		w.WriteHeader(http.StatusNoContent)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	if err := util.SendJSONWebhook(server.URL+"/redirect", "test notification"); err == nil || delivered.Load() {
		t.Fatalf("got err=%v, delivered=%t; want redirect rejected without delivery", err, delivered.Load())
	}
	if err := util.SendJSONWebhook(server.URL+"/deliver", "test notification"); err != nil || !delivered.Load() {
		t.Fatalf("got err=%v, delivered=%t; want direct delivery", err, delivered.Load())
	}
}

func TestSendJSONWebhookErrorOmitsURL(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const marker = "synthetic-webhook-token"
		err := util.SendJSONWebhook("https://example.test:invalid/"+marker, "test notification")
		if err == nil || !strings.Contains(err.Error(), "transport failed") || strings.Contains(err.Error(), marker) {
			t.Fatalf("got %v, want a transport error without the URL", err)
		}
	})
}
