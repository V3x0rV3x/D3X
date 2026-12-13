package crossseed

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/V3x0rV3x/D3X/internal/client"
	"github.com/V3x0rV3x/D3X/internal/config"
	"github.com/V3x0rV3x/D3X/internal/qbit"
	"github.com/V3x0rV3x/D3X/internal/torrent"
	"github.com/V3x0rV3x/D3X/internal/v3x"
)

// Torrents du client qui annoncent à V3X alors que le tracker ne les connaît
// plus (YataReborn, forum V3X, 11/12/26) : listés à part, plus comptés comme
// « Seedé pour V3X », et retirables du client s'ils n'annoncent qu'à V3X.
// Seuls les info-hash de torrents qui annoncent déjà à V3X partent au site.
func TestStale(t *testing.T) {
	isolatedConfig(t)
	const v3xTr = "https://announce.v3x.club/pk/announce"
	mk := func(name, tracker, src string) ([]byte, *torrent.Torrent) {
		raw := mkTorrent(name, map[string]int64{name + ".mkv": 2_000_000_000 + int64(len(name))}, tracker, src)
		p, err := torrent.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		return raw, p
	}
	rawA, pa := mk("Release.A", v3xTr, "")                                 // fiche en ligne
	rawB, pb := mk("Release.B", v3xTr, "")                                 // fiche retirée, même contenu en ligne ailleurs
	_, pb2 := mk("Release.B", v3xTr, "V3X")                                // la nouvelle fiche du même contenu
	rawC, pc := mk("Release.C", v3xTr, "")                                 // remplacée, annonce aussi ailleurs
	rawD, pd := mk("Release.D", v3xTr, "")                                 // hash inconnu de V3X, incomplet
	rawE, pe := mk("Release.E", "https://autre.invalid/announce", "AUTRE") // autre tracker

	fq := &fakeQbit{list: map[string]*fakeTorrent{}, complete: map[string]float64{}}
	add := func(p *torrent.Torrent, raw []byte, progress float64, trackers ...string) string {
		h := strings.ToLower(p.InfoHash)
		magnet := "magnet:?xt=urn:btih:" + h
		for _, tr := range trackers {
			magnet += "&tr=https%3A%2F%2F" + tr + "%2Fannounce"
		}
		state := "stalledUP"
		if progress < 1 {
			state = "stoppedDL"
		}
		fq.list[h] = &fakeTorrent{Torrent: qbit.Torrent{
			Hash: h, Name: p.Name, SavePath: "/data/" + p.Name, ContentPath: "/data/" + p.Name + "/" + p.Name, Progress: progress, State: state,
			Size: p.Total, TotalSize: p.Total, MagnetURI: magnet,
		}, raw: raw}
		return h
	}
	add(pa, rawA, 1, "announce.v3x.club")
	hb := add(pb, rawB, 1, "announce.v3x.club")
	hc := add(pc, rawC, 1, "announce.v3x.club", "autre.invalid")
	hd := add(pd, rawD, 0.5, "announce.v3x.club")
	he := add(pe, rawE, 1, "autre.invalid")
	qs := httptest.NewServer(fq.handler(t))
	defer qs.Close()

	var asked []string
	vs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/me":
			io.WriteString(w, `{"username":"test","ratio":2.5,"hitAndRun":0}`)
		case "/api/d3x/registered":
			var in struct{ Hashes []string }
			json.NewDecoder(r.Body).Decode(&in)
			asked = append(asked, in.Hashes...)
			json.NewEncoder(w).Encode(map[string]interface{}{"gone": []map[string]interface{}{
				{"hash": hb, "status": "removed", "name": "Release.B", "own": true, "reason": "mauvaise piste audio", "current": map[string]string{"id": "44444444-4444-4444-4444-444444444444", "name": "Release.B.v2"}},
				{"hash": hc, "status": "trumped", "name": "Release.C", "current": nil},
				{"hash": hd, "status": "unknown"},
			}})
		case "/api/d3x/match":
			var in struct{ Items []v3x.MatchItem }
			json.NewDecoder(r.Body).Decode(&in)
			type res struct {
				Key   string     `json:"key"`
				Match *v3x.Match `json:"match"`
			}
			var out []res
			for _, it := range in.Items {
				var m *v3x.Match
				if it.ContentHash == pb.ContentHash {
					m = &v3x.Match{Kind: "exact", ID: "44444444-4444-4444-4444-444444444444", Name: "Release.B.v2", InfoHash: pb2.InfoHash, Seeders: 2, Size: pb2.Total}
				}
				out = append(out, res{Key: it.Key, Match: m})
			}
			json.NewEncoder(w).Encode(map[string]interface{}{"results": out})
		case "/api/d3x/match-files":
			io.WriteString(w, `{"matches":{}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer vs.Close()

	q, _ := client.New(client.Options{URL: qs.URL, User: "admin", Pass: "secret"})
	e := New(oneClient(q, v3x.New(vs.URL, "cle", "D3X/test"), config.Defaults()))
	if err := e.StartScan(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return !e.Scanning() })
	if st := e.State(); st.Scan.Error != "" || st.Scan.Warn != "" {
		t.Fatalf("analyse : erreur %q, avertissement %q", st.Scan.Error, st.Scan.Warn)
	}

	// Au site : les info-hash des quatre torrents qui annoncent à V3X, jamais
	// celui du torrent d'un autre tracker.
	slices.Sort(asked)
	want := []string{strings.ToLower(pa.InfoHash), hb, hc, hd}
	slices.Sort(want)
	if !slices.Equal(asked, want) || slices.Contains(asked, he) {
		t.Fatalf("info-hash envoyés : %v, attendu %v", asked, want)
	}

	stale := e.Stale()
	if len(stale) != 3 || stale[0].Name != "Release.B" || stale[1].Name != "Release.C" || stale[2].Name != "Release.D" {
		t.Fatalf("torrents retirés de V3X : %+v", stale)
	}
	b, c, d := stale[0], stale[1], stale[2]
	if b.Hash != hb || b.Client != "c1" || b.Status != "removed" || !strings.Contains(b.Why, "mauvaise piste audio") || b.CurrentID != "44444444-4444-4444-4444-444444444444" || b.CurrentName != "Release.B.v2" || len(b.Others) != 0 {
		t.Fatalf("Release.B : %+v", b)
	}
	if c.Status != "trumped" || !strings.Contains(c.Why, "meilleure version") || !slices.Equal(c.Others, []string{"autre.invalid"}) || c.CurrentID != "" {
		t.Fatalf("Release.C : %+v", c)
	}
	if d.Status != "unknown" || !strings.Contains(d.Why, "ne connaît pas") {
		t.Fatalf("Release.D : %+v", d)
	}

	// Les lignes : A reste « Seedé pour V3X » ; B n'y est plus, son contenu a
	// une fiche en ligne et se propose à l'ajout ; C n'est plus sur V3X.
	status := map[string]string{}
	for _, r := range e.Rows() {
		status[r.Name] = r.Status
	}
	if status["Release.A"] != StOnV3X || status["Release.B"] != StAdd || status["Release.C"] != StNone || status["Release.E"] != StNone {
		t.Fatalf("statuts : %v", status)
	}

	// Retrait : refusé pour un torrent qui annonce aussi ailleurs, ou qui
	// n'est pas dans la liste ; fait pour B, sans toucher aux autres.
	if err := e.RemoveStale("c1", hc); err == nil || !strings.Contains(err.Error(), "autres trackers") {
		t.Fatalf("retrait de C : %v", err)
	}
	if err := e.RemoveStale("c1", strings.ToLower(pa.InfoHash)); err == nil {
		t.Fatal("retrait de A accepté : sa fiche est en ligne")
	}
	if err := e.RemoveStale("c1", strings.ToUpper(hb)); err != nil {
		t.Fatal(err)
	}
	fq.mu.Lock()
	_, stillB := fq.list[hb]
	n := len(fq.list)
	fq.mu.Unlock()
	if stillB || n != 4 {
		t.Fatalf("après le retrait de B : encore là %v, %d torrents", stillB, n)
	}
	if left := e.Stale(); len(left) != 2 || left[0].Name != "Release.C" {
		t.Fatalf("liste après le retrait : %+v", left)
	}
}

// Un site qui ne connaît pas encore la vérification (404) : l'analyse se
// déroule comme avant, sans liste ni avertissement.
func TestStaleUnknownRoute(t *testing.T) {
	isolatedConfig(t)
	raw := mkTorrent("Release.A", map[string]int64{"A.mkv": 2_000_000_000}, "https://announce.v3x.club/pk/announce", "")
	p, _ := torrent.Parse(raw)
	h := strings.ToLower(p.InfoHash)
	fq := &fakeQbit{list: map[string]*fakeTorrent{}, complete: map[string]float64{}}
	fq.list[h] = &fakeTorrent{Torrent: qbit.Torrent{
		Hash: h, Name: p.Name, SavePath: "/data", ContentPath: "/data/" + p.Name, Progress: 1, State: "stalledUP",
		Size: p.Total, TotalSize: p.Total, MagnetURI: "magnet:?xt=urn:btih:" + h + "&tr=https%3A%2F%2Fannounce.v3x.club%2Fannounce",
	}, raw: raw}
	qs := httptest.NewServer(fq.handler(t))
	defer qs.Close()
	vs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/me" {
			io.WriteString(w, `{"username":"test","ratio":2.5,"hitAndRun":0}`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer vs.Close()
	q, _ := client.New(client.Options{URL: qs.URL, User: "admin", Pass: "secret"})
	e := New(oneClient(q, v3x.New(vs.URL, "cle", "D3X/test"), config.Defaults()))
	if err := e.StartScan(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return !e.Scanning() })
	st := e.State()
	rows := e.Rows()
	if st.Scan.Error != "" || st.Scan.Warn != "" || len(e.Stale()) != 0 || len(rows) != 1 || rows[0].Status != StOnV3X {
		t.Fatalf("erreur %q, avertissement %q, liste %+v, lignes %+v", st.Scan.Error, st.Scan.Warn, e.Stale(), rows)
	}
}
