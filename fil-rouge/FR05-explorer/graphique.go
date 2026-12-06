package main

// graphique.go : les calculs des graphiques SVG.
// Go calcule les positions et les longueurs ; le template ne fait que dessiner.
// Pas de JavaScript : le graphique suit la recherche et les filtres,
// puisqu'il est calculé sur la même liste que le tableau.

import "sort"

const (
	longueurMax = 300 // longueur en pixels de la plus grande barre
	pasBarre    = 34  // écart vertical entre deux barres
)

// Barre : une ligne du graphique, déjà calculée en Go.
type Barre struct {
	Libelle  string
	Valeur   int
	Y        int // position verticale
	Longueur int // longueur en pixels
}

// Graphique : les barres et la hauteur totale du dessin.
type Graphique struct {
	Titre   string
	Barres  []Barre
	Hauteur int
}

// calculerBarres transforme un comptage (libellé -> valeur) en barres prêtes à dessiner,
// triées de la plus grande à la plus petite.
func calculerBarres(titre string, compte map[string]int) Graphique {
	maxi := 0
	for _, n := range compte {
		maxi = max(maxi, n)
	}
	barres := []Barre{}
	for libelle, n := range compte {
		barres = append(barres, Barre{Libelle: libelle, Valeur: n})
	}
	// À valeur égale, on trie par libellé : l'ordre reste le même d'un affichage à l'autre
	// (l'ordre de parcours d'une map en Go est aléatoire).
	sort.Slice(barres, func(i, j int) bool {
		if barres[i].Valeur != barres[j].Valeur {
			return barres[i].Valeur > barres[j].Valeur
		}
		return barres[i].Libelle < barres[j].Libelle
	})
	for i := range barres {
		barres[i].Y = i * pasBarre
		if maxi > 0 {
			barres[i].Longueur = barres[i].Valeur * longueurMax / maxi
		}
	}
	return Graphique{Titre: titre, Barres: barres, Hauteur: len(barres) * pasBarre}
}

// paysParRegion compte les pays de la liste dans chaque région du monde.
func paysParRegion(liste []Pays) Graphique {
	compte := map[string]int{}
	for _, p := range liste {
		compte[nomRegion(p.Region)]++
	}
	return calculerBarres("Nombre de pays par région", compte)
}

// populationParRegion additionne la population de la liste par région du monde.
func populationParRegion(liste []Pays) Graphique {
	compte := map[string]int{}
	for _, p := range liste {
		compte[nomRegion(p.Region)] += p.Population
	}
	return calculerBarres("Population par région", compte)
}
