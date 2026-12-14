package crossseed

import (
	"context"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/V3x0rV3x/D3X/internal/client"
	"github.com/V3x0rV3x/D3X/internal/config"
	"github.com/V3x0rV3x/D3X/internal/v3x"
)

// Même torrent, autre tracker (YataReborn, forum V3X, 13/12/26) : la fiche
// V3X a le même info-hash qu'un torrent du client, mais ce torrent annonce à
// un autre tracker. La ligne disait « Déjà dans le client » sans plus : rien
// n'indiquait qu'il ne seede pas pour V3X, ni lequel des torrents du client
// était concerné. Elle le dit, donne ses trackers à la page (jamais au
// diagnostic), et le diagnostic donne l'info-hash de la fiche.
func TestElsewhere(t *testing.T) {
	isolatedConfig(t)

	mk := func(name string, files map[string]int64) (theirs, other []byte) {
		return mkTorrent(name, files, "https://announce.v3x.club/pk/announce", ""), mkTorrent(name, files, "https://a.invalid/announce", "AUTRE")
	}
	// E : dans le client sous le torrent même de la fiche (même info-hash),
	// annoncé à c.invalid, et une seconde copie des mêmes données venue d'un
	// troisième tracker.
	v3xE, otherE := mk("Release.E", map[string]int64{"E.mkv": 3_000_000_000})
	// S : le torrent de la fiche, annoncé à V3X (témoin).
	v3xS, _ := mk("Release.S", map[string]int64{"S.mkv": 2_000_000_000})
	// A : une copie d'un autre tracker seulement, à ajouter (témoin).
	v3xA, otherA := mk("Release.A", map[string]int64{"A.mkv": 1_000_000_000})
	// P : le torrent de la fiche, mais le client ne donne que son tracker en
	// cours : rien ne dit qu'il n'annonce pas aussi à V3X.
	v3xP, _ := mk("Release.P", map[string]int64{"P.mkv": 1_500_000_000})
	// D : le torrent de la fiche annonce ailleurs dans la seedbox, et à V3X
	// dans le PC : il seede pour V3X.
	v3xD, _ := mk("Release.D", map[string]int64{"D.mkv": 2_500_000_000})

	box := &fakeQbit{list: map[string]*fakeTorrent{}, complete: map[string]float64{}}
	hE := box.seed(v3xE, "/data", "c.invalid")
	box.seed(otherE, "/data", "a.invalid")
	box.seed(v3xS, "/data", "announce.v3x.club")
	box.seed(otherA, "/data", "a.invalid")
	hP := box.seed(v3xP, "/data", "c.invalid")
	box.list[hP].MagnetURI, box.list[hP].Tracker = "magnet:?xt=urn:btih:"+hP, "https://c.invalid/announce"
	box.seed(v3xD, "/data", "c.invalid")
	pc := &fakeQbit{list: map[string]*fakeTorrent{}, complete: map[string]float64{}}
	pc.seed(v3xD, "/pc", "announce.v3x.club")
	bs := httptest.NewServer(box.handler(t))
	defer bs.Close()
	ps := httptest.NewServer(pc.handler(t))
	defer ps.Close()
	vs := fakeV3X(t, []fakeRel{
		{"eeeeeeee-0000-4000-8000-000000000001", "exact", v3xE}, {"eeeeeeee-0000-4000-8000-000000000002", "exact", v3xS},
		{"eeeeeeee-0000-4000-8000-000000000003", "exact", v3xA}, {"eeeeeeee-0000-4000-8000-000000000004", "exact", v3xP},
		{"eeeeeeee-0000-4000-8000-000000000005", "exact", v3xD},
	})
	defer vs.Close()

	qb, _ := client.New(client.Options{URL: bs.URL, User: "admin", Pass: "secret"})
	qp, _ := client.New(client.Options{URL: ps.URL, User: "admin", Pass: "secret"})
	cfg := config.Defaults()
	cfg.Clients = []config.ClientConfig{{ID: "box", Name: "Seedbox", URL: bs.URL}, {ID: "pc", Name: "PC", URL: ps.URL}}
	env := &Env{V3X: v3x.New(vs.URL, "cle", "D3X/test"), Cfg: cfg, Targets: []Target{{ID: "box", Name: "Seedbox", Client: qb}, {ID: "pc", Name: "PC", Client: qp}}}
	e := New(func() (*Env, error) { return env, nil })
	if err := e.StartScan(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return !e.Scanning() })
	if st := e.State(); st.Scan.Phase != "done" {
		t.Fatalf("analyse : %+v", st.Scan)
	}

	type got struct {
		status    string
		elsewhere bool
	}
	rows := map[string]got{}
	var rowE Row
	for _, r := range e.Rows() {
		rows[r.Name+"@"+r.ClientName] = got{r.Status, r.Elsewhere}
		if r.Name == "Release.E" {
			rowE = r
		}
		if !r.Elsewhere && len(r.ElsewhereOn) > 0 {
			t.Errorf("%s : des trackers sans la mention (%v)", r.Name, r.ElsewhereOn)
		}
	}
	want := map[string]got{
		"Release.E@Seedbox": {StInClient, true},  // même info-hash, autre tracker
		"Release.S@Seedbox": {StOnV3X, false},    // annonce à V3X
		"Release.A@Seedbox": {StAdd, false},      // autre torrent : ajoutable
		"Release.P@Seedbox": {StInClient, false}, // trackers incomplets : pas d'affirmation
		"Release.D@Seedbox": {StInClient, false}, // seedé pour V3X depuis le PC
		"Release.D@PC":      {StOnV3X, false},
	}
	for k, w := range want {
		if rows[k] != w {
			t.Errorf("%s : %+v, attendu %+v", k, rows[k], w)
		}
	}
	if len(rows) != len(want) {
		t.Errorf("lignes : %v", rows)
	}

	// La ligne E : ses deux copies, la mention, les trackers du torrent qui
	// porte l'info-hash de la fiche (pas ceux de l'autre copie).
	if rowE.Copies != 2 || rowE.Idle {
		t.Errorf("Release.E : %d copies, à l'arrêt %v", rowE.Copies, rowE.Idle)
	}
	if !slices.Equal(rowE.ElsewhereOn, []string{"c.invalid"}) {
		t.Errorf("Release.E : trackers %v, attendu c.invalid seul", rowE.ElsewhereOn)
	}
	if !strings.Contains(rowE.Detail, "annonce à un autre tracker, pas à V3X") || strings.Contains(rowE.Detail, "invalid") {
		t.Errorf("Release.E : détail %q", rowE.Detail)
	}
	if rowE.Match == nil || strings.ToLower(rowE.Match.InfoHash) != hE {
		t.Fatalf("Release.E : fiche retenue %+v", rowE.Match)
	}

	// Le diagnostic : l'état en clair, l'info-hash de la fiche, aucun tracker.
	diag, ok := e.Diag(context.Background(), rowE.Key, "test")
	if !ok {
		t.Fatal("diagnostic introuvable")
	}
	for _, s := range []string{"État : " + elsewhereLabel, "Info-hash de la fiche V3X, à chercher dans ton client : " + hE} {
		if !strings.Contains(diag, s) {
			t.Errorf("diagnostic sans %q :\n%s", s, diag)
		}
	}
	if strings.Contains(diag, "invalid") {
		t.Errorf("le diagnostic nomme un tracker :\n%s", diag)
	}
	// Une ligne ordinaire ne donne pas d'info-hash.
	for _, r := range e.Rows() {
		if r.Name != "Release.P" {
			continue
		}
		if d, _ := e.Diag(context.Background(), r.Key, "test"); strings.Contains(d, "Info-hash") || strings.Contains(d, hP) {
			t.Errorf("diagnostic d'une ligne ordinaire avec un info-hash :\n%s", d)
		}
	}
}

