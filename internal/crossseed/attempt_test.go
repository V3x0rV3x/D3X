package crossseed

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/V3x0rV3x/D3X/internal/client"
	"github.com/V3x0rV3x/D3X/internal/config"
	"github.com/V3x0rV3x/D3X/internal/journal"
	"github.com/V3x0rV3x/D3X/internal/torrent"
	"github.com/V3x0rV3x/D3X/internal/v3x"
)

// La suite d'une demande d'ajout, d'après le statut rendu à la ligne.
func TestClassifyAttempt(t *testing.T) {
	for _, c := range []struct{ status, detail, want string }{
		{StChecking, "", OutAdded},
		{StChecking, "liens dans « /data/liens »", OutAdded},
		{StInClient, "", OutInClient},
		{StFailed, "le client n'a pas confirmé l'ajout", OutFailed},
		// Rien n'est entré dans le client : la ligne redevient ajoutable, avec la raison.
		{StAdd, "liste du client illisible", OutBlocked},
		{StRenamed, "contenu différent de ta copie après vérification", OutBlocked},
		{StLibComplete, "compléter demande le dossier de liens", OutBlocked},
		{StMissing, "ta copie n'est plus à cet endroit", OutBlocked},
		// File arrêtée avant d'essayer : rien à dire.
		{StAdd, "", ""},
		{StLibComplete, "", ""},
	} {
		if got := classifyAttempt(c.status, c.detail); got != c.want {
			t.Errorf("classifyAttempt(%q, %q) = %q, attendu %q", c.status, c.detail, got, c.want)
		}
	}
}

// Une demande refusée avant d'atteindre le client laisse une trace datée sur
// la ligne et dans l'Historique : avant, la ligne redevenait « à compléter »
// et rien ne disait qu'elle avait été tentée (fredthefrenchy, forum V3X,
// 7/12/26). Ici : une release à compléter, sans dossier de liens.
func TestBlockedRequestLeavesTrace(t *testing.T) {
	isolatedConfig(t)
	old := libMinSize
	libMinSize = 100_000
	t.Cleanup(func() { libMinSize = old })
	work := t.TempDir()
	lib := filepath.Join(work, "medias")
	film := fill(3_000_000, 1)
	write := func(p string, b []byte) {
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(lib, "Film (2020)", "Film (2020).mkv"), film)
	rel := filepath.Join(work, "v3x", "Film.2020.MULTi.1080p-GRP")
	write(filepath.Join(rel, "Film.2020.MULTi.1080p-GRP.mkv"), film)
	write(filepath.Join(rel, "Film.2020.MULTi.1080p-GRP.nfo"), []byte("nfo de la release"))
	raw := hashed(t, rel)
	p, _ := torrent.Parse(raw)
	const id = "44444444-4444-4444-8444-444444444444"
	fq := &fakeQbit{list: map[string]*fakeTorrent{}, complete: map[string]float64{}, disk: map[string]int64{}}
	qs := httptest.NewServer(fq.handler(t))
	defer qs.Close()
	vs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/me":
			io.WriteString(w, `{"username":"test","ratio":2.5,"hitAndRun":0}`)
		case "/api/d3x/match-files":
			out := map[string][]v3x.FileMatch{"3000000": {{ID: id, Name: p.Name, InfoHash: p.InfoHash, Size: p.Total, FileCount: 2}}}
			json.NewEncoder(w).Encode(map[string]interface{}{"matches": out})
		case "/torznab/download":
			w.Write(raw)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer vs.Close()
	q, _ := client.New(client.Options{URL: qs.URL, User: "admin", Pass: "secret"})
	// Aucun dossier de liens : compléter est impossible, rien n'entre dans le client.
	e := New(oneClient(q, v3x.New(vs.URL, "cle", "D3X/test"), config.Defaults()))
	e.SetLibraryIO(testLib{root: lib})
	if err := e.StartLibrary([]config.LibFolder{{Path: lib, Source: "local"}}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { st := e.Library(); return st.Scan.Phase == "done" || st.Scan.Phase == "error" })
	var row LibRow
	for _, r := range e.LibraryRows() {
		row = r
	}
	if row.Status != StLibComplete || row.Last != nil {
		t.Fatalf("avant la demande : %s %s %+v", row.Status, row.Detail, row.Last)
	}
	if n, err := e.ApplyLibrary([]string{row.Key}); err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
	waitFor(t, func() bool {
		for _, r := range e.LibraryRows() {
			if r.Key == row.Key {
				return r.Status != StQueued && r.Last != nil
			}
		}
		return false
	})
	for _, r := range e.LibraryRows() {
		if r.Key == row.Key {
			row = r
		}
	}
	// La ligne reste à compléter, avec la suite de la demande, datée.
	if row.Status != StLibComplete || row.Last.Outcome != OutBlocked || row.Last.At.IsZero() {
		t.Fatalf("après la demande : %s %+v", row.Status, row.Last)
	}
	if !strings.Contains(row.Last.Detail, "dossier de liens") {
		t.Fatalf("raison : %q", row.Last.Detail)
	}
	// Rien n'est entré dans le client.
	fq.mu.Lock()
	n := len(fq.list)
	fq.mu.Unlock()
	if n != 0 {
		t.Fatalf("%d torrent(s) dans le client", n)
	}
	// L'Historique garde la demande, avec la fiche et la raison.
	var ev *journal.Event
	for _, x := range journal.Last(20) {
		if x.Kind == "crossseed_blocked" {
			x := x
			ev = &x
			break
		}
	}
	if ev == nil {
		t.Fatalf("pas d'événement crossseed_blocked : %+v", journal.Last(20))
	}
	if ev.ID != id || ev.Name != row.Name || !strings.Contains(ev.Detail, "dossier de liens") {
		t.Fatalf("événement : %+v", *ev)
	}
	// Redemander remet la trace à zéro le temps de la file.
	if n, err := e.ApplyLibrary([]string{row.Key}); err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
	waitFor(t, func() bool {
		blocked := 0
		for _, x := range journal.Last(20) {
			if x.Kind == "crossseed_blocked" {
				blocked++
			}
		}
		return blocked == 2
	})
}
