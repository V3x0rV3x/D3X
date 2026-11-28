package crossseed

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/V3x0rV3x/D3X/internal/bencode"
	"github.com/V3x0rV3x/D3X/internal/client"
	"github.com/V3x0rV3x/D3X/internal/config"
	"github.com/V3x0rV3x/D3X/internal/qbit"
	"github.com/V3x0rV3x/D3X/internal/torrent"
	"github.com/V3x0rV3x/D3X/internal/v3x"
)

// mkSingle : un .torrent d'un seul fichier, sans dossier.
func mkSingle(name string, size int64, tracker, src string) []byte {
	const pl = int64(1 << 20)
	info := bencode.Dict{"name": []byte(name), "piece length": pl, "length": size, "pieces": make([]byte, (size+pl-1)/pl*20)}
	if src != "" {
		info["private"] = int64(1)
		info["source"] = []byte(src)
	}
	b, _ := bencode.Encode(bencode.Dict{"announce": []byte(tracker), "info": info})
	return b
}

func TestPairSubset(t *testing.T) {
	v := []torrent.File{{Path: "R/R.mkv", Size: 1000, Index: 0}, {Path: "R/R.nfo", Size: 45, Index: 1}}
	local := []torrent.File{{Path: "L/l.mkv", Size: 1000}, {Path: "L/l.nfo", Size: 99}, {Path: "L/cover.jpg", Size: 7}}
	pairs, missing := pairSubset(v, local)
	if len(pairs) != 1 || pairs[0].From != "R/R.mkv" || pairs[0].To != "L/l.mkv" {
		t.Fatalf("pairs : %+v", pairs)
	}
	if len(missing) != 1 || missing[0].Path != "R/R.nfo" {
		t.Fatalf("missing : %+v", missing)
	}
	if !biggestPaired(v, pairs) {
		t.Fatal("la vidéo est appariée")
	}
	if biggestPaired(v, nil) {
		t.Fatal("rien d'apparié")
	}
}

func TestExtraDir(t *testing.T) {
	for _, tc := range []struct {
		pairs []client.Rename
		dir   string
		ok    bool
	}{
		{[]client.Rename{{From: "R/a.mkv", To: "R/a.mkv"}}, "", true},
		{[]client.Rename{{From: "a.mkv", To: "Dossier/a.mkv"}}, "Dossier", true},
		{[]client.Rename{{From: "a.mkv", To: "Dossier/b.mkv"}}, "", false},
		{[]client.Rename{{From: "R/a.mkv", To: "R/a.mkv"}, {From: "R/b.srt", To: "X/R/b.srt"}}, "", false},
		{nil, "", false},
	} {
		d, ok := extraDir(tc.pairs)
		if d != tc.dir || ok != tc.ok {
			t.Errorf("%+v : %q %v, attendu %q %v", tc.pairs, d, ok, tc.dir, tc.ok)
		}
	}
}

func TestMapMissing(t *testing.T) {
	miss := []torrent.File{{Path: "Film.V3X/Film.V3X.nfo", Index: 1}}
	for _, tc := range []struct {
		pairs []client.Rename
		want  string
	}{
		// Racine renommée : l'annexe suit dans le dossier de ta copie.
		{[]client.Rename{{From: "Film.V3X/Film.V3X.mkv", To: "Ma.Copie/Film.V3X.mkv"}}, "Ma.Copie/Film.V3X.nfo"},
		// Ta copie sans dossier : l'annexe à côté de la vidéo.
		{[]client.Rename{{From: "Film.V3X/Film.V3X.mkv", To: "Film.V3X.mkv"}}, "Film.V3X.nfo"},
		// Vidéo renommée aussi : l'annexe va à la racine de ta copie.
		{[]client.Rename{{From: "Film.V3X/Film.V3X.mkv", To: "Ma.Copie/autre.mkv"}}, "Ma.Copie/Film.V3X.nfo"},
		// Fichiers de ta copie dans deux dossiers différents : chemin de la fiche.
		{[]client.Rename{{From: "Film.V3X/a.mkv", To: "Un/a2.mkv"}, {From: "Film.V3X/b.mkv", To: "Deux/b2.mkv"}}, "Film.V3X/Film.V3X.nfo"},
	} {
		got := mapMissing(tc.pairs, miss)
		if len(got) != 1 || got[0].To != tc.want || got[0].From != miss[0].Path {
			t.Errorf("%+v : %+v, attendu %q", tc.pairs, got, tc.want)
		}
	}
}

