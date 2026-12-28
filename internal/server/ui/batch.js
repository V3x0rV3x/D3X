"use strict";

// Vue « Lot ». Le lot tourne dans D3X, release par release ; la page choisit
// les releases, le lance, l'arrête et suit son état. D3X ne publie seul une
// release que si tout est sûr ; le reste est « à vérifier ».

const lot = {
  dir: "",
  source: "local", // local ou ssh
  entries: [], // { name, path, size, files, video, exec, flat, error, last, state, detail, checked }
  tab: "pending",
  running: false,
  current: "",
  done: 0,
  total: 0,
  seen: "", // dernier état du lot de D3X vu par cette page
  lastRun: null, // dernier état reçu, reposé sur le dossier relu
  gen: 0, // un par lot lancé d'ici : écarte un suivi parti avant
  poll: null,
  calmUntil: 0, // « Lancer le lot » grisé jusque-là, juste après la fin d'un lot
  saving: null, // remise en attente en cours d'écriture au journal (lotReset)
  skipTags: [], // réglage « Étiquettes à ne jamais publier », tel que D3X le rend
  skipSet: new Set(), // le même, en minuscules
  tagged: false, // étiquettes à ne jamais publier réglées et au moins un client : la colonne « Étiquettes » s'affiche
  tagsWarn: "", // un client n'a pas répondu : ses étiquettes manquent
  shown: 0, // lignes affichées au plus (lotRows)
  view: "", // onglet, tri et dossier affichés : en changer remet shown à PAGE
  sort: { key: "", dir: 1 }, // tri de la liste : "" (ordre du dossier), name ou size ; dir 1 croissant, -1 décroissant
};

// États du lot, dans l'ordre des onglets.
const LOT_TABS = [
  ["pending", "En attente", "Pas encore traitées par un lot."],
  ["ready", "Prête", "Corrigée dans Publier et gardée : le lot la publiera avec ta fiche, telle quelle. « Revoir » pour la modifier."],
  // « À vérifier » plutôt que « À revoir » (AntoineAngel, 22/10/26) ; le bouton
  // « Revoir » de chaque ligne garde son nom : il ouvre la release dans Publier.
  ["review", "À vérifier", "Le lot n'a pas osé : la raison est sur la ligne. « Revoir » l'ouvre dans Publier."],
  ["simulated", "Simulé", "Le lot l'aurait publiée. Décoche Simulation pour le faire pour de vrai."],
  ["published", "Publié", "Publiée sur V3X et mise en seed."],
  ["duplicate", "Déjà présent", "Déjà sur V3X : rien à publier. « Revoir » la met en seed avec tes fichiers (ou la Médiathèque, s'ils portent d'autres noms)."],
  ["ignored", "Ignoré", "Écartée à la main : les lots la sautent."],
  ["error", "Erreur", "Illisible ou refusée par V3X."],
];
const LOT_STATE_OF_KIND = { published: "published", batch_ready: "ready", batch_review: "review", batch_simulated: "simulated", batch_duplicate: "duplicate", batch_ignored: "ignored", batch_error: "error" };

// ---------- liste ----------

function lotEntries(list, hits) {
  return list.map((e) => {
    const st = e.error ? "error" : (e.last && LOT_STATE_OF_KIND[e.last.kind]) || "pending";
    const takable = st === "pending" || st === "ready" || st === "review" || st === "simulated";
    const blocked = lotBlocked({ badName: e.badName, state: st });
    // Écartée par une étiquette ou sans nom de release : la raison remplace le
    // détail d'une release que le lot aurait prise ; une release déjà publiée
    // (ou présente) garde le sien. L'étiquette passe avant le nom, comme dans
    // D3X : renommer ne la rendrait pas au lot.
    let detail = e.error || (e.last && e.last.detail) || "";
    if (takable && e.skipped) detail = skipDetail(e.tags);
    else if (takable && blocked) detail = e.badName;
    return { ...e, state: st, detail, checked: takable && !e.skipped && !blocked, requests: (hits && hits[e.path]) || null };
  });
}

// Lot lancé sur un disque rangé par une médiathèque (Ekhstaz, 04/11/26) : une
// vidéo dont ni le dossier ni la vidéo principale n'ont un nom de release
// (« 21 Grams (2003) [ImdbID-tt0315733] ») reste affichée, grisée, jamais
// cochable ; D3X la saute aussi de son côté. Une fiche gardée depuis Publier
// (« Prête ») porte le nom choisi à la main : elle passe.
function lotBlocked(e) {
  return !!e.badName && e.state !== "ready";
}

// lotOff : la release n'est jamais cochable (étiquette à ne jamais publier,
// ou pas de nom de release).
function lotOff(e) {
  return !!e.skipped || lotBlocked(e);
}

// lotHasBox : la ligne a une case qu'on peut cocher (ni publiée, ni déjà
// présente, ni en erreur, ni écartée).
function lotHasBox(e) {
  return !lotOff(e) && e.state !== "published" && e.state !== "duplicate" && e.state !== "error";
}

// lotTakes : la release est cochée et « Lancer le lot » la prendrait.
function lotTakes(e) {
  return e.checked && !lotOff(e) && (e.state === "pending" || e.state === "ready" || e.state === "review" || e.state === "simulated");
}

// Case du haut (Encrypted_Shards, 05/11/26) : les cases restent cochées d'un
// onglet à l'autre, et « À vérifier », « Simulé » et « Prête » le sont d'office
// après une liste ou un lot ; « tout cocher » dans « En attente » laissait donc
// le lot prendre aussi ces releases-là, hors de vue. Cochée, elle coche les
// releases affichées de l'onglet ouvert et décoche celles des autres onglets :
// le lot prend cet onglet, et lui seul. Décochée, elle décoche l'onglet ouvert.
// Une case de ligne coche toujours en plus, d'un onglet à l'autre.
function lotCheckTab(on) {
  const show = showSkipped();
  for (const e of lot.entries) {
    if (e.state === lot.tab) {
      if (lotVisible(e, show) && lotHasBox(e)) e.checked = on;
    } else if (on) {
      e.checked = false;
    }
  }
  lotRender();
}

