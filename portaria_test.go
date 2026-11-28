package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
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

func TestRoteamentoPorPrefixoMaisLongo(t *testing.T) {
	geral := backend(t, "geral")
	usuarios := backend(t, "usuarios")
	p, err := NovaPortaria([]Rota{
		{Prefixo: "/api", Destino: geral.URL},
		{Prefixo: "/api/usuarios", Destino: usuarios.URL},
	}, 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest("GET", "/api/usuarios/1", nil))
	if rec.Header().Get("X-Backend") != "usuarios" {
		t.Fatalf("rota errada: %q", rec.Header().Get("X-Backend"))
	}
}

func TestChaveInvalidaERota404(t *testing.T) {
	b := backend(t, "b")
	p, _ := NovaPortaria([]Rota{{Prefixo: "/x", Destino: b.URL}}, 100, []string{"segredo"})
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest("GET", "/x", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401, veio %d", rec.Code)
	}
	req := httptest.NewRequest("GET", "/nada", nil)
	req.Header.Set("X-API-Key", "segredo")
	rec = httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("esperava 404, veio %d", rec.Code)
	}
}

func TestLimiteDeRequisicoes(t *testing.T) {
	b := backend(t, "b")
	p, _ := NovaPortaria([]Rota{{Prefixo: "/", Destino: b.URL}}, 2, nil)
	agora := time.Unix(0, 0)
	p.limite.agora = func() time.Time { return agora }

	codigos := []int{}
	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set("X-API-Key", "cliente-a")
		p.ServeHTTP(rec, req)
		codigos = append(codigos, rec.Code)
	}
	if codigos[0] != 200 || codigos[1] != 200 || codigos[2] != 429 {
		t.Fatalf("esperava 200,200,429 e veio %v", codigos)
	}

	// Outro cliente não é afetado.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-API-Key", "cliente-b")
	p.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("cliente-b deveria passar, veio %d", rec.Code)
	}

	// Depois de 30s (taxa 2/min), volta a ter 1 token.
	agora = agora.Add(30 * time.Second)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-API-Key", "cliente-a")
	p.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("após recarga deveria passar, veio %d", rec.Code)
	}
}

func TestDescartaBaldesOciosos(t *testing.T) {
	agora := time.Unix(0, 0)
	l := NovoLimitador(60)
	l.agora = func() time.Time { return agora }
	for i := 0; i < limiteBaldes; i++ {
		l.Permitir(fmt.Sprintf("ip-%d", i))
	}
	agora = agora.Add(11 * time.Minute)
	l.Permitir("novo")
	if len(l.baldes) > 1 {
		t.Fatalf("baldes ociosos deveriam ser descartados, restaram %d", len(l.baldes))
	}
}
