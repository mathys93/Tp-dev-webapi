// CampusLink Explorer — FR05.
// Un site en Go qui explore les pays du monde (API REST Countries v5)
// et affiche la météo actuelle dans la capitale de chaque pays (API Open-Meteo).
//
// Lancement (PowerShell) : $env:API_KEY="ta-cle"; go run .   puis ouvrir http://localhost:8080
// Sans clé, le site fonctionne en mode secours avec la copie locale data/secours.json.
package main

// main.go : les routes, les handlers, le lancement du serveur.

import (
	"bytes"
	"encoding/csv"
	"html/template"
	"log"
	"math"
	"math/rand/v2"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// pages : tous les templates, chargés une seule fois au démarrage (voir main).
// Après une modification d'un template, il faut relancer le serveur.
var pages *template.Template

// fonctions : petites fonctions utilisables dans les templates.
var fonctions = template.FuncMap{
	"milliers": milliers,  // 66351959 -> "66 351 959"
	"decimal":  decimal,   // 4.95, 1 -> "5,0"
	"region":   nomRegion, // "Europe" -> "Europe", "Africa" -> "Afrique"
	"arrondi":  arrondi,   // 121.6 -> 122
}

// arrondi donne l'entier le plus proche (utile pour afficher une densité avec milliers).
func arrondi(f float64) int { return int(math.Round(f)) }

// milliers écrit un entier avec une espace tous les trois chiffres.
func milliers(n int) string {
	s := strconv.Itoa(n)
	var b strings.Builder
	for i, chiffre := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteRune(' ')
		}
		b.WriteRune(chiffre)
	}
	return b.String()
}

// decimal écrit un nombre à virgule « à la française ».
func decimal(f float64, chiffres int) string {
	return strings.Replace(strconv.FormatFloat(f, 'f', chiffres, 64), ".", ",", 1)
}

func main() {
	// La configuration vient de l'environnement, pas du code.
	if v := os.Getenv("API_BASE"); v != "" {
		apiBase = v
	}
	if v := os.Getenv("METEO_BASE"); v != "" {
		meteoBase = v
	}
	port := "8080"
	if v := os.Getenv("PORT"); v != "" {
		port = v
	}
	if os.Getenv("API_KEY") == "" {
		log.Println("API_KEY absente : le site utilisera la copie locale data/secours.json (mode secours)")
	}

	// Les fonctions doivent être déclarées AVANT de lire les fichiers.
	pages = template.Must(template.New("").Funcs(fonctions).ParseGlob("templates/*.html"))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", accueil) // {$} : uniquement "/" exactement
	mux.HandleFunc("GET /catalogue", catalogue)
	mux.HandleFunc("GET /pays/{code}", detail)
	mux.HandleFunc("GET /favoris", pageFavoris)
	mux.HandleFunc("POST /favoris", favori)
	mux.HandleFunc("GET /decouverte", decouverte)
	mux.HandleFunc("GET /comparer", comparer)
	mux.HandleFunc("GET /export.csv", exportCSV)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	// "/" attrape toutes les adresses qui ne correspondent à aucune autre route.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		pageErreur(w, http.StatusNotFound, "Page introuvable.")
	})

	adresse := "localhost:" + port
	log.Println("CampusLink Explorer : http://" + adresse)
	log.Fatal(http.ListenAndServe(adresse, securite(mux)))
}

// ---------- Affichage ----------