// offDetail : le détail d'une release remise « En attente » : la raison qui
// l'écarte, s'il y en a une, sinon rien.
function offDetail(e) {
  if (e.skipped) return skipDetail(e.tags);
  return lotBlocked(e) ? e.badName : "";
}

// lotTake garde ce que la liste dit des clients : le réglage des étiquettes à
// écarter, s'il y a un client (colonne), et un client muet.
function lotTake(r) {
  lot.skipTags = r.skipTags || [];
  lot.skipSet = new Set(lot.skipTags.map((t) => t.trim().toLowerCase()));
  lot.tagged = !!r.tagged;
  lot.tagsWarn = r.tagsWarn || "";
}

// skipDetail : la raison d'une release écartée, comme D3X l'écrit pendant un
// lot. Réglage pas encore relu (page rouverte sur un lot en cours) : la
// raison sans le nom de l'étiquette, plutôt qu'un nom vide.
function skipDetail(tags) {
  const bad = (tags || []).filter((t) => lot.skipSet.has(t.trim().toLowerCase()));
  if (!bad.length) return "étiquette à ne jamais publier dans ton client : jamais publiée par un lot";
  return (bad.length > 1 ? "étiquettes " : "étiquette ") + bad.join(", ") + " dans ton client : jamais publiée par un lot";
}

// Option « Afficher les releases écartées par une étiquette » : un filtre
// d'affichage, gardé sur l'appareil, allumé par défaut.
function showSkipped() {
  try { return localStorage.getItem("d3x-lot-showskip") !== "0"; } catch (err) { return true; }
}

// lotVisible : la ligne s'affiche-t-elle, l'option « Afficher… » valant show
// (lue une fois par rendu, pas une fois par ligne).
function lotVisible(e, show) {
  return !e.skipped || show;
}

async function lotList() {
  const dir = $("#b-path").value.trim();
  if (!dir) return toast("Choisis le dossier qui contient les releases.", "bad");
  try {
    const r = await api("/ui/batch/list?source=" + lot.source + "&path=" + encodeURIComponent(dir));
    lot.dir = r.path;
    lot.picked = false;
    $("#b-from").classList.add("hidden");
    lotTake(r);
    lot.entries = lotEntries(r.entries);
    $("#b-fs").classList.add("hidden");
    lot.tab = "pending";
    lotRender();
  } catch (e) {
    if (e.message !== "session") toast(e.message, "bad");
  }
}

async function lotBrowse(path) {
  const ul = $("#b-fs");
  try {
    const r = await api("/ui/fs?source=" + lot.source + "&path=" + encodeURIComponent(path || ""));
    ul.replaceChildren();
    if (r.parent !== null) {
      const up = el("li");
      const b = el("button", "fs-name", "Dossier parent");
      b.type = "button";
      b.addEventListener("click", () => lotBrowse(r.parent));
      up.append(el("span", "fs-ico dir"), b);
      ul.append(up);
    }
    // Un dossier « caché » (.cross-seed…) s'ouvre aussi : c'est un dossier
    // qui CONTIENT des releases ; seule une release dont le nom commence par un
    // point est écartée par le lot (Encrypted_Shards, 15/11/26).
    for (const e of r.entries.filter((x) => x.dir)) {
      const li = el("li");
      const b = el("button", "fs-name", e.name);
      b.type = "button";
      b.addEventListener("click", () => lotBrowse(e.path));
      const pick = el("button", "btn small", "Choisir ce dossier");
      pick.type = "button";
      pick.addEventListener("click", () => { $("#b-path").value = e.path; lotList(); });
      li.append(el("span", "fs-ico dir"), b, pick);
      ul.append(li);
    }
    if (r.path) $("#b-path").value = r.path;
    ul.classList.remove("hidden");
  } catch (e) {
    if (e.message !== "session") toast(e.message, "bad");
  }
}

// Releases choisies dans « Pas sur V3X » : le lot les prend telles quelles.
window.lotFromPaths = async (paths, source, hits) => {
  if (lot.running) {
    setView("batch");
    return toast("Un lot tourne : attends sa fin ou arrête-le d'abord.", "bad");
  }
  try {
    const r = await api("/ui/batch/entries", { paths, source });
    lot.source = source;
    lot.dir = "";
    lot.picked = true;
    $("#b-path").value = "";
    $("#b-fs").classList.add("hidden");
    lotTake(r);
    lot.entries = lotEntries(r.entries, hits);
    const from = $("#b-from");
    from.textContent = lot.entries.length + " " + plural(lot.entries.length, "release choisie", "releases choisies") + " dans Cross-seed ▸ Pas sur V3X" + (source === "ssh" ? ", sur ta seedbox." : ".");
    from.classList.remove("hidden");
    lot.tab = "pending";
    window.lotSources();
    setView("batch");
    lotRender();
  } catch (e) {
    if (e.message !== "session") toast(e.message, "bad");
  }
};

// Ce PC ou la seedbox : changer de source vide la liste.
window.lotSources = () => {
  if (lot.source === "ssh" && !(ui.state && ui.state.ssh && ui.state.ssh.ok)) lot.source = "local";
  const shown = renderSourceSwitch($("#b-src"), lot.source, (id) => {
    if (lot.running) return toast("Un lot tourne : arrête-le avant de changer de source.", "bad");
    lot.source = id;
    lot.entries = [];
    lot.dir = "";
    lot.picked = false;
    $("#b-from").classList.add("hidden");
    $("#b-path").value = "";
    $("#b-fs").classList.add("hidden");
    window.lotSources();
    lotRender();
    if (id === "ssh") lotBrowse("");
  });
  $("#b-src-row").classList.toggle("hidden", !shown);
};

