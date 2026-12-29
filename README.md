# D3X

L'outil de bureau des membres de [V3X](https://v3x.club).

![Cross-seed avec D3X : le client est analysé, trois releases cochées sont ajoutées, vérifiées, puis mises en seed ; celle dont les fichiers diffèrent reste à l'arrêt](docs/images/cross-seed.gif)

- **Cross-seed** : D3X regarde ce que ton client torrent seede déjà pour d'autres trackers, retrouve sur V3X les releases identiques et les ajoute sur **les mêmes fichiers**. Tu seedes pour V3X sans rien retélécharger ni dupliquer sur ton disque. Les releases mortes et les relais primés passent en tête ; celles qui manquent à V3X se publient d'un clic, et celles qu'un membre demande sont signalées avec leur prime.
- **Médiathèque** : tes films et séries rangés et renommés, sans leur .torrent, retrouvés sur V3X et vérifiés morceau par morceau sur ton disque.
- **Mon seed** : ce que V3X attend de ton seed (hit and run à éviter, relais à reprendre) comparé à ce que fait vraiment ton client.
- **Surveillance** : D3X relance l'analyse tout seul, te prévient des nouvelles releases à cross-seeder et d'un hit and run en vue, et peut ajouter seul les releases identiques.
- **Publier** : tu choisis un dossier ou un fichier, sur ce PC ou sur ta seedbox, D3X fabrique le .torrent là où sont les fichiers pendant que tu remplis la fiche, que V3X prépare exactement comme sur sa page d'upload. Une fois publiée, la release part en seed dans ton client, sur les mêmes fichiers, ou par [liens](#les-liens) si tu l'as choisi.
- **Musique** : D3X lit les tags et la qualité des pistes, retrouve l'album dans MusicBrainz en comparant les durées, et prépare la fiche album du site.
- **Jeux vidéo** : dans Jeux vidéo ou Émulation, tu cherches le jeu par son titre ; titre, jaquette et fiche jeu du site (genres, studios, config requise) se remplissent, comme sur la page d'upload.
- **Livres** : dans Ebook (ou pour une release faite de .epub, .pdf…), le lien Open Library du livre ou son ISBN remplit titre, auteur, couverture et fiche livre, comme sur la page d'upload. Il est facultatif : un livre introuvable (sortie récente, petite édition) se publie sans, en choisissant soi-même la sous-catégorie.
- **Lot** : un dossier entier passé au crible. D3X ne publie seul que ce qui est sûr ; le reste attend ta revue.

Clients pris en charge : **qBittorrent**, **Transmission**, **Deluge**, **rTorrent** (ruTorrent) et **Hydranos**, sur ce PC, un NAS ou une seedbox, et [plusieurs à la fois](#plusieurs-clients) (une seedbox et ce PC, par exemple).

## Ce que fait D3X, et ce qu'il ne fait jamais

- **Il ne modifie ni ne supprime aucun de tes fichiers.** Pour publier, il lit tes fichiers (hachage, MediaInfo) ; pour le reste, tout passe par l'interface web de ton client. Sur une seedbox, il n'écrit que son agent dans `~/.d3x` et son cache de hachage dans `~/.config/D3X`. Seule exception, si tu l'actives : les [liens](#les-liens) (physiques ou symboliques), créés dans un dossier que tu choisis, sans jamais rien écraser.
- **Il ne télécharge rien à ta place.** Chaque release est ajoutée *à l'arrêt*, ton client vérifie les données, et D3X ne la démarre que si elle est complète à 100 %. Sinon elle reste arrêtée, avec un bouton pour la retirer (fichiers intacts ; avec rTorrent, D3X l'arrête et te laisse la retirer, car rTorrent peut être réglé pour effacer les données au retrait). Une release sortie de la file d'attente de vérification sans avoir été vérifiée (client redémarré pendant l'attente) est revérifiée une fois avant d'être dite différente.
- **Cross-seed : il n'envoie à V3X que des empreintes.** Pour chaque torrent de ton client, D3X calcule chez toi deux empreintes (SHA-256 des chemins et des tailles, puis des tailles seules). Aucun nom de fichier, aucun chemin, aucun info-hash d'un autre tracker ne quitte ta machine.
- **Correspondance exacte seulement.** Une release n'est proposée que si ses fichiers ont exactement les mêmes tailles que sur V3X, fichier par fichier, et les mêmes noms (sinon elle va dans « Noms différents »), jamais sur la seule taille totale ni sur une ressemblance de nom. Pour une petite release (moins de 100 Mio), un nom qui ne diffère que par les majuscules ou la ponctuation passe aussi en « Noms différents ». Le .torrent reçu de V3X est revérifié avant l'ajout, et le client vérifie chaque octet avant tout démarrage.
- **Médiathèque : seules les tailles des gros fichiers partent vers V3X** (plus de 50 Mio), jamais un nom ni un chemin. Les .torrent des releases trouvées sont ensuite comparés à tes fichiers chez toi.
- **Musique : seuls l'artiste et le titre de l'album partent vers [MusicBrainz](https://musicbrainz.org)** (base ouverte de la musique), interrogée directement, une requête par seconde comme elle le demande.
- **Publier : il envoie ce que tu enverrais sur le site**, le .torrent et la fiche (nom, catégorie, présentation, NFO avec le MediaInfo, sans aucun chemin local). Tes fichiers ne sont jamais envoyés à V3X.

Le code est ouvert : tu peux vérifier tout ce qui précède avant de lancer l'outil. Les appels au site sont tous dans [`internal/v3x`](internal/v3x).

## Cross-seed

L'analyse range tes releases en onglets :

- **À ajouter** : identiques sur V3X. Les **relais** passent en tête (releases rares lâchées par un membre : une prime en jetons aux premiers qui la reprennent, après 24 h de seed), puis les **releases mortes** (plus aucun seeder depuis trois jours : ton seed les ramène, et la prime de résurrection tombe une fois qu'elles ont servi).
- **Déjà en seed pour V3X** : la release V3X est déjà dans ton client (ou la même vidéo, dans un pack de saison par exemple). Si ce torrent V3X est à l'arrêt ou incomplet, la ligne porte la pastille **À l'arrêt** : il ne seede pas pour V3X tant que tu ne le relances pas dans ton client. Si ton client a ce torrent sous le même info-hash que la fiche V3X mais l'annonce à un autre tracker, la ligne porte la pastille **Même torrent, autre tracker** : il ne seede pas pour V3X, et D3X ne peut pas ajouter celui de V3X à côté (un client ne garde qu'un torrent par info-hash). La ligne donne l'info-hash et le tracker annoncé, pour le retrouver dans ton client (voir [Questions](#questions)).
- **Noms différents** : les mêmes fichiers sous d'autres noms (voir les [questions](#questions)).
- **Pas sur V3X** : ce que tu seedes ailleurs et qui manque à V3X. « Publier » ouvre la fiche d'une release, ou coches-en plusieurs pour les passer au crible du lot. Celles qui répondent à une **demande ouverte** sur le site sont en tête, avec la prime ; une fois ta release publiée et validée, D3X la propose au demandeur d'un clic. Une release seedée plusieurs fois (un torrent par tracker, sur des liens physiques) n'y apparaît qu'une fois, avec son nombre de copies (×2, ×3…). Celles d'une team qui interdit le réupload, ou le soumet à son accord, portent une pastille qui le dit, comme celles d'un **groupe refusé sur V3X** (avec la raison donnée par le site), et une case masque celles que V3X refusera. Le tag est reconnu aussi séparé par un espace (`… x264 ac3 mHDgz.mkv`). Une copie sans tag, ou renommée, de la même taille au fichier près qu'une copie taguée que tu as (au-delà de 100 Mio) porte la pastille « Detag » de cette team : un detag d'une team qui interdit le réupload ne se publie pas, D3X ne l'ouvre pas dans Publier et ne la passe pas au lot.
- **Même vidéo** : le plus gros fichier de ta copie, une vidéo de 200 Mio ou plus, existe à l'octet près dans une fiche V3X, sous une autre forme (nom refait, .nfo en plus ou en moins, dossier au lieu d'un fichier seul). Rien ne manque au site, rien à publier. Pour une image disque (`.iso`, souvent un jeu), la taille ne suffit pas : il faut aussi le même nom de release, ou une image au même nom de fichier que celle de la fiche. Depuis la 1.1.71, ces lignes s'ajoutent (**À poser sur ta copie**) : D3X récupère le .torrent de la fiche, associe chacun de ses fichiers à un fichier de ta copie de même taille, et pose la release V3X dessus, à l'arrêt, puis la fait vérifier. Les fichiers de ta copie que la fiche n'a pas (un .nfo d'un autre site, une image) sont simplement ignorés. S'il manque à ta copie des fichiers de la fiche, ce ne peut être que de petites annexes (.nfo, image, texte, sous-titre : 20 Mio au plus, 64 Mio de morceaux à télécharger au plus) : le torrent ne démarre que si tout le reste est vérifié, puis le client les télécharge et seede. D3X refuse quand une annexe prendrait la place d'un fichier qui existe déjà (un .nfo du même nom chez toi, par exemple), ou quand personne ne peut vérifier le disque. Selon les cas : même rangement (rien à renommer, tout client), fiche au fichier seul posée dans le dossier de ta copie, dossier de la fiche retiré (qBittorrent), renommages dans le client comme pour « Noms différents », ou liens physiques dans le dossier de liens.
- **Autres** :
  - **Absente du disque** : le client croit la copie complète, mais ses fichiers ne sont plus là (supprimés, ou déplacés par un outil de médiathèque). D3X ne l'ajoute pas.
  - **Retirée de V3X** : aucune fiche en ligne, mais V3X a retiré (ou remplacé, archivé) une fiche de ce contenu. D3X ne la propose pas à la publication ; le motif s'affiche si c'était ta fiche. Publier reste possible si la raison ne s'applique plus.

