package publish

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/V3x0rV3x/D3X/internal/crossseed"
	"github.com/V3x0rV3x/D3X/internal/maketorrent"
	"github.com/V3x0rV3x/D3X/internal/source"
	"github.com/V3x0rV3x/D3X/internal/torrent"
)

// reusable dit si le .torrent t décrit exactement le plan p : mêmes chemins
// et tailles, sans bourrage, morceaux de taille raisonnable. Les empreintes
// suivent l'ordre des fichiers du .torrent, qui peut différer du tri du plan :
// files est la liste du plan dans cet ordre. Sinon, why dit l'écart.
func reusable(p *maketorrent.Plan, t *torrent.Torrent) (files []maketorrent.Entry, why string) {
	if t.ContentHash != p.ContentHash {
		return nil, "contenu différent"
	}
	pl := t.PieceLength
	if pl < maketorrent.MinPieceLength || pl > maketorrent.MaxPieceLength || pl&(pl-1) != 0 || int64(len(t.Pieces)) != 20*((p.Total+pl-1)/pl) {
		return nil, fmt.Sprintf("pièces de %d octets", pl)
	}
	byPath := make(map[string]maketorrent.Entry, len(p.Files))
	for _, f := range p.Files {
		key := p.Name
		if !p.Single {
			key = p.Name + "/" + f.Rel
		}
		byPath[key] = f
	}
	files = make([]maketorrent.Entry, len(t.Files))
	for i, f := range t.Files {
		e, ok := byPath[f.Path]
		if !ok {
			return nil, "contenu différent"
		}
		files[i] = e
	}
	return files, ""
}

// sameData relit quelques morceaux de chaque fichier sur la source et les
// compare aux empreintes de t : files est la liste rendue par reusable. Un
// fichier plus petit qu'un morceau n'en contient aucun : on relit alors le
// morceau qui le commence, à cheval sur les fichiers voisins.
func sameData(ctx context.Context, src source.Source, t *torrent.Torrent, files []maketorrent.Entry) bool {
	for i, f := range t.Files {
		n, err := t.VerifyFile(f, crossseed.VerifiedPerFile, func(off, size int64) ([]byte, error) {
			return src.ReadAt(ctx, files[i].Abs, off, size)
		})
		if err != nil || n < 0 {
			return false
		}
		if f.Size == 0 || len(t.InnerPieces(f, 1)) > 0 {
			continue
		}
		ok, err := t.VerifyFirstPiece(i, func(k int, off, size int64) ([]byte, error) {
			return src.ReadAt(ctx, files[k].Abs, off, size)
		})
		if err != nil || !ok {
			return false
		}
	}
	return true
}

// reuseFromClients cherche, dans tous les clients réglés, un torrent de même
// nom et de même taille que le plan, où qu'il soit rangé et quel que soit son
// avancement : les empreintes valent pour toute copie des mêmes fichiers. Le
// premier dont le .torrent décrit exactement le plan, et dont quelques
// morceaux de chaque fichier se retrouvent sur la source, sert à refaire le
// .torrent avec ses empreintes. Aucune erreur n'est remontée : ok vaut faux,
// et le journal dit pourquoi, sauf pour un job annulé.
func reuseFromClients(ctx context.Context, env *crossseed.Env, src source.Source, p *maketorrent.Plan, createdBy string) (raw []byte, pieceLength int64, ok bool) {
	logf := func(format string, a ...any) {
		if !errors.Is(ctx.Err(), context.Canceled) {
			log.Printf("reprise du .torrent de %s : "+format, append([]any{p.Name}, a...)...)
		}
	}
	lists, down := crossseed.ListAll(ctx, env)
	for _, d := range down {
		logf("liste de %s illisible : %s", d.Name, d.Error)
	}
	for _, l := range lists {
		for _, e := range l.List {
			if e.Name != p.Name || e.TotalSize != p.Total {
				continue
			}
			b, err := l.Target.Client.Export(ctx, e.Hash)
			if err != nil {
				logf("export de %s impossible : %v", e.Hash, err)
				continue
			}
			t, err := torrent.Parse(b)
			if err != nil {
				logf(".torrent de %s illisible : %v", e.Hash, err)
				continue
			}
			files, why := reusable(p, t)
			if files == nil {
				logf("%s ne correspond pas : %s", e.Hash, why)
				continue
			}
			if !sameData(ctx, src, t, files) {
				logf("%s : les données lues ne correspondent pas à ses empreintes", e.Hash)
				continue
			}
			q := *p
			q.Files = files
			out, err := q.Encode(t.PieceLength, t.Pieces, createdBy)
			if err != nil {
				logf("encodage impossible : %v", err)
				continue
			}
			logf("empreintes de %s reprises", e.Hash)
			return out, t.PieceLength, true
		}
	}
	return nil, 0, false
}
