package main

// Tests automatisés (bonus B9) : go test ./...
// On teste les fonctions pures (critères, filtres, tri, pagination, graphique, décodage)
// sans lancer le serveur ni appeler l'API.

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

// nouveauPays fabrique un pays de test en quelques lignes.
func nouveauPays(code, nomFr, nomEn, capitale, region string, population int, km2 float64, enclave bool) Pays {
	var p Pays
	p.Codes.Alpha3 = code
	p.Noms.Commun = nomEn
	p.Noms.Traductions = map[string]Traduction{"fra": {Commun: nomFr}}
	p.Capitales = []Capitale{{Nom: capitale}}
	p.Region = region
	p.Population = population
	p.Superficie.Km2 = km2
	p.Enclave = enclave
	return p
}

// jeu : une petite liste fictive, toujours la même, pour des tests reproductibles.
var jeu = []Pays{
	nouveauPays("FRA", "France", "France", "Paris", "Europe", 66000000, 543908, false),
	nouveauPays("USA", "États-Unis", "United States", "Washington, D.C.", "Americas", 340000000, 9525067, false),
	nouveauPays("CHE", "Suisse", "Switzerland", "Berne", "Europe", 9000000, 41284, true),
	nouveauPays("JPN", "Japon", "Japan", "Tokyo", "Asia", 123000000, 377930, false),
	nouveauPays("MLI", "Mali", "Mali", "Bamako", "Africa", 22000000, 1240192, true),
}

func TestFiltresCombines(t *testing.T) {
	c, ok := lireCriteres(url.Values{"region": {"Europe"}, "enclave": {"oui"}})
	if !ok {
		t.Fatal("critères refusés à tort")
	}
	got := filtrer(jeu, c)
	if len(got) != 1 || got[0].Code() != "CHE" {
		t.Errorf("attendu la Suisse seule, obtenu %v", got)
	}
}

func TestFiltrePopulation(t *testing.T) {
	c, _ := lireCriteres(url.Values{"popmin": {"50000000"}, "popmax": {"200000000"}})
	got := filtrer(jeu, c)
	if len(got) != 2 { // France et Japon
		t.Errorf("attendu 2 pays entre 50 et 200 millions, obtenu %d", len(got))
	}
}

func TestFiltreVideGardeTout(t *testing.T) {
	c, _ := lireCriteres(url.Values{})
	if got := filtrer(jeu, c); len(got) != len(jeu) {
		t.Errorf("sans filtre : attendu %d pays, obtenu %d", len(jeu), len(got))
	}
}

func TestRechercheSansAccentNiMajuscule(t *testing.T) {
	c, _ := lireCriteres(url.Values{"q": {"etats"}})
	got := filtrer(jeu, c)
	if len(got) != 1 || got[0].Code() != "USA" {
		t.Errorf("« etats » devrait trouver les États-Unis, obtenu %v", got)
	}
}

func TestRechercheNomAnglaisCapitaleEtCode(t *testing.T) {
	cas := map[string]string{"japan": "JPN", "bamako": "MLI", "che": "CHE"}
	for q, attendu := range cas {
		c, _ := lireCriteres(url.Values{"q": {q}})
		got := filtrer(jeu, c)
		if len(got) != 1 || got[0].Code() != attendu {
			t.Errorf("q=%s : attendu %s, obtenu %v", q, attendu, got)
		}
	}
}

func TestParametresInvalides(t *testing.T) {
	invalides := []url.Values{
		{"page": {"abc"}},
		{"page": {"0"}},
		{"parpage": {"7"}},
		{"popmin": {"-5"}},
		{"popmax": {"beaucoup"}},
		{"region": {"Mars"}},
		{"enclave": {"peut-etre"}},
		{"tri": {"couleur"}},
		{"q": {strings.Repeat("a", 101)}},
	}
	for _, q := range invalides {
		if _, ok := lireCriteres(q); ok {
			t.Errorf("%v aurait dû être refusé", q)
		}
	}
}

