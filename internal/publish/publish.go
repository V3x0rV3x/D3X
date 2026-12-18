// Package publish mène une publication de bout en bout : liste des fichiers,
// doublon cherché AVANT de hacher, hachage en tâche de fond pendant que le
// membre remplit sa fiche, publication, puis seed sur les mêmes fichiers (ajout
// à l'arrêt, vérification, démarrage à 100 %).
package publish

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/V3x0rV3x/D3X/internal/audio"
	"github.com/V3x0rV3x/D3X/internal/client"
	"github.com/V3x0rV3x/D3X/internal/config"
	"github.com/V3x0rV3x/D3X/internal/crossseed"
	"github.com/V3x0rV3x/D3X/internal/journal"
	"github.com/V3x0rV3x/D3X/internal/maketorrent"
	"github.com/V3x0rV3x/D3X/internal/pathmap"
	"github.com/V3x0rV3x/D3X/internal/releases"
	"github.com/V3x0rV3x/D3X/internal/source"
	"github.com/V3x0rV3x/D3X/internal/torrent"
	"github.com/V3x0rV3x/D3X/internal/v3x"
)

// États d'une tâche.
const (
	StHashing    = "hashing"
	StReady      = "ready" // .torrent prêt
	StPublishing = "publishing"
	StSeeding    = "seeding" // publiée, ajout au client en cours ou fait
	StDone       = "done"    // publiée (seed suivi par le moteur de cross-seed)
	StError      = "error"
)

// Clients fournit V3X, les réglages et les clients torrent joignables.
type Clients = crossseed.Clients

// File est un fichier de la release, tel que la page le voit.
type File struct {
	Rel   string `json:"rel"`
	Size  int64  `json:"size"`
	Video bool   `json:"video"`
	Audio bool   `json:"audio,omitempty"`
}

// Job est une publication en cours.
type Job struct {
	ID          string   `json:"id"`
	Path        string   `json:"path"`
	Name        string   `json:"name"`
	Single      bool     `json:"single"`
	Files       []File   `json:"files"`
	Skipped     []string `json:"skipped,omitempty"`
	Total       int64    `json:"total"`
	PieceLength int64    `json:"pieceLength"`
	MainFile    int      `json:"mainFile"` // index du plus gros fichier vidéo, sinon audio (MediaInfo)
	// NameFromVideo : nom de release proposé à la place de celui du dossier,
	// repris de sa vidéo principale (releases.NameFromVideo) ; vide sinon.
	NameFromVideo string `json:"nameFromVideo,omitempty"`
	// Album : tags et qualité des pistes, quand la release en est un.
	Audio *audio.Album `json:"audio,omitempty"`
	// La release a des vidéos et des pistes audio : la page propose de la
	// basculer d'album en vidéo, ou l'inverse (SetMusic).
	HasVideo  bool       `json:"hasVideo,omitempty"`
	HasAudio  bool       `json:"hasAudio,omitempty"`
	Duplicate *v3x.Match `json:"duplicate,omitempty"`
	Gone      *v3x.Gone  `json:"gone,omitempty"`
	State     string     `json:"state"`
	Hashed    int64      `json:"hashed"`
	FromCache bool       `json:"fromCache"`
	InfoHash  string     `json:"infoHash,omitempty"`
	Error     string     `json:"error,omitempty"`
	ErrorBody string     `json:"errorBody,omitempty"`
	// DupError : la recherche de doublon sur V3X n'a pas répondu (la raison) ;
	// Duplicate et Gone ne disent alors rien. Publier passe outre (le site
	// refuse un doublon à l'envoi) ; le Lot ne range pas la release sans savoir.
	DupError string `json:"-"`
	// Le client torrent qui seedera la release (identifiant et nom), et où
	// il voit le dossier qui la contient.
	Client     string                `json:"client"`
	ClientName string                `json:"clientName"`
	ClientDir  string                `json:"clientDir"`
	MapGuess   *pathmap.Rule         `json:"mapGuess,omitempty"`
	MapVotes   int                   `json:"mapVotes"`
	Published  *v3x.Uploaded         `json:"published,omitempty"`
	Seed       *crossseed.WatchState `json:"seed,omitempty"`
	SeedError  string                `json:"seedError,omitempty"`
	// Freeleech de 7 jours demandé avec la publication (case de Publier) : ce
	// que le site a débité, ou pourquoi il ne l'a pas activé. La release, elle,
	// est publiée dans les deux cas.
	Boost      *v3x.Boosted `json:"boost,omitempty"`
	BoostError string       `json:"boostError,omitempty"`
	// SeedOnly : rien n'est publié, la release déjà sur V3X à l'identique est
	// mise en seed avec ces fichiers (SeedExisting).
	SeedOnly bool   `json:"seedOnly,omitempty"`
	SeedNote string `json:"seedNote,omitempty"` // « déjà dans ton client »
	// Seed par liens (Réglages ▸ Liens ▸ « Mes publications aussi ») : la
	// release est rangée dans le dossier de liens du client, ses fichiers
	// étant des liens vers l'original, comme pour les autres trackers.
	// LinksDir : ce dossier, vu par le client (vide : il n'en a pas, Links
	// reste faux). Le membre peut changer Links jusqu'à l'envoi.
	Links    bool   `json:"links"`
	LinksDir string `json:"linksDir,omitempty"`
	// Après l'ajout au client : « links » ou « origin », et la raison du
	// repli sur les fichiers d'origine quand les liens étaient demandés.
	SeedVia   string `json:"seedVia,omitempty"`
	LinksNote string `json:"linksNote,omitempty"`

	// Source des fichiers (ce PC ou la seedbox) et son nom pour la page.
	Source string `json:"source"`

	plan    *maketorrent.Plan
	src     source.Source
	exclude []string
	raw     []byte
	cancel  context.CancelFunc
}

