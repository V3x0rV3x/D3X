package v3x

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// SeedStatus : ce que le site attend du seed du membre (hit and run à
// régler) et les relais ouverts (releases rares à reprendre, avec prime).
type SeedStatus struct {
	HnR struct {
		Enabled              bool      `json:"enabled"`
		MinSeedHours         int       `json:"minSeedHours"`
		WindowDays           int       `json:"windowDays"`
		MaxActive            int       `json:"maxActive"`
		UploaderMinSeedHours int       `json:"uploaderMinSeedHours"`
		UploaderSafeSeeders  int       `json:"uploaderSafeSeeders"`
		Exempt               bool      `json:"exempt"`
		Active               int       `json:"active"`
		Items                []HnRItem `json:"items"`
	} `json:"hnr"`
	Relays struct {
		Prime        int     `json:"prime"`
		MaxPaid      int     `json:"maxPaid"`
		SustainHours int     `json:"sustainHours"`
		Items        []Relay `json:"items"`
	} `json:"relays"`
}

// HnRItem : une release à seeder encore pour éviter un hit and run.
type HnRItem struct {
	InfoHash        string    `json:"infoHash"`
	TorrentID       string    `json:"torrentId"`
	Name            string    `json:"name"`
	SeedSeconds     int64     `json:"seedSeconds"`
	RequiredSeconds int64     `json:"requiredSeconds"`
	Deadline        time.Time `json:"deadline"`
	HnR             bool      `json:"hnr"` // hit and run déjà marqué
	Uploader        bool      `json:"uploader"`
	Seeders         int       `json:"seeders"`
	SeedingNow      bool      `json:"seedingNow"` // vu en seed par le tracker
}

// Relay : release rare lâchée par un membre ; prime au repreneur.
type Relay struct {
	InfoHash  string    `json:"infoHash"`
	TorrentID string    `json:"torrentId"`
	Name      string    `json:"name"`
	Seeders   int       `json:"seeders"`
	Until     time.Time `json:"until"`
}

// SeedStatus lit l'état du seed du membre.
func (c *Client) SeedStatus(ctx context.Context) (*SeedStatus, error) {
	var out SeedStatus
	if err := c.doJSON(ctx, &Retry{}, http.MethodGet, "/api/d3x/seed-status", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Request : une demande ouverte sur V3X.
type Request struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Year         string `json:"year"`
	MediaType    string `json:"mediaType"` // movie, tv
	TmdbID       int    `json:"tmdbId"`
	Quality      string `json:"quality"`
	Sources      string `json:"sources"`
	Language     string `json:"language"`
	CategorySlug string `json:"categorySlug"`
	Reward       int    `json:"reward"` // jetons pour qui la remplit
	Mine         bool   `json:"mine"`
}

// Requests liste les demandes ouvertes.
func (c *Client) Requests(ctx context.Context) ([]Request, error) {
	var out struct {
		Requests []Request `json:"requests"`
	}
	if err := c.doJSON(ctx, &Retry{}, http.MethodGet, "/api/d3x/requests", nil, &out); err != nil {
		return nil, err
	}
	return out.Requests, nil
}

// Propose propose une release publiée pour une demande.
func (c *Client) Propose(ctx context.Context, requestID, torrentID string) error {
	return c.doJSON(ctx, nil, http.MethodPost, "/api/d3x/requests/"+url.PathEscape(requestID)+"/propose", map[string]string{"torrentId": torrentID}, nil)
}

// FileMatch : un torrent V3X qui contient un fichier de la taille cherchée.
// File : le nom de ce fichier dans la fiche (sans dossier), quand V3X le donne.
type FileMatch struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	File      string `json:"file,omitempty"`
	InfoHash  string `json:"infoHash"`
	Size      int64  `json:"size"`
	FileCount int    `json:"fileCount"`
	Seeders   int    `json:"seeders"`
	Leechers  int    `json:"leechers"`
}

// MatchFilesSize : au plus 1000 tailles par appel.
const MatchFilesSize = 1000