// bestFileMatch : la fiche qui seede déjà pour V3X d'abord, puis une fiche
// encore posable sur la copie, et seulement à défaut celle dont le torrent
// du client annonce ailleurs.
func TestBestFileMatchElsewhere(t *testing.T) {
	ours := v3x.FileMatch{ID: "ours", InfoHash: "AA", Seeders: 1}
	away := v3x.FileMatch{ID: "away", InfoHash: "BB", Seeders: 9}
	free := v3x.FileMatch{ID: "free", InfoHash: "CC", Seeders: 3}
	more := v3x.FileMatch{ID: "more", InfoHash: "DD", Seeders: 5}
	known := map[string]bool{"aa": true, "bb": true}
	other := map[string][]string{"bb": {"c.invalid"}}
	all := func(v3x.FileMatch) bool { return true }
	for _, c := range []struct {
		name     string
		list     []v3x.FileMatch
		id       string
		inClient bool
	}{
		{"seedée pour V3X d'abord", []v3x.FileMatch{away, free, ours}, "ours", true},
		{"sinon la plus seedée des fiches posables", []v3x.FileMatch{away, free, more}, "more", false},
		{"à défaut, celle qui annonce ailleurs", []v3x.FileMatch{away}, "away", true},
	} {
		best, inClient, ok := bestFileMatch(c.list, known, other, all)
		if !ok || best.ID != c.id || inClient != c.inClient {
			t.Errorf("%s : %s (dans le client %v), attendu %s (%v)", c.name, best.ID, inClient, c.id, c.inClient)
		}
	}
	if _, _, ok := bestFileMatch([]v3x.FileMatch{away}, known, other, func(v3x.FileMatch) bool { return false }); ok {
		t.Error("une fiche écartée a été retenue")
	}
}