// Manager garde les publications de la session.
type Manager struct {
	clients Clients
	engine  *crossseed.Engine
	version string

	mu   sync.Mutex
	jobs map[string]*Job
}

// New crée le gestionnaire.
func New(c Clients, e *crossseed.Engine, version string) *Manager {
	return &Manager{clients: c, engine: e, version: version, jobs: map[string]*Job{}}
}

var videoExt = map[string]bool{".mkv": true, ".mp4": true, ".avi": true, ".m2ts": true, ".ts": true, ".mov": true, ".wmv": true, ".webm": true, ".mpg": true, ".mpeg": true, ".m4v": true, ".iso": true, ".vob": true}

// kind : la plus grosse vidéo et la plus grosse piste d'une release (-1 si
// aucune), et si c'est un album (audio.Dominates).
type kind struct {
	mainVideo, mainAudio int
	album                bool
}

func kindOf(plan *maketorrent.Plan) kind {
	k := kind{mainVideo: -1, mainAudio: -1}
	var bestVideo, bestAudio, videoBytes, audioBytes int64 = -1, -1, 0, 0
	for i, f := range plan.Files {
		if videoExt[strings.ToLower(path.Ext(f.Rel))] {
			videoBytes += f.Size
			if f.Size > bestVideo {
				bestVideo, k.mainVideo = f.Size, i
			}
		}
		if audio.IsAudio(f.Rel) {
			audioBytes += f.Size
			if f.Size > bestAudio {
				bestAudio, k.mainAudio = f.Size, i
			}
		}
	}
	k.album = k.mainAudio >= 0 && (k.mainVideo < 0 || audio.Dominates(audioBytes, videoBytes))
	return k
}