// YataReborn, 28/11/26 : la même vidéo est sur V3X sous une autre forme. La
// fiche ajoute un .nfo (God Save the Tuche), n'est que le .mkv seul (L'Homme
// Parfait), ou range la vidéo sous un autre nom : D3X la pose sur la copie et
// le client ne télécharge que la petite annexe. Une annexe qui écraserait un
// fichier de la copie, ou un fichier manquant qui n'est pas une annexe : refus,
// rien n'est ajouté.
func TestSameVideoApply(t *testing.T) {
	isolatedConfig(t)
	const tr = "https://autre.invalid/announce"
	const v3xTr = "https://announce.v3x.club/pk/announce"
	type cas struct {
		name     string
		local    []byte
		onV3X    []byte
		disk     map[string]int64
		video    int64
		id       string
		seeds    bool   // finit en seed
		save     string // dossier d'ajout attendu
		renames  int
		refusal  string // refus attendu (rien d'ajouté)
		download bool   // une annexe à télécharger
	}
	cases := []cas{
		{
			name: "nfo en plus", video: 300_000_000, id: "11111111-1111-4111-8111-111111111111",
			local: mkTorrent("Tuche.TyHD", map[string]int64{"Tuche.TyHD.mkv": 300_000_000}, tr, "AUTRE"),
			onV3X: mkTorrent("Tuche.TyHD", map[string]int64{"Tuche.TyHD.mkv": 300_000_000, "Tuche.TyHD.nfo": 4_510}, v3xTr, ""),
			disk:  map[string]int64{"/data/autre/Tuche.TyHD/Tuche.TyHD.mkv": 300_000_000},
			seeds: true, save: "/data/autre", download: true,
		},
		{
			name: "fiche au fichier seul", video: 310_000_000, id: "22222222-2222-4222-8222-222222222222",
			local: mkTorrent("Parfait.TFA", map[string]int64{"Parfait.TFA.mkv": 310_000_000, "Parfait.TFA.nfo": 3_000}, tr, "AUTRE"),
			onV3X: mkSingle("Parfait.TFA.mkv", 310_000_000, v3xTr, ""),
			disk:  map[string]int64{"/data/autre/Parfait.TFA/Parfait.TFA.mkv": 310_000_000, "/data/autre/Parfait.TFA/Parfait.TFA.nfo": 3_000},
			seeds: true, save: "/data/autre/Parfait.TFA",
		},
		{
			name: "autres noms", video: 320_000_000, id: "33333333-3333-4333-8333-333333333333",
			local: mkTorrent("Ma.Copie", map[string]int64{"copie.mkv": 320_000_000}, tr, "AUTRE"),
			onV3X: mkTorrent("Film.Z", map[string]int64{"Film.Z.mkv": 320_000_000, "Film.Z.srt": 60_000}, v3xTr, ""),
			disk:  map[string]int64{"/data/autre/Ma.Copie/copie.mkv": 320_000_000},
			seeds: true, save: "/data/autre", renames: 2, download: true,
		},
		{
			name: "annexe qui écraserait", video: 330_000_000, id: "44444444-4444-4444-8444-444444444444",
			local:   mkTorrent("Film.X", map[string]int64{"Film.X.mkv": 330_000_000, "Film.X.nfo": 100}, tr, "AUTRE"),
			onV3X:   mkTorrent("Film.X", map[string]int64{"Film.X.mkv": 330_000_000, "Film.X.nfo": 4_510}, v3xTr, ""),
			disk:    map[string]int64{"/data/autre/Film.X/Film.X.mkv": 330_000_000, "/data/autre/Film.X/Film.X.nfo": 100},
			refusal: "existe déjà dans ta copie",
		},
		{
			name: "pas qu'une annexe", video: 340_000_000, id: "55555555-5555-4555-8555-555555555555",
			local:   mkTorrent("Film.Y", map[string]int64{"Film.Y.mkv": 340_000_000}, tr, "AUTRE"),
			onV3X:   mkTorrent("Film.Y", map[string]int64{"Film.Y.mkv": 340_000_000, "Sample/sample.mkv": 50_000_000}, v3xTr, ""),
			disk:    map[string]int64{"/data/autre/Film.Y/Film.Y.mkv": 340_000_000},
			refusal: "pas seulement de petites annexes",
		},
	}

	fq := &fakeQbit{list: map[string]*fakeTorrent{}, complete: map[string]float64{}, disk: map[string]int64{}}
	bySize := map[string][]v3x.FileMatch{}
	byID := map[string][]byte{}
	for _, c := range cases {
		p, _ := torrent.Parse(c.local)
		h := strings.ToLower(p.InfoHash)
		fq.list[h] = &fakeTorrent{Torrent: qbit.Torrent{
			Hash: h, Name: p.Name, SavePath: "/data/autre", ContentPath: "/data/autre/" + p.Name, Progress: 1, State: "stalledUP",
			Size: p.Total, TotalSize: p.Total, MagnetURI: "magnet:?xt=urn:btih:" + h + "&tr=https%3A%2F%2Fautre.invalid%2Fannounce",
		}, raw: c.local}
		for k, n := range c.disk {
			fq.disk[k] = n
		}
		pv, _ := torrent.Parse(c.onV3X)
		bySize[strconv.FormatInt(c.video, 10)] = []v3x.FileMatch{{ID: c.id, Name: pv.Name, InfoHash: pv.InfoHash, Size: pv.Total, FileCount: len(pv.Files), Seeders: 26}}
		byID[c.id] = c.onV3X
	}
	qs := httptest.NewServer(fq.handler(t))
	defer qs.Close()
	vs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/me":
			io.WriteString(w, `{"username":"test","ratio":2.5,"hitAndRun":0}`)
		case "/api/d3x/match":
			io.WriteString(w, `{"results":[]}`)
		case "/api/d3x/match-files":
			json.NewEncoder(w).Encode(map[string]interface{}{"matches": bySize})
		case "/torznab/download":
			w.Write(byID[r.URL.Query().Get("id")])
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
	keyOf := map[string]string{}
	for _, r := range e.Rows() {
		for _, c := range cases {
			p, _ := torrent.Parse(c.local)
			if r.Name == p.Name {
				if r.Status != StSameVideo || !r.CanAdd {
					t.Fatalf("%s : %s (%s), canAdd %v", c.name, r.Status, r.Detail, r.CanAdd)
				}
				keyOf[c.name] = r.Key
			}
		}
	}
	var keys []string
	for _, c := range cases {
		if keyOf[c.name] == "" {
			t.Fatalf("%s : ligne absente", c.name)
		}
		keys = append(keys, keyOf[c.name])
	}
	if n, err := e.Apply(keys); err != nil || n != len(cases) {
		t.Fatalf("%d %v", n, err)
	}
	for _, c := range cases {
		pv, _ := torrent.Parse(c.onV3X)
		h := strings.ToLower(pv.InfoHash)
		if c.seeds {
			waitFor(t, func() bool { st, ok := e.WatchOf(h); return ok && st.Status == StSeeding })
			continue
		}
		waitFor(t, func() bool {
			for _, r := range e.Rows() {
				if r.Key == keyOf[c.name] && r.Status == StSameVideo && strings.Contains(r.Detail, c.refusal) {
					return true
				}
			}
			return false
		})
	}

	fq.mu.Lock()
	defer fq.mu.Unlock()
	renames := strings.Join(fq.renames, " | ")
	for _, c := range cases {
		pv, _ := torrent.Parse(c.onV3X)
		h := strings.ToLower(pv.InfoHash)
		ft := fq.list[h]
		if c.refusal != "" {
			if ft != nil {
				t.Fatalf("%s : ajoutée malgré le refus", c.name)
			}
			continue
		}
		if ft == nil || ft.SavePath != c.save {
			t.Fatalf("%s : ajout %+v, attendu dans %s", c.name, ft, c.save)
		}
		if (ft.Progress < 1) != c.download {
			t.Fatalf("%s : vérifiée à %v", c.name, ft.Progress)
		}
	}
	if len(fq.renames) != 2 || !strings.Contains(renames, "Film.Z/Film.Z.mkv -> Ma.Copie/copie.mkv") || !strings.Contains(renames, "Film.Z/Film.Z.srt -> Ma.Copie/Film.Z.srt") {
		t.Fatalf("renommages : %s", renames)
	}
}
