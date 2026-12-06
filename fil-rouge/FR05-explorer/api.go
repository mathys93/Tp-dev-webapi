package main

// api.go : les types qui décrivent le JSON, et les appels aux API.
//
// Deux API publiques :
//   - REST Countries v5 (api.restcountries.com) : la liste des pays du monde (la collection).
//     Elle demande une clé gratuite, lue dans la variable d'environnement API_KEY ;
//   - Open-Meteo (api.open-meteo.com) : la météo actuelle dans la capitale d'un pays (page détail),
//     sans clé, comme au TP de la séance 1.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Adresses par défaut ; on peut les changer avec les variables d'environnement
// API_BASE et METEO_BASE (voir main.go), sans toucher au code.
var (
	apiBase   = "https://api.restcountries.com"
	meteoBase = "https://api.open-meteo.com"
)

// ---------- Les types qui décrivent le JSON ----------

// Pays : une ressource de l'API REST Countries v5.
// On ne garde que les champs utiles ; chaque tag relie un champ Go à la clé JSON exacte.
//
//	{"names":{"common":"France","official":"French Republic","translations":{"fra":{"common":"France",...}}},
//	 "codes":{"alpha_2":"FR","alpha_3":"FRA"},
//	 "capitals":[{"name":"Paris","coordinates":{"lat":48.87,"lng":2.33}}],
//	 "region":"Europe","subregion":"Western Europe","landlocked":false,
//	 "borders":["AND","BEL","DEU",...],"area":{"kilometers":543908},"population":66351959,
//	 "flag":{"emoji":"🇫🇷"},"languages":[{"iso639_3":"fra","name":"French"}],
//	 "currencies":[{"code":"EUR","name":"euro","symbol":"€"}],"coordinates":{"lat":46,"lng":2}}
type Pays struct {
	Noms struct {
		Commun      string                `json:"common"`
		Officiel    string                `json:"official"`
		Traductions map[string]Traduction `json:"translations"` // objet JSON aux clés variables -> map
	} `json:"names"`
	Codes struct {
		Alpha2 string `json:"alpha_2"` // "FR"
		Alpha3 string `json:"alpha_3"` // "FRA" : notre identifiant
	} `json:"codes"`
	Capitales  []Capitale `json:"capitals"` // tableau JSON d'objets -> slice de structs
	Region     string     `json:"region"`
	SousRegion string     `json:"subregion"`
	Enclave    bool       `json:"landlocked"` // booléen JSON -> bool : pas d'accès à la mer
	Frontieres []string   `json:"borders"`    // codes alpha_3 des pays voisins
	Superficie struct {
		Km2 float64 `json:"kilometers"`
	} `json:"area"`
	Population int `json:"population"`
	Drapeau    struct {
		Emoji string `json:"emoji"`
	} `json:"flag"`
	Langues     []Langue    `json:"languages"`
	Monnaies    Monnaies    `json:"currencies"`
	Coordonnees Coordonnees `json:"coordinates"` // centre géographique du pays
}

// Traduction : le nom du pays dans une autre langue.
type Traduction struct {
	Commun   string `json:"common"`
	Officiel string `json:"official"`
}

// Capitale : une capitale et sa position.
type Capitale struct {
	Nom         string      `json:"name"`
	Coordonnees Coordonnees `json:"coordinates"`
}

// Coordonnees : une position GPS.
type Coordonnees struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// Langue : une langue parlée dans le pays.
type Langue struct {
	Code string `json:"iso639_3"`
	Nom  string `json:"name"`
}

// Monnaie : une monnaie officielle.
type Monnaie struct {
	Code    string `json:"code"`
	Nom     string `json:"name"`
	Symbole string `json:"symbol"`
}

// Monnaies : la doc de l'API v5 décrit "currencies" comme un objet, mais un pays
// peut en avoir plusieurs. On accepte donc les trois formes possibles :
//
//	{"code":"CAD","name":"Canadian dollar","symbol":"$"}            (un objet)
//	[{"code":"EUR",...},{"code":"CHF",...}]                         (un tableau)
//	{"EUR":{"name":"euro","symbol":"€"}}                            (objet par code, ancienne forme)
type Monnaies []Monnaie

