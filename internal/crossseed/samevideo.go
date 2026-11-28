package crossseed

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/V3x0rV3x/D3X/internal/client"
	"github.com/V3x0rV3x/D3X/internal/config"
	"github.com/V3x0rV3x/D3X/internal/links"
	"github.com/V3x0rV3x/D3X/internal/torrent"
	"github.com/V3x0rV3x/D3X/internal/v3x"
)

// « Même vidéo sur V3X » à ajouter (YataReborn, 28/11/26 : God Save the Tuche,
// la fiche V3X ajoute un .nfo dans le dossier ; L'Homme Parfait, la fiche V3X
// est le .mkv seul, sa copie un dossier avec le .mkv et un .nfo). La vidéo est
// la même à l'octet près, seule la forme change : la release V3X est posée sur
// ta copie, et s'il lui manque des fichiers, ce ne sont que de petites annexes
// (.nfo, image, sous-titre : mêmes limites que « À compléter » de la
// Médiathèque) que le client télécharge après la vérification. Les fichiers de
// ta copie que la fiche n'a pas sont ignorés. Le torrent ne démarre que si
// tout le reste est vérifié ; une annexe ne prend jamais la place d'un fichier
// qui existe déjà.

// sameVideoCanAdd : texte d'une ligne « Même vidéo » qu'on peut ajouter.
const sameVideoCanAdd = " : D3X peut la poser sur ta copie (le client ne télécharge au plus que de petits fichiers annexes, .nfo ou sous-titres)"

// pairSubset associe les fichiers de la release V3X (v) à ceux de ta copie
// (local) de même taille, comme planRenames, mais sans exiger le même nombre :
// les fichiers V3X sans équivalent sont rendus dans missing, ceux de ta copie
// en trop sont ignorés.
func pairSubset(v, local []torrent.File) (pairs []client.Rename, missing []torrent.File) {
	bySize := map[int64][]int{}
	for i, f := range local {
		bySize[f.Size] = append(bySize[f.Size], i)
	}
	type cand struct {
		vi, li int
		score  float64
	}
	var cands []cand
	for vi, f := range v {
		for _, li := range bySize[f.Size] {
			cands = append(cands, cand{vi, li, pairScore(f.Path, local[li].Path)})
		}
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score > cands[j].score
		}
		if v[cands[i].vi].Path != v[cands[j].vi].Path {
			return v[cands[i].vi].Path < v[cands[j].vi].Path
		}
		return local[cands[i].li].Path < local[cands[j].li].Path
	})
	to := make([]int, len(v))
	for i := range to {
		to[i] = -1
	}
	lUsed := make([]bool, len(local))
	for _, c := range cands {
		if to[c.vi] >= 0 || lUsed[c.li] {
			continue
		}
		to[c.vi], lUsed[c.li] = c.li, true
	}
	for vi, f := range v {
		if to[vi] < 0 {
			missing = append(missing, f)
			continue
		}
		pairs = append(pairs, client.Rename{Index: f.Index, From: f.Path, To: local[to[vi]].Path})
	}
	return pairs, missing
}

// biggestPaired : le plus gros fichier de la release V3X (la vidéo) est bien
// un de ceux de ta copie.
func biggestPaired(v []torrent.File, pairs []client.Rename) bool {
	big := -1
	for i, f := range v {
		if big < 0 || f.Size > v[big].Size {
			big = i
		}
	}
	if big < 0 {
		return false
	}
	for _, p := range pairs {
		if p.Index == v[big].Index {
			return true
		}
	}
	return false
}

// extraDir : les fichiers de ta copie sont ceux de la release V3X rangés dans
// un dossier de plus (« Film/Film.mkv » contre « Film.mkv ») : la release V3X
// se pose dans ce dossier, sans rien renommer. "" et true : mêmes chemins.
func extraDir(pairs []client.Rename) (string, bool) {
	dir, first := "", true
	for _, p := range pairs {
		d := ""
		if p.To != p.From {
			if !strings.HasSuffix(p.To, "/"+p.From) {
				return "", false
			}
			d = strings.TrimSuffix(p.To, "/"+p.From)
		}
		if !first && d != dir {
			return "", false
		}
		dir, first = d, false
	}
	return dir, !first
}

