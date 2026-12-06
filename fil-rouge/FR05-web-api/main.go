// Client météo CampusLink — FR05 séance 1 (étapes 5 à 8 + bonus 1 et 2).
//
// Lancement :
//
//	go run .                                  (API simulée du kit, http://localhost:8081)
//	go run . -lat 48.85 -lon 2.78             (autre lieu)
//	go run . -api https://api.open-meteo.com  (bonus 3 : vraie API publique)
package main

import (
	"encoding/json" // décoder le JSON
	"flag"          // options en ligne de commande (bonus 1)
	"fmt"           // afficher et fabriquer des messages d'erreur
	"net/http"      // faire la requête HTTP
	"net/url"       // construire les paramètres d'URL proprement (bonus 1)
	"os"            // quitter avec un code de sortie
	"strconv"       // convertir un float64 en texte
	"time"          // délai maximal du client
)

// Meteo décrit la partie du JSON qui nous intéresse.
// Les autres clés du JSON (latitude, current_units...) sont simplement ignorées.
//
//	{"current": {"time": "2026-11-16T10:00", "temperature_2m": 8.4, "wind_speed_10m": 12.6}}
type Meteo struct {
	Current struct {
		Time        string  `json:"time"`           // chaîne JSON  -> string
		Temperature float64 `json:"temperature_2m"` // nombre JSON  -> float64
		Vent        float64 `json:"wind_speed_10m"` // nombre JSON  -> float64
	} `json:"current"` // objet JSON -> struct Go
}

// client : le client par défaut de Go n'a pas de délai ; ici, 5 secondes maximum.
var client = &http.Client{Timeout: 5 * time.Second}

// getJSON appelle une adresse, vérifie le statut et décode le JSON dans cible (bonus 2).
// cible est de type any : on peut lui donner l'adresse de n'importe quelle struct.
func getJSON(adresse string, cible any) error {
	// 1. Envoyer la requête. err n'est rempli que si l'échange échoue
	//    (API arrêtée, réseau coupé, délai dépassé), PAS sur un 404.
	resp, err := client.Get(adresse)
	if err != nil {
		return fmt.Errorf("appel impossible : %w", err)
	}
	// 2. Fermer le corps à la fin de la fonction. APRÈS le test de err :
	//    si err != nil, resp vaut nil et Close() ferait planter le programme.
	defer resp.Body.Close()

	// 3. Tester le code de statut nous-mêmes.
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("l'API a répondu %d", resp.StatusCode)
	}

	// 4. Décoder le corps dans la cible.
	if err := json.NewDecoder(resp.Body).Decode(cible); err != nil {
		return fmt.Errorf("JSON illisible : %w", err)
	}
	return nil
}

// recupererMeteo construit l'adresse, appelle l'API et renvoie la météo ou une erreur.
// Elle n'affiche rien : c'est main qui décide quoi faire de l'erreur.
func recupererMeteo(baseURL string, lat, lon float64) (Meteo, error) {
	// url.Values gère les "&", les "=" et l'encodage (la virgule devient %2C).
	params := url.Values{}
	params.Set("latitude", strconv.FormatFloat(lat, 'f', -1, 64)) // -1 : juste les décimales utiles
	params.Set("longitude", strconv.FormatFloat(lon, 'f', -1, 64))
	params.Set("current", "temperature_2m,wind_speed_10m")
	adresse := baseURL + "/v1/forecast?" + params.Encode()

	var m Meteo
	err := getJSON(adresse, &m) // &m : l'adresse de m, pour que getJSON puisse la remplir
	return m, err
}

func main() {
	// flag.String et flag.Float64 renvoient des POINTEURS : on lit la valeur avec *api, *lat...
	api := flag.String("api", "http://localhost:8081", "adresse de base de l'API")
	lat := flag.Float64("lat", 48.89, "latitude")
	lon := flag.Float64("lon", 2.20, "longitude")
	flag.Parse()

	m, err := recupererMeteo(*api, *lat, *lon)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Erreur :", err) // message sur la sortie d'erreur
		os.Exit(1)                               // code de sortie 1 = échec
	}
	fmt.Printf("Météo du campus à %s : %.1f °C, vent %.1f km/h\n",
		m.Current.Time, m.Current.Temperature, m.Current.Vent)
}
