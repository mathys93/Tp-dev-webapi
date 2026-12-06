package main

// catalogue.go : lecture des critères, recherche, filtres, tri et pagination.
// Toutes ces fonctions sont « pures » : elles ne font ni appel réseau ni affichage,
// ce qui permet de les tester facilement (catalogue_test.go).

import (
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// Region : une valeur de l'API et son nom en français, pour le menu et les libellés.
type Region struct{ Code, Nom string }

// Regions : les régions renvoyées par l'API (champ "region"), dans l'ordre d'affichage.
var Regions = []Region{
	{"Africa", "Afrique"}, {"Americas", "Amériques"}, {"Asia", "Asie"},
	{"Europe", "Europe"}, {"Oceania", "Océanie"}, {"Antarctic", "Antarctique"},
}

// nomRegion renvoie « Afrique » à partir de « Africa ».
func nomRegion(code string) string {
	for _, r := range Regions {
		if r.Code == code {
			return r.Nom
		}
	}
	return code
}

// estRegion dit si la valeur fait partie de la liste permise.
func estRegion(code string) bool {
	for _, r := range Regions {
		if r.Code == code {
			return true
		}
	}
	return false
}

// Criteres : ce que l'utilisateur a demandé dans l'URL.
type Criteres struct {
	Q, Region, Tri string
	Enclave        string // "" = tous, "oui" = sans accès à la mer, "non" = avec accès à la mer
	PopMin, PopMax int    // -1 = pas de limite
	Page, ParPage  int
}

// lireCriteres lit et valide les paramètres de l'URL.
// Le booléen vaut false si une valeur n'a pas de sens : le handler répond alors 400.
func lireCriteres(q url.Values) (Criteres, bool) {
	c := Criteres{
		Q:       strings.TrimSpace(q.Get("q")),
		Region:  q.Get("region"),
		Tri:     q.Get("tri"),
		Enclave: q.Get("enclave"),
		PopMin:  -1,
		PopMax:  -1,
		Page:    1,
		ParPage: 20,
	}
	if len(c.Q) > 100 { // une recherche de plus de 100 caractères n'a pas de sens
		return c, false
	}
	// Région : vide (= toutes) ou l'une des 6 valeurs connues. Rien d'autre.
	if c.Region != "" && !estRegion(c.Region) {
		return c, false
	}
	switch c.Enclave {
	case "", "oui", "non":
	default:
		return c, false
	}
	switch c.Tri {
	case "", "nom", "population", "densite", "superficie":
	default:
		return c, false
	}
	var ok bool
	if c.PopMin, ok = lireEntier(q.Get("popmin"), -1); !ok {
		return c, false
	}
	if c.PopMax, ok = lireEntier(q.Get("popmax"), -1); !ok {
		return c, false
	}
	if v := q.Get("page"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return c, false
		}
		c.Page = n
	}
	switch q.Get("parpage") {
	case "", "20":
	case "10":
		c.ParPage = 10
	case "50":
		c.ParPage = 50
	default:
		return c, false
	}
	return c, true
}

// lireEntier lit un entier positif ou nul ; une valeur vide donne defaut.
func lireEntier(v string, defaut int) (int, bool) {
	if v == "" {
		return defaut, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return defaut, false
	}
	return n, true
}

// simplifier met en minuscules et enlève les accents, pour que « etats » trouve « États-Unis ».
var sansAccents = strings.NewReplacer(
	"é", "e", "è", "e", "ê", "e", "ë", "e", "à", "a", "â", "a", "ä", "a", "á", "a", "ã", "a", "å", "a",
	"î", "i", "ï", "i", "í", "i", "ô", "o", "ö", "o", "ó", "o", "ø", "o", "ù", "u", "û", "u", "ü", "u", "ú", "u",
	"ç", "c", "ñ", "n", "œ", "oe", "-", " ", "'", " ", "’", " ",
)

func simplifier(s string) string {
	return sansAccents.Replace(strings.ToLower(s))
}