// mapMissing : où ranger les annexes manquantes pour qu'elles tombent à côté
// de ta copie. Quand tous les fichiers appariés changent de racine de la même
// façon (« Release.V3X/x » devient « Ta.Copie/x », ou « x » seul), les annexes
// suivent ; si les noms changent aussi, elles vont à la racine de ta copie
// (« Ta.Copie/… ») plutôt que dans un dossier à part ; sinon elles gardent le
// chemin de la release V3X.
func mapMissing(pairs []client.Rename, missing []torrent.File) []client.Rename {
	root, prefix, ok := "", "", len(pairs) > 0
	lroot, okRoot := "", len(pairs) > 0
	for i, p := range pairs {
		j := strings.IndexByte(p.From, '/')
		if j <= 0 {
			ok, okRoot = false, false
			break
		}
		lr := ""
		if k := strings.IndexByte(p.To, '/'); k > 0 {
			lr = p.To[:k]
		}
		rest := p.From[j+1:]
		pre, same := "", p.To == rest || strings.HasSuffix(p.To, "/"+rest)
		if same {
			pre = strings.TrimSuffix(p.To, rest)
		}
		if i == 0 {
			root, prefix, lroot, ok = p.From[:j], pre, lr, same
			continue
		}
		if p.From[:j] != root {
			ok, okRoot = false, false
			break
		}
		if !same || pre != prefix {
			ok = false
		}
		if lr != lroot {
			okRoot = false
		}
	}
	out := make([]client.Rename, 0, len(missing))
	for _, f := range missing {
		to := f.Path
		if rest, under := strings.CutPrefix(f.Path, root+"/"); under {
			switch {
			case ok:
				to = prefix + rest
			case okRoot && lroot != "":
				to = lroot + "/" + rest
			case okRoot:
				to = rest
			}
		}
		out = append(out, client.Rename{Index: f.Index, From: f.Path, To: to})
	}
	return out
}

// freeFor : les annexes à télécharger ne doivent rien écraser. Un chemin pris
// par un fichier de ta copie (une autre annexe sous le même nom) ou présent
// sur le disque est refusé, comme un disque qu'on ne peut pas vérifier.
func freeFor(targets []string, local []torrent.File, lookup lookupFunc) error {
	localSet := map[string]bool{}
	for _, f := range local {
		localSet[strings.ToLower(f.Path)] = true
	}
	for _, rel := range targets {
		if localSet[strings.ToLower(rel)] {
			return errors.New("« " + rel + " » existe déjà dans ta copie, avec un autre contenu : le télécharger l'écraserait")
		}
		exists, supported, err := lookup(rel)
		if err != nil {
			return errors.New("vérification du disque impossible : " + err.Error())
		}
		if !supported {
			return errors.New("D3X ne peut pas vérifier le disque de ton client (nécessaire avant de télécharger les petits fichiers manquants) : client sur la même machine, qBittorrent 5 ou Deluge, ou indique où D3X voit ce dossier")
		}
		if exists {
			return errors.New("« " + rel + " » existe déjà sur le disque : le télécharger l'écraserait")
		}
	}
	return nil
}

