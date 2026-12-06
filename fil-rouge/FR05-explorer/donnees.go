package main

// donnees.go : le cache, la copie de secours et les favoris enregistrés.

import (
	"encoding/json"
	"log"
	"os"
	"slices"
	"sync"
	"time"
)

const (
	fichierSecours = "data/secours.json"
	fichierFavoris = "data/favoris.json"
	dureeCache     = 10 * time.Minute
)

// Cache : la collection est chargée une fois, puis gardée 10 minutes en mémoire.
// Le serveur traite plusieurs requêtes en même temps : le verrou (Mutex)
// empêche deux requêtes de modifier le cache au même moment.
var (
	cacheMu      sync.Mutex
	cache        []Pays
	cacheDate    time.Time
	cacheSecours bool // vrai si les données viennent de la copie locale
)

// collection renvoie la liste des pays, et dit si c'est la copie de secours.
//
//  1. cache récent -> on le renvoie, sans appeler l'API ;
//  2. sinon on appelle l'API ; si elle répond, on remplit le cache ;
//  3. si elle échoue : l'ancien cache s'il existe, sinon la copie de secours.
func collection() ([]Pays, bool, error) {
	cacheMu.Lock()
	defer cacheMu.Unlock()

	if cache != nil && time.Since(cacheDate) < dureeCache {
		return cache, cacheSecours, nil
	}
	liste, err := telechargerPays()
	if err == nil && len(liste) > 0 {
		cache, cacheDate, cacheSecours = liste, time.Now(), false
		return liste, false, nil
	}
	log.Println("API pays :", err) // le détail technique va dans le journal
	if cache != nil {
		return cache, cacheSecours, nil // données un peu anciennes, mais utiles
	}
	liste, err = secours()
	if err != nil {
		return nil, false, err // ni API ni copie : le handler répondra 502
	}
	// On garde la copie en cache 1 minute seulement, pour réessayer l'API bientôt.
	cache, cacheDate, cacheSecours = liste, time.Now().Add(-dureeCache+time.Minute), true
	return liste, true, nil
}

// secours lit une copie locale enregistrée à l'avance (mode démo, niveau +).
func secours() ([]Pays, error) {
	contenu, err := os.ReadFile(fichierSecours)
	if err != nil {
		return nil, err
	}
	var liste []Pays
	err = json.Unmarshal(contenu, &liste)
	return liste, err
}

// chercher renvoie le pays qui a ce code (FRA, DEU...), et false si elle n'existe pas.
func chercher(liste []Pays, code string) (Pays, bool) {
	for _, c := range liste {
		if c.Code() == code {
			return c, true
		}
	}
	return Pays{}, false
}

// ---------- Favoris (niveau +) ----------

var favorisMu sync.Mutex // deux visiteurs ne doivent pas écrire le fichier en même temps

// lireFavoris renvoie les codes des pays mis en favori.
// Fichier absent ou vide : liste vide (pas d'erreur).
func lireFavoris() []string {
	codes := []string{}
	contenu, err := os.ReadFile(fichierFavoris)
	if err == nil {
		json.Unmarshal(contenu, &codes)
	}
	return codes
}

// ensembleFavoris transforme la liste en map, pratique dans le template :
// {{if index $.Favoris .Code}} ... {{end}}
func ensembleFavoris() map[string]bool {
	m := map[string]bool{}
	for _, code := range lireFavoris() {
		m[code] = true
	}
	return m
}

// basculerFavori ajoute le code s'il n'y est pas, le retire s'il y est déjà.
func basculerFavori(code string) error {
	favorisMu.Lock()
	defer favorisMu.Unlock()

	codes := lireFavoris()
	if i := slices.Index(codes, code); i >= 0 {
		codes = slices.Delete(codes, i, i+1)
	} else {
		codes = append(codes, code)
	}
	contenu, err := json.MarshalIndent(codes, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(fichierFavoris, contenu, 0o644)
}