// ---------- affichage ----------

// Option « Seeder par liens » : visible si le réglage « Mes publications
// aussi » est allumé et qu'un client a un dossier de liens ; cochée d'après le
// réglage à chaque apparition (décocher vaut pour ce lot, rien n'est mémorisé).
// Chaque release part dans le client qui a ses fichiers : avec plusieurs
// dossiers de liens, l'option n'en nomme aucun (la ligne publiée dit lequel).
function lotLinksRow() {
  const s = ui.state || {};
  const dirs = [...new Set((s.clients || []).map((c) => (c.linksDir || "").trim()).filter((d) => d))];
  const where = dirs.length === 1 ? "dans « " + dirs[0] + " »" : "dans le dossier de liens de son client";
  const show = !!(s.links && s.links.on && s.links.publish) && dirs.length > 0;
  const row = $("#b-links-row");
  if (row.dataset.where === where && row.dataset.show === String(show)) return;
  row.dataset.where = where;
  row.dataset.show = String(show);
  row.classList.toggle("hidden", !show);
  $("#b-links-dir").textContent = where;
  if (!lot.running) $("#b-links").checked = show;
}

function lotRender() {
  lotLinksRow();
  const has = lot.entries.length > 0;
  $("#b-tabs").classList.toggle("hidden", !has);
  $("#b-wrap").classList.toggle("hidden", !has);
  const show = showSkipped();
  const counts = {};
  for (const e of lot.entries) if (lotVisible(e, show)) counts[e.state] = (counts[e.state] || 0) + 1;
  const nSkip = lot.entries.filter((e) => e.skipped).length;
  $("#b-showskip-row").classList.toggle("hidden", nSkip === 0);
  $("#b-showskip-n").textContent = "(" + nSkip + ")";
  $("#b-th-tags").classList.toggle("hidden", !lot.tagged);
  const warn = $("#b-tags-warn");
  warn.textContent = lot.tagsWarn;
  warn.classList.toggle("hidden", !lot.tagsWarn || !has);
  const tabs = $("#b-tabs");
  tabs.replaceChildren();
  for (const [id, label, help] of LOT_TABS) {
    const b = el("button", "tab");
    b.setAttribute("role", "tab");
    b.setAttribute("aria-selected", String(id === lot.tab));
    b.title = help;
    b.append(el("span", null, label), el("span", "n", String(counts[id] || 0)));
    b.addEventListener("click", () => { lot.tab = id; lotRender(); });
    tabs.append(b);
  }
  const list = lotSorted(lot.entries.filter((e) => e.state === lot.tab && lotVisible(e, show)));
  lotSortHeads();
  lotRows(list);
  const empty = $("#b-empty");
  const help = LOT_TABS.find((t) => t[0] === lot.tab);
  empty.textContent = list.length ? "" : "Rien ici. " + (help ? help[2] : "");
  empty.classList.toggle("hidden", list.length > 0);
  const checkable = list.filter(lotHasBox);
  // Cochée quand le lot prendrait exactement cet onglet : toutes ses releases,
  // et aucune d'un autre onglet (voir lotCheckTab).
  const elsewhere = lot.entries.some((e) => e.state !== lot.tab && lotTakes(e));
  $("#b-all").checked = checkable.length > 0 && checkable.every((e) => e.checked) && !elsewhere;
  $("#b-all").disabled = lot.running || checkable.length === 0;
  // Pendant un lot, ses options et le choix du dossier sont figés : un
  // « Lister » serait défait au prochain suivi du lot.
  for (const id of ["#b-sim", "#b-video", "#b-fixname", "#b-waitcheck", "#b-seedlater", "#b-links", "#b-cap", "#b-max", "#b-maxgib", "#b-list", "#b-browse", "#b-path"]) {
    $(id).disabled = lot.running;
  }
  const resettable = lotResettable();
  $("#b-reset-line").classList.toggle("hidden", lot.running || resettable.length === 0);
  $("#b-reset").textContent = "Tout remettre en attente (" + resettable.length + ")";
  const retry = lot.tab === "error" ? lotRetryable() : [];
  $("#b-retry-line").classList.toggle("hidden", lot.running || retry.length === 0);
  $("#b-retry").textContent = "Réessayer les erreurs (" + retry.length + ")";
  $("#b-retry").disabled = Date.now() < lot.calmUntil;
  $("#b-retry-how").textContent = ($("#b-sim").checked ? "En simulation (option cochée plus haut) : " : "Pour de vrai, avec les options plus haut : ") + "D3X les reprend du début (doublon cherché sur V3X, hachage, fiche). Une release publiée entre-temps n'est jamais republiée.";
  lotBar();
}

// Lignes déjà dessinées, par release, avec ce qu'elles montraient.
const lotDrawn = new WeakMap();

