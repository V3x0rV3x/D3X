package crossseed

import (
	"context"
	"encoding/json"
	"os"
	"time"

	"github.com/V3x0rV3x/D3X/internal/client"
	"github.com/V3x0rV3x/D3X/internal/config"
)

// Un client qui ajoute avec l'interdiction de télécharger (Hydranos, « seed
// only ») la perd le temps de compléter une release. Ses fichiers sont des
// liens vers ceux du membre : une fois complète, l'interdiction est remise,
// pour qu'aucune vérification ultérieure ne retélécharge par-dessus. La liste
// des releases ouvertes survit à un redémarrage de D3X.

const openFile = "completing.json"

// startIncomplete démarre sous 100 % une release que le membre a demandé de
// compléter. Le seul endroit où D3X laisse un client télécharger.
func (e *Engine) startIncomplete(ctx context.Context, q client.Client, clientID, h string) error {
	c, ok := q.(client.Completer)
	if !ok {
		return q.Start(ctx, h)
	}
	lifted, err := c.StartIncomplete(ctx, h)
	if lifted { // même si le démarrage a échoué ensuite
		e.mu.Lock()
		if e.open == nil {
			e.open = map[string]*openTorrent{}
		}
		e.open[h] = &openTorrent{Client: clientID}
		e.saveOpenLocked()
		e.mu.Unlock()
	}
	return err
}

func (e *Engine) anyOpen() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.open) > 0
}

// reblock remet l'interdiction sur les releases devenues complètes. Client
// injoignable ou refus : on réessaie au passage suivant.
func (e *Engine) reblock(env *Env) {
	byClient := map[string][]string{}
	e.mu.Lock()
	for h, o := range e.open {
		byClient[o.Client] = append(byClient[o.Client], h)
	}
	e.mu.Unlock()
	for id, hashes := range byClient {
		t := env.Get(id)
		if t == nil {
			if id != "" && env.Cfg != nil && env.Cfg.Client(id) == nil {
				e.closeOpen(hashes...) // client retiré des réglages
			}
			continue
		}
		c, ok := t.Client.(client.Completer)
		if !ok {
			e.closeOpen(hashes...) // l'identifiant désigne un autre type de client
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		if lst, err := t.Client.List(ctx, hashes); err == nil {
			byHash := map[string]client.Torrent{}
			for _, x := range lst {
				byHash[x.Hash] = x
			}
			for _, h := range hashes {
				x, there := byHash[h]
				if e.goneOpen(h, there) || (there && !x.Checking && x.Progress >= 1 && c.BlockDownload(ctx, h) == nil) {
					e.closeOpen(h)
				}
			}
		}
		cancel()
	}
}

// goneOpen : absent du client depuis assez longtemps pour le dire retiré.
func (e *Engine) goneOpen(h string, there bool) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	o := e.open[h]
	switch {
	case o == nil:
		return false
	case there:
		o.MissSince = time.Time{}
		return false
	case o.MissSince.IsZero():
		o.MissSince = time.Now()
	}
	return time.Since(o.MissSince) >= missGrace
}

func (e *Engine) closeOpen(hashes ...string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, h := range hashes {
		delete(e.open, h)
	}
	e.saveOpenLocked()
}

func (e *Engine) loadOpen() {
	p, err := config.Path(openFile)
	if err != nil {
		return
	}
	if b, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(b, &e.open)
	}
}

func (e *Engine) saveOpenLocked() {
	if b, err := json.Marshal(e.open); err == nil {
		_ = config.WriteFileAtomic(openFile, b)
	}
}