// addSameVideo : la release V3X posée sur ta copie, dans le client tg qui l'a.
// Dans l'ordre : même rangement (aucun renommage, n'importe quel client),
// dossier de la fiche retiré (qBittorrent), renommages dans le client, liens
// physiques dans le dossier de liens.
func (e *Engine) addSameVideo(ctx context.Context, env *Env, tg Target, r *Row) (string, string) {
	q, cfg := tg.Client, WithCategory(env.Cfg, r.category)
	link := e.linkerFor(cfg, tg)
	m := r.Match
	raw, err := env.V3X.DownloadTorrent(ctx, &v3x.Retry{}, m.ID)
	if err != nil {
		return StSameVideo, err.Error()
	}
	t, err := torrent.Parse(raw)
	if err != nil {
		return StSameVideo, "le .torrent reçu de V3X est illisible"
	}
	if !strings.EqualFold(t.InfoHash, m.InfoHash) {
		return StSameVideo, "le .torrent reçu ne correspond pas à la fiche (info-hash différent)"
	}
	files, _, err := q.Files(ctx, r.hash)
	if err != nil {
		return StSameVideo, "fichiers de ta copie illisibles : " + err.Error()
	}
	var local []torrent.File
	for _, f := range files {
		if !torrent.IsPadPath(f.Path) {
			local = append(local, f)
		}
	}
	if len(local) == 0 {
		return StSameVideo, "fichiers de ta copie illisibles"
	}
	root := local[0].Path
	if i := strings.IndexByte(root, '/'); i >= 0 {
		root = root[:i]
	}
	save, ok := saveDir(r.contentPath, root)
	if !ok && len(local) == 1 {
		save, ok = saveDir(r.contentPath, local[0].Path)
	}
	if !ok {
		return StSameVideo, "emplacement de ta copie introuvable dans le client"
	}
	pairs, missing := pairSubset(t.Files, local)
	if !biggestPaired(t.Files, pairs) {
		return StSameVideo, "la vidéo de la release V3X n'a pas d'équivalent de même taille dans ta copie"
	}
	var minP float64
	if len(missing) > 0 {
		_, p, ok := completable(t, missing)
		if !ok {
			return StSameVideo, fmt.Sprintf("il manque à ta copie %d fichier%s de la release V3X, pas seulement de petites annexes (.nfo, image, sous-titre) : ajout impossible", len(missing), plural(len(missing)))
		}
		minP = p
	}
	all, err := q.List(ctx, nil)
	if err != nil {
		return StSameVideo, err.Error()
	}
	done := func(hash string, err error, detail string) (string, string) {
		if err != nil {
			var le *LinkError
			switch {
			case errors.Is(err, ErrInClient):
				return StInClient, ""
			case errors.As(err, &le):
				return StSameVideo, le.Reason
			case hash == "":
				return StSameVideo, err.Error()
			}
			return StFailed, err.Error()
		}
		if minP > 0 {
			e.allowMissing(hash, minP)
			n := len(missing)
			detail += map[bool]string{true: " ; après la vérification, le client télécharge le petit fichier manquant, puis seede", false: fmt.Sprintf(" ; après la vérification, le client télécharge les %d petits fichiers manquants, puis seede", n)}[n == 1]
		}
		return StChecking, detail
	}
	missRen := mapMissing(pairs, missing)

	// 1. Même rangement : la release V3X tombe telle quelle sur ta copie, au
	//    besoin dans son dossier (fiche au fichier seul, copie en dossier).
	if d, ok := extraDir(pairs); ok {
		dest := save
		if d != "" {
			dest = clientJoin(save, d)
		}
		targets := make([]string, len(missing))
		for i, f := range missing {
			targets[i] = f.Path
		}
		inLocal := local
		if d != "" {
			// Chemins de ta copie vus depuis ce dossier.
			inLocal = nil
			for _, f := range local {
				if strings.HasPrefix(f.Path, d+"/") {
					inLocal = append(inLocal, torrent.File{Path: strings.TrimPrefix(f.Path, d+"/"), Size: f.Size})
				}
			}
		}
		if len(targets) > 0 {
			if err := freeFor(targets, inLocal, diskLookup(ctx, q, dest, tg.PathMap)); err != nil {
				return StSameVideo, err.Error()
			}
		}
		hash, err := e.AddAndVerify(ctx, tg, cfg, r.Key, m.ID, raw, dest)
		where := "sur ta copie, rien ne bouge sur le disque"
		if d != "" {
			where = "dans le dossier « " + d + " » de ta copie, rien ne bouge sur le disque"
		}
		return done(hash, err, "posée "+where)
	}

	ren := append(append([]client.Rename{}, pairs...), missRen...)
	missTo := make([]string, len(missRen))
	for i, p := range missRen {
		missTo[i] = p.To
	}
	// 2. La fiche range seulement ta copie dans un dossier en plus : ajoutée
	//    sans ce dossier, aucun renommage.
	if wr := wrappedRoot(ren); wr != "" && canStripRoot(q) {
		if len(missTo) > 0 {
			if err := freeFor(missTo, local, diskLookup(ctx, q, save, tg.PathMap)); err != nil {
				return StSameVideo, err.Error()
			}
		}
		hash, _, err := e.addAndRename(ctx, tg, cfg, r.Key, m.ID, raw, save, ren, true)
		return done(hash, err, "ajoutée sans le dossier « "+wr+" » du .torrent, rien ne bouge sur le disque")
	}
	// 3. Renommages dans le client.
	var renErr error
	if q.CanRename() {
		lookup := diskLookup(ctx, q, save, tg.PathMap)
		renErr = renameSafe(ren, local, save, r.contentPath, all, lookup)
		if renErr == nil && len(missTo) > 0 {
			renErr = freeFor(missTo, local, lookup)
		}
		if renErr == nil {
			hash, n, err := e.addAndRename(ctx, tg, cfg, r.Key, m.ID, raw, save, ren, false)
			return done(hash, err, fmt.Sprintf("%d nom%s ajusté%s dans le client, rien ne bouge sur le disque", n, plural(n), plural(n)))
		}
	}
	// 4. Liens physiques dans le dossier de liens : ta copie n'est pas touchée,
	//    les annexes sont téléchargées à côté des liens.
	if link != nil {
		if minP > 0 && cfg.Links.Symbolic {
			return StSameVideo, "compléter n'est pas possible avec des liens symboliques : le client doit pouvoir écrire les morceaux qui touchent tes fichiers"
		}
		return e.sameVideoLinked(ctx, tg, cfg, r, link, raw, t, save, pairs, all, done)
	}
	if renErr != nil {
		return StSameVideo, renErr.Error() + " : ajout à faire à la main"
	}
	return StSameVideo, q.Kind() + " ne sait pas renommer les fichiers d'un torrent : ajout impossible (ou active les liens dans les réglages)"
}