// afficher génère la page en mémoire AVANT de l'envoyer.
// Si le template échoue au milieu, on peut encore répondre 500 proprement
// (sinon la moitié de la page serait déjà partie avec un code 200).
func afficher(w http.ResponseWriter, code int, nom string, donnees any) {
	var tampon bytes.Buffer
	if err := pages.ExecuteTemplate(&tampon, nom, donnees); err != nil {
		log.Println("template :", err)
		http.Error(w, "Erreur interne", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	tampon.WriteTo(w)
}

// pageErreur affiche un message simple ; le détail technique reste dans le journal.
func pageErreur(w http.ResponseWriter, code int, message string) {
	afficher(w, code, "erreur.html", map[string]any{
		"Titre": "Erreur " + strconv.Itoa(code), "Code": code, "Message": message,
	})
}

const (
	msgParametre    = "Paramètre invalide dans l'adresse."
	msgIndisponible = "Les données sont indisponibles pour le moment."
	msgIntrouvable  = "Pays introuvable."
)

// ---------- Handlers ----------

// accueil : quelques chiffres et le graphique de la population par région.
func accueil(w http.ResponseWriter, r *http.Request) {
	liste, secours, err := collection()
	if err != nil {
		pageErreur(w, http.StatusBadGateway, msgIndisponible)
		return
	}
	population := 0
	regions := map[string]bool{}
	for _, p := range liste {
		population += p.Population
		regions[p.Region] = true
	}
	afficher(w, http.StatusOK, "accueil.html", map[string]any{
		"Titre":      "Accueil",
		"Secours":    secours,
		"Nombre":     len(liste),
		"Population": population,
		"NbRegions":  len(regions),
		"Graphique":  populationParRegion(liste),
	})
}

// catalogue : lire et valider les critères, filtrer, trier, paginer, afficher.
func catalogue(w http.ResponseWriter, r *http.Request) {
	c, ok := lireCriteres(r.URL.Query())
	if !ok {
		pageErreur(w, http.StatusBadRequest, msgParametre)
		return
	}
	liste, secours, err := collection()
	if err != nil {
		pageErreur(w, http.StatusBadGateway, msgIndisponible)
		return
	}
	resultat := filtrer(liste, c)
	trier(resultat, c.Tri)
	afficher(w, http.StatusOK, "catalogue.html", map[string]any{
		"Titre":     "Catalogue",
		"Secours":   secours,
		"C":         c,
		"Regions":   Regions,
		"Page":      paginer(resultat, c, r.URL.Query()),
		"Graphique": paysParRegion(resultat),
		"Favoris":   ensembleFavoris(),
		"Export":    "/export.csv?" + r.URL.Query().Encode(), // l'export reprend les filtres
		"Retour":    r.URL.RequestURI(),                      // pour revenir ici après un favori
	})
}

// codeValide : un code ISO alpha-3 fait exactement 3 lettres majuscules (FRA, DEU, USA).
func codeValide(code string) bool {
	if len(code) != 3 {
		return false
	}
	for _, r := range code {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

// lireCode lit un code dans l'adresse ; "fra" est accepté et devient "FRA".
func lireCode(v string) string { return strings.ToUpper(strings.TrimSpace(v)) }

// Voisin : un pays frontalier, pour faire un lien sur la fiche.
type Voisin struct{ Code, Nom string }

// detail : la fiche d'un pays, ses voisins, et la météo actuelle dans sa capitale.
func detail(w http.ResponseWriter, r *http.Request) {
	code := lireCode(r.PathValue("code")) // le {code} de la route
	if !codeValide(code) {
		pageErreur(w, http.StatusBadRequest, msgParametre)
		return
	}
	liste, secours, err := collection()
	if err != nil {
		pageErreur(w, http.StatusBadGateway, msgIndisponible)
		return
	}
	p, trouve := chercher(liste, code)
	if !trouve {
		pageErreur(w, http.StatusNotFound, msgIntrouvable)
		return
	}
	// Les frontières sont des codes (["BEL","DEU",...]) : on cherche le nom de chaque voisin.
	voisins := []Voisin{}
	for _, cv := range p.Frontieres {
		if v, ok := chercher(liste, cv); ok {
			voisins = append(voisins, Voisin{Code: cv, Nom: v.Nom()})
		}
	}
	// La météo est un « plus » : si elle échoue, la fiche s'affiche quand même.
	pos := p.Position()
	meteo, err := recupererMeteo(pos.Lat, pos.Lng)
	if err != nil {
		log.Println("API météo :", err)
	}
	afficher(w, http.StatusOK, "detail.html", map[string]any{
		"Titre":   p.Nom(),
		"Secours": secours,
		"Pays":    p,
		"Voisins": voisins,
		"Meteo":   meteo,
		"MeteoOK": err == nil,
		"Favori":  ensembleFavoris()[p.Code()],
		"Retour":  r.URL.RequestURI(),
	})
}

// pageFavoris : la liste des pays mis en favori.
func pageFavoris(w http.ResponseWriter, r *http.Request) {
	liste, secours, err := collection()
	if err != nil {
		pageErreur(w, http.StatusBadGateway, msgIndisponible)
		return
	}
	favoris := []Pays{}
	for _, code := range lireFavoris() {
		if p, ok := chercher(liste, code); ok {
			favoris = append(favoris, p)
		}
	}
	afficher(w, http.StatusOK, "favoris.html", map[string]any{
		"Titre":   "Favoris",
		"Secours": secours,
		"Pays":    favoris,
		"Retour":  "/favoris",
	})
}

// favori : ajoute ou retire un favori. Modifier des données = POST, jamais un simple lien.
func favori(w http.ResponseWriter, r *http.Request) {
	code := lireCode(r.FormValue("code"))
	if !codeValide(code) {
		pageErreur(w, http.StatusBadRequest, "Identifiant invalide.")
		return
	}
	liste, _, err := collection()
	if err != nil {
		pageErreur(w, http.StatusBadGateway, msgIndisponible)
		return
	}
	if _, ok := chercher(liste, code); !ok {
		pageErreur(w, http.StatusNotFound, msgIntrouvable)
		return
	}
	if err := basculerFavori(code); err != nil {
		log.Println("favoris :", err)
		pageErreur(w, http.StatusInternalServerError, "Impossible d'enregistrer le favori.")
		return
	}
	// On revient sur la page d'où vient le formulaire, mais seulement si c'est
	// une adresse de NOTRE site ("/..."), jamais "//autre-site.com" (redirection ouverte).
	retour := r.FormValue("retour")
	if !strings.HasPrefix(retour, "/") || strings.HasPrefix(retour, "//") || strings.HasPrefix(retour, "/\\") {
		retour = "/catalogue"
	}
	http.Redirect(w, r, retour, http.StatusSeeOther) // 303 : le navigateur revient en GET
}

// decouverte (bonus B3) : un pays au hasard.
func decouverte(w http.ResponseWriter, r *http.Request) {
	liste, _, err := collection()
	if err != nil {
		pageErreur(w, http.StatusBadGateway, msgIndisponible)
		return
	}
	if len(liste) == 0 { // rand.IntN(0) provoquerait une panique
		pageErreur(w, http.StatusNotFound, "Aucun pays à découvrir.")
		return
	}
	p := liste[rand.IntN(len(liste))]
	http.Redirect(w, r, "/pays/"+p.Code(), http.StatusFound)
}

// comparer (bonus B4) : deux pays côte à côte, /comparer?a=FRA&b=DEU.
func comparer(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	a, b := lireCode(q.Get("a")), lireCode(q.Get("b"))
	donnees := map[string]any{"Titre": "Comparer", "A": a, "B": b}
	if a == "" && b == "" { // formulaire vide : on affiche juste le formulaire
		afficher(w, http.StatusOK, "comparer.html", donnees)
		return
	}
	if !codeValide(a) || !codeValide(b) {
		pageErreur(w, http.StatusBadRequest, msgParametre)
		return
	}
	liste, secours, err := collection()
	if err != nil {
		pageErreur(w, http.StatusBadGateway, msgIndisponible)
		return
	}
	pa, okA := chercher(liste, a)
	pb, okB := chercher(liste, b)
	if !okA || !okB {
		pageErreur(w, http.StatusNotFound, msgIntrouvable)
		return
	}
	donnees["Secours"] = secours
	donnees["PA"], donnees["PB"] = pa, pb
	afficher(w, http.StatusOK, "comparer.html", donnees)
}

// exportCSV (bonus B5) : la sélection filtrée, sous forme de fichier à télécharger.
func exportCSV(w http.ResponseWriter, r *http.Request) {
	c, ok := lireCriteres(r.URL.Query())
	if !ok {
		pageErreur(w, http.StatusBadRequest, msgParametre)
		return
	}
	liste, _, err := collection()
	if err != nil {
		pageErreur(w, http.StatusBadGateway, msgIndisponible)
		return
	}
	resultat := filtrer(liste, c)
	trier(resultat, c.Tri)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="pays.csv"`)
	w.Write([]byte{0xEF, 0xBB, 0xBF}) // marque UTF-8 (BOM) : Excel affiche correctement les accents
	ecrivain := csv.NewWriter(w)
	ecrivain.Comma = ';' // séparateur attendu par Excel en français
	ecrivain.Write([]string{"code", "nom", "nom_officiel", "capitale", "region", "sous_region", "population", "superficie_km2", "densite_hab_km2"})
	for _, p := range resultat {
		ecrivain.Write([]string{
			p.Code(), protegerCSV(p.Nom()), protegerCSV(p.NomOfficiel()), protegerCSV(p.Capitale()),
			nomRegion(p.Region), p.SousRegion,
			strconv.Itoa(p.Population), decimal(p.Superficie.Km2, 0), decimal(p.Densite(), 1),
		})
	}
	ecrivain.Flush()
}

// protegerCSV neutralise une cellule qui commence par = + - @ : un tableur
// la prendrait pour une formule (injection de formule CSV).
func protegerCSV(s string) string {
	if s != "" && strings.ContainsRune("=+-@", rune(s[0])) {
		return "'" + s
	}
	return s
}

// ---------- Middleware (bonus B7) ----------

// securite entoure tous les handlers : elle ajoute des en-têtes de sécurité
// avant chaque réponse, et écrit une ligne de journal après.
func securite(suivant http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		debut := time.Now()
		// N'autorise que les ressources de notre propre site : une protection de plus contre le XSS.
		// Seule exception : les images des drapeaux, servies par le CDN de REST Countries.
		// Conséquence : aucun style="..." ni <script> dans les pages, tout le CSS est dans static/.
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' https://flags.restcountries.com")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		suivant.ServeHTTP(w, r)
		log.Printf("%s %s (%v)", r.Method, r.URL.Path, time.Since(debut))
	})
}