// SetMusic corrige D3X quand il s'est trompé de genre sur une release qui a
// des vidéos et des pistes (Indrop, 28/10/26) : en album, les pistes sont
// lues à la demande et MediaInfo passe sur la plus grosse ; en vidéo, l'album
// est oublié et MediaInfo repasse sur la plus grosse vidéo.
func (m *Manager) SetMusic(id string, music bool) error {
	m.mu.Lock()
	j := m.jobs[id]
	m.mu.Unlock()
	if j == nil {
		return errors.New("publication inconnue")
	}
	k := kindOf(j.plan)
	if !music {
		if k.mainVideo < 0 {
			return errors.New("cette release n'a aucune vidéo")
		}
		m.mu.Lock()
		j.Audio, j.MainFile = nil, k.mainVideo
		j.NameFromVideo = releases.NameFromVideo(j.plan, k.mainVideo)
		m.mu.Unlock()
		return nil
	}
	if k.mainAudio < 0 {
		return errors.New("cette release n'a aucune piste audio")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	a, err := j.src.Audio(ctx, j.plan, j.exclude)
	if err != nil {
		return errors.New("pistes illisibles : " + err.Error())
	}
	if a == nil || len(a.Tracks) == 0 {
		return errors.New("aucune piste audio lisible dans cette release")
	}
	m.mu.Lock()
	j.Audio, j.MainFile, j.NameFromVideo = a, k.mainAudio, ""
	m.mu.Unlock()
	return nil
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Start liste la release, cherche un doublon sur V3X et lance le hachage.
func (m *Manager) Start(src source.Source, where string) (*Job, error) {
	return m.StartCtx(context.Background(), src, where)
}

// StartCtx : Start avec le contexte de l'appelant. Le Lot y met son Retry
// (v3x.WithRetry) : la recherche de doublon attend alors la pause demandée par
// le site au lieu d'échouer. Le hachage, lui, ne dépend jamais de parent.
func (m *Manager) StartCtx(parent context.Context, src source.Source, where string) (*Job, error) {
	if err := private(src, where); err != nil {
		return nil, err
	}
	env, err := m.clients()
	if err != nil {
		return nil, err
	}
	v, cfg := env.V3X, env.Cfg
	ctx0, cancel0 := context.WithTimeout(parent, 2*time.Minute)
	defer cancel0()
	exclude := cfg.ExcludeList()
	plan, err := src.Scan(ctx0, where, exclude)
	if err != nil {
		return nil, err
	}
	j := &Job{ID: newID(), Path: plan.Root, Name: plan.Name, Single: plan.Single, Skipped: plan.Skipped, Total: plan.Total, PieceLength: plan.PieceLength, MainFile: -1, State: StHashing, plan: plan, src: src, exclude: exclude, Source: src.Label()}
	for _, f := range plan.Files {
		ext := strings.ToLower(path.Ext(f.Rel))
		j.Files = append(j.Files, File{Rel: f.Rel, Size: f.Size, Video: videoExt[ext], Audio: audio.IsAudio(f.Rel)})
	}
	k := kindOf(plan)
	j.HasVideo, j.HasAudio = k.mainVideo >= 0, k.mainAudio >= 0
	if k.album {
		// Album (sans vidéo, ou l'audio pèse plus lourd) : tags et qualité lus
		// là où sont les fichiers ; MediaInfo sur la plus grosse piste.
		j.MainFile = k.mainAudio
		if a, err := src.Audio(ctx0, plan, exclude); err == nil {
			j.Audio = a
		}
	} else if k.mainVideo >= 0 {
		j.MainFile = k.mainVideo
		j.NameFromVideo = releases.NameFromVideo(plan, j.MainFile)
	}

	// Doublon : mêmes fichiers (ou mêmes tailles au-delà de 100 Mio) déjà sur V3X.
	dctx, dcancel := context.WithTimeout(parent, v3x.Timeout(parent, 20*time.Second))
	res, err := v.MatchBatch(dctx, nil, []v3x.MatchItem{{Key: "0", ContentHash: plan.ContentHash, SizeHash: plan.SizeHash, Total: plan.Total}})
	dcancel()
	if err != nil {
		j.DupError = err.Error()
	} else if d := res["0"]; d != nil && d.Kind == "gone" {
		// Fiche retirée : pas un doublon (le site accepte de republier ce
		// contenu), mais la page le signale et le lot ne la publie pas seul.
		j.Gone = d.Gone
	} else {
		j.Duplicate = d
	}

	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	// Le client qui seedera, et où il voit le dossier parent.
	j.setPlace(pick(ctx, env, src, src.Dir(plan.Root)), cfg)

	// L'annulation existe avant le hachage : posée dans la goroutine, elle
	// manquait à un Cancel arrivé juste après Start (le Lot annule tout de
	// suite un doublon), et le hachage tournait jusqu'au bout sans job pour
	// l'arrêter (bertho-zero, ticket n°3, 27/10/26 : 23 hachages à la fois,
	// 3,3 Gio de mémoire après une simulation interrompue puis reprise).
	hctx, hcancel := context.WithCancel(context.Background())
	j.cancel = hcancel
	m.mu.Lock()
	m.jobs[j.ID] = j
	m.mu.Unlock()
	go m.hash(hctx, j)
	return j, nil
}

func (m *Manager) hash(ctx context.Context, j *Job) {
	raw, cached, err := j.src.Hash(ctx, j.plan, j.exclude, "D3X "+m.version, func(done, total int64) {
		m.mu.Lock()
		j.Hashed = done
		m.mu.Unlock()
	})
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		if j.State == StHashing {
			j.State, j.Error = StError, err.Error()
		}
		return
	}
	t, perr := torrent.Parse(raw)
	// Fichier pas fini (des morceaux de zéros) : V3X refuserait ce .torrent,
	// et personne ne pourrait le finir. Rien n'est envoyé (dann, 24/11/26).
	if perr == nil {
		if e := t.EmptyMedia(); e != nil {
			if j.State == StHashing {
				j.State, j.Error = StError, IncompleteText(e)
			}
			return
		}
	}
	j.raw, j.FromCache, j.Hashed = raw, cached, j.Total
	if perr == nil {
		j.InfoHash = strings.ToLower(t.InfoHash)
	}
	if j.State == StHashing {
		j.State = StReady
	}
}

// IncompleteText : le refus d'un fichier pas fini, en clair.
func IncompleteText(e *torrent.Empty) string {
	mib := (e.Bytes + 1<<19) >> 20
	if mib < 1 {
		mib = 1
	}
	return "« " + path.Base(e.File) + " » n'est pas complet : " + strconv.FormatInt(mib, 10) +
		" Mio sont vides (des zéros à la place des données). Il est sans doute encore en téléchargement dans ton client : attends qu'il affiche 100 % (au besoin, force une revérification), vérifie qu'il se lit jusqu'au bout, puis relance la publication."
}

// Busy dit si une publication est en route (hachage, envoi au site, seed).
func (m *Manager) Busy() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.State == StHashing || j.State == StPublishing || j.State == StSeeding {
			return true
		}
	}
	return false
}

