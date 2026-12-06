# FR05 - Séance 1 - Notes du TP météo

> Les valeurs ci-dessous sont celles de l'exemple du sujet. Relancez chaque
> requête avec `curl.exe -i` sur l'API simulée du kit (`go run ./mockapi`) et
> corrigez si votre kit répond autre chose.

## Étape 2 - Requête et réponse observées

Requête :

```
curl.exe -i "http://localhost:8081/v1/forecast?latitude=48.89&longitude=2.20&current=temperature_2m,wind_speed_10m"
```

| Élément                         | Réponse                          |
|---------------------------------|----------------------------------|
| Méthode de la requête           | `GET`                            |
| Chemin (sans les paramètres)    | `/v1/forecast`                   |
| Paramètres de requête (noms)    | `latitude`, `longitude`, `current` |
| Code de statut et son texte     | `200 OK`                         |
| Valeur de l'en-tête Content-Type| `application/json`               |

## Étape 3 - Le JSON reçu

```json
{"latitude": 48.89, "longitude": 2.2,
 "current_units": {"time": "iso8601", "temperature_2m": "°C", "wind_speed_10m": "km/h"},
 "current": {"time": "2026-11-16T10:00", "temperature_2m": 8.4, "wind_speed_10m": 12.6}}
```

| Chemin dans le JSON            | Exemple              | Type JSON | Type Go   |
|--------------------------------|----------------------|-----------|-----------|
| `latitude`                     | `48.89`              | nombre    | `float64` |
| `current`                      | `{ "time": ..., ... }`   | objet     | `struct`  |
| `current.time`                 | `"2026-11-16T10:00"` | chaîne    | `string`  |
| `current.temperature_2m`       | `8.4`                | nombre    | `float64` |
| `current_units.temperature_2m` | `"°C"`               | chaîne    | `string`  |

## Étape 4 - Erreurs provoquées

| Requête                                        | Code | Famille | En faute    |
|------------------------------------------------|------|---------|-------------|
| `/v1/forecast` (sans paramètre)                | 400  | 4xx     | Ma requête  |
| `/v1/forecast?latitude=abc&longitude=2.20`     | 400  | 4xx     | Ma requête  |
| `/v1/previsions` (route inexistante)           | 404  | 4xx     | Ma requête  |

## Partie B - Vérifications du client Go

| Test                                   | Résultat obtenu                                             |
|----------------------------------------|-------------------------------------------------------------|
| `go run .` (API simulée lancée)        | `Météo du campus à 2026-11-16T10:00 : 8.4 °C, vent 12.6 km/h` |
| API arrêtée                            | `Erreur : appel impossible : ... connection refused`, code 1  |
| Mauvaise route (`/v1/previsions`)      | `Erreur : l'API a répondu 404`, code de sortie 1            |
| `go run . -api http://localhost:9999`  | `Erreur : appel impossible : ...`, code 1                     |

## Bonus 3 - Vraie API publique (Open-Meteo)

Commande : `go run . -api https://api.open-meteo.com`

Résultat le 06/12/2026 : `Météo du campus à 2026-12-06T15:00 : 4.9 °C, vent 7.4 km/h`

Différences observées :

- La réponse contient des champs en plus : `generationtime_ms`, `utc_offset_seconds`,
  `timezone`, `elevation`, et `current.interval` (900 secondes). Notre struct les
  ignore : on ne déclare que ce qui nous sert.
- La latitude renvoyée (`48.881363`) n'est pas exactement celle demandée : l'API
  se cale sur le point de grille le plus proche.
- L'heure change à chaque appel (données réelles), et elle est en GMT.
- Avec `curl.exe -v https://...`, on voit en plus la poignée de main TLS :
  version de TLS, algorithme de chiffrement, certificat du serveur et autorité
  qui l'a signé. En `http://localhost:8081`, rien de tout ça : tout passe en clair.