// lotRows met le tableau à jour sans redessiner ce qui n'a pas changé : pendant
// un lot, lotRender passe chaque seconde. PAGE lignes d'abord, comme dans le
// Cross-seed ; un autre onglet, tri ou dossier repart de là.
function lotRows(list) {
  const view = JSON.stringify([lot.tab, lot.sort, lot.source, lot.dir, !!lot.picked]);
  if (lot.view !== view) {
    lot.view = view;
    lot.shown = PAGE;
  }
  // Tout ce que lit lotRow en dehors de la release.
  const common = JSON.stringify([lot.running, lot.tagged, lot.skipTags, proposed.size]);
  const drawn = list.slice(0, lot.shown);
  // La release en cours se voit toujours, même plus loin dans la liste.
  const now = lot.running ? list.findIndex((e) => e.path === lot.current) : -1;
  if (now >= lot.shown) drawn.push(list[now]);
  const rows = drawn.map((e) => {
    const sig = JSON.stringify(e) + (e.path === lot.current) + common;
    let d = lotDrawn.get(e);
    if (!d || d.sig !== sig) {
      d = { sig, tr: lotRow(e) };
      lotDrawn.set(e, d);
    }
    // Un clic sur la case ne redessine pas la ligne : elle suit la release,
    // sinon une ligne reprise montrerait l'inverse de ce que le lot prendra.
    const cb = d.tr.querySelector(".c-check input");
    if (cb) cb.checked = e.checked && !lotOff(e);
    return d.tr;
  });
  const tb = $("#b-tbody");
  const keep = new Set(rows);
  for (const tr of [...tb.children]) if (!keep.has(tr)) tr.remove();
  let at = tb.firstElementChild;
  for (const tr of rows) {
    if (tr === at) at = at.nextElementSibling;
    else tb.insertBefore(tr, at);
  }
  const more = $("#b-more");
  const left = list.length - rows.length;
  more.classList.toggle("hidden", left <= 0);
  // Le bouton reste le même d'un rendu à l'autre : il garde le focus et le clic.
  if (!more.firstChild) {
    const b = el("button", "btn small", "Afficher la suite");
    b.type = "button";
    b.addEventListener("click", () => { lot.shown += PAGE; lotRender(); });
    more.append(el("span"), " ", b);
  }
  more.firstChild.textContent = left + " de plus.";
}

// Tri de la liste (Turias, 12/11/26) : un clic sur l'en-tête « Taille » ou
// « Release » trie l'onglet affiché, un second inverse le sens, un troisième
// rend l'ordre du dossier. L'affichage seulement : le lot prend toujours les
// releases dans l'ordre du dossier.
function lotSorted(list) {
  const { key, dir } = lot.sort;
  if (!key) return list;
  const cmp = key === "size"
    ? (a, b) => (a.size || 0) - (b.size || 0)
    : (a, b) => (a.name || "").localeCompare(b.name || "", "fr", { numeric: true, sensitivity: "base" });
  return list.map((e, i) => [e, i]).sort((x, y) => dir * cmp(x[0], y[0]) || x[1] - y[1]).map((x) => x[0]);
}

function lotSortBy(key) {
  const s = lot.sort;
  if (s.key !== key) lot.sort = { key, dir: 1 };
  else if (s.dir === 1) lot.sort = { key, dir: -1 };
  else lot.sort = { key: "", dir: 1 };
  lotRender();
}

// lotSortHeads : la flèche du sens sur l'en-tête trié, et aria-sort.
function lotSortHeads() {
  for (const [key, id] of [["name", "#b-th-name"], ["size", "#b-th-size"]]) {
    const th = $(id);
    const on = lot.sort.key === key;
    th.setAttribute("aria-sort", on ? (lot.sort.dir === 1 ? "ascending" : "descending") : "none");
    th.querySelector(".arrow").textContent = on ? (lot.sort.dir === 1 ? " ▲" : " ▼") : "";
  }
}

// lotRetryOK : une release en erreur que « Réessayer » reprend. Pas une
// release illisible (son erreur vient de la lecture du dossier : « Lister »
// la relit), ni une écartée par une étiquette ou sans nom de release.
function lotRetryOK(e) {
  return e.state === "error" && !e.error && !lotOff(e);
}

function lotRetryable() {
  return lot.entries.filter(lotRetryOK);
}

// Onglet ouvert (À revoir, Simulé, Ignoré, Erreur) : ses releases repartent
// « En attente », pour relancer le lot avec d'autres options (Turias, 21/10/26 :
// « Vidéos et albums seulement » laissé coché, aucun moyen de recommencer).
// Une release illisible le reste : son erreur vient de la lecture du dossier.
// « Déjà présent » aussi (CoprinusComatus, 23/10/26 : 15 releases rangées là
// par erreur, sans moyen de les relancer).
function lotResettable() {
  if (!["ready", "review", "simulated", "ignored", "error", "duplicate"].includes(lot.tab)) return [];
  const show = showSkipped();
  return lot.entries.filter((e) => e.state === lot.tab && !e.error && lotVisible(e, show));
}

// La page d'abord, d'un coup, puis le journal release par release : avec des
// dizaines de releases, l'onglet ouvert restait affiché pendant
// l'enregistrement, et un second clic reprenait celles pas encore passées.
// « Lancer le lot » attend la fin de l'enregistrement (lot.saving) : D3X relit
// l'état de chaque release dans le journal au départ du lot.
async function lotReset() {
  const list = lotResettable();
  for (const e of list) {
    e.state = "pending";
    e.detail = offDetail(e);
    e.checked = !lotOff(e);
  }
  lot.tab = "pending";
  lotRender();
  toast(list.length + " " + plural(list.length, "release remise", "releases remises") + " en attente.", "ok");
  const source = lot.source;
  lot.saving = Promise.resolve(lot.saving).then(async () => {
    for (const e of list) {
      try { await api("/ui/batch/decision", { path: e.path, source, name: e.name, kind: "batch_reset", detail: "" }); } catch (err) { /* rien */ }
    }
  });
  await lot.saving;
}