// Get renvoie une copie de la tâche, avec l'état du seed.
func (m *Manager) Get(id string) (*Job, bool) {
	m.mu.Lock()
	j := m.jobs[id]
	if j == nil {
		m.mu.Unlock()
		return nil, false
	}
	c := *j
	m.mu.Unlock()
	if (c.Published != nil || c.SeedOnly) && c.InfoHash != "" {
		if st, ok := m.engine.WatchOf(c.InfoHash); ok {
			c.Seed = &st
		}
	}
	return &c, true
}

// Cancel abandonne une publication pas encore envoyée.
func (m *Manager) Cancel(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.jobs[id]
	if j == nil || j.Published != nil || j.State == StPublishing {
		return
	}
	if j.cancel != nil {
		j.cancel()
	}
	delete(m.jobs, id)
}

// ReadFile lit un morceau d'un fichier de la release (MediaInfo dans la page),
// sur ce PC ou sur la seedbox. Seuls les fichiers de cette release sont lisibles.
func (m *Manager) ReadFile(ctx context.Context, id string, index int, off, n int64) ([]byte, int64, error) {
	m.mu.Lock()
	j := m.jobs[id]
	if j == nil || index < 0 || index >= len(j.plan.Files) {
		m.mu.Unlock()
		return nil, 0, errors.New("fichier inconnu")
	}
	f, src := j.plan.Files[index], j.src
	m.mu.Unlock()
	if off < 0 || off > f.Size || n <= 0 {
		return nil, f.Size, nil
	}
	if n > 32<<20 {
		n = 32 << 20
	}
	if off+n > f.Size {
		n = f.Size - off
	}
	b, err := src.ReadAt(ctx, f.Abs, off, n)
	return b, f.Size, err
}

// FilePath : le chemin réel d'un fichier de la release (MediaInfo calculé
// par le binaire, sur ce PC). Faux si la publication ou l'index est inconnu.
func (m *Manager) FilePath(id string, index int) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.jobs[id]
	if j == nil || j.plan == nil || index < 0 || index >= len(j.plan.Files) {
		return "", false
	}
	return j.plan.Files[index].Abs, true
}

// Download renvoie les informations de la release pour la fiche.
func (m *Manager) Download(id string) (v3x.FicheDownload, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.jobs[id]
	if j == nil {
		return v3x.FicheDownload{}, false
	}
	return v3x.FicheDownload{Name: j.Name, TotalSize: j.Total, FileCount: len(j.Files)}, true
}

// SetClientDir corrige le dossier vu par le client. Renvoie la règle à
// retenir pour les prochaines publications (nil si le chemin est le même des
// deux côtés) et le client qu'elle concerne.
func (m *Manager) SetClientDir(id, dir string) (*pathmap.Rule, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.jobs[id]
	if j == nil {
		return nil, "", errors.New("publication inconnue")
	}
	if j.Published != nil || j.State == StPublishing || j.State == StSeeding || j.State == StDone {
		return nil, "", errors.New("release déjà envoyée : son dossier ne change plus")
	}
	j.ClientDir = strings.TrimSpace(dir)
	j.MapGuess = nil
	parent := j.src.Dir(j.Path)
	if j.ClientDir == "" || j.ClientDir == parent {
		return nil, j.Client, nil
	}
	return &pathmap.Rule{From: parent, To: j.ClientDir}, j.Client, nil
}

