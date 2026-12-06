package main

// Tests des handlers avec httptest : on appelle le site comme un navigateur,
// sans ouvrir de port. L'API est remplacée par une adresse injoignable.

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// preparer charge les templates et coupe les API (adresse injoignable, fausse clé).
func preparer(t *testing.T) {
	t.Helper()
	t.Setenv("API_KEY", "cle-de-test")
	pages = template.Must(template.New("").Funcs(fonctions).ParseGlob("templates/*.html"))
	ancienneAPI, ancienneMeteo := apiBase, meteoBase
	apiBase, meteoBase = "http://127.0.0.1:9", "http://127.0.0.1:9"
	t.Cleanup(func() {
		apiBase, meteoBase = ancienneAPI, ancienneMeteo
		cache, cacheSecours = nil, false // on vide le cache pour le test suivant
	})
	cache = nil
}

func appeler(methode, adresse string, h http.HandlerFunc) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(methode, adresse, nil))
	return rec
}

func TestModeSecours(t *testing.T) {
	preparer(t)
	rec := appeler("GET", "/catalogue", catalogue)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Mode secours") {
		t.Errorf("API coupée + copie locale : attendu 200 avec bandeau, obtenu %d", rec.Code)
	}
}

func TestSansAPINiCopie(t *testing.T) {
	preparer(t)
	// On se place dans un dossier vide : data/secours.json n'y existe pas.
	dossier, _ := os.Getwd()
	os.Chdir(t.TempDir())
	defer os.Chdir(dossier)

	rec := appeler("GET", "/catalogue", catalogue)
	if rec.Code != http.StatusBadGateway {
		t.Errorf("ni API ni copie : attendu 502, obtenu %d", rec.Code)
	}
}

func TestDetailSansMeteo(t *testing.T) {
	preparer(t)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /pays/{code}", detail)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/pays/FRA", nil))
	corps := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(corps, "France") && strings.Contains(corps, "Allemagne") || !strings.Contains(corps, "météo est indisponible") {
		t.Errorf("météo coupée : attendu 200, la fiche et « indisponible », obtenu %d", rec.Code)
	}
}

func TestXSSEchappe(t *testing.T) {
	preparer(t)
	rec := appeler("GET", "/catalogue?q=%3Cscript%3Ealert(1)%3C%2Fscript%3E", catalogue)
	if strings.Contains(rec.Body.String(), "<script>alert(1)") {
		t.Error("la recherche <script> a été insérée telle quelle dans la page")
	}
}
