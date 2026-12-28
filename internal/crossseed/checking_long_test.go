package crossseed

import (
	"context"
	"testing"
	"time"

	"github.com/V3x0rV3x/D3X/internal/client"
)

// Client simulé : seule la liste, le démarrage et la vérification comptent.
type stepClient struct {
	client.Client
	starts, rechecks int
}

func (s *stepClient) Start(context.Context, string) error   { s.starts++; return nil }
func (s *stepClient) Stop(context.Context, string) error    { return nil }
func (s *stepClient) Recheck(context.Context, string) error { s.rechecks++; return nil }

// Un client qui retient l'ajout pour le prouver (Hydranos) le dit « en
// vérification » aussi longtemps qu'il le veut : step ne compte aucun délai
// sur un torrent en vérification, ne relance rien, et ne démarre qu'à la fin,
// une fois complet.
func TestStepLongChecking(t *testing.T) {
	isolatedConfig(t)
	const h = "0123456789abcdef0123456789abcdef01234567"
	e := &Engine{rows: map[string]*Row{}, watches: map[string]*watch{}, final: map[string]WatchState{}}
	// Ajouté il y a dix minutes (bien au-delà de recheckGap et missGrace).
	e.watches[h] = &watch{Key: "k", Name: "Release.X", Client: "c1", InfoHash: h, Status: StChecking, Since: time.Now().Add(-10 * time.Minute)}
	q := &stepClient{}
	ctx := context.Background()
	state := func() string {
		e.mu.Lock()
		defer e.mu.Unlock()
		return e.watches[h].Status
	}
	checking := map[string]client.Torrent{h: {Hash: h, Checking: true, Progress: 0}}
	for i := 0; i < 5; i++ {
		e.step(ctx, q, h, checking)
		if state() != StChecking || q.starts != 0 || q.rechecks != 0 {
			t.Fatalf("passe %d : %s, démarrages %d, revérifications %d", i, state(), q.starts, q.rechecks)
		}
	}
	// La retenue se termine : complet, arrêté (il a été ajouté ainsi) → démarré.
	done := map[string]client.Torrent{h: {Hash: h, Progress: 1, Stopped: true}}
	e.step(ctx, q, h, done)
	if q.starts != 1 || q.rechecks != 0 {
		t.Fatalf("fin de retenue : démarrages %d, revérifications %d", q.starts, q.rechecks)
	}
	if st, ok := e.WatchOf(h); !ok || st.Status != StSeeding {
		t.Fatalf("fin de retenue : %v %v", st, ok)
	}
}

// Client simulé qui sait passer un torrent en gestion automatique.
type autoClient struct {
	stepClient
	auto []string
}

func (a *autoClient) AutoManage(_ context.Context, t client.Torrent) (bool, error) {
	a.auto = append(a.auto, t.Hash)
	return true, nil
}

// Réglage « gestion automatique » (YataReborn, 21/11/26) : demandée au client
// au démarrage du seed d'un torrent vérifié à 100 %, et seulement si le
// réglage est allumé.
func TestStepAutoManage(t *testing.T) {
	isolatedConfig(t)
	const h = "89abcdef0123456789abcdef0123456789abcdef"
	ctx := context.Background()
	done := map[string]client.Torrent{h: {Hash: h, Progress: 1, Stopped: true, Category: "tv", SavePath: "/data/tv"}}
	for _, on := range []bool{false, true} {
		e := &Engine{rows: map[string]*Row{}, watches: map[string]*watch{}, final: map[string]WatchState{}, autoTMM: on}
		e.watches[h] = &watch{Key: "k", Name: "Release.Y", Client: "c1", InfoHash: h, Status: StChecking, Since: time.Now().Add(-10 * time.Minute)}
		q := &autoClient{}
		e.step(ctx, q, h, done)
		want := 0
		if on {
			want = 1
		}
		if q.starts != 1 || len(q.auto) != want {
			t.Fatalf("réglage %v : démarrages %d, gestion automatique %v", on, q.starts, q.auto)
		}
	}
}

// Client simulé qui interdit de télécharger tant qu'on ne complète pas.
type completeClient struct {
	stepClient
	completes int
}

func (c *completeClient) StartIncomplete(context.Context, string) (bool, error) {
	c.completes++
	return true, nil
}
func (c *completeClient) BlockDownload(context.Context, string) error { return nil }

// Sous 100 %, seul un ajout « à compléter » a le droit de télécharger ; un
// cross-seed ordinaire reste à l'arrêt, et un ajout complet démarre sans que
// l'interdiction soit levée.
func TestStepOnlyCompletesWhenAsked(t *testing.T) {
	isolatedConfig(t)
	const h = "fedcba9876543210fedcba9876543210fedcba98"
	for _, x := range []struct {
		name              string
		min, at           float64
		starts, completes int
		status            string
	}{
		{"à compléter", 0.9, 0.95, 0, 1, StSeeding},
		{"ordinaire", 0, 0.95, 0, 0, StFailed},
		{"complet", 0, 1, 1, 0, StSeeding},
	} {
		e := &Engine{rows: map[string]*Row{}, watches: map[string]*watch{}, final: map[string]WatchState{}}
		e.watches[h] = &watch{Key: "k", Name: "Release.Z", Client: "c1", InfoHash: h, Status: StChecking, Since: time.Now(),
			SawChecking: true, CheckMoved: true, MinProgress: x.min, EndAt: time.Now().Add(-time.Hour), EndProgress: x.at}
		q := &completeClient{}
		e.step(context.Background(), q, h, map[string]client.Torrent{h: {Hash: h, Progress: x.at, Stopped: true}})
		st, _ := e.WatchOf(h)
		if q.starts != x.starts || q.completes != x.completes || st.Status != x.status {
			t.Errorf("%s : démarrages %d, complétés %d, état %s", x.name, q.starts, q.completes, st.Status)
		}
	}
}