// sameVideoLinked : comme addLinked, pour les seuls fichiers appariés ; les
// annexes manquantes seront téléchargées dans le dossier de liens.
func (e *Engine) sameVideoLinked(ctx context.Context, tg Target, cfg *config.Config, r *Row, link Linker, raw []byte, t *torrent.Torrent, save string, pairs []client.Rename, all []client.Torrent, done func(string, error, string) (string, string)) (string, string) {
	dir := strings.TrimSpace(tg.LinksDir)
	size := map[int]int64{}
	for _, f := range t.Files {
		size[f.Index] = f.Size
	}
	roots := map[string]bool{}
	lp := make([]links.Pair, 0, len(pairs))
	for _, p := range pairs {
		root := p.From
		if i := strings.IndexByte(root, '/'); i >= 0 {
			root = root[:i]
		}
		roots[root] = true
		lp = append(lp, links.Pair{Src: clientJoin(save, p.To), Dst: clientJoin(dir, p.From), Size: size[p.Index]})
	}
	for root := range roots {
		if occupied(all, clientJoin(dir, root)) {
			return StSameVideo, "« " + root + " » est déjà l'emplacement d'un torrent dans ton dossier de liens"
		}
	}
	hash, err := e.linkAndAdd(ctx, tg, cfg, link, dir, lp, r.Key, r.Match.ID, raw)
	return done(hash, err, fmt.Sprintf("%d lien%s physique%s dans « %s », ta copie n'est pas touchée", len(lp), plural(len(lp)), plural(len(lp)), dir))
}