func TestTriPopulation(t *testing.T) {
	liste := append([]Pays{}, jeu...) // copie : on ne modifie pas le jeu partagé
	trier(liste, "population")
	if liste[0].Code() != "USA" || liste[len(liste)-1].Code() != "CHE" {
		t.Errorf("tri par population incorrect : %s ... %s", liste[0].Nom(), liste[len(liste)-1].Nom())
	}
}

func TestTriNomIgnoreLesAccents(t *testing.T) {
	liste := append([]Pays{}, jeu...)
	trier(liste, "nom")
	// « États-Unis » doit être rangé à E (accent ignoré), donc en premier.
	attendu := []string{"États-Unis", "France", "Japon", "Mali", "Suisse"}
	for i, nom := range attendu {
		if liste[i].Nom() != nom {
			t.Fatalf("position %d : attendu %s, obtenu %s", i, nom, liste[i].Nom())
		}
	}
}

func TestPagination(t *testing.T) {
	liste := make([]Pays, 47)
	c, _ := lireCriteres(url.Values{"parpage": {"10"}, "page": {"3"}, "region": {"Asia"}})
	p := paginer(liste, c, url.Values{"parpage": {"10"}, "page": {"3"}, "region": {"Asia"}})
	if p.NbPages != 5 || p.Numero != 3 || len(p.Elements) != 10 || p.Debut != 21 || p.Fin != 30 {
		t.Errorf("page 3 : obtenu %+v", p)
	}
	// Les liens gardent les filtres et ne changent que la page.
	if !strings.Contains(p.Suivant, "region=Asia") || !strings.Contains(p.Suivant, "page=4") {
		t.Errorf("lien suivant incorrect : %s", p.Suivant)
	}

	// Une page trop grande affiche la dernière (7 éléments sur la page 5).
	c.Page = 99
	p = paginer(liste, c, url.Values{})
	if p.Numero != 5 || len(p.Elements) != 7 || p.Suivant != "" {
		t.Errorf("page 99 : obtenu numéro %d, %d éléments", p.Numero, len(p.Elements))
	}
}

func TestPaginationListeVide(t *testing.T) {
	c, _ := lireCriteres(url.Values{})
	p := paginer([]Pays{}, c, url.Values{})
	if p.NbPages != 1 || p.Total != 0 || len(p.Elements) != 0 {
		t.Errorf("liste vide : obtenu %+v", p)
	}
}

func TestGraphique(t *testing.T) {
	g := paysParRegion(jeu)
	if len(g.Barres) != 4 {
		t.Fatalf("attendu 4 régions, obtenu %d", len(g.Barres))
	}
	premiere := g.Barres[0]
	if premiere.Libelle != "Europe" || premiere.Valeur != 2 || premiere.Longueur != longueurMax {
		t.Errorf("la plus grande barre devrait être l'Europe (2 pays, %d px) : %+v", longueurMax, premiere)
	}
	if g.Barres[1].Longueur != longueurMax/2 {
		t.Errorf("un pays = moitié de la longueur max, obtenu %d", g.Barres[1].Longueur)
	}
	if g.Barres[1].Libelle != "Afrique" { // libellé traduit en français
		t.Errorf("libellé attendu « Afrique », obtenu %q", g.Barres[1].Libelle)
	}
}

func TestDensiteEtFormats(t *testing.T) {
	suisse := jeu[2] // 9 000 000 hab. sur 41 284 km²
	if d := suisse.Densite(); d < 217 || d > 219 {
		t.Errorf("densité de la Suisse : %f", d)
	}
	if milliers(2100000) != "2 100 000" || milliers(96) != "96" {
		t.Errorf("milliers incorrect : %q", milliers(2100000))
	}
	if decimal(8.4, 1) != "8,4" || decimal(1221.6, 0) != "1222" {
		t.Errorf("decimal incorrect : %q", decimal(8.4, 1))
	}
	if protegerCSV("=SOMME(A1)") != "'=SOMME(A1)" || protegerCSV("Paris") != "Paris" {
		t.Error("protegerCSV ne neutralise pas les formules")
	}
}