function lotRow(e) {
  const off = lotOff(e);
  const tr = el("tr", e.path === lot.current ? "current" : "");
  // Même déjà publiée : l'infobulle dit pourquoi la ligne est grisée.
  if (e.skipped) {
    tr.classList.add("skipped");
    tr.title = skipDetail(e.tags);
  } else if (lotBlocked(e)) {
    tr.classList.add("noname");
    tr.title = e.badName;
  }
  const td = el("td", "c-check");
  if (e.state !== "published" && e.state !== "duplicate" && e.state !== "error") {
    const cb = el("input");
    cb.type = "checkbox";
    cb.checked = e.checked && !off;
    cb.disabled = lot.running || off;
    cb.setAttribute("aria-label", "Inclure " + e.name);
    cb.addEventListener("change", () => { e.checked = cb.checked; lotBar(); });
    td.append(cb);
  }
  tr.append(td);
  const name = el("td");
  name.append(el("div", "name", e.name));
  // Dossier rangé par une médiathèque : le lot la publie sous le nom de sa
  // vidéo, comme Publier le propose.
  if (e.releaseName && (e.state === "pending" || e.state === "review" || e.state === "simulated")) name.append(el("div", "sub", "Nom de release repris de sa vidéo : " + e.releaseName));
  const tags = [];
  if (e.files > 1) tags.push(e.files + " fichiers");
  if (e.audio) tags.push("album");
  else if (!e.video) tags.push("pas de vidéo");
  if (e.exec) tags.push("contient un exécutable");
  if (tags.length) name.append(el("div", "sub", tags.join(" · ")));
  const asked = (e.requests || []).filter((h) => !h.mine);
  if (asked.length) {
    const reqs = el("div", "reqs");
    if (e.state === "published" && e.active && e.last && e.last.id) for (const h of asked.slice(0, 2)) reqs.append(proposeButton(h, e.last.id));
    else reqs.append(...requestBadges(asked));
    name.append(reqs);
  }
  if (e.last && e.last.id && /^[0-9a-f-]{36}$/i.test(e.last.id)) {
    const a = el("a", "sub", "Voir la fiche sur V3X");
    a.href = "https://v3x.club/torrents/" + e.last.id;
    a.target = "_blank";
    a.rel = "noopener";
    name.append(a);
  }
  tr.append(name, el("td", "num", e.size ? fmtSize(e.size) : ""));
  if (lot.tagged) {
    const tc = el("td");
    const wrap = el("div", "lot-tags");
    for (const tg of e.tags || []) wrap.append(el("span", "pill" + (lot.skipSet.has(tg.trim().toLowerCase()) ? " bad" : ""), tg));
    tc.append(wrap);
    tr.append(tc);
  }
  const st = el("td");
  const label = (LOT_TABS.find((t) => t[0] === e.state) || [e.state, e.state])[1];
  const kind = { ready: "add", review: "warn", simulated: "add", published: "ok", duplicate: "ok", error: "bad" }[e.state] || "";
  st.append(el("span", "pill " + kind, e.path === lot.current ? "En cours…" : label));
  if (e.detail) st.append(el("div", "sub", e.detail));
  tr.append(st);
  const act = el("td");
  const box = el("div", "b-actions");
  // Déjà sur V3X : « Revoir » ouvre Publier, qui la met en seed avec ces
  // fichiers (Turias, 22/10/26).
  if (e.state === "review" || e.state === "simulated" || e.state === "pending" || e.state === "ready" || e.state === "duplicate") {
    const r = el("button", "btn small", "Revoir");
    r.type = "button";
    r.title = e.state === "duplicate" ? "Ouvrir dans Publier pour la seeder avec ces fichiers" : "Ouvrir dans Publier pour finir la fiche à la main, puis la publier ou la garder pour le lot";
    r.disabled = lot.running;
    r.addEventListener("click", () => { setView("publish"); choose(e.path, lot.source, { fromLot: true }); });
    box.append(r);
  }
  if (lotRetryOK(e)) {
    const rt = el("button", "btn small", "Réessayer");
    rt.type = "button";
    rt.title = "La relancer seule dans un lot, avec les options plus haut";
    rt.disabled = lot.running;
    rt.addEventListener("click", (ev) => lotRetry(ev, e));
    box.append(rt);
  }
  if (e.state !== "published" && e.state !== "duplicate") {
    const ig = el("button", "btn small", e.state === "ignored" ? "Ne plus ignorer" : "Ignorer");
    ig.type = "button";
    ig.disabled = lot.running;
    ig.addEventListener("click", () => lotIgnore(e));
    box.append(ig);
  }
  act.append(box);
  tr.append(act);
  return tr;
}

function lotBar() {
  const bar = $("#b-bar");
  const show = $("#view-batch") && !$("#view-batch").classList.contains("hidden") && lot.entries.length > 0;
  bar.classList.toggle("hidden", !show);
  if (!show) return;
  const checked = lot.entries.filter(lotTakes);
  const n = checked.length;
  // Les cases restent cochées d'un onglet à l'autre et le lot les prend
  // toutes : on dit combien sont dans l'onglet ouvert, et « Tout décocher »
  // évite de repasser par chaque onglet (sultar, 22/10/26).
  const here = checked.filter((e) => e.state === lot.tab).length;
  const elsewhere = n > 0 && here < n ? ", dont " + (here ? here : "aucune") + " dans cet onglet" : "";
  $("#b-bar-txt").textContent = lot.running ? "Lot en cours : " + lot.done + " / " + lot.total : n + (n > 1 ? " releases cochées" : " release cochée") + elsewhere;
  $("#b-uncheck").classList.toggle("hidden", lot.running || n === 0);
  $("#b-bar-how").textContent = $("#b-sim").checked ? "Simulation : rien ne sera publié, tu verras ce que le lot ferait." : "Pour de vrai : les releases sûres seront publiées et mises en seed.";
  $("#b-run").classList.toggle("hidden", lot.running);
  $("#b-run").disabled = n === 0 || Date.now() < lot.calmUntil;
  $("#b-run").textContent = $("#b-sim").checked ? "Simuler le lot" : "Lancer le lot";
  $("#b-stop").classList.toggle("hidden", !lot.running);
}