// UnmarshalJSON est appelée par encoding/json pour remplir un champ de type Monnaies.
func (m *Monnaies) UnmarshalJSON(donnees []byte) error {
	texte := strings.TrimSpace(string(donnees))
	switch {
	case texte == "null" || texte == "":
		*m = nil
		return nil
	case strings.HasPrefix(texte, "["): // un tableau
		var liste []Monnaie
		if err := json.Unmarshal(donnees, &liste); err != nil {
			return err
		}
		*m = liste
		return nil
	}
	// Un objet : soit une seule monnaie (avec "code"), soit une map code -> monnaie.
	var une Monnaie
	if err := json.Unmarshal(donnees, &une); err == nil && une.Code != "" {
		*m = Monnaies{une}
		return nil
	}
	var parCode map[string]Monnaie
	if err := json.Unmarshal(donnees, &parCode); err != nil {
		return err
	}
	liste := Monnaies{}
	for code, mo := range parCode {
		mo.Code = code
		liste = append(liste, mo)
	}
	*m = liste
	return nil
}

// ---------- Méthodes : utilisables dans Go (p.Nom()) et dans les templates ({{.Nom}}) ----------

// Code renvoie l'identifiant du pays : son code ISO à 3 lettres (FRA, DEU...).
func (p Pays) Code() string { return p.Codes.Alpha3 }

// Nom renvoie le nom français s'il existe, sinon le nom anglais.
func (p Pays) Nom() string {
	if fr, ok := p.Noms.Traductions["fra"]; ok && fr.Commun != "" {
		return fr.Commun
	}
	return p.Noms.Commun
}

// NomOfficiel renvoie le nom officiel en français s'il existe.
func (p Pays) NomOfficiel() string {
	if fr, ok := p.Noms.Traductions["fra"]; ok && fr.Officiel != "" {
		return fr.Officiel
	}
	return p.Noms.Officiel
}

// Capitale renvoie le nom de la capitale principale ("" s'il n'y en a pas, ex. l'Antarctique).
func (p Pays) Capitale() string {
	if len(p.Capitales) == 0 {
		return ""
	}
	return p.Capitales[0].Nom
}

// Densite renvoie le nombre d'habitants par km².
func (p Pays) Densite() float64 {
	if p.Superficie.Km2 <= 0 {
		return 0
	}
	return float64(p.Population) / p.Superficie.Km2
}

// Position renvoie l'endroit où on demande la météo : la capitale si on connaît
// sa position, sinon le centre du pays.
func (p Pays) Position() Coordonnees {
	if len(p.Capitales) > 0 {
		c := p.Capitales[0].Coordonnees
		if c.Lat != 0 || c.Lng != 0 {
			return c
		}
	}
	return p.Coordonnees
}

// DrapeauURL : l'image du drapeau sur le CDN gratuit de REST Countries (sans clé).
func (p Pays) DrapeauURL() string {
	if p.Codes.Alpha2 == "" {
		return ""
	}
	return "https://flags.restcountries.com/v5/w320/" + strings.ToLower(p.Codes.Alpha2) + ".png"
}

// Meteo : la partie utile de la réponse d'Open-Meteo (même struct qu'au TP de la séance 1).
type Meteo struct {
	Current struct {
		Time        string  `json:"time"`
		Temperature float64 `json:"temperature_2m"`
		Vent        float64 `json:"wind_speed_10m"`
	} `json:"current"`
}

// ---------- Les appels ----------

// client : le client par défaut n'a pas de délai ; si l'API ne répond pas,
// la page attendrait sans fin. Ici : 10 secondes maximum.
var client = &http.Client{Timeout: 10 * time.Second}

// ErrIntrouvable : l'API a répondu 404.
var ErrIntrouvable = errors.New("ressource introuvable")