func TestCodeValide(t *testing.T) {
	for _, code := range []string{"FRA", "USA"} {
		if !codeValide(code) {
			t.Errorf("%s devrait être valide", code)
		}
	}
	for _, code := range []string{"", "FR", "FRAN", "fra", "F1A", "<s>"} {
		if codeValide(code) {
			t.Errorf("%q devrait être refusé", code)
		}
	}
	if lireCode(" fra ") != "FRA" {
		t.Error("lireCode devrait mettre en majuscules")
	}
}

// TestDecodageV5 vérifie qu'on lit bien la forme exacte renvoyée par l'API v5
// (extrait de la réponse réelle pour le Canada), y compris "currencies" en objet.
func TestDecodageV5(t *testing.T) {
	brut := `{"data":{"objects":[{"names":{"common":"Canada","official":"Canada",
		"translations":{"fra":{"common":"Canada","official":"Canada"}}},
		"codes":{"alpha_2":"CA","alpha_3":"CAN"},
		"capitals":[{"name":"Ottawa","coordinates":{"lat":45.42,"lng":-75.7}}],
		"region":"Americas","subregion":"North America","landlocked":false,"borders":["USA"],
		"area":{"kilometers":9984670,"miles":3855101.1},"population":41798407,
		"flag":{"emoji":"🇨🇦"},"languages":[{"iso639_3":"eng","name":"English"},{"iso639_3":"fra","name":"French"}],
		"currencies":{"code":"CAD","name":"Canadian dollar","symbol":"$"},
		"coordinates":{"lat":60,"lng":-95}}],"meta":{"total":1,"more":false}}}`
	var r reponsePays
	if err := json.Unmarshal([]byte(brut), &r); err != nil {
		t.Fatal(err)
	}
	if len(r.Data.Objets) != 1 {
		t.Fatalf("attendu 1 pays, obtenu %d", len(r.Data.Objets))
	}
	p := r.Data.Objets[0]
	if p.Code() != "CAN" || p.Capitale() != "Ottawa" || p.Population != 41798407 || p.Superficie.Km2 != 9984670 {
		t.Errorf("décodage incorrect : %+v", p)
	}
	if len(p.Monnaies) != 1 || p.Monnaies[0].Code != "CAD" || len(p.Langues) != 2 {
		t.Errorf("monnaies ou langues mal lues : %+v %+v", p.Monnaies, p.Langues)
	}
	if pos := p.Position(); pos.Lat != 45.42 { // la météo est demandée à Ottawa, pas au centre
		t.Errorf("position attendue : Ottawa, obtenu %+v", pos)
	}
	if p.DrapeauURL() != "https://flags.restcountries.com/v5/w320/ca.png" {
		t.Errorf("URL du drapeau : %s", p.DrapeauURL())
	}
}

func TestPaysSansCodeEcartes(t *testing.T) {
	sansCode := nouveauPays("", "Abkhazie", "Abkhazia", "Sukhumi", "Asia", 244236, 8665, false)
	got := avecCode(append([]Pays{sansCode}, jeu...))
	if len(got) != len(jeu) {
		t.Errorf("le pays sans code aurait dû être écarté : %d pays gardés", len(got))
	}
}

func TestMonnaiesTroisFormes(t *testing.T) {
	cas := []string{
		`[{"code":"EUR","name":"euro","symbol":"€"},{"code":"CHF","name":"franc","symbol":"Fr."}]`,
		`{"EUR":{"name":"euro","symbol":"€"},"CHF":{"name":"franc","symbol":"Fr."}}`,
	}
	for _, brut := range cas {
		var m Monnaies
		if err := json.Unmarshal([]byte(brut), &m); err != nil || len(m) != 2 {
			t.Errorf("%s : obtenu %v (err %v)", brut, m, err)
		}
	}
}
