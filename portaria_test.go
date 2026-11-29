package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func backend(t *testing.T, nome string) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Backend", nome)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(s.Close)
	return s
}

func novaPortaria(t *testing.T, c Config) *Portaria {
	t.Helper()
	p, err := NovaPortaria(c)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRoteamentoPorPrefixoMaisLongo(t *testing.T) {
	geral, usuarios := backend(t, "geral"), backend(t, "usuarios")
	p := novaPortaria(t, Config{LimitePorMinuto: 100, Rotas: []Rota{
		{Prefixo: "/api", Destino: geral.URL},
		{Prefixo: "/api/usuarios", Destino: usuarios.URL},
	}})
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest("GET", "/api/usuarios/1", nil))
	if rec.Header().Get("X-Backend") != "usuarios" {
		t.Fatalf("rota errada: %q", rec.Header().Get("X-Backend"))
	}
}

func TestChaveInvalidaRecusada(t *testing.T) {
	b := backend(t, "b")
	p := novaPortaria(t, Config{LimitePorMinuto: 100, Chaves: []string{"chave-com-dezesseis-ou-mais"}, Rotas: []Rota{{Prefixo: "/x", Destino: b.URL}}})
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest("GET", "/x", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("sem chave: %d", rec.Code)
	}
	req := httptest.NewRequest("GET", "/x", nil)
	req.Header.Set("X-API-Key", "chave-com-dezesseis-ou-mais")
	rec = httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("com chave válida: %d", rec.Code)
	}
}

func TestLimiteValeMesmoComPortasDiferentes(t *testing.T) {
	// Bug corrigido: a chave do balde era o RemoteAddr com porta, então cada
	// conexão nova ganhava um balde novo e o limite nunca valia.
	b := backend(t, "b")
	p := novaPortaria(t, Config{LimitePorMinuto: 2, Rotas: []Rota{{Prefixo: "/", Destino: b.URL}}})
	codigos := []int{}
	for i := 0; i < 4; i++ {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = fmt.Sprintf("10.0.0.1:%d", 40000+i)
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		codigos = append(codigos, rec.Code)
	}
	if codigos[2] != http.StatusTooManyRequests || codigos[3] != http.StatusTooManyRequests {
		t.Fatalf("limite não valeu entre portas diferentes: %v", codigos)
	}
}

func TestRetryAfterNoLimite(t *testing.T) {
	b := backend(t, "b")
	p := novaPortaria(t, Config{LimitePorMinuto: 1, Rotas: []Rota{{Prefixo: "/", Destino: b.URL}}})
	p.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("esperava 429 com Retry-After, veio %d", rec.Code)
	}
}

func TestDestinoFora502ComJSON(t *testing.T) {
	b := backend(t, "b")
	url := b.URL
	b.Close()
	p := novaPortaria(t, Config{LimitePorMinuto: 100, Rotas: []Rota{{Prefixo: "/", Destino: url}}})
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	var corpo map[string]string
	json.Unmarshal(rec.Body.Bytes(), &corpo)
	if rec.Code != http.StatusBadGateway || corpo["erro"] == "" {
		t.Fatalf("esperava 502 JSON, veio %d %s", rec.Code, rec.Body)
	}
}

func TestRotaInexistente404(t *testing.T) {
	b := backend(t, "b")
	p := novaPortaria(t, Config{LimitePorMinuto: 100, Rotas: []Rota{{Prefixo: "/x", Destino: b.URL}}})
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest("GET", "/outra", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("esperava 404, veio %d", rec.Code)
	}
}

func TestHealthNaoPassaPeloLimite(t *testing.T) {
	b := backend(t, "b")
	p := novaPortaria(t, Config{LimitePorMinuto: 1, Rotas: []Rota{{Prefixo: "/", Destino: b.URL}}})
	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, httptest.NewRequest("GET", "/_portaria/health", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("health bloqueado na tentativa %d: %d", i, rec.Code)
		}
	}
}

func TestValidacaoDaConfiguracao(t *testing.T) {
	casos := map[string]Config{
		"sem rotas":         {},
		"prefixo sem barra": {Rotas: []Rota{{Prefixo: "api", Destino: "http://x"}}},
		"prefixo repetido":  {Rotas: []Rota{{Prefixo: "/a", Destino: "http://x"}, {Prefixo: "/a", Destino: "http://y"}}},
		"destino sem http":  {Rotas: []Rota{{Prefixo: "/a", Destino: "ftp://x"}}},
		"chave curta":       {Rotas: []Rota{{Prefixo: "/a", Destino: "http://x"}}, Chaves: []string{"curta"}},
	}
	for nome, c := range casos {
		if err := c.Validar(); err == nil {
			t.Errorf("%s: esperava erro", nome)
		}
	}
}

func TestCampoDesconhecidoEhRecusado(t *testing.T) {
	dir := t.TempDir()
	caminho := filepath.Join(dir, "p.json")
	os.WriteFile(caminho, []byte(`{"limite_por_minuto": 5, "rota": []}`), 0o644)
	if _, err := CarregarConfig(caminho); err == nil {
		t.Fatal("campo com erro de digitação deveria ser recusado")
	}
}

func TestLimitadorReabasteceComTempo(t *testing.T) {
	l := NovoLimitador(60) // 1 token por segundo
	agora := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l.agora = func() time.Time { return agora }
	for i := 0; i < 60; i++ {
		l.Permitir("k")
	}
	if ok, _ := l.Permitir("k"); ok {
		t.Fatal("balde vazio deveria negar")
	}
	agora = agora.Add(2 * time.Second)
	if ok, _ := l.Permitir("k"); !ok {
		t.Fatal("depois de 2s deveria liberar")
	}
}
