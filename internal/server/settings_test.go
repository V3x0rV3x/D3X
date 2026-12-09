package server

import (
	"net/http"
	"testing"
)

func TestSettingsReuseClientTorrent(t *testing.T) {
	s := testServer(t, Options{})

	if _, st, _ := call(t, s, "GET", "/ui/state", nil); st["reuseClientTorrent"] != false {
		t.Fatalf("défaut : %v", st["reuseClientTorrent"])
	}
	if code, _, body := call(t, s, "POST", "/ui/settings", map[string]interface{}{"reuseClientTorrent": true}); code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	if _, st, _ := call(t, s, "GET", "/ui/state", nil); st["reuseClientTorrent"] != true {
		t.Fatalf("après la case cochée : %v", st["reuseClientTorrent"])
	}
	if code, _, body := call(t, s, "POST", "/ui/settings", map[string]interface{}{"category": ""}); code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	if _, st, _ := call(t, s, "GET", "/ui/state", nil); st["reuseClientTorrent"] != true {
		t.Fatalf("clé absente : %v", st["reuseClientTorrent"])
	}
	if code, _, body := call(t, s, "POST", "/ui/settings", map[string]interface{}{"reuseClientTorrent": false}); code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	if _, st, _ := call(t, s, "GET", "/ui/state", nil); st["reuseClientTorrent"] != false {
		t.Fatalf("après la case décochée : %v", st["reuseClientTorrent"])
	}
}
