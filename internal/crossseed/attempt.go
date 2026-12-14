package crossseed

import (
	"time"

	"github.com/V3x0rV3x/D3X/internal/journal"
)

// Attempt : la suite donnée à une demande d'ajout (« Ajouter à mon client »).
// Avant la 1.1.76, une demande refusée avant d'atteindre le client (dossier
// non déclaré, liens symboliques pour une release à compléter, emplacement
// déjà pris…) remettait la ligne « à ajouter » avec une petite ligne grise, et
// l'Historique n'en gardait rien : le membre lisait « 1 release mise en file »,
// puis plus rien, et le torrent n'apparaissait jamais dans son client
// (fredthefrenchy, forum V3X, 7/12/26). Chaque demande laisse maintenant une
// trace datée, sur la ligne et dans l'Historique.
type Attempt struct {
	At      time.Time `json:"at"`
	Outcome string    `json:"outcome"`
	Detail  string    `json:"detail,omitempty"`
}

// Suites possibles d'une demande d'ajout.
const (
	OutAdded    = "added"     // entré dans le client, à l'arrêt, vérification lancée
	OutBlocked  = "blocked"   // rien n'est entré dans le client : Detail dit pourquoi
	OutFailed   = "failed"    // entré dans le client, laissé à l'arrêt
	OutInClient = "in_client" // le torrent V3X y était déjà
)

// attemptKind : le type d'événement de l'Historique pour chaque suite.
var attemptKind = map[string]string{
	OutAdded:    "crossseed_added",
	OutBlocked:  "crossseed_blocked",
	OutFailed:   "crossseed_failed",
	OutInClient: "crossseed_inclient",
}

// classifyAttempt : la suite d'une demande, d'après le statut rendu à la
// ligne. "" quand il n'y a rien à dire (la ligne revient « à ajouter » sans
// raison : la file a été arrêtée avant d'essayer).
func classifyAttempt(status, detail string) string {
	switch status {
	case StChecking, StSeeding:
		return OutAdded
	case StInClient:
		return OutInClient
	case StFailed:
		return OutFailed
	}
	if detail == "" {
		return ""
	}
	return OutBlocked
}

// noteAttempt écrit la suite d'une demande d'ajout dans l'Historique et la
// renvoie pour la ligne (nil s'il n'y a rien à dire).
func noteAttempt(name, id, status, detail string) *Attempt {
	out := classifyAttempt(status, detail)
	if out == "" {
		return nil
	}
	a := &Attempt{At: time.Now().UTC(), Outcome: out, Detail: detail}
	d := detail
	if out == OutAdded && d == "" {
		d = "ajouté à l'arrêt, ton client vérifie les fichiers"
	}
	journal.Add(journal.Event{At: a.At, Kind: attemptKind[out], Name: name, ID: id, Detail: d})
	return a
}