// Fini, arrêté ou interrompu, le lot rend « Lancer le lot » à la place
// d'« Arrêter » : grisé 3 s, un second clic sur « Arrêter » ne relance rien
// (bertho-zero, ticket n°3, 27/10/26).
function lotCalm() {
  lot.calmUntil = Date.now() + 3000;
  setTimeout(lotRender, 3100);
}

function lotProgress(label, detail) {
  const p = $("#b-progress");
  p.classList.toggle("hidden", !lot.running);
  $("#b-progress-label").textContent = label || "";
  $("#b-progress-detail").textContent = detail || "";
  $("#b-progress-fill").style.width = (lot.total ? Math.max(3, (lot.done / lot.total) * 100) : 0) + "%";
}

async function decide(e, state, detail) {
  e.state = state;
  e.detail = detail || "";
  e.checked = !lotOff(e) && (state === "review" || state === "simulated");
  const kind = { review: "batch_review", simulated: "batch_simulated", duplicate: "batch_duplicate", ignored: "batch_ignored", error: "batch_error" }[state];
  if (kind) {
    try { await api("/ui/batch/decision", { path: e.path, source: lot.source, name: e.name, kind, detail: e.detail }); } catch (err) { /* rien */ }
  }
  lotRender();
}

async function lotIgnore(e) {
  if (e.state === "ignored") {
    e.state = "pending";
    e.detail = offDetail(e);
    e.checked = !lotOff(e);
    try { await api("/ui/batch/decision", { path: e.path, source: lot.source, name: e.name, kind: "batch_unignored", detail: "" }); } catch (err) { /* rien */ }
    lotRender();
    return;
  }
  await decide(e, "ignored", "écartée à la main");
}

function waitCheckSaved() {
  try { return localStorage.getItem("d3x-lot-waitcheck") === "1"; } catch (err) { return false; }
}

// Option « Démarrer le seed à la fin du lot » (karat, 22/10/26) : D3X garde les
// releases publiées à l'arrêt pendant qu'il hache les suivantes.
function seedLaterSaved() {
  try { return localStorage.getItem("d3x-lot-seedlater") === "1"; } catch (err) { return false; }
}

// ---------- le lot tourne dans D3X ----------

// La page ne mène plus le lot : elle l'envoie à D3X (releases cochées et
// options), puis suit son état. Fermée et rouverte, elle le retrouve. Sur un
// serveur (Docker), le lot continue sans elle ; sur ce PC sans binaire
// mediainfo, c'est elle qui calcule le MediaInfo quand D3X le lui demande.

function lotOptions() {
  return {
    sim: $("#b-sim").checked,
    video: $("#b-video").checked,
    fixName: $("#b-fixname").checked,
    waitCheck: $("#b-waitcheck").checked,
    seedLater: $("#b-seedlater").checked,
    keepNfo: keepNfoOn(),
    links: $("#b-links").checked,
    cap: Number($("#b-cap").value) || 0,
    max: Number($("#b-max").value) || 0,
    maxGib: Number($("#b-maxgib").value) || 0,
  };
}

// Un lot ne part que d'un vrai clic sur « Lancer le lot » (ou de la touche
// Entrée sur ce bouton), jamais d'un appel du code de la page, et seulement
// pour ce lancement de D3X : un lot interrompu ne repart pas seul, même après
// un redémarrage du conteneur (bertho-zero, ticket n°3, 27/10/26).
async function lotRun(ev) {
  if (!lotClicked(ev)) return;
  await lot.saving; // une remise en attente pas encore écrite au journal
  if (!pub.ctx) await loadCtx();
  if (!pub.ctx) return toast("Publication impossible : " + (pub.ctxError || "V3X injoignable"), "bad");
  // Seulement ce qui est coché ET affiché à l'écran : un dossier apparu entre-temps
  // n'est jamais publié sans avoir été vu.
  await lotSend(lot.entries.filter(lotTakes), false);
}

// lotClicked : un vrai clic, hors d'un lot et des 3 s qui suivent sa fin.
function lotClicked(ev) {
  return !lot.running && !!ev && ev.isTrusted && Date.now() >= lot.calmUntil;
}

// « Réessayer » (AsTaGoR, 12/11/26) : une coupure du réseau laissait des
// releases dans l'onglet Erreur (« V3X injoignable », « HTTP 502 »…), qu'il
// fallait rajouter à la main. Elles repartent dans un lot à elles seules (les
// cases cochées ailleurs n'y entrent pas), avec les options plus haut : D3X
// les reprend du début, et relit le journal au départ, si bien qu'une release
// publiée entre-temps ne l'est jamais deux fois. one : une seule release
// (bouton de sa ligne), sinon toutes celles de l'onglet.
async function lotRetry(ev, one) {
  if (!lotClicked(ev)) return;
  await lot.saving;
  if (!pub.ctx) await loadCtx();
  if (!pub.ctx) return toast("Publication impossible : " + (pub.ctxError || "V3X injoignable"), "bad");
  await lotSend(one ? [one].filter(lotRetryOK) : lotRetryable(), true);
}

// lotSend envoie le lot à D3X. retry : « Réessayer » (les erreurs repartent).
async function lotSend(todo, retry) {
  if (!todo.length) return;
  try {
    // D3X refuse une demande faite pour un lancement d'avant le sien.
    const st = await api("/ui/state");
    const run = await api("/ui/batch/start", { path: lot.dir, source: lot.source, paths: todo.map((e) => e.path), options: lotOptions(), boot: st.boot, retry });
    // Un suivi parti avant le départ rapporterait le lot d'avant (fini) : sa
    // réponse est ignorée.
    lot.gen++;
    lot.seen = "";
    lot.tab = "pending";
    applyRun(run);
    lotPollSoon(0);
  } catch (e) {
    if (e.message !== "session") toast(e.message, "bad");
  }
}

