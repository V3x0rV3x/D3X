package crossseed

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/V3x0rV3x/D3X/internal/client"
)

// Revérification d'un ajout à 95 % dans Hydranos, relevé par relevé. Faite
// jusqu'au bout et de nouveau à 95 %, elle n'est pas relancée ; annulée dans la
// file d'attente, elle l'est une fois.
func TestHydranosRecheckSameResult(t *testing.T) {
	isolatedConfig(t)
	old := endStable
	endStable = 0
	defer func() { endStable = old }()
	const h = "fedcba9876543210fedcba9876543210fedcba98"
	const stopped = -1.0 // pas de vérification en cours
	for _, x := range []struct {
		name     string
		reads    []float64
		rechecks int
		status   string
	}{
		{"faite", []float64{0, 0.3, 0.8, stopped, stopped}, 0, StFailed},
		{"faite, un seul relevé", []float64{0.5, stopped, stopped}, 0, StFailed},
		{"annulée dans la file", []float64{0, 0, stopped, stopped}, 1, StChecking},
	} {
		at := stopped
		rechecks := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var out interface{}
			switch {
			case r.URL.Path == "/api/engines":
				out = []map[string]string{{"id": "hoard", "role": "hoard"}}
			case strings.HasSuffix(r.URL.Path, "/verify"):
				rechecks++
				out = map[string]string{"status": "ok"}
			default:
				row := map[string]interface{}{"info_hash": h, "name": "R", "state": "stopped", "progress": 0.95, "checking_progress": nil}
				if at != stopped {
					row["state"], row["checking_progress"] = "checking_files", at
				}
				out = row
			}
			json.NewEncoder(w).Encode(out)
		}))
		q, err := client.New(client.Options{Kind: "hydranos", URL: srv.URL, Pass: "cle"})
		if err != nil {
			t.Fatal(err)
		}
		e := &Engine{rows: map[string]*Row{}, watches: map[string]*watch{}, final: map[string]WatchState{}}
		e.watches[h] = &watch{Key: "k", Name: "R", Client: "c1", InfoHash: h, Status: StChecking, Since: time.Now()}
		for _, at = range x.reads {
			l, err := q.List(context.Background(), []string{h})
			if err != nil || len(l) != 1 {
				t.Fatalf("%s : %v %v", x.name, l, err)
			}
			e.step(context.Background(), q, h, map[string]client.Torrent{h: l[0]})
		}
		srv.Close()
		if st, _ := e.WatchOf(h); rechecks != x.rechecks || st.Status != x.status {
			t.Errorf("%s : %d relances, %+v", x.name, rechecks, st)
		}
	}
}
