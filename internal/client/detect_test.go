package client

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Hydranos est reconnu à sa page d'accueil, et rien d'autre ne l'est : ni une
// page qui le cite, ni un qBittorrent, ni une page d'erreur.
func TestIsHydranos(t *testing.T) {
	for _, x := range []struct {
		name, home string
		code       int
		want       bool
	}{
		{"hydranos", "<html><head><title>Hydranos - Torrent Daemon</title></head></html>", 200, true},
		{"page qui le cite", "<title>Mes services</title><a>Hydranos</a>", 200, false},
		{"qbittorrent", "<title>qBittorrent WebUI</title>", 200, false},
		{"erreur", "<title>Hydranos</title>", 503, false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(x.code)
			io.WriteString(w, x.home)
		}))
		if got := isHydranos(srv.Client(), srv.URL); got != x.want {
			t.Errorf("%s : %v", x.name, got)
		}
		srv.Close()
	}
}

// Un Hydranos réglé sur un port de qBittorrent n'est pas pris pour lui : sa
// page d'accueil cite pourtant qBittorrent.
func TestIsQbitNotHydranos(t *testing.T) {
	for home, want := range map[string]bool{
		"<title>qBittorrent WebUI</title>":                                           true,
		"<title>Hydranos - Torrent Daemon</title><p>importer depuis qBittorrent</p>": false,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			io.WriteString(w, home)
		}))
		if got := isQbit(srv.Client(), srv.URL); got != want {
			t.Errorf("%s : %v", home, got)
		}
		srv.Close()
	}
}