// lireJSON appelle une adresse, vérifie le statut et décode le JSON dans v.
// Chaque cas d'échec donne une erreur différente, que le handler transforme en code HTTP.
// Si cle n'est pas vide, elle est envoyée dans l'en-tête Authorization.
func lireJSON(adresse, cle string, v any) error {
	req, err := http.NewRequest(http.MethodGet, adresse, nil)
	if err != nil {
		return err
	}
	if cle != "" {
		req.Header.Set("Authorization", "Bearer "+cle)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("appel impossible : %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrIntrouvable
	case resp.StatusCode == http.StatusUnauthorized:
		return errors.New("l'API a répondu 401 : clé absente ou invalide (variable API_KEY)")
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("l'API a répondu %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return fmt.Errorf("JSON illisible : %w", err)
	}
	return nil
}

// reponsePays : l'enveloppe de l'API v5. Les pays sont dans data.objects,
// et data.meta dit s'il reste des pages ("more").
//
//	{"data":{"objects":[...],"meta":{"total":250,"count":100,"limit":100,"offset":0,"more":true}}}
type reponsePays struct {
	Data struct {
		Objets []Pays `json:"objects"`
		Meta   struct {
			Total int  `json:"total"`
			Plus  bool `json:"more"`
		} `json:"meta"`
		Demo json.RawMessage `json:"_demo"` // présent seulement avec la clé de démonstration
	} `json:"data"`
}

// champsUtiles : on ne demande à l'API que les champs dont on a besoin (réponse plus légère).
const champsUtiles = "names.common,names.official,names.translations,codes.alpha_2,codes.alpha_3," +
	"capitals,region,subregion,landlocked,borders,area,population,flag.emoji,languages,currencies,coordinates"

// parPageAPI : 100 pays maximum par appel avec le plan gratuit.
const parPageAPI = 100

// telechargerPays récupère tous les pays. L'API renvoie 100 pays au maximum par appel :
// on demande donc les pages une à une (offset 0, 100, 200...) tant que meta.more est vrai.
// Cela fait 3 appels pour 250 pays, puis tout est gardé en cache (donnees.go).
func telechargerPays() ([]Pays, error) {
	cle := os.Getenv("API_KEY") // la clé vient de l'environnement, jamais du code
	if cle == "" {
		return nil, errors.New("pas de clé : définir la variable API_KEY (clé gratuite sur restcountries.com)")
	}
	tous := []Pays{}
	for offset := 0; offset < 2000; offset += parPageAPI { // garde-fou : 20 pages au plus
		params := url.Values{}
		params.Set("limit", strconv.Itoa(parPageAPI))
		params.Set("offset", strconv.Itoa(offset))
		params.Set("response_fields", champsUtiles)

		var r reponsePays
		if err := lireJSON(apiBase+"/countries/v5?"+params.Encode(), cle, &r); err != nil {
			return nil, err
		}
		if len(r.Data.Demo) > 0 {
			return nil, errors.New("clé de démonstration : elle ne renvoie qu'un pays d'exemple")
		}
		tous = append(tous, avecCode(r.Data.Objets)...)
		if !r.Data.Meta.Plus || len(r.Data.Objets) == 0 {
			break
		}
	}
	return tous, nil
}

// avecCode ne garde que les pays qui ont un code ISO à 3 lettres.
// L'API renvoie aussi 4 territoires contestés sans aucun code (Abkhazie, Chypre du Nord,
// Somaliland, Ossétie du Sud) : sans identifiant, on ne peut pas leur faire de fiche /pays/{code}.
func avecCode(liste []Pays) []Pays {
	garde := []Pays{}
	for _, p := range liste {
		if codeValide(p.Code()) {
			garde = append(garde, p)
		}
	}
	return garde
}

// recupererMeteo demande la météo actuelle à un endroit donné (Open-Meteo, sans clé).
func recupererMeteo(lat, lon float64) (Meteo, error) {
	params := url.Values{}
	params.Set("latitude", strconv.FormatFloat(lat, 'f', -1, 64))
	params.Set("longitude", strconv.FormatFloat(lon, 'f', -1, 64))
	params.Set("current", "temperature_2m,wind_speed_10m")
	var m Meteo
	err := lireJSON(meteoBase+"/v1/forecast?"+params.Encode(), "", &m)
	return m, err
}
