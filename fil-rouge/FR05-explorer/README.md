# CampusLink Explorer — FR05

Site web écrit en Go qui explore les **250 pays et territoires du monde** :
recherche, filtres combinables, tri, pagination, graphique SVG, fiche détaillée
avec le drapeau, les pays voisins et la **météo actuelle dans la capitale**,
favoris enregistrés, comparateur et export CSV.

## API utilisées

L'API a été choisie dans la liste du projet
[public-apis](https://github.com/davemachado/public-api) (catégorie *Geocoding*).

| API | Adresse | Ce qu'on en tire | Clé |
|-----|---------|------------------|-----|
| REST Countries v5 | `https://api.restcountries.com/countries/v5?limit=100&offset=…&response_fields=…` | la collection : noms (dont le français), codes, capitale, région, population, superficie, langues, monnaies, frontières | **oui**, gratuite |
| Flag CDN de REST Countries | `https://flags.restcountries.com/v5/w320/fr.png` | l'image du drapeau (page détail) | non |
| Open-Meteo | `https://api.open-meteo.com/v1/forecast?latitude=…&longitude=…&current=…` | température et vent dans la capitale (page détail) | non |

La collection est demandée **par pages de 100** (limite du plan gratuit) : 3 appels
pour 250 pays, puis tout est gardé **10 minutes en cache** et toute la recherche,
les filtres et le tri sont faits en Go.

> Les anciennes versions v1 à v4 de REST Countries (`restcountries.com/v3.1/...`) ont été
> fermées : elles renvoient maintenant une erreur. Le projet utilise donc la **v5**, qui
> demande une clé gratuite.

### Obtenir la clé (gratuit)

1. Créer un compte sur <https://restcountries.com/sign-up>.
2. Copier la clé de l'espace personnel.
3. La donner au programme par une **variable d'environnement** (jamais dans le code :
   elle finirait dans Git).

**Sans clé, le site marche quand même** : il affiche un bandeau « Mode secours » et utilise
la copie locale `data/secours.json` (250 pays, mise à la forme de la v5).

## Lancer le projet

Il faut **Go 1.22 ou plus** (`go version`).

PowerShell :

```powershell
cd fil-rouge\FR05-explorer
$env:API_KEY="ta-cle-restcountries"; go run .
```

Linux/macOS : `API_KEY=ta-cle go run .`

Puis ouvrir <http://localhost:8080>.

| Variable | Défaut | Rôle |
|----------|--------|------|
| `API_KEY` | *(vide → mode secours)* | clé REST Countries, envoyée en `Authorization: Bearer …` |
| `API_BASE` | `https://api.restcountries.com` | adresse de l'API des pays |
| `METEO_BASE` | `https://api.open-meteo.com` | adresse de l'API météo |
| `PORT` | `8080` | port du serveur |

Tests automatisés : `go test ./...`

## Organisation du code

| Fichier | Rôle |
|---------|------|
| `main.go` | routes, handlers, lancement du serveur, middleware de sécurité |
| `api.go` | types qui décrivent le JSON (`Pays`, `Meteo`), appels aux API, pagination de l'API |
| `donnees.go` | cache, copie de secours, favoris |
| `catalogue.go` | lecture des critères, recherche, filtres, tri, pagination |
| `graphique.go` | calculs des graphiques SVG |
| `catalogue_test.go` | tests des fonctions pures et du décodage JSON |
| `serveur_test.go` | tests des pages (httptest) |
| `templates/` | pages HTML (`layout.html` = en-tête et pied communs) |
| `static/` | CSS et icône |
| `data/secours.json` | copie locale des pays (mode secours) |
| `data/favoris.json` | favoris enregistrés (créé automatiquement, non versionné) |

### Le JSON de l'API v5 et la struct Go

```json
{"data": {"objects": [
   {"names": {"common": "France", "official": "French Republic",
              "translations": {"fra": {"common": "France", "official": "République française"}}},
    "codes": {"alpha_2": "FR", "alpha_3": "FRA"},
    "capitals": [{"name": "Paris", "coordinates": {"lat": 48.87, "lng": 2.33}}],
    "region": "Europe", "subregion": "Western Europe", "landlocked": false,
    "borders": ["AND", "BEL", "DEU", "ITA", "LUX", "MCO", "ESP", "CHE"],
    "area": {"kilometers": 543908}, "population": 66351959, ...}],
  "meta": {"total": 250, "count": 100, "limit": 100, "offset": 0, "more": true}}}
```