async function lotStop() {
  try {
    await api("/ui/batch/stop", {});
    toast("Le lot s'arrête après la release en cours.");
  } catch (e) {
    if (e.message !== "session") toast(e.message, "bad");
  }
}

// applyRun reporte l'état du lot de D3X sur la liste de la page. Une page
// rouverte sans liste reprend le dossier du lot ; une liste déjà préparée (ou
// choisie dans Cross-seed) est gardée, le lot n'y met que ses états.
function applyRun(run) {
  if (!run) {
    // D3X redémarré en plein lot : plus rien ne tourne, la page rend la main.
    // Le lot ne repart pas seul : c'est au membre de le relancer.
    if (lot.running) {
      lot.running = false;
      lot.current = "";
      lot.seen = ""; // un prochain lot, suivi par une autre page, n'est pas « fini » pour celle-ci
      lotCalm();
      lotRender();
      lotProgress("", "");
      toast("D3X a redémarré : le lot est interrompu et ne repart pas seul. Coche les releases à reprendre, puis « Lancer le lot ».");
    }
    return;
  }
  const active = run.state === "running" || run.state === "paused" || run.state === "stopping";
  const ending = !!lot.seen && lot.seen !== "done" && run.state === "done";
  let adopted = false;
  if (active && lot.dir !== run.dir && !lot.picked) {
    lot.dir = run.dir;
    lot.source = run.source;
    $("#b-path").value = run.dir || "";
    $("#b-fs").classList.add("hidden");
    // Tout de suite les releases du lot, puis le dossier entier relu dans le
    // journal (Déjà présent, Ignoré, Publié d'avant…), le lot par-dessus.
    lot.entries = lotEntries(run.entries);
    window.lotSources();
    adopted = true;
    if (run.dir) lotAdoptFolder(run.dir, run.source);
  }
  lot.lastRun = run;
  // Les états du lot ne s'appliquent que pendant qu'il tourne, et une fois à
  // sa fin : ensuite la liste est à l'utilisateur (cases décochées, Ignorer,
  // remise en attente, autre dossier listé), le suivi ne la réécrit plus.
  if (active || ending) {
    // Les releases du lot inconnues de la page n'y entrent que si la liste
    // est celle du lot ; une liste choisie dans Cross-seed ou un autre
    // dossier ne reçoit rien d'étranger.
    const ours = adopted || (run.dir === lot.dir && !lot.picked);
    const byPath = new Map(lot.entries.map((e) => [e.path, e]));
    for (const re of run.entries) {
      let e = byPath.get(re.path);
      if (!e) {
        if (!ours) continue;
        e = lotEntries([re])[0];
        lot.entries.push(e);
      }
      overlayEntry(e, re, active);
    }
  }
  lot.running = active;
  lot.current = run.current || "";
  lot.done = run.done;
  lot.total = run.total;
  if (ending) lotCalm();
  lotRender();
  lotProgress(run.label, run.state === "paused" ? "MediaInfo en cours dans une page de D3X…" : run.detail);
  if (run.mediainfoWanted) lotServeMediaInfo(run.mediainfoWanted);
  // Fin du lot vue par cette page : le bilan, une fois. Une page ouverte sur
  // un lot déjà fini (lot.seen vide) n'en refait pas.
  if (ending) {
    const counts = {};
    for (const e of lot.entries) counts[e.state] = (counts[e.state] || 0) + 1;
    lot.tab = run.options.sim ? "simulated" : counts.published ? "published" : "review";
    lotRender();
    const sim = counts.simulated || 0;
    const done = run.options.sim ? sim + " " + plural(sim, "serait publiée", "seraient publiées") : run.published + " " + plural(run.published, "publiée", "publiées");
    const started = run.options.seedLater && !run.options.sim && run.published > 0 ? " Leurs seeds démarrent maintenant." : "";
    toast((run.stopped ? "Lot arrêté." : "Lot terminé : " + done + ", " + (counts.review || 0) + " à vérifier.") + started, "ok");
  }
  lot.seen = run.state;
}

// overlayEntry reporte l'état d'une release du lot sur la ligne de la page.
function overlayEntry(e, re, active) {
  e.state = re.state;
  e.detail = re.detail || "";
  e.job = re.job || e.job;
  e.last = re.last || e.last;
  e.active = !!re.active;
  if (re.requests) e.requests = re.requests;
  if (re.tags) e.tags = re.tags;
  e.skipped = !!re.skipped;
  // Les noms lus par D3X au démarrage du lot font foi.
  e.badName = re.badName || "";
  e.releaseName = re.releaseName || "";
  if (active) e.checked = false;
  else e.checked = !lotOff(e) && (re.state === "review" || re.state === "simulated");
}

// Dossier d'un lot repris par une page rouverte : relu en entier, puis le
// dernier état du lot posé dessus. Si l'utilisateur a listé un autre dossier
// (ou choisi dans Cross-seed) entre-temps, la réponse est jetée ; illisible,
// la liste du lot seul reste.
async function lotAdoptFolder(dir, source) {
  let r;
  try {
    r = await api("/ui/batch/list?source=" + source + "&path=" + encodeURIComponent(dir));
  } catch (e) {
    return; // la liste du lot seul reste (session perdue : api() le dit déjà)
  }
  if (lot.dir !== dir || lot.picked) return;
  const run = lot.lastRun;
  const active = !!run && (run.state === "running" || run.state === "paused" || run.state === "stopping");
  lotTake(r);
  const entries = lotEntries(r.entries);
  const byPath = new Map(entries.map((e) => [e.path, e]));
  // Une release du lot absente du dossier relu (déplacée, renommée) reste affichée.
  if (run && run.dir === dir) {
    for (const re of run.entries) {
      let e = byPath.get(re.path);
      if (!e) {
        e = lotEntries([re])[0];
        entries.push(e);
      }
      overlayEntry(e, re, active);
    }
  }
  lot.entries = entries;
  lotRender();
}