// correspond dit si un pays passe la recherche ET tous les filtres.
// Un filtre vide ne filtre rien : c'est ce qui rend les filtres combinables.
func correspond(p Pays, cr Criteres) bool {
	if cr.Q != "" {
		q := simplifier(cr.Q)
		// On cherche dans le nom français, le nom anglais, la capitale et le code (FRA).
		trouve := strings.Contains(simplifier(p.Nom()), q) ||
			strings.Contains(simplifier(p.Noms.Commun), q) ||
			strings.Contains(simplifier(p.Capitale()), q) ||
			strings.EqualFold(p.Code(), cr.Q)
		if !trouve {
			return false
		}
	}
	if cr.Region != "" && p.Region != cr.Region {
		return false
	}
	if cr.Enclave == "oui" && !p.Enclave {
		return false
	}
	if cr.Enclave == "non" && p.Enclave {
		return false
	}
	if cr.PopMin >= 0 && p.Population < cr.PopMin {
		return false
	}
	if cr.PopMax >= 0 && p.Population > cr.PopMax {
		return false
	}
	return true
}

// filtrer garde les pays qui correspondent aux critères.
// On crée une nouvelle slice : la collection du cache n'est jamais modifiée.
func filtrer(liste []Pays, cr Criteres) []Pays {
	resultat := []Pays{}
	for _, p := range liste {
		if correspond(p, cr) {
			resultat = append(resultat, p)
		}
	}
	return resultat
}

// trier range la liste sur place. Par défaut : ordre alphabétique (nom français).
// Les grandeurs (population, densité, superficie) sont triées de la plus grande à la plus petite.
// sort.SliceStable garde l'ordre alphabétique entre deux pays à égalité.
func trier(liste []Pays, tri string) {
	sort.SliceStable(liste, func(i, j int) bool { return simplifier(liste[i].Nom()) < simplifier(liste[j].Nom()) })
	switch tri {
	case "population":
		sort.SliceStable(liste, func(i, j int) bool { return liste[i].Population > liste[j].Population })
	case "densite":
		sort.SliceStable(liste, func(i, j int) bool { return liste[i].Densite() > liste[j].Densite() })
	case "superficie":
		sort.SliceStable(liste, func(i, j int) bool { return liste[i].Superficie.Km2 > liste[j].Superficie.Km2 })
	}
}

// Page : un morceau de la liste, et de quoi construire les liens.
type Page struct {
	Elements           []Pays
	Numero, NbPages    int
	Total              int
	Debut, Fin         int    // positions affichées (« 21 à 40 sur 250 »)
	Precedent, Suivant string // liens, vides s'il n'y en a pas
}

// paginer découpe la liste. Exemple : 250 résultats, 20 par page -> 13 pages ;
// la page 3 va du 41e au 60e élément. Une page trop grande affiche la dernière.
func paginer(liste []Pays, cr Criteres, q url.Values) Page {
	total := len(liste)
	nbPages := (total + cr.ParPage - 1) / cr.ParPage // division arrondie au-dessus
	if nbPages == 0 {
		nbPages = 1
	}
	numero := min(cr.Page, nbPages)
	debut := (numero - 1) * cr.ParPage
	fin := min(debut+cr.ParPage, total)
	p := Page{Elements: liste[debut:fin], Numero: numero, NbPages: nbPages, Total: total, Debut: debut + 1, Fin: fin}
	if total == 0 {
		p.Debut = 0
	}

	// Les liens recopient TOUS les paramètres reçus et ne changent que la page :
	// la recherche, les filtres et le tri sont conservés.
	lien := func(n int) string {
		v := url.Values{}
		for cle, val := range q {
			v[cle] = val
		}
		v.Set("page", strconv.Itoa(n))
		return "/catalogue?" + v.Encode()
	}
	if numero > 1 {
		p.Precedent = lien(numero - 1)
	}
	if numero < nbPages {
		p.Suivant = lien(numero + 1)
	}
	return p
}
