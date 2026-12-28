package crossseed

import (
	"context"
	"errors"
	"testing"

	"github.com/V3x0rV3x/D3X/internal/client"
)

type openClient struct {
	stepClient
	list     []client.Torrent
	startErr error
	blockErr error
	blocks   int
}

func (o *openClient) List(context.Context, []string) ([]client.Torrent, error) { return o.list, nil }
func (o *openClient) StartIncomplete(context.Context, string) (bool, error)    { return true, o.startErr }
func (o *openClient) BlockDownload(context.Context, string) error {
	o.blocks++
	return o.blockErr
}

// L'interdiction levée pour compléter une release est remise à 100 %, pas
// avant, même après un redémarrage de D3X ou un démarrage d'abord refusé.
func TestReblockOnceComplete(t *testing.T) {
	isolatedConfig(t)
	const h = "fedcba9876543210fedcba9876543210fedcba98"
	q := &openClient{startErr: errors.New("refusé")}
	first := &Engine{}
	if err := first.startIncomplete(context.Background(), q, "c1", h); err == nil || !first.anyOpen() {
		t.Fatalf("démarrage refusé : %v, suivie %v", err, first.anyOpen())
	}
	e := &Engine{} // D3X redémarre
	e.loadOpen()
	env := &Env{Targets: []Target{{ID: "c1", Client: q}}}
	pass := func(what string, blocks int, open bool, l ...client.Torrent) {
		t.Helper()
		q.list = l
		e.reblock(env)
		if q.blocks != blocks || e.anyOpen() != open {
			t.Fatalf("%s : %d remises, suivie %v", what, q.blocks, e.anyOpen())
		}
	}
	pass("absente un instant", 0, true)
	pass("en téléchargement", 0, true, client.Torrent{Hash: h, Progress: 0.99, Downloading: true})
	pass("en vérification", 0, true, client.Torrent{Hash: h, Progress: 1, Checking: true})
	q.blockErr = errors.New("refusé")
	pass("remise refusée", 1, true, client.Torrent{Hash: h, Progress: 1})
	q.blockErr = nil
	pass("complète", 2, false, client.Torrent{Hash: h, Progress: 1})
	again := &Engine{}
	if again.loadOpen(); again.anyOpen() {
		t.Fatal("encore suivie après la remise")
	}
}