// Suivi du lot : chaque seconde tant qu'il tourne, toutes les 5 s quand le
// Lot est affiché, sinon rien (le statut d'app.js voit encore les demandes
// de MediaInfo).
async function lotPoll() {
  clearTimeout(lot.poll);
  lot.poll = null;
  const gen = lot.gen;
  try {
    const run = await api("/ui/batch/state");
    if (gen !== lot.gen) return; // un lot vient de partir : son suivi a pris le relais
    applyRun(run);
  } catch (e) {
    if (e.message === "session") return;
  }
  lotLinksRow(); // sans lot ni liste, lotRender ne passe pas : l'option suit quand même le réglage
  const shown = $("#view-batch") && !$("#view-batch").classList.contains("hidden");
  if (lot.running) lotPollSoon(1000);
  else if (shown) lotPollSoon(5000);
}

function lotPollSoon(ms) {
  clearTimeout(lot.poll);
  lot.poll = setTimeout(lotPoll, ms);
}

// MediaInfo demandé par D3X : une seule fois par publication, par cette page.
// Illisible, la réponse vide part quand même : D3X range la release « à
// vérifier » au lieu d'attendre. Si l'envoi échoue (réseau), il est retenté
// au suivi suivant ; un refus (une autre page a répondu, lot arrêté) est final.
const miServed = new Set();
async function lotServeMediaInfo(req) {
  if (!req || miServed.has(req.jobId) || !window.mediaInfoRead) return;
  miServed.add(req.jobId);
  let text = "";
  try { text = await window.mediaInfoRead(req.jobId, req.fileIndex, req.size); } catch (e) { text = ""; }
  try {
    await api("/ui/pub/" + req.jobId + "/mediainfo", { text });
  } catch (e) {
    if (e.message !== "aucun MediaInfo attendu pour cette publication" && e.message !== "session") miServed.delete(req.jobId);
  }
}
window.lotServeMediaInfo = lotServeMediaInfo;

window.batchShow = async (on) => {
  lotBar();
  if (!on) return;
  if (!pub.ctx) loadCtx();
  if (!$("#b-path").value && !lot.picked) {
    try { const s = await api("/ui/state"); $("#b-path").value = s.lastDir || ""; } catch (e) { /* rien */ }
  }
  lotRefresh();
  lotPoll();
};

// Retour sur le Lot : états relus dans le journal. Une release ouverte par
// « Revoir » et publiée dans Publier restait « À revoir » (Ekhstaz, 21/10/26).
// Les cases cochées et l'onglet ouvert sont gardés.
async function lotRefresh() {
  if (lot.running || !lot.entries.length || (!lot.picked && !lot.dir)) return;
  const before = new Map(lot.entries.map((e) => [e.path, e]));
  const hits = {};
  for (const e of lot.entries) if (e.requests) hits[e.path] = e.requests;
  // La liste relue ne vaut que pour celle d'où elle part : un autre dossier
  // listé (ou d'autres releases choisies) entre-temps, la réponse est jetée,
  // comme dans lotAdoptFolder.
  const { dir, picked, source, entries } = lot;
  try {
    const r = picked
      ? await api("/ui/batch/entries", { paths: entries.map((e) => e.path), source })
      : await api("/ui/batch/list?source=" + source + "&path=" + encodeURIComponent(dir));
    if (lot.running || lot.dir !== dir || lot.picked !== picked || lot.source !== source || lot.entries !== entries) return;
    lotTake(r);
    lot.entries = lotEntries(r.entries, hits).map((e) => {
      const old = before.get(e.path);
      return old && old.state === e.state ? { ...e, checked: old.checked && !lotOff(e) } : e;
    });
    lotRender();
  } catch (e) {
    /* liste gardée telle quelle */
  }
}

function bindBatch() {
  $("#b-list").addEventListener("click", lotList);
  $("#b-path").addEventListener("keydown", (e) => { if (e.key === "Enter") lotList(); });
  $("#b-browse").addEventListener("click", () => lotBrowse($("#b-path").value));
  $("#b-run").addEventListener("click", lotRun);
  $("#b-stop").addEventListener("click", lotStop);
  $("#b-uncheck").addEventListener("click", () => {
    for (const e of lot.entries) e.checked = false;
    lotRender();
  });
  $("#b-sim").addEventListener("change", lotRender); // la barre et la ligne « Réessayer » disent le mode
  $("#b-waitcheck").checked = waitCheckSaved();
  $("#b-waitcheck").addEventListener("change", (ev) => {
    try { localStorage.setItem("d3x-lot-waitcheck", ev.target.checked ? "1" : "0"); } catch (err) { /* rien */ }
  });
  $("#b-seedlater").checked = seedLaterSaved();
  $("#b-seedlater").addEventListener("change", (ev) => {
    try { localStorage.setItem("d3x-lot-seedlater", ev.target.checked ? "1" : "0"); } catch (err) { /* rien */ }
  });
  $("#b-showskip").checked = showSkipped();
  $("#b-showskip").addEventListener("change", (ev) => {
    try { localStorage.setItem("d3x-lot-showskip", ev.target.checked ? "1" : "0"); } catch (err) { /* rien */ }
    lotRender();
  });
  $("#b-reset").addEventListener("click", lotReset);
  $("#b-retry").addEventListener("click", (ev) => lotRetry(ev));
  $("#b-all").addEventListener("change", (ev) => lotCheckTab(ev.target.checked));
  for (const b of document.querySelectorAll("#b-wrap .th-sort")) b.addEventListener("click", () => lotSortBy(b.dataset.sort));
}

bindBatch();