// MatchFiles cherche les torrents qui contiennent un fichier de ces tailles
// (gros fichiers seulement : ni nom ni chemin ne sont envoyés).
func (c *Client) MatchFiles(ctx context.Context, r *Retry, sizes []int64) (map[int64][]FileMatch, error) {
	var out struct {
		Matches map[string][]FileMatch `json:"matches"`
	}
	if err := c.doJSON(ctx, r, http.MethodPost, "/api/d3x/match-files", map[string]interface{}{"sizes": sizes}, &out); err != nil {
		return nil, err
	}
	res := make(map[int64][]FileMatch, len(out.Matches))
	for k, v := range out.Matches {
		if n, err := strconv.ParseInt(k, 10, 64); err == nil {
			res[n] = v
		}
	}
	return res, nil
}

// Unregistered : un torrent que le tracker de V3X refuse (« unregistered ») :
// sa fiche a été retirée, remplacée ou archivée, ou V3X ne connaît pas ce
// hash (Status « unknown »). Reason n'est donnée qu'à l'uploadeur de la fiche
// (Own). Inactive : retirée pour inactivité, donc libre au réupload. Current :
// la fiche en ligne du même contenu, s'il y en a une.
type Unregistered struct {
	Hash     string `json:"hash"`
	Status   string `json:"status"` // removed, trumped, archived, unknown
	Name     string `json:"name,omitempty"`
	Own      bool   `json:"own,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Inactive bool   `json:"inactive,omitempty"`
	Current  *struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"current,omitempty"`
}

// UnregisteredSize : au plus 2000 info-hash par appel.
const UnregisteredSize = 2000

// Unregistered demande à V3X lesquels de ces info-hash son tracker refuse.
// Seuls ceux de torrents qui annoncent déjà à V3X sont envoyés : rien que le
// tracker ne reçoive pas à chaque annonce. Un site qui ne connaît pas encore
// cette route (404) ne répond rien, sans erreur.
func (c *Client) Unregistered(ctx context.Context, r *Retry, hashes []string) (map[string]*Unregistered, error) {
	var out struct {
		Gone []*Unregistered `json:"gone"`
	}
	err := c.doJSON(ctx, r, http.MethodPost, "/api/d3x/registered", map[string]interface{}{"hashes": hashes}, &out)
	var ae *APIError
	if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	res := make(map[string]*Unregistered, len(out.Gone))
	for _, g := range out.Gone {
		if g != nil && g.Hash != "" {
			res[strings.ToLower(g.Hash)] = g
		}
	}
	return res, nil
}

// TeamPolicy : une team dont le réupload est interdit (« forbidden ») ou soumis
// à son accord (« ask »). Allowed : le membre en fait partie ou a leur accord.
// Policy « banned » : un tag de groupe refusé sur V3X (liste du staff), Name
// est alors le tag et Reason la raison donnée par V3X.
type TeamPolicy struct {
	Name    string   `json:"name"`
	Tags    []string `json:"tags"`
	Policy  string   `json:"policy"`
	Allowed bool     `json:"allowed"`
	Reason  string   `json:"reason,omitempty"`
}

// TeamPolicies liste les teams dont le réupload n'est pas libre, puis les tags
// de groupes refusés sur V3X.
func (c *Client) TeamPolicies(ctx context.Context) ([]TeamPolicy, error) {
	var out struct {
		Teams      []TeamPolicy `json:"teams"`
		BannedTags []struct {
			Tag    string `json:"tag"`
			Reason string `json:"reason"`
		} `json:"bannedTags"`
	}
	if err := c.doJSON(ctx, &Retry{}, http.MethodGet, "/api/d3x/team-policies", nil, &out); err != nil {
		return nil, err
	}
	list := out.Teams
	for _, b := range out.BannedTags {
		if b.Tag != "" {
			list = append(list, TeamPolicy{Name: b.Tag, Tags: []string{b.Tag}, Policy: "banned", Reason: b.Reason})
		}
	}
	return list, nil
}
