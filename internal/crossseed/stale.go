package crossseed

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/V3x0rV3x/D3X/internal/client"
	"github.com/V3x0rV3x/D3X/internal/journal"
	"github.com/V3x0rV3x/D3X/internal/v3x"
)

// Stale : un torrent du client qui annonce à V3X alors que le tracker ne le
// connaît plus : sa fiche a été retirée, remplacée ou archivée, ou V3X n'a
// jamais eu ce hash. Il ne seede plus pour personne ici et son tracker est en
// erreur dans le client, où rien ne le signale sans faire défiler les
// torrents un à un (YataReborn, forum V3X, 11/12/26).
type Stale struct {
	Hash       string `json:"hash"`
	Client     string `json:"client"`
	ClientName string `json:"clientName,omitempty"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	Status     string `json:"status"` // removed, trumped, archived, unknown
	Why        string `json:"why"`
	// Current : le même contenu est en ligne sous cette autre fiche V3X.
	CurrentID   string `json:"currentId,omitempty"`
	CurrentName string `json:"currentName,omitempty"`
	// Others : les autres trackers du torrent. D3X ne propose de le retirer
	// du client que s'il n'annonce qu'à V3X.
	Others []string `json:"others,omitempty"`
}

// staleKey : la clé d'un torrent dans son client.
func staleKey(clientID, hash string) string { return clientID + "|" + strings.ToLower(hash) }

// announceHashes : les info-hash qu'un torrent annonce, en minuscules et sur
// 40 caractères (le hash v2 s'annonce tronqué).
func announceHashes(t client.Torrent) []string {
	var out []string
	for _, h := range append([]string{t.Hash}, t.Hashes...) {
		h = strings.ToLower(strings.TrimSpace(h))
		if len(h) > 40 {
			h = h[:40]
		}
		if len(h) != 40 || strings.Trim(h, "0123456789abcdef") != "" || slices.Contains(out, h) {
			continue
		}
		out = append(out, h)
	}
	return out
}

// staleWhy : la phrase montrée au membre.
func staleWhy(u *v3x.Unregistered) string {
	switch u.Status {
	case "trumped":
		return "sa fiche a été remplacée par une meilleure version"
	case "archived":
		return "sa fiche a été archivée"
	case "removed":
		if u.Inactive {
			return "sa fiche a été retirée pour inactivité (plus aucun seeder) : la release est libre au réupload"
		}
		if u.Own && strings.TrimSpace(u.Reason) != "" {
			return "ta fiche a été retirée (motif : " + strings.TrimSpace(u.Reason) + ")"
		}
		return "sa fiche a été retirée"
	}
	return "V3X ne connaît pas ce torrent (fiche supprimée, ou torrent jamais publié ici)"
}

// findStale demande à V3X lesquels des torrents du client qui annoncent chez
// lui son tracker refuse. Un torrent n'est retenu que si TOUS ses info-hash
// sont refusés (un hybride s'annonce sous deux). dead : les mêmes, par clé
// (voir staleKey), pour que l'analyse ne les compte plus comme « Seedé pour
// V3X ». Un site qui ne connaît pas cette vérification ne donne rien.
func findStale(ctx context.Context, v *v3x.Client, retry *v3x.Retry, lists []Listed) (stale []Stale, dead map[string]bool, err error) {
	type cand struct {
		tg Target
		t  client.Torrent
	}
	var cands []cand
	var hashes []string
	seen := map[string]bool{}
	for _, l := range lists {
		for _, t := range l.List {
			if !slices.ContainsFunc(t.Trackers, isV3XHost) {
				continue
			}
			cands = append(cands, cand{l.Target, t})
			for _, h := range announceHashes(t) {
				if !seen[h] {
					seen[h] = true
					hashes = append(hashes, h)
				}
			}
		}
	}
	dead = map[string]bool{}
	gone := map[string]*v3x.Unregistered{}
	for i := 0; i < len(hashes); i += v3x.UnregisteredSize {
		res, err := v.Unregistered(ctx, retry, hashes[i:min(i+v3x.UnregisteredSize, len(hashes))])
		if err != nil {
			return nil, dead, err
		}
		if res == nil {
			return nil, dead, nil
		}
		for h, u := range res {
			gone[h] = u
		}
	}
	for _, c := range cands {
		hs := announceHashes(c.t)
		var hit *v3x.Unregistered
		for _, h := range hs {
			u := gone[h]
			if u == nil {
				hit = nil
				break
			}
			// La fiche connue l'emporte sur le hash inconnu (le v2 d'un hybride).
			if hit == nil || (hit.Status == "unknown" && u.Status != "unknown") {
				hit = u
			}
		}
		if hit == nil {
			continue
		}
		dead[staleKey(c.tg.ID, c.t.Hash)] = true
		s := Stale{Hash: strings.ToLower(c.t.Hash), Client: c.tg.ID, ClientName: c.tg.Name, Name: c.t.Name, Size: c.t.TotalSize, Status: hit.Status, Why: staleWhy(hit), Others: addHosts(nil, c.t.Trackers)}
		if hit.Current != nil {
			s.CurrentID, s.CurrentName = hit.Current.ID, hit.Current.Name
		}
		stale = append(stale, s)
	}
	sort.SliceStable(stale, func(i, j int) bool { return strings.ToLower(stale[i].Name) < strings.ToLower(stale[j].Name) })
	return stale, dead, nil
}

// Stale renvoie les torrents du client que le tracker de V3X refuse, tels
// que la dernière analyse les a trouvés.
func (e *Engine) Stale() []Stale {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]Stale{}, e.stale...)
}

// RemoveStale retire du client un torrent que V3X ne connaît plus. Les
// fichiers ne sont jamais touchés. Refusé s'il annonce aussi ailleurs : il
// seede peut-être pour un autre tracker.
func (e *Engine) RemoveStale(clientID, hash string) error {
	hash = strings.ToLower(strings.TrimSpace(hash))
	e.mu.Lock()
	var found *Stale
	for i := range e.stale {
		if e.stale[i].Client == clientID && e.stale[i].Hash == hash {
			s := e.stale[i]
			found = &s
		}
	}
	e.mu.Unlock()
	if found == nil {
		return errors.New("ce torrent n'est plus dans la liste, relance l'analyse")
	}
	if len(found.Others) > 0 {
		return errors.New("ce torrent annonce aussi à d'autres trackers : D3X ne le retire pas, enlève seulement l'adresse de V3X dans ton client")
	}
	env, err := e.clients()
	if err != nil {
		return err
	}
	t := env.Get(clientID)
	if t == nil {
		return env.Unreachable(clientID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := t.Client.RemoveKeepFiles(ctx, hash); err != nil {
		// Déjà retiré à la main : la ligne part quand même.
		lst, lerr := t.Client.List(ctx, []string{hash})
		if lerr != nil || hasHash(lst, hash) {
			return err
		}
	}
	journal.Add(journal.Event{Kind: "removed", Name: found.Name, InfoHash: hash, Detail: "retiré du client (sa fiche n'est plus sur V3X), fichiers intacts"})
	e.mu.Lock()
	e.stale = slices.DeleteFunc(e.stale, func(s Stale) bool { return s.Client == clientID && s.Hash == hash })
	e.touch()
	e.mu.Unlock()
	return nil
}