Au-dessus de la liste, **Filtrer** ne garde que les releases dont le nom contient tous tes mots ; un mot précédé de « - » les écarte (`1080p MULTi -720p`, ou le tag d'une team). « Tout cocher » ne prend que ce qui est affiché.

**Trier** : un clic sur l'en-tête « Release » trie l'onglet affiché par nom, un clic sur « Taille » par taille (la plus grosse d'abord), sur « Sur V3X » par nombre de sources (la moins seedée d'abord), sur « État » par état ; un second clic inverse le sens (la flèche le montre), un troisième rend l'ordre de l'onglet (demandes primées, relais et releases mortes en tête). Le choix reste sur l'appareil.

Dès qu'un onglet contient des releases de plusieurs trackers, une ligne **Trackers** les liste avec leur nombre de releases : un clic masque celles d'un tracker (par exemple un tracker étranger dont tu ne publieras rien sur V3X), un autre clic les réaffiche. « Tout masquer » puis un clic sur un tracker n'affiche que le sien ; « Tout afficher » remet tout. Une release seedée aussi sur un tracker affiché reste visible. Le choix reste sur l'appareil.

De la même façon, dès qu'un onglet contient des releases dans plusieurs états, une ligne **États** les liste avec leur nombre : un clic masque un état, un autre le réaffiche, et « Tout masquer » puis un clic n'affiche que celui-là (retrouver les torrents **À l'arrêt** parmi mille « Déjà en seed », par exemple). Ce filtre-là ne dure que le temps de la visite.

**Plus sur V3X** : à chaque analyse, D3X demande à V3X si les torrents de ton client qui annoncent chez lui y sont toujours. Ceux dont la fiche a été retirée, remplacée ou archivée ont leur tracker en erreur dans ton client et ne seedent plus pour V3X : D3X les liste au-dessus des onglets, avec la raison, et la fiche en ligne du même contenu quand il y en a une. « Retirer du client » enlève le torrent sans toucher à tes fichiers ; il n'est proposé que pour un torrent qui n'annonce qu'à V3X. Leur contenu, lui, est reclassé comme le reste : à ajouter si une autre fiche l'a repris, « Pas sur V3X » s'il est libre au réupload. Seuls les info-hash de torrents qui annoncent déjà à V3X sont envoyés, jamais ceux d'un autre tracker.

Une release classée d'une façon qui te surprend : **Diagnostic** affiche ce que D3X en sait (nom, fichiers et tailles, ce qu'il en a conclu), sans chemin sur ton disque ni nom de tracker, prêt à copier pour le staff. Il ne donne aucun info-hash, sauf celui de la fiche V3X sur une ligne **Même torrent, autre tracker**, pour retrouver le torrent dans ton client.

Une release que tu ne veux pas seeder pour l'instant : **Ignorer** la retire de la liste et de « Tout cocher », et elle ne revient plus à chaque analyse. Ça marche dans « À ajouter », « Noms différents », « Même vidéo » et « Pas sur V3X » ; « Les réafficher » la retrouve. La liste des releases ignorées reste sur l'appareil.

Dans « Autres », **Masquer** cache une ligne déjà vue (release retirée, copie absente du disque…) pour garder l'onglet propre : elle ne revient plus à chaque analyse. La case « Afficher les masquées (N) » les montre de nouveau, grisées, avec **Réafficher**. La liste des lignes masquées reste sur l'appareil.

D3X retrouve les fichiers d'une release sur ce PC, sur ta seedbox, ou sur un NAS si tu lui indiques où il voit les dossiers du client (Réglages ▸ Clients torrent ▸ Dossiers du client). Depuis la 1.1.77, quand il voit bien le dossier mais que la release n'y est plus (déplacée, renommée ou supprimée depuis que ton client l'a ajoutée), il le dit, au lieu de te renvoyer vers les Dossiers du client.

## Plusieurs clients

Tes films sur une seedbox dans Deluge, tes livres sur ce PC dans qBittorrent ? Règle les deux dans Réglages ▸ Clients torrent (huit au plus), chacun avec son nom (« Seedbox », « PC »), son adresse, et ses propres dossiers du client.

- **Analyse** : D3X interroge tous les clients en même temps et fusionne ce qu'ils seedent. Chaque ligne porte le nom de son client.
- **Chaque cross-seed part dans le client qui a déjà les fichiers**, avec le chemin que ce client connaît. Si deux clients ont les mêmes fichiers, une seule ligne, ajoutée au premier de la liste (« Monter » change l'ordre). Une release déjà présente dans l'un des clients n'est jamais proposée.
- **Un client injoignable ne bloque pas les autres** : un bandeau le signale (« Seedbox injoignable : … ») et l'analyse continue sans lui. Il est retenté seul (voir [Régler](#régler)), et au début de chaque analyse.
- **Mon seed et la surveillance** regardent tous les clients : une release en seed dans l'un d'eux est en seed. Si un client ne répond pas, ce qu'il seede n'est pas compté comme absent, et aucune alerte de hit and run n'en découle.
- **Publier** : la release part en seed dans le client dont les dossiers couvrent celui de la release, sinon celui qui seede déjà dans ce dossier, sinon celui qui tourne sur la machine des fichiers, sinon le premier. Tu peux en choisir un autre jusqu'à l'envoi.
- **Médiathèque** : tu choisis le client qui reçoit ses ajouts (le premier par défaut).
- **Liens** : un dossier de liens par client, tel que ce client le voit.

Avec un seul client, rien ne change : mêmes écrans, aucune étiquette.

## Mon seed

- **Hit and run** : chaque release à seeder encore, le temps fait et l'échéance, comparés à l'état réel dans ton client (en seed, arrêtée, absente). Une release absente de ce D3X mais que V3X voit en seed chez toi (une autre machine, un autre D3X) est marquée « En seed ailleurs », pas « Absente du client ». Celles qui n'auront plus le temps d'y arriver passent en rouge, en tête.
- **Relais** : ceux que tu as déjà, ou que tu peux ajouter en cross-seed.
- **Releases V3X arrêtées** : complètes dans ton client mais arrêtées, elles ne seedent pas. Un bouton les redémarre (seulement les complètes : D3X ne lance jamais un téléchargement).

## Surveillance

Dans Réglages ▸ Surveillance, D3X relance l'analyse à intervalle régulier : toutes les 15 ou 30 minutes, toutes les heures, toutes les 3, 6 ou 12 heures, ou une fois par jour. Une analyse part aussi au lancement de D3X. Seuls les torrents arrivés depuis la dernière fois sont relus : ton client n'est presque pas sollicité.

- **Notification** sur ton bureau pour les nouvelles releases à cross-seeder et pour un hit and run en vue.
- **Ajout automatique**, si tu le coches : seulement les nouvelles releases identiques (mêmes fichiers, mêmes noms), jamais les « noms différents », avec la règle habituelle (à l'arrêt, vérifiées, démarrées à 100 %). Le premier passage ne fait que noter l'existant : ce qui était déjà là s'ajoute à la main.
- Fenêtre fermée, D3X reste dans la zone de notification. Sous Windows, il peut aussi se lancer avec la session, sans ouvrir sa fenêtre (voir [Zone de notification](#zone-de-notification-windows)).
- Sous Windows, la fenêtre de D3X s'épingle dans la barre des tâches avec l'icône de D3X, et l'épingle relance D3X. Une épingle faite avant la 1.1.21 garde l'icône d'Edge : retire-la et épingle de nouveau.
- Depuis la 1.1.49, un lien cliqué dans la fenêtre de D3X (une fiche V3X, TMDB, VirusTotal…) s'ouvre dans ton navigateur habituel, et non plus dans l'Edge ou le Chrome qui sert de fenêtre à D3X. En mode serveur (Docker), rien ne change : les liens s'ouvrent dans le navigateur qui affiche la page.
- Depuis la 1.1.64, **Réglages ▸ Ajouts ▸ « Ouvrir les liens avec »** choisit le programme qui ouvre ces liens et « Ouvrir dans le navigateur » : un autre navigateur, ou un profil à part (`"C:\Program Files\Mozilla Firefox\firefox.exe" -P p2p`). Le chemin complet du programme, entre guillemets s'il contient des espaces, puis ses arguments ; D3X ajoute l'adresse à la fin, sans passer par un interpréteur de commandes. Vide : le navigateur par défaut.

## La médiathèque

Une médiathèque renomme les fichiers et ne garde pas le .torrent : D3X les retrouve quand même.

1. Indique tes dossiers de films et de séries, sur ce PC ou sur ta seedbox.
2. D3X liste les fichiers et envoie à V3X **leurs tailles seules** (les gros fichiers). V3X répond par les releases qui ont un fichier de cette taille.
3. Pour chaque candidate, D3X lit son .torrent et cherche **chacun de ses fichiers** dans ta médiathèque, puis lit quelques morceaux de chaque fichier sur ton disque et compare leur empreinte à celle du .torrent. Une taille identique ne suffit jamais.
4. Tu coches ce que tu veux seeder. L'ajout se fait par [liens](#les-liens) si tu les as activés (ta médiathèque n'est jamais touchée), sinon en renommant dans ton client, comme pour les « noms différents ». Avant l'ajout, D3X demande à ton client (qBittorrent 5, Deluge, Hydranos) s'il voit bien ces fichiers, là où il va les lire : D3X les a lus sur son disque, qui n'est pas forcément celui du client (deux conteneurs Docker qui ne montent pas le dossier au même endroit, partage réseau, droits de lecture). S'il répond que non, rien n'est ajouté et la ligne dit quel chemin il ne trouve pas, au lieu d'une release bloquée à 0 %.
5. Une release à qui il ne manque que des petits fichiers annexes (.nfo, image, texte, sous-titre) est **À compléter** (onglet Incomplètes) : avec le dossier de liens et des liens physiques, ton client vérifie ce qui est là, télécharge les morceaux qui contiennent ces fichiers (quelques Mio au plus), puis seede.

Sans liens, si qBittorrent a l'option « Ajouter l'extension .!qB aux fichiers incomplets » (Outils ▸ Options ▸ Téléchargements), la Médiathèque affiche un avertissement : pendant la vérification d'un ajout, qBittorrent peut renommer les fichiers de ta médiathèque en « .!qB », et Plex ou Jellyfin les croire supprimés (une corbeille vidée automatiquement efface alors leurs fiches). Décoche cette option avant d'ajouter, ou active les liens.

Une release dont il manque un fichier (souvent un petit .nfo) est signalée « incomplète » : ton client ne pourrait pas la vérifier à 100 %, elle n'est pas proposée.

Un ajout resté en **Vérification incomplète** (ton client n'a pas lancé la vérification, ou elle s'est arrêtée sous 100 %) a, comme dans le cross-seed, **Revérifier** (la release démarre si elle atteint 100 %) et **Retirer du client** (tes fichiers ne sont pas touchés).

Une release que tu ne veux pas voir revenir (par exemple un fichier que tu as modifié, que ton client refusera toujours à la vérification) : **Ignorer** la retire de son onglet et de « Tout cocher », et elle ne revient plus à chaque analyse. Ça marche dans « À ajouter », « Incomplètes » et « Autres » ; « Les réafficher » la retrouve, grisée, avec **Ne plus ignorer**. La liste des releases ignorées reste sur l'appareil.

![La médiathèque : deux films renommés retrouvés sur V3X, vérifiés morceau par morceau sur le disque, prêts à être ajoutés](docs/images/mediatheque.png)

## Les liens

Certains clients ne savent pas renommer les fichiers d'un torrent (rTorrent), et D3X refuse de renommer quand un nom pourrait déjà exister. Dans Réglages ▸ Liens, choisis un **dossier de liens**, tel que ton client le voit (un par client si tu en as plusieurs) : D3X y range la release V3X, chacun de ses fichiers étant un lien physique vers le fichier de ta copie.

- Aucune place en plus : un lien physique est le même fichier sous un autre nom.
- Ta copie n'est pas touchée, et rien n'est jamais écrasé : un lien ne se crée que là où il n'y a rien. Si l'ajout échoue, les liens sont retirés, et D3X n'efface un lien que s'il pointe bien vers ta copie.
- Le dossier doit exister, sur le même disque que tes fichiers, et D3X doit le voir : sur ce PC, par un partage avec les dossiers du client, ou sur ta seedbox par son agent. Sans dossier des liens, D3X n'en fait aucun pour ce client et repasse par le renommage : les Réglages le signalent.
- **Liens symboliques** (case à cocher au même endroit, qui active aussi les liens) : pour une copie qu'on ne peut pas lier physiquement, comme un partage NFS ou SMB en lecture seule ou un autre disque. Chaque lien vise le fichier tel que ton client le voit, et le dossier des liens peut être n'importe où, tant que ton client peut y écrire. Ne déplace pas ta copie ensuite : le lien pointerait dans le vide. Sous Windows, il faut le mode développeur.
- **Mes publications aussi** (case au même endroit) : une release publiée (Publier, le lot, « Seeder la release V3X avec ces fichiers ») est rangée dans le dossier de liens du client qui la seede, `dossier de liens/NomDeLaRelease`, chaque fichier étant un lien vers l'original, comme une release seedée pour plusieurs trackers. Publier et le lot permettent de décocher pour une fois. Si les liens sont impossibles (client sans dossier de liens, nom déjà pris par un torrent du client, autre disque, dossier en lecture seule), la release part en seed sur ses fichiers d'origine et D3X dit pourquoi. Les liens ne sont posés qu'une fois la fiche acceptée par V3X : une publication refusée n'en laisse aucun, et si la vérification échoue ensuite, « Retirer » enlève le torrent et ses liens. Seule fenêtre : D3X coupé net entre la pose des liens et l'ajout au client, quelques secondes.

## Publier, en mieux

- **Doublon repéré avant de hacher** : l'empreinte des noms et tailles suffit pour savoir si la release existe déjà sur V3X, sans passer dix minutes à hacher 50 Gio pour rien. Si elle y est à l'identique, « Seeder la release V3X avec ces fichiers » l'ajoute à ton client à l'arrêt, la fait vérifier et la démarre à 100 %, sans rien publier.
- **Le nom de release, même quand le dossier n'en porte pas** : un dossier rangé par une médiathèque (`1917 (2019)`) n'a pas le nom de la release. Si sa vidéo principale en a un (`1917.2019.MULTi.1080p.BluRay.x264-GROUPE.mkv`), c'est lui qui est proposé, sans l'extension. Un dossier qui porte déjà un nom de release (tag de groupe, résolution, source ou codec) garde le sien. Le [lot](#le-lot) suit la même règle.
- **Déjà sur V3X** : les versions du même film, du même épisode ou du même livre déjà en ligne, avec leur taille ; celle qui a presque la même taille que la tienne est signalée, et un REPACK (ou PROPER) de ta release passe en tête. Dans le Lot, la version d'origine d'une release dont le REPACK est en ligne attend dans « À vérifier ». Rien n'est bloqué dans Publier : c'est toi qui décides. Si tu ne publieras pas ta version, « Ignorer cette release » l'écarte du Lot, et de « Pas sur V3X » si tu l'as ouverte depuis là, sans repasser par le cross-seed. Depuis la 1.1.63, la liste s'affiche même pendant un long hachage, et si la vérification échoue (V3X injoignable, trop d'appels), Publier le dit et propose « Réessayer » au lieu d'une liste vide.
- **Hachage sur tous les cœurs**, mémoire bornée, et un cache : une release déjà hachée ne l'est plus jamais.
- **Vitesse de lecture réglable** (Réglages ▸ Ajouts, en Mo/s) : des fichiers sur un NAS par le réseau se lisent sinon aussi vite que ta carte le permet, et le reste (internet compris) peut ramer le temps du hachage. 50 Mo/s laisse plus de la moitié d'un réseau à 1 Gbit/s. La limite vaut aussi pour la Médiathèque.
- **MediaInfo sans rien installer** : la même bibliothèque que la page d'upload du site, calculée dans la page de D3X.
- **La fiche est celle du site** : nom suggéré, catégorie, TMDB, NFO et présentation viennent du même générateur que la page d'upload de V3X. Éditeur avec barre d'outils et aperçu en direct.
- **Ton propre .nfo** : avec l'option « Reprendre le .nfo de la release » (sous le NFO, gardée sur l'appareil), le .nfo du dossier de la release (NFO de team, source…) remplace celui de V3X, avec le MediaInfo ajouté à la suite s'il n'en contient pas. Elle vaut aussi pour le Lot.
- **Sagas TMDB** : une intégrale ou un pack de films se rattache à sa saga (collection TMDB), comme sur le site. Elle sort en fin de liste quand tu cherches le titre (« Terminator - Saga »), et tu peux aussi coller son lien (`themoviedb.org/collection/528`) ou taper `collection/528`. Un nombre seul (`528`) désigne un film ou une série, jamais une saga. Depuis la 1.1.56.
- **Une série choisie une fois** : la série TMDB que tu choisis à la main pour une saison est reprise pour les autres saisons de la même série, dans Publier comme dans le Lot.
- **Présentation en HTML** pour les membres que V3X y autorise (même règle que le site) : choix BBCode ou HTML au-dessus de l'éditeur, retenu sur l'appareil, et aperçu tel que le site l'affichera.
- **Rapport VirusTotal** demandé pour les catégories où V3X l'exige (applications, jeux), compté dans « Il manque » tant qu'il n'est pas rempli, avec le lien vers le site d'analyse. Vingt rapports au plus, un par ligne.
- **Release modifiée** : pour un film ou une série, la case « J'ai modifié cette release » ouvre le champ « Release d'origine et modifications ». Tu y donnes le nom exact de la release d'origine et ce que tu as ajouté ou retiré (pistes, sous-titres, piste par défaut), et V3X l'affiche sur la fiche. Jamais obligatoire, rappelé dans la confirmation avant l'envoi, et gardé avec une fiche mise de côté pour le Lot. Depuis la 1.1.73.
- **Freeleech dès la mise en ligne** : la case « Freeleech 7 jours dès la mise en ligne » offre à ta release le freeleech de 7 jours du site, celui du bouton « Freeleech 7 j » de la fiche. D3X l'active juste après l'envoi, avant le seed et avant que les téléchargements automatiques ne passent, et les jetons sont débités de ton solde V3X. La case affiche le prix du moment et ton solde (prix progressif sur 7 jours : 2 500, puis 5 000, 10 000, 20 000 et 40 000 jetons, cinq freeleech au plus), elle est rappelée dans la confirmation avant l'envoi, et elle n'est jamais cochée d'avance. Si V3X refuse (plus assez de jetons, cinq freeleech déjà offerts, ou fiche déjà en freeleech : 100 Gio et plus, freeleech général), rien n'est débité, la release est publiée quand même et D3X te le dit ; l'Historique garde « Freeleech 7 jours » ou « Freeleech non activé ». Ta clé d'API ne peut offrir le freeleech qu'à tes propres fiches. Dans Publier seulement, pas dans le Lot. Depuis la 1.1.77.
- **Image du PC** : un bouton de la barre d'outils envoie une image de ton ordinateur (pochette, capture), hébergée sur V3X avec ta clé, et l'insère dans la présentation.
- **Charger un fichier** : remplace la présentation par celle d'un fichier, un .txt en BBCode, ou un .html si V3X t'autorise la présentation en HTML.
- **Pochette Discogs** : pour un album sans pochette sur MusicBrainz, avec ton jeton Discogs (Réglages ; il se crée sur discogs.com ▸ Paramètres ▸ Développeurs). Tu choisis l'édition, D3X récupère sa pochette en grand, l'héberge sur V3X et la place en tête de la présentation.
- **Seed automatique**, même quand ton client tourne sur un NAS ou dans Docker : D3X devine où le client voit tes fichiers, d'après les torrents qu'il seede déjà.
- **Effacer** : en bas de la fiche, à côté de « Publier sur V3X », abandonne la release sans rien publier et revient au choix d'une release (comme « Changer de release », en haut).
- Fichiers cachés et aperçus de médiathèque écartés (`.DS_Store`, `*.trickplay`, `extrafanart`…), liens symboliques suivis sans boucle, fichier encore en cours d'écriture détecté. Depuis la 1.1.63, sous Windows, un dossier ou un fichier dont le nom finit par un point ou une espace (« Agents of S.H.I.E.L.D. ») est lu comme les autres : il était écarté comme illisible et le .torrent partait sans lui. Les fichiers d'un téléchargement pas fini (`*.!qB`, `*.part`) restent écartés ; la case « Écartés » en donne le nombre, et la liste au survol. Depuis la 1.1.67, une vidéo, une piste ou un livre pas encore fini sous son vrai nom (le client a réservé sa place, les morceaux pas reçus valent des zéros) est repéré après le hachage : Publier dit quel fichier n'est pas complet et rien ne part à V3X, qui refuserait ce .torrent. Attends que ton client affiche 100 %, puis relance. La petite zone vide qu'un FLAC ou un MP3 garde après ses tags et sa pochette n'est pas prise pour un trou.

![La fiche d'un film dans Publier : l'éditeur de présentation et l'aperçu tel que le site l'affichera](docs/images/publier-apercu.png)

## La musique

Un dossier d'album (une ou plusieurs pistes, plusieurs disques compris) est reconnu tout seul. Avec une vidéo dedans (un clip, un live), c'est le poids qui tranche : un album si ses pistes pèsent plus lourd que ses vidéos (une discographie avec un clip), une vidéo sinon (un film livré avec sa bande originale). Le Lot suit la même règle. Si D3X se trompe, un bouton de Publier bascule la release en album ou en vidéo.

![Un album dans Publier : l'édition MusicBrainz retrouvée d'après les durées des pistes, Audio ▸ Musique, et la qualité proposée pour le nom](docs/images/musique.png)

- **Tags et qualité lus sur place**, sur ce PC ou sur la seedbox : FLAC, MP3, M4A (AAC, ALAC), Ogg Vorbis, Opus, WAV et DSF. Seuls les en-têtes sont lus.
- **L'album retrouvé dans MusicBrainz** : chaque édition est comparée aux pistes, leur nombre puis leurs durées à deux secondes près. L'édition désignée par les tags (Picard, beets…) est reprise telle quelle. Entre un CD et une édition numérique aux mêmes pistes, le support noté dans les tags l'emporte.
- **La fiche album du site** (jaquette, tracklist, label), dans Audio ▸ Musique.
- **Le nom** : V3X exige la qualité dans le nom d'un album (`FLAC 24bit-96kHz`, `MP3 320`). D3X la lit dans les fichiers et propose de l'ajouter d'un clic.

Le lot ne publie seul un album que si l'édition est certaine (tags, ou mêmes pistes aux mêmes durées, d'une seule œuvre) et que toutes les pistes ont la même qualité. Un nom sans la qualité part « à vérifier » avec le nom corrigé, ou est complété si l'option du lot est cochée.

## Depuis une seedbox (SSH)

Tes releases sont sur une seedbox ? Pas besoin de les rapatrier : dans Réglages ▸ Seedbox (SSH), indique l'adresse, ton utilisateur et ton mot de passe (ou ta clé SSH). Publier et Lot proposent alors « Ce PC » ou ta seedbox. Plusieurs seedboxes ? Chacune reste enregistrée (sans mot de passe) : choisis-la dans « Seedboxes enregistrées », puis « Se connecter ».

- D3X y dépose son **agent** (un petit programme Linux de 1,4 Mio, compilé avec chaque version, dans `~/.d3x`) qui liste, hache et lit les fichiers **sur place**. Seuls la liste des fichiers, le .torrent et les morceaux lus par MediaInfo reviennent sur ton PC, par la connexion SSH chiffrée.
- L'agent est vérifié par son empreinte SHA-256 avant chaque usage ; il est remplacé à la version suivante de D3X.
- **Clé d'hôte vérifiée** : à la première connexion, D3X te montre l'empreinte de la seedbox et attend ton accord. Si elle change ensuite, tout est bloqué jusqu'à ce que tu acceptes la nouvelle.
- **Le mot de passe n'est jamais enregistré** : il reste en mémoire le temps de la session. Avec une clé SSH sans phrase de passe, la seedbox se reconnecte seule au lancement.
- Aucun nom de fichier ne passe par le shell de la seedbox : chaque demande à l'agent part en un seul argument encodé.
- Le client torrent de la seedbox doit être dans tes clients (Réglages ▸ Clients torrent) : la release publiée part en seed sur les mêmes fichiers.

Seedbox sous Linux x86_64 ou arm64.

## Le lot

Chaque sous-dossier ou fichier d'un dossier est une release (une release dont le nom commence par un point est écartée, mais un dossier « caché » comme `.cross-seed` s'ouvre et se choisit dans le navigateur du Lot depuis la 1.1.60). D3X la publie seule **seulement** si l'œuvre TMDB est trouvée avec certitude (même titre, même année à un an près, bon type), que la catégorie est connue, que le MediaInfo est lu et que V3X n'annonce aucun refus. Jamais pour un exécutable, une collection sans fichier à sa racine ou une release au-delà du plafond de taille. Le reste part « à vérifier », avec la raison, et s'ouvre dans Publier d'un clic.

Le **nom de release** suit la règle de Publier : un dossier rangé par une médiathèque (`1917 (2019)`) part sous le nom de sa vidéo principale quand celui-ci en est un (`1917.2019.MULTi.1080p.BluRay.x264-GROUPE`), et la ligne le dit. Une vidéo dont ni le dossier (ou le fichier seul) ni la vidéo principale n'ont un nom de release (`21 Grams (2003) [ImdbID-tt0315733]`, `3 from Hell (2019) {tmdb-489064}`) n'est jamais publiée par un lot : la ligne est grisée, jamais cochable, avec la raison. Renomme-la, ou publie-la avec Publier (« Revoir »), où tu choisis le nom ; gardée pour le lot depuis Publier, elle part sous le nom choisi. D3X la saute aussi de son côté, quoi qu'envoie la page. Les albums, livres et jeux ne sont pas concernés.

Les **règles de réupload de V3X** valent pour toute release, d'où qu'elle vienne (dossier parcouru, « Pas sur V3X », fiche gardée, Publier ouvert à la main sur un fichier). Une release d'une team qui interdit le réupload, ou qui le soumet à son accord sans te l'avoir donné, celle d'un groupe refusé sur V3X, et le detag ou le retag de l'une d'elles ne partent jamais. Le detag est reconnu à une copie taguée de même taille au fichier près et de même nombre de fichiers : dans tes clients torrent, dans le même lot, ou à côté d'elle dans le même dossier de ce PC (pas encore sur la seedbox). Le Lot la range dans « à vérifier » avant de la hacher, avec la même pastille que dans « Pas sur V3X », sauf si elle est déjà sur V3X : la recherche de doublon passe avant, et elle va alors dans « Déjà présent » (depuis la 1.1.59) ; Publier l'annonce dès l'ouverture et bloque « Publier » et « Garder pour le lot » ; et D3X refuse la publication de son côté si la page ou le lot ne l'avaient pas vue. Si la team t'a donné son accord depuis, D3X relit ses règles sur V3X avant de refuser. Le tag d'une team est reconnu après un tiret en fin de nom (`…x264-TAG`, majuscules ou minuscules, comme sur V3X), ou en dernier mot séparé par un espace ou un point (`… x264 ac3 TAG.mkv`), écrit alors exactement comme la team l'écrit : depuis la 1.1.57, le dernier mot d'un titre d'album ou de livre (`Artiste - Album Chill (1999)`) n'est plus pris pour le tag d'une team qui s'écrit pareil à la casse près.

**Les étiquettes de ton client** comptent aussi. Dans Réglages ▸ Ajouts, « Étiquettes à ne jamais publier » (`noHL`, par exemple) écarte du Lot toute release qu'un torrent portant l'une d'elles couvre dans l'un de tes clients (tags de qBittorrent, labels de Transmission et de Deluge, étiquette de ruTorrent), que la release soit le contenu du torrent, un fichier dedans ou un dossier qui en contient, et même si d'autres torrents sans l'étiquette seedent les mêmes fichiers. D3X retrouve le torrent par la correspondance de dossiers de chaque client (réglée, ou devinée d'après ses torrents déjà rangés dans le même dossier, comme dans Publier). Un torrent multi-fichiers sans dossier racine (qBittorrent), dont le contenu est le dossier d'enregistrement lui-même, n'écarte pas pour autant toutes les releases de ce dossier. La liste du Lot montre les étiquettes de chaque release dans une colonne, grise les écartées (jamais cochables ; une case les masque), et le lot les refuse quoi qu'il reçoive. Un client injoignable est retenté avant la lecture ; s'il ne répond toujours pas, la page le dit et **le lot ne part pas** tant que ses étiquettes ne sont pas lues, pour ne rien publier de ce qu'il aurait écarté. Le champ laissé vide, D3X ne lit aucune étiquette : ni colonne, ni attente, comme avant.

Simulation par défaut, plafond de publications (en nombre, ou en Gio publiés pour suivre le rythme de ton envoi), pause entre deux publications, arrêt propre. **Le lot tourne dans D3X, pas dans la page.** Sur un NAS ou un serveur (Docker), ferme la page : le lot continue, et la page rouverte montre où il en est. Sur ce PC, le MediaInfo est calculé par la page (comme pour Publier) ; avec [MediaInfo](https://mediaarea.net/fr/MediaInfo) installé (`mediainfo` dans le PATH, ou `D3X_MEDIAINFO` pointant vers lui), D3X le calcule seul. Sans lui, fermer la fenêtre met le lot en pause à la release suivante, puis D3X s'arrête comme d'habitude. Pendant un lot, D3X empêche Windows de mettre l'ordinateur en veille de lui-même (l'écran peut s'éteindre), et il ne s'arrête pas si le navigateur endort sa fenêtre (écran éteint) : le lot reprend quand elle se réveille. Disque lent ? L'option « Attendre la vérification du client » fait vérifier chaque release publiée par ton client avant de passer à la suivante, au lieu d'empiler les vérifications, et « Démarrer le seed à la fin du lot » garde les releases publiées à l'arrêt pendant que le lot hache les suivantes, puis les démarre toutes à la fin. « Seeder par liens » range chaque release publiée dans le dossier de liens (voir [Les liens](#les-liens)), et la ligne dit si elle y est ou pourquoi elle est partie sur ses fichiers d'origine. Les décisions sont gardées : un lot interrompu ne repart pas seul, même après un redémarrage du conteneur. Il ne part que d'un clic sur « Lancer le lot » (D3X refuse une demande faite avant son redémarrage), et il reprend alors où il en était : ce qui est publié n'est plus proposé. Une release que V3X refuse parce qu'elle, ou le même contenu, y est déjà passe dans « Déjà présent », comme les doublons repérés avant le hachage, et non dans « Erreur ». Pour recommencer avec d'autres options, « Tout remettre en attente » vide l'onglet ouvert (À vérifier, Simulé, Ignoré, Erreur, Déjà présent) sans rien publier ni effacer.

**Quand V3X limite les appels** (beaucoup de recherches en peu de temps), le lot se met en pause le temps demandé par le site, avec un compte à rebours sur la page (« V3X limite les appels, reprise dans 40 s »), puis reprend la même release là où elle en était. Une recherche qui échoue malgré tout (œuvre TMDB, doublon, REPACK déjà en ligne) met la release dans « Erreur » avec la raison, et non dans « À vérifier » ou « Simulé » : le lot ne conclut rien d'une réponse qui manque, et une release ne change plus d'onglet d'une analyse à l'autre.

**Réessayer les erreurs.** Une coupure du réseau (« V3X injoignable », « HTTP 502 », délai dépassé) laisse des releases dans l'onglet Erreur. « Réessayer les erreurs », en tête de cet onglet, les relance toutes dans un lot à elles seules (les releases cochées ailleurs n'y entrent pas), et « Réessayer » sur une ligne la relance seule. Le lot prend les options cochées plus haut, simulation comprise, et reprend chaque release du début : recherche de doublon sur V3X, hachage, fiche, puis publication. Une release publiée entre-temps (dans Publier, ou une publication qui a fini par aboutir malgré l'erreur) n'est jamais republiée : D3X relit ses décisions au départ du lot, et une release déjà sur V3X passe dans « Déjà présent ». Une fiche gardée pour le lot sert de nouveau. Une release illisible (erreur à la lecture du dossier) n'est pas concernée : « Lister » la relit. « Tout remettre en attente » reste là pour la reprendre au lot suivant sans la lancer tout de suite.

**La case en tête de la liste** coche les releases affichées de l'onglet ouvert et décoche celles des autres onglets : « Lancer le lot » prend alors cet onglet, et lui seul. Les cases restent cochées d'un onglet à l'autre (« À vérifier », « Simulé » et « Prête » le sont d'office après une liste ou un lot) ; une case de ligne coche toujours en plus, d'un onglet à l'autre.

**Trier la liste** : un clic sur l'en-tête « Taille » trie l'onglet affiché par taille, un second clic inverse le sens (la flèche le montre), un troisième rend l'ordre du dossier. Même chose pour « Release », par nom. Le tri ne change que l'affichage : le lot prend toujours les releases dans l'ordre du dossier.

Une release « à vérifier » s'ouvre dans Publier avec **Revoir** : corrige la fiche, puis publie-la tout de suite, ou **Garder pour le lot**. Elle passe alors dans l'onglet **Prête**, et le prochain lot la publie avec ta fiche, telle quelle, sans rien redécider.

![Un lot en simulation : les releases mises de côté, chacune avec sa raison](docs/images/lot.png)

## Aux couleurs de V3X

Le logo, la barre latérale et les polices du site, pour ne pas être perdu. D3X reprend le fond et la couleur d'accent choisis sur ton profil V3X ; tu peux aussi les changer dans Réglages ▸ Apparence (trois fonds, huit accents).

![D3X dans trois fonds et trois accents : sombre, jour, bleu nuit](docs/images/themes.png)

## Installer

1. Télécharge le fichier de ton système dans les [versions publiées](https://github.com/V3x0rV3x/D3X/releases/latest) :
   - Windows : `d3x_windows_amd64.exe`
   - macOS : `d3x_darwin_arm64` (puces Apple) ou `d3x_darwin_amd64` (Intel)
   - Linux : `d3x_linux_amd64` ou `d3x_linux_arm64`
2. Lance-le. D3X s'ouvre dans sa propre fenêtre, avec Edge, Chrome, Brave ou Vivaldi (Brave et Vivaldi depuis la 1.1.61) ; sans aucun des quatre, il s'ouvre dans un onglet de ton navigateur habituel. Cette fenêtre a son propre profil, rangé dans le dossier de D3X : ni ton profil habituel ni ton compte Windows n'y sont reliés. Sous Windows, son icône apparaît aussi près de l'horloge (voir [Zone de notification](#zone-de-notification-windows)). Tout reste sur ta machine (`http://127.0.0.1`). Fermer la fenêtre arrête D3X, sauf s'il a un travail en cours (il le termine d'abord), si la surveillance est active, si tu as choisi de le garder lancé ou s'il a démarré réduit (il reste alors dans la zone de notification).

Les mises à jour s'installent d'un clic depuis D3X, et seulement après deux vérifications : la liste des empreintes doit être signée par la clé de V3X, et le fichier doit avoir l'empreinte annoncée. D3X cherche une nouvelle version toutes les heures ; le bouton **Vérifier**, sous le numéro de version en bas à gauche, cherche tout de suite.

Premier lancement :

- **Windows** affiche parfois « Windows a protégé votre ordinateur » pour un programme qu'il ne connaît pas encore : *Informations complémentaires*, puis *Exécuter quand même*. Si **Windows Defender** a mis la 1.1.57 en quarantaine (« Behavior:Win32/DefenseEvasion.A!ml » au clic sur « Ouvrir dans le navigateur ») : c'était un faux positif, prends la 1.1.58 ou plus récente, qui ouvre le navigateur par l'appel normal de Windows.
- **macOS** : `xattr -d com.apple.quarantine d3x_darwin_*` puis `chmod +x d3x_darwin_*`. Depuis macOS 15 (Sequoia), le clic droit ▸ Ouvrir ne suffit plus : lance D3X une fois, puis *Réglages Système ▸ Confidentialité et sécurité ▸ Ouvrir quand même*.
- **Linux** : `chmod +x d3x_linux_*`.

### Zone de notification (Windows)

L'icône de D3X près de l'horloge :

- **Un clic** ouvre la fenêtre de D3X, ou la remet devant les autres si elle est déjà ouverte (même réduite). Il n'y a jamais deux fenêtres : les clics rapprochés sont ignorés le temps que la fenêtre paraisse. Relancer D3X alors qu'il tourne fait de même.
- **Clic droit ▸ Ouvrir dans le navigateur** ouvre la page dans ton navigateur habituel (ou celui de « Ouvrir les liens avec », Réglages ▸ Ajouts), avec une session valide. L'adresse seule (`http://localhost:8733/`) n'a pas de session : la page le dit et renvoie à ce menu.
- **Clic droit ▸ Quitter** arrête D3X (un lot s'arrête d'abord après la release en cours).

Dans Réglages ▸ Zone de notification :

- **Garder D3X lancé quand sa fenêtre est fermée** : il reste dans la zone de notification même sans surveillance ni travail en cours, jusqu'à « Quitter ».
- **Démarrer réduit dans la zone de notification** : un lancement de D3X n'ouvre pas sa fenêtre. Pour la voir, clic sur l'icône, ou relance D3X.
- **Lancer D3X avec Windows**, réduit dans la zone de notification.

Lancé réduit (avec Windows, par ce réglage ou avec `-tray`), D3X attend dans la zone de notification jusqu'à « Quitter » : sa fenêtre ouverte puis fermée ne l'arrête pas. Pour un lancement différé par une tâche planifiée : dans le Planificateur de tâches, l'action « Démarrer un programme » sur `d3x_windows_amd64.exe`, avec l'argument `-tray`, et le délai voulu dans le déclencheur. `-no-browser` fait la même chose.

### Sur un NAS ou un serveur (Docker)

L'image `ghcr.io/v3x0rv3x/d3x` (amd64 et arm64) contient le même binaire que la version publiée, en mode serveur : pas de fenêtre, la page s'ouvre depuis n'importe quel appareil du réseau.

```yaml
services:
  d3x:
    image: ghcr.io/v3x0rv3x/d3x:latest
    container_name: d3x
    restart: unless-stopped
    ports:
      - "8733:8733"
    volumes:
      - d3x:/config
      - /chemin/vers/tes/medias:/data:ro
volumes:
  d3x:
```

1. `docker compose up -d`, puis `docker compose logs d3x` : le journal donne le lien d'accès, `http://ADRESSE-DE-CETTE-MACHINE:8733/auth?t=…`. **Ouvre D3X par ce lien** : l'adresse seule (`IP:8733`) ne suffit pas, la page le rappelle. Le jeton est gardé dans `/config` (ou choisi avec `D3X_TOKEN`) ; le navigateur s'en souvient 400 jours.
2. Dans Réglages, l'adresse du client torrent est celle de son conteneur (`http://qbittorrent:8080`) ou de la machine, jamais `127.0.0.1`. Si le client est dans le même fichier compose, ajoute `depends_on: [qbittorrent]` au service `d3x` pour qu'il démarre après lui. Le nom du conteneur ne marche que si les deux conteneurs partagent un réseau Docker (même stack) ; sinon, l'adresse IP de la machine. Sur un NAS avec pare-feu, autorise les adresses Docker (172.16.0.0/12) vers le port du client.
3. Tes médias sont montés en lecture seule : D3X n'écrit jamais dedans. S'il n'a pas le droit de les lire, lance-le avec l'utilisateur qui les possède (`user: "1000:1000"`, voir `id -u` et `id -g`). Même chose si tu montes un dossier de ta machine sur `/config` ou pour le dossier de liens de la Médiathèque : D3X doit pouvoir y écrire, sinon il affiche « permission denied » avec la ligne `user:` à ajouter.
4. Mise à jour : `docker compose pull && docker compose up -d`. D3X signale les nouvelles versions mais ne se remplace pas lui-même dans un conteneur. Sur un NAS Synology (Container Manager), « Construire » réutilise l'image `latest` déjà présente sans la retélécharger : ajoute `pull_policy: always` au service `d3x`, ou supprime l'image avant de reconstruire.
5. **Le lot continue page fermée** : l'image contient `mediainfo`, D3X calcule le MediaInfo lui-même sur `/data`. Pour une release sur ta seedbox (SSH), c'est encore la page qui le calcule : le lot attend qu'une page soit ouverte, puis repart. `docker stop` n'attend que quelques secondes : pour laisser finir une grosse publication en cours, ajoute `stop_grace_period: 1m` au service `d3x`.

Le jeton protège la page : ne publie pas le lien, et derrière un proxy https, le cookie passe en `Secure`. Le binaire seul fait pareil avec `d3x -listen 0.0.0.0:8733`.

### Vérifier un téléchargement

Chaque version publie `checksums.txt` (l'empreinte SHA-256 de chaque fichier) et `checksums.txt.sig`, la signature de cette liste par la clé de V3X. La clé publique est dans ce dépôt : [`d3x-signature.pub`](d3x-signature.pub).

1. Vérifie que la liste vient bien de V3X (OpenSSL 3, fourni avec Git sous Windows) :
   ```sh
   openssl pkeyutl -verify -pubin -inkey d3x-signature.pub -rawin -in checksums.txt -sigfile checksums.txt.sig
   ```
   La réponse doit être `Signature Verified Successfully`.
2. Compare l'empreinte de ton fichier avec la sienne dans la liste : `sha256sum d3x_linux_amd64`, ou `certutil -hashfile d3x_windows_amd64.exe SHA256` sous Windows.

## Régler

1. **Ta clé API V3X** : [Réglages ▸ Intégrations](https://v3x.club/settings?tab=integrations) sur le site, avec le droit « Torznab » (cross-seed) et le droit « Upload » (publier).
2. **Ton client torrent**, par son interface web, ou plusieurs (« Ajouter un autre client »). Le bouton *Détecter sur ce PC* trouve ceux qui tournent ici. « Tester la connexion » essaie un client sans rien enregistrer ; s'il ne répond pas, D3X dit quoi vérifier (adresse, port, pare-feu, adresse vue depuis Docker). Un client réglé qui ne répond pas (lancé après D3X, NAS ou seedbox qui redémarre) est retenté seul une fois par minute, trois fois au plus ; ensuite, il l'est de nouveau au lancement d'une analyse, de la Médiathèque, d'une publication ou d'un lot, avant d'échouer. Sa pastille repasse au vert sans repasser par les Réglages, et « Analyser » reste cliquable pendant ce temps. Un client qui refuse son mot de passe n'est jamais retenté seul : qBittorrent bloquerait ton adresse après quelques échecs.
3. **Ta seedbox** (facultatif), par SSH, pour publier ce qui s'y trouve.
4. **Les dossiers du client** (facultatif), pour chaque client : s'il tourne ailleurs (NAS, Docker), une ligne par dossier, son chemin ici et le même vu par le client. Depuis la 1.1.53, un chemin de ce PC qu'aucune ligne ne traduit n'est plus envoyé à un client qui range ses torrents sous des chemins Linux (il ne saurait pas le lire) : D3X refuse l'ajout et te dit quel dossier déclarer. Depuis la 1.1.54, la Médiathèque et Publier demandent aussi au client (qBittorrent 5, Deluge, Hydranos) s'il voit les fichiers à l'endroit indiqué : s'il répond que non, rien n'est ajouté, et Publier n'envoie rien au site, pour qu'aucune release ne parte sans personne pour la seeder.
5. **Catégorie et étiquette** (facultatif), posées sur chaque torrent ajouté par D3X pour les retrouver dans ton client, et une **catégorie** et une **étiquette de tes publications** pour ranger à part ce que tu publies avec Publier et le Lot (vide : les mêmes). Dans la catégorie, `{cat}` reprend celle de ta copie d'origine dans qBittorrent : `{cat}.cross` range un cross-seed de « tv » dans « tv.cross » (sans catégorie d'origine : « cross »). Et des **étiquettes à ne jamais publier** (`noHL`…) : une release qu'un torrent ainsi étiqueté couvre dans ton client n'est jamais publiée par le Lot. Depuis la 1.1.64, **« Gestion automatique de qBittorrent quand c'est possible »** : un torrent ajouté dans le dossier même de sa catégorie passe en gestion automatique une fois vérifié à 100 %, et suit ensuite la catégorie comme un téléchargement ordinaire (déplacements compris). Rangé ailleurs, il reste en gestion manuelle, sinon qBittorrent déplacerait ses fichiers vers le dossier de la catégorie.
6. **La zone de notification** (Windows, facultatif) : garder D3X lancé fenêtre fermée, le démarrer réduit, le lancer avec Windows. Voir [Zone de notification](#zone-de-notification-windows).

| Client | Adresse habituelle | À activer |
| --- | --- | --- |
| qBittorrent (4.5+ conseillé) | `http://127.0.0.1:8080` | Outils ▸ Options ▸ Interface Web, puis un nom d'utilisateur et un mot de passe dans « Authentification » (à créer : aucun d'office depuis la 4.6) |
| Transmission | `http://127.0.0.1:9091` | Préférences ▸ Distant. L'adresse de l'interface web (`…:9091/transmission/web/`) convient aussi. Dans Docker, un refus vient souvent de la liste blanche de Transmission (`rpc-whitelist`, `rpc-host-whitelist` ; variables `WHITELIST` et `HOST_WHITELIST` de l'image linuxserver) : D3X le dit. |
| Deluge | `http://127.0.0.1:8112` | greffon WebUI (mot de passe seul) |
| rTorrent | `https://ta-seedbox/RPC2` | XML-RPC, avec l'identification de la seedbox |
| Hydranos | `http://127.0.0.1:8199` | sa clé API dans le champ « Clé API » (pas d'utilisateur) ; Hydranos 4.8.1 ou plus requis. À partir de la 4.12, D3X ajoute en « seed only » : même démarré à la main sous 100 %, le torrent ne télécharge rien et ne touche pas à tes fichiers. Seule une release **À compléter** lève cette interdiction, le temps de se compléter |

Seedbox qui demande d'abord une identification du serveur (une fenêtre « identifiez-vous » avant même qBittorrent) : D3X y présente le pseudo et le mot de passe des champs du client. Inutile de les écrire dans l'adresse.

Les réglages restent sur ta machine, lisibles par toi seul :

| Système | Dossier |
| --- | --- |
| Windows | `%AppData%\D3X` |
| macOS | `~/Library/Application Support/D3X` |
| Linux | `~/.config/D3X` |

## Questions

**Un cross-seed compte-t-il comme un téléchargement ?** La release apparaît dans tes téléchargements sur V3X, mais comme tu n'as reçu aucun octet, le hit and run ne s'applique pas aux cross-seeds.

**V3X refuse le .torrent ?** Si ton ratio est sous le plancher ou si tu as trop de hit and run non régularisés, le site bloque les nouveaux .torrent, cross-seed compris. D3X affiche la raison. Tes propres publications ne sont jamais bloquées.

**Et l'onglet « Noms différents » ?** Ce sont les mêmes fichiers que sur V3X sous d'autres noms (dossier renommé, épisodes renommés par ta médiathèque…). D3X ajoute la release V3X à l'arrêt, donne à ses fichiers les noms de ta copie *dans le client* (chaque fichier V3X associé à un fichier de même taille), puis lance la vérification : elle ne démarre qu'à 100 %, sinon elle reste arrêtée. Rien n'est créé, déplacé ni renommé sur ton disque. Par prudence, D3X refuse quand un nom de la release V3X existe déjà, car le client déplacerait ce fichier : autre fichier de ta copie, autre torrent du client, ou fichier présent sur le disque. Le disque est vérifié par D3X quand il le voit (même machine, ou dossier partagé avec une correspondance de chemins), sinon demandé au client (qBittorrent 5, Deluge, Hydranos) ; quand personne ne peut le vérifier, D3X refuse au lieu de deviner. Possible avec qBittorrent, Deluge, Hydranos (4.6 ou plus) et Transmission (même rangement des dossiers, disque vu par D3X) ; rTorrent ne sait pas renommer les fichiers d'un torrent. Depuis la 1.1.65, quand la release V3X range seulement ta copie dans un dossier en plus (`Film (2003)/Film.mkv` sur V3X, `Film.mkv` chez toi), qBittorrent l'ajoute sans ce dossier : aucun renommage, rien ne bouge sur le disque. Et l'ajout sous tes noms prend la catégorie de ta copie quand la tienne contient `{cat}`. Depuis la 1.1.66, une copie dont tu as renommé les fichiers dans ton client est comparée avec leurs noms actuels : s'ils sont déjà ceux de la fiche V3X, elle passe en « À ajouter », sans aucun renommage. Depuis la 1.1.68, un torrent de ton client rangé sans dossier racine (« Ne pas créer de sous-dossier » dans qBittorrent) dans le même dossier ne bloque plus le renommage : son emplacement est le dossier entier, et D3X croyait à tort que tous les noms de ce dossier étaient déjà pris. Depuis la 1.1.69, D3X attend jusqu'à 2 minutes que le client réponde après l'ajout et après les renommages (un qBittorrent sur NAS occupé à vérifier un gros fichier peut mettre près d'une minute) ; si l'ajout échoue quand même, le torrent est retiré du client, tes fichiers restent en place. Depuis la 1.1.70, les releases V3X dont le .torrent est « hybride » (empreintes v1 et v2, des fiches d'avant le 11 septembre 2026) s'ajoutent aussi à qBittorrent, renommées ou non : il les range sous leur empreinte v2, et D3X, qui les cherchait sous la v1, ne les retrouvait jamais (« le client n'a pas confirmé l'ajout »).

**J'ai cliqué sur « Ajouter à mon client » et rien n'est arrivé dans mon client ?** Depuis la 1.1.76, chaque demande d'ajout laisse une trace datée. Si D3X n'a rien pu ajouter (dossier que le client ne voit pas, dossier de liens manquant pour une release à compléter, liens symboliques, emplacement déjà pris…), la ligne affiche « Non ajouté à 14:32 » avec la raison, un message le dit dès que la file est vide, et l'Historique garde la demande sous « Non ajouté ». Quand le client a bien reçu le torrent, la ligne et l'Historique disent « Ajouté, en vérification », puis le résultat de la vérification comme avant. Avant, D3X répondait seulement « mise en file » : une demande refusée juste après remettait la ligne « à ajouter » avec une ligne grise, et l'Historique n'en gardait rien. L'Historique nomme aussi en clair les décisions du Lot (« Lot : doublon » au lieu de « batch_duplicate »).

**Toutes les lignes du Cross-seed sont « Illisible » avec un qBittorrent de seedbox ?** Un qBittorrent d'avant la 4.5 (les 4.3 et 4.4 sont encore courants sur les seedbox) ne sait pas rendre le .torrent d'origine d'un torrent. Depuis la 1.1.78, D3X le reconnaît et lit à la place la liste des fichiers que donne le client, comme il le fait déjà pour Transmission, Deluge et rTorrent : l'analyse se fait normalement. Avant, chaque torrent de ce client s'affichait « Illisible », avec une erreur « HTTP 404 » à la place de l'explication. Une version 4.5 ou plus reste conseillée.

**Une ligne reste en « Vérification incomplète » alors que mon client seede la release ?** Depuis la 1.1.77, D3X suit ton client. Une vérification arrêtée sous 100 % laisse le torrent à l'arrêt, avec « Revérifier » et « Retirer du client ». Avec Hydranos, la ligne donne sa raison quand il en a une (fichiers introuvables, torrent rangé à part parce qu'un autre utilise déjà des fichiers du même nom). Si tu règles le souci toi-même (fichier remis à sa place, dossier corrigé, vérification relancée dans ton client), D3X le voit tout seul, D3X ouvert : dès que le torrent est complet à 100 % dans ton client, il le démarre s'il était encore à l'arrêt, la ligne passe « En seed » et l'Historique le note. Une vérification que tu relances dans ton client est suivie comme celle de D3X : en seed à 100 %, de nouveau « Vérification incomplète » sinon. Avant, la ligne restait rouge jusqu'à un clic sur « Revérifier », même quand la release seedait déjà.

**« Même torrent, autre tracker » ?** Ton client a déjà ce torrent, avec le même info-hash que la fiche V3X, mais il l'annonce à un autre tracker : rien ne seede pour V3X, alors que la ligne disait seulement « Déjà dans le client » avant la 1.1.75. Un client ne garde qu'un torrent par info-hash, D3X ne peut donc pas ajouter celui de V3X à côté. N'ajoute pas l'adresse de V3X à ce torrent : le même envoi serait compté par les deux trackers. Pour le seeder sur V3X, il faut un second client avec le seul .torrent de V3X ; sinon, laisse-le de côté. D3X ne l'affirme que si ton client lui donne tous les trackers du torrent. Les trackers affichés sur la ligne restent sur ton PC : ni V3X ni le diagnostic ne les reçoivent.

**Un Mac qui lit les fichiers d'un PC (partage réseau) ?** macOS décompose les lettres accentuées (la lettre, puis l'accent), même sur un partage Windows. Depuis la 1.1.42, D3X écrit les noms du .torrent et les chemins envoyés au client comme Windows et Linux : le client du PC retrouve les fichiers. Rien ne change sous Windows et Linux.

**Mon client tourne sur un NAS.** Publier lit les fichiers depuis ce PC (partage réseau) et ton client les seede là où il les voit : D3X traduit le chemin, en le devinant d'après les torrents que le client seede déjà dans ce dossier. Tu peux le corriger, il s'en souviendra (dans les dossiers de ce client). Depuis la 1.1.64, un client qui range déjà des torrents dans ce même dossier le voit tel quel, et un client qui tourne sur ce PC n'a pas de traduction devinée vers un autre dossier du même disque : un dossier de cross-seed (`.cross-seed\TrackerB`) n'est plus confondu avec celui des originaux (`TrackerA`). Le hachage lit toute la release à travers le réseau : pour garder du débit pendant ce temps, règle la vitesse de lecture (Réglages ▸ Ajouts), ou fais tourner D3X [sur le NAS lui-même](#sur-un-nas-ou-un-serveur-docker), qui lit alors ses disques sans passer par le réseau.

**Une seedbox et des fichiers sur ce PC ?** Règle les deux clients : D3X les analyse ensemble, et chaque cross-seed part dans le client qui a les fichiers. Voir [Plusieurs clients](#plusieurs-clients). Les réglages restent lisibles par D3X 1.0 : il n'y retrouverait que le premier client.

## Compiler soi-même

Go 1.26 ou plus :

```sh
go test ./...
sh scripts/build-agents.sh   # agent de seedbox, facultatif
go build -trimpath -o d3x .
```

Sans `scripts/build-agents.sh`, tout marche sauf la seedbox.

Pour regarder l'interface sans compte ni client torrent, le mode démo lance la page avec un faux qBittorrent, un faux V3X et un faux MusicBrainz, peuplés de releases inventées, avec une médiathèque, des demandes et des relais (c'est lui qui a servi aux captures) :

```sh
D3X_DEMO=600 go test ./internal/server -run 'TestDemo$' -v
```

puis ouvrir `http://127.0.0.1:8799/auth?t=demo`. Avec `D3X_DEMO_CLIENTS=1`, la démo a trois clients : une seedbox, ce PC et un NAS éteint.

## Licence

[MIT](LICENSE). MediaInfo : [mediainfo.js](https://github.com/buzz/mediainfo.js) 0.3.7 (MediaInfoLib), licence BSD-2-Clause, voir [`internal/server/ui/vendor/mediainfo`](internal/server/ui/vendor/mediainfo).