| Chemin JSON | Type JSON | Type Go |
|-------------|-----------|---------|
| `data.objects` | tableau d'objets | `[]Pays` |
| `names.translations` | objet aux clés variables | `map[string]Traduction` |
| `capitals` | tableau d'objets | `[]Capitale` |
| `landlocked` | booléen | `bool` |
| `borders` | tableau de chaînes | `[]string` |
| `population` | nombre | `int` |
| `area.kilometers` | nombre | `float64` |
| `data.meta.more` | booléen | `bool` (reste-t-il une page ?) |

## Routes

| Route | Rôle |
|-------|------|
| `GET /` | accueil : chiffres clés et population par région |
| `GET /catalogue` | liste avec `q`, `region`, `enclave`, `popmin`, `popmax`, `tri`, `page`, `parpage` |
| `GET /pays/{code}` | fiche d'un pays (code ISO à 3 lettres, ex. `FRA`) + voisins + météo |
| `GET /favoris` · `POST /favoris` | voir / ajouter-retirer un favori |
| `GET /comparer?a=FRA&b=DEU` | comparer deux pays |
| `GET /decouverte` | un pays au hasard |
| `GET /export.csv?…` | la sélection filtrée en CSV |

## Scénario de test

Valeurs relevées avec la copie locale (mode secours, 250 pays).

| # | Requête | Situation | Attendu |
|---|---------|-----------|---------|
| 1 | `/catalogue` | normale | 200, 250 pays, page 1 sur 13 |
| 2 | `/catalogue?q=etats` | normale | 200, 3 pays dont « États-Unis » (accents ignorés) |
| 3 | `/catalogue?q=ottawa` | normale | 200, Canada (recherche dans la capitale) |
| 4 | `/catalogue?region=Europe&tri=population` | normale | 200, 53 pays, Russie en premier |
| 5 | `/catalogue?region=Africa&enclave=oui` | normale | 200, 16 pays africains sans accès à la mer |
| 6 | `/catalogue?parpage=50&page=3` | normale | 200, page 3 sur 5 |
| 7 | `/catalogue?page=999` | normale | 200, dernière page affichée |
| 8 | `/catalogue?popmin=abc` · `?page=0` · `?parpage=7` · `?region=Mars` | — | 400 |
| 9 | `/pays/FRA` (ou `/pays/fra`) | normale | 200, fiche de la France, 8 voisins, météo à Paris |
| 10 | `/pays/ZZZ` | — | 404 |
| 11 | `/pays/12` | — | 400 |
| 12 | `/nimporte` | — | 404 |
| 13 | `/catalogue?q=<script>alert(1)</script>` | — | 200, le texte s'affiche sans s'exécuter |
| 14 | ☆ sur une ligne du catalogue | — | 303 puis retour sur la même page, étoile pleine |
| 15 | `/catalogue` sans `API_KEY` | pas de clé | 200 + bandeau « Mode secours » |
| 16 | idem, sans `data/secours.json` | ni clé ni copie | 502 |
| 17 | `/pays/FRA` avec `METEO_BASE=http://localhost:9` | météo coupée | 200, « météo indisponible » |
| 18 | `/export.csv?region=Oceania` | — | fichier `pays.csv` (27 pays) |
| 19 | `/comparer?a=FRA&b=DEU` | — | 200, tableau comparatif |

## Bonus réalisés

- **B1** thème clair/sombre automatique (`prefers-color-scheme`)
- **B2** accessibilité : focus visible, lien d'évitement, `label` sur chaque champ, `alt` sur le drapeau, `aria-label` sur le graphique
- **B3** page découverte (`/decouverte`)
- **B4** comparateur (`/comparer`)
- **B5** export CSV
- **B7** en-têtes de sécurité (CSP qui n'autorise que le site et le CDN des drapeaux) + journal des requêtes
- **B9** tests automatisés
- Niveau + : favoris enregistrés, mode secours

## Origine de la copie de secours

`data/secours.json` a été produit à partir du jeu de données open source de REST Countries
(`countriesV3.1.json`, dépôt GitLab restcountries/restcountries, licence MPL-2.0),
converti à la forme de la v5 en ne gardant que les champs utilisés par le site.