// SetClient change le client qui seedera la release (avant l'envoi) : le
// dossier vu par ce client est recalculé.
func (m *Manager) SetClient(id, clientID string) error {
	m.mu.Lock()
	j := m.jobs[id]
	if j == nil {
		m.mu.Unlock()
		return errors.New("publication inconnue")
	}
	if j.Published != nil || j.State == StPublishing || j.State == StSeeding || j.State == StDone {
		m.mu.Unlock()
		return errors.New("release déjà envoyée : elle reste dans son client")
	}
	src, parent := j.src, j.src.Dir(j.Path)
	m.mu.Unlock()
	env, err := m.clients()
	if err != nil {
		return err
	}
	t := env.Get(clientID)
	if t == nil {
		return env.Unreachable(clientID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var list []client.Torrent
	if !pathmap.Covers(parent, t.PathMap) {
		list, _ = t.Client.List(ctx, nil)
	}
	pl := place(*t, list, parent, src.Names(ctx, parent), onMachine(src, t.Host))
	m.mu.Lock()
	j.setPlace(pl, env.Cfg)
	m.mu.Unlock()
	return nil
}

// SetLinks : la release partira par liens (on) ou sur ses fichiers d'origine,
// au choix du membre jusqu'à l'envoi.
func (m *Manager) SetLinks(id string, on bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.jobs[id]
	if j == nil {
		return errors.New("publication inconnue")
	}
	if j.Published != nil || j.State == StPublishing || j.State == StSeeding || j.State == StDone {
		return errors.New("release déjà envoyée : son rangement ne change plus")
	}
	if on && j.LinksDir == "" {
		return errors.New("ce client n'a pas de dossier de liens (Réglages ▸ Liens)")
	}
	j.Links = on
	return nil
}

// seed ajoute le .torrent au client : par liens si la tâche le demande, sinon
// sur les fichiers d'origine. Liens impossibles (rien n'est entré dans le
// client) : repli sur l'origine, raison gardée dans LinksNote. Renvoie
// l'erreur de l'ajout retenu, ErrInClient comprise.
func (m *Manager) seed(ctx context.Context, j *Job, t crossseed.Target, cfg *config.Config, key, id string, raw []byte) error {
	m.mu.Lock()
	viaLinks, clientDir := j.Links, j.ClientDir
	m.mu.Unlock()
	// Dossier de ce PC resté sans traduction pour un client sous Linux : il ne
	// le lirait pas (ftpktf, 7/11/26). Rien n'est ajouté, le membre corrige
	// l'emplacement ou déclare le dossier.
	if clientDir != "" {
		if list, lerr := t.Client.List(ctx, nil); lerr == nil && crossseed.ForeignDir(clientDir, list) {
			return crossseed.ForeignDirError(clientDir, t.Name)
		}
	}
	note, via := "", "origin"
	var err error
	if viaLinks {
		_, err = m.engine.AddLinked(ctx, t, cfg, key, id, raw, clientDir)
		var le *crossseed.LinkError
		if errors.As(err, &le) {
			note = "liens impossibles : " + le.Reason
		} else {
			via = "links"
		}
		if errors.Is(err, crossseed.ErrInClient) {
			via = "" // elle est là où elle était déjà, les liens sont retirés
		}
	}
	if via == "origin" {
		// Le client lira les fichiers d'origine : les voit-il (meptalon) ?
		unseen := ""
		if clientDir != "" {
			unseen = crossseed.UnseenRelease(ctx, t.Client, clientDir, raw)
		}
		if unseen != "" {
			err = crossseed.UnseenError(unseen, t.Name)
		} else {
			_, err = m.engine.AddAndVerify(ctx, t, cfg, key, id, raw, clientDir)
		}
	}
	m.mu.Lock()
	j.SeedVia, j.LinksNote = via, note
	if note != "" {
		j.Links = false
	}
	m.mu.Unlock()
	return err
}

// clientSees refuse l'envoi quand le client choisi dit ne voir ni les
// fichiers de la release, ni (seed par liens) son dossier de liens. Un client
// qui ne sait pas répondre laisse passer. Le membre corrige, puis renvoie.
func (m *Manager) clientSees(ctx context.Context, env *crossseed.Env, j *Job, raw []byte) error {
	m.mu.Lock()
	clientID, dir, viaLinks, linksDir := j.Client, j.ClientDir, j.Links, j.LinksDir
	m.mu.Unlock()
	t := env.Get(clientID)
	if t == nil || dir == "" {
		return nil
	}
	p := crossseed.UnseenRelease(ctx, t.Client, dir, raw)
	if p == "" {
		return nil
	}
	// Par liens, le client lira son dossier de liens, pas l'origine.
	if viaLinks && linksDir != "" && crossseed.Unseen(ctx, t.Client, []string{linksDir}) == "" {
		return nil
	}
	return crossseed.UnseenError(p, t.Name)
}

// placement : un client et où il voit le dossier d'une release.
type placement struct {
	t     crossseed.Target
	dir   string
	guess *pathmap.Rule
	votes int
}

// setPlace pose le client, le dossier qu'il voit, et le seed par liens : le
// réglage, si ce client a un dossier de liens.
func (j *Job) setPlace(p placement, cfg *config.Config) {
	j.Client, j.ClientName, j.ClientDir, j.MapGuess, j.MapVotes = p.t.ID, p.t.Name, p.dir, p.guess, p.votes
	j.LinksDir = strings.TrimSpace(p.t.LinksDir)
	j.Links = cfg != nil && cfg.Links.On && cfg.Links.Publish && j.LinksDir != ""
}

// place : où le client t voit le dossier parent. Règle enregistrée, sinon
// devinée d'après les torrents qu'il a déjà dans ce dossier (list), sinon le
// même chemin. votes : torrents du client rangés dans ce dossier. local : le
// client tourne sur la machine des fichiers.
func place(t crossseed.Target, list []client.Torrent, parent string, names []string, local bool) placement {
	p := placement{t: t, dir: parent}
	if pathmap.Covers(parent, t.PathMap) {
		p.dir = pathmap.ToClient(parent, t.PathMap)
		return p
	}
	if len(list) == 0 {
		return p
	}
	paths := make([]string, 0, len(list))
	for _, x := range list {
		paths = append(paths, x.ContentPath)
	}
	if rule, n := pathmap.SuggestNames(parent, names, paths); n > 0 {
		p.votes = n
		// Client sur ce PC et même lecteur Windows des deux côtés : il voit ce
		// dossier tel quel, rien à traduire. Un autre dossier du même disque
		// aux mêmes noms n'est qu'une autre copie (cross-seed, Encrypted_Shards
		// 21/11). Un lecteur réseau vu autrement par le client reste deviné.
		if rule.To != "" && !(local && winVolume(parent) != "" && winVolume(parent) == winVolume(rule.To)) {
			p.guess = &rule
			p.dir = rule.To
		}
	}
	return p
}

// winVolume : le lecteur (« c: ») ou le partage (« \\nas\films ») d'un chemin
// Windows, en minuscules ; "" pour un autre chemin.
func winVolume(p string) string {
	if len(p) >= 2 && p[1] == ':' {
		return strings.ToLower(p[:2])
	}
	if strings.HasPrefix(p, `\\`) {
		if parts := strings.SplitN(p[2:], `\`, 3); len(parts) >= 2 && parts[0] != "" && parts[1] != "" {
			return strings.ToLower(`\\` + parts[0] + `\` + parts[1])
		}
	}
	return ""
}

// pick choisit le client qui seedera une release du dossier parent : celui
// dont la correspondance de dossiers couvre ce dossier ; sinon celui qui
// seede déjà le plus de torrents rangés dans ce dossier ; sinon un client
// qui tourne sur la machine des fichiers (ce PC, ou la seedbox) ; sinon le
// premier. Le membre peut en choisir un autre avant l'envoi.
func pick(ctx context.Context, env *crossseed.Env, src source.Source, parent string) placement {
	for _, t := range env.Targets {
		if pathmap.Covers(parent, t.PathMap) {
			return place(t, nil, parent, nil, false)
		}
	}
	lists, _ := crossseed.ListAll(ctx, env)
	names := src.Names(ctx, parent)
	var best *placement
	for _, l := range lists {
		p := place(l.Target, l.List, parent, names, onMachine(src, l.Target.Host))
		if p.votes > 0 && (best == nil || p.votes > best.votes) {
			best = &p
		}
	}
	if best != nil {
		return *best
	}
	for _, t := range env.Targets {
		if onMachine(src, t.Host) {
			return place(t, nil, parent, nil, false)
		}
	}
	return place(env.Targets[0], nil, parent, nil, false)
}

// onMachine : le client d'hôte host tourne-t-il là où sont les fichiers ?
func onMachine(src source.Source, host string) bool {
	host = strings.ToLower(strings.Trim(host, "[]"))
	if host == "" {
		return false
	}
	if src.ID() == "local" {
		return host == "127.0.0.1" || host == "localhost" || host == "::1"
	}
	label := src.Label() // « user@hôte »
	if i := strings.LastIndexByte(label, '@'); i >= 0 {
		label = label[i+1:]
	}
	return strings.EqualFold(label, host)
}

// Publish envoie la release au site puis la met en seed. fields : les champs
// de la fiche (mêmes noms que la page d'upload du site).
func (m *Manager) Publish(id string, fields map[string]string) error {
	return m.PublishCtx(context.Background(), id, fields, false)
}

// PublishCtx : Publish, avec les valeurs de parent (le Retry du Lot,
// v3x.WithRetry : un 429 à l'envoi attend la pause demandée puis renvoie).
// L'envoi continue après le retour : l'annulation de parent ne l'arrête pas.
// boost : offrir aussi 7 jours de freeleech à la release, dès qu'elle est sur
// V3X et avant le seed (les téléchargements automatiques partent aussitôt).
func (m *Manager) PublishCtx(parent context.Context, id string, fields map[string]string, boost bool) error {
	m.mu.Lock()
	j := m.jobs[id]
	if j == nil {
		m.mu.Unlock()
		return errors.New("publication inconnue")
	}
	if j.State != StReady || j.raw == nil {
		state := j.State
		m.mu.Unlock()
		if state == StHashing {
			return errors.New("le .torrent n'est pas encore prêt : attends la fin du hachage")
		}
		return errors.New("cette publication n'est plus disponible")
	}
	j.State, j.Error, j.ErrorBody = StPublishing, "", ""
	j.Boost, j.BoostError = nil, ""
	raw, name, clientID := j.raw, j.Name, j.Client
	m.mu.Unlock()

	go func() {
		env, err := m.clients()
		ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), v3x.Timeout(parent, 5*time.Minute))
		defer cancel()
		var up *v3x.Uploaded
		if err == nil {
			// Avant l'envoi : une release que le client ne pourra pas lire
			// partirait sans source (meptalon, 9/11/26).
			err = m.clientSees(ctx, env, j, raw)
		}
		if err == nil {
			up, err = env.V3X.Upload(ctx, name+".torrent", raw, fields)
		}
		if err != nil {
			m.mu.Lock()
			j.State, j.Error = StReady, err.Error()
			var ue *v3x.UploadError
			if errors.As(err, &ue) {
				j.Error, j.ErrorBody = ue.Code, string(ue.Body)
			}
			m.mu.Unlock()
			return
		}
		m.mu.Lock()
		j.Published, j.State = up, StSeeding
		if up.InfoHash != "" {
			j.InfoHash = strings.ToLower(up.InfoHash)
		}
		m.mu.Unlock()
		journal.Add(journal.Event{Kind: "published", Name: name, InfoHash: up.InfoHash, ID: up.ID, Detail: statusLabel(up.Status), Path: j.src.Key(j.Path)})

		// Freeleech demandé : un refus n'annule rien, la release est publiée.
		if boost {
			b, berr := env.V3X.Boost(ctx, up.ID)
			m.mu.Lock()
			if berr != nil {
				j.BoostError = boostRefusal(berr)
			} else {
				j.Boost = b
			}
			kind, detail := "boost_failed", j.BoostError
			m.mu.Unlock()
			if berr == nil {
				kind, detail = "boost", "7 jours offerts, "+thousands(b.Cost)+" jetons débités"
			}
			journal.Add(journal.Event{Kind: kind, Name: name, InfoHash: up.InfoHash, ID: up.ID, Detail: detail})
		}

		// Seed : le .torrent du site (avec ta passkey), dans le client
		// choisi, sur les fichiers d'origine ou par liens.
		seedErr := ""
		torrentRaw, err := env.V3X.OwnTorrent(ctx, up.ID)
		if err == nil {
			if t := env.Get(clientID); t == nil {
				err = env.Unreachable(clientID)
			} else {
				err = m.seed(ctx, j, *t, pubConfig(env.Cfg), "pub:"+id, up.ID, torrentRaw)
			}
			if errors.Is(err, crossseed.ErrInClient) {
				err = nil
			}
		}
		if err != nil {
			seedErr = err.Error()
		}
		m.mu.Lock()
		j.State, j.SeedError = StDone, seedErr
		m.mu.Unlock()
	}()
	return nil
}

// thousands écrit un nombre à la française (« 2 500 »).
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + " " + s[i:]
	}
	return s
}

// boostRefusal dit en clair pourquoi le site n'a pas activé le freeleech.
// Rien n'est débité dans ces cas.
func boostRefusal(err error) string {
	var ae *v3x.APIError
	if !errors.As(err, &ae) {
		return "le freeleech n'a pas pu être activé (" + err.Error() + "), rien n'a été débité"
	}
	switch ae.Code {
	case "insufficient_bonus":
		return "pas assez de jetons pour le freeleech, rien n'a été débité"
	case "already_freeleech", "global_freeleech":
		return "la fiche est déjà en freeleech, rien n'a été débité"
	case "boost_limit":
		return "tu as déjà offert 5 freeleech ces 7 derniers jours, rien n'a été débité"
	case "busy":
		return "un autre achat de freeleech était en cours sur ton compte, rien n'a été débité"
	}
	if ae.Status == http.StatusNotFound {
		return "le site n'a pas activé le freeleech, rien n'a été débité"
	}
	return "le freeleech n'a pas pu être activé (" + ae.Code + "), rien n'a été débité"
}

// SeedExisting : la release est déjà sur V3X à l'identique (Turias, 22/10/26 :
// Publier renvoyait vers Cross-seed, qui ne voit que ce qui est déjà dans le
// client). Rien n'est publié : D3X ajoute le .torrent de la fiche V3X, à
// l'arrêt, sur ces mêmes fichiers, le fait vérifier et le démarre à 100 %,
// comme après une publication.
func (m *Manager) SeedExisting(id string) error {
	m.mu.Lock()
	j := m.jobs[id]
	if j == nil {
		m.mu.Unlock()
		return errors.New("publication inconnue")
	}
	d := j.Duplicate
	if d == nil || (d.Kind != "exact" && d.Kind != "self") {
		m.mu.Unlock()
		return errors.New("seulement pour une release identique à celle de V3X")
	}
	if j.State == StPublishing || j.State == StSeeding || j.State == StDone {
		m.mu.Unlock()
		return errors.New("cette release est déjà en route")
	}
	j.State, j.SeedOnly, j.SeedError, j.Error = StSeeding, true, "", ""
	j.InfoHash = strings.ToLower(d.InfoHash)
	if j.cancel != nil {
		j.cancel() // le hachage ne sert plus : le .torrent vient de V3X
	}
	clientID, contentHash := j.Client, j.plan.ContentHash
	m.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		seedErr := ""
		note, err := m.seedExisting(ctx, j, d, clientID, contentHash)
		if err != nil {
			seedErr = err.Error()
		}
		m.mu.Lock()
		j.State, j.SeedError, j.SeedNote = StDone, seedErr, note
		m.mu.Unlock()
	}()
	return nil
}

// seedExisting rend une note quand il n'y a rien à suivre (déjà dans le client).
func (m *Manager) seedExisting(ctx context.Context, j *Job, d *v3x.Match, clientID, contentHash string) (string, error) {
	env, err := m.clients()
	if err != nil {
		return "", err
	}
	raw, err := env.V3X.DownloadTorrent(ctx, &v3x.Retry{}, d.ID)
	if err != nil {
		return "", err
	}
	t, err := torrent.Parse(raw)
	if err != nil {
		return "", errors.New("le .torrent reçu de V3X est illisible")
	}
	// Ceinture : le site a dit « identique », on le constate soi-même.
	if t.ContentHash != contentHash {
		return "", errors.New("les fichiers de la fiche V3X ne sont pas exactement les tiens : la Médiathèque sait les rapprocher")
	}
	tg := env.Get(clientID)
	if tg == nil {
		return "", env.Unreachable(clientID)
	}
	if err := m.seed(ctx, j, *tg, env.Cfg, "pub:"+j.ID, d.ID, raw); err != nil {
		if errors.Is(err, crossseed.ErrInClient) {
			return "elle est déjà dans ton client", nil
		}
		return "", err
	}
	return "", nil
}

func statusLabel(s string) string {
	if s == "active" {
		return "publiée"
	}
	return "en attente de validation"
}

// private refuse les dossiers qui ne sont jamais des releases et gardent des
// secrets : celui de D3X (clé API, mot de passe du client) et ceux des clés
// SSH ou GPG.
func private(src source.Source, where string) error {
	norm := strings.ToLower(strings.ReplaceAll(where, `\`, "/"))
	for _, part := range strings.Split(norm, "/") {
		switch part {
		case ".ssh", ".gnupg", ".d3x":
			return errors.New("ce dossier n'est pas une release")
		}
	}
	if src.ID() == "local" {
		if dir, err := config.Dir(); err == nil {
			d := strings.ToLower(strings.ReplaceAll(dir, `\`, "/"))
			if norm == d || strings.HasPrefix(norm, strings.TrimRight(d, "/")+"/") {
				return errors.New("le dossier de D3X n'est pas une release")
			}
		}
	}
	return nil
}

// pubConfig : la release publiée part dans la catégorie des publications si
// elle est réglée (demande d'Ekhstaz), sinon dans celle des cross-seeds ; de
// même pour l'étiquette (Encrypted_Shards).
func pubConfig(cfg *config.Config) *config.Config {
	if cfg == nil {
		return crossseed.WithCategory(cfg, "")
	}
	c := *cfg
	if v := strings.TrimSpace(cfg.PubCategory); v != "" {
		c.Category = v
	}
	if v := strings.TrimSpace(cfg.PubTag); v != "" {
		c.Tag = v
	}
	// Modèle {cat} des cross-seeds : une publication n'a pas de copie
	// d'origine rangée, il reste le texte autour.
	return crossseed.WithCategory(&c, "")
}
