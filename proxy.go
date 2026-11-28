package main

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sort"
	"strings"
)

// Rota leva requisições com um prefixo para um serviço de destino.
type Rota struct {
	Prefixo string `json:"prefixo"`
	Destino string `json:"destino"`
}

// Portaria é o gateway: escolhe a rota pelo maior prefixo e aplica limite por cliente.
type Portaria struct {
	rotas   []Rota
	proxies map[string]http.Handler
	limite  *Limitador
	chaves  map[string]bool // chaves válidas; vazio = aceita qualquer cliente (identificado por IP)
}

func NovaPortaria(rotas []Rota, porMinuto int, chaves []string) (*Portaria, error) {
	p := &Portaria{proxies: map[string]http.Handler{}, limite: NovoLimitador(porMinuto), chaves: map[string]bool{}}
	for _, c := range chaves {
		p.chaves[c] = true
	}
	for _, r := range rotas {
		u, err := url.Parse(r.Destino)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return nil, fmt.Errorf("destino inválido para %s: %q", r.Prefixo, r.Destino)
		}
		p.proxies[r.Prefixo] = httputil.NewSingleHostReverseProxy(u)
	}
	p.rotas = rotas
	sort.Slice(p.rotas, func(i, j int) bool { return len(p.rotas[i].Prefixo) > len(p.rotas[j].Prefixo) })
	return p, nil
}

func (p *Portaria) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	chave := r.Header.Get("X-API-Key")
	if len(p.chaves) > 0 && !p.chaves[chave] {
		http.Error(w, `{"erro":"chave de API inválida"}`, http.StatusUnauthorized)
		return
	}
	id := chave
	if id == "" {
		id = r.RemoteAddr
	}
	ok, espera := p.limite.Permitir(id)
	if !ok {
		w.Header().Set("Retry-After", fmt.Sprint(int(espera.Seconds())+1))
		http.Error(w, `{"erro":"limite de requisições excedido"}`, http.StatusTooManyRequests)
		return
	}
	for _, rota := range p.rotas {
		if strings.HasPrefix(r.URL.Path, rota.Prefixo) {
			p.proxies[rota.Prefixo].ServeHTTP(w, r)
			return
		}
	}
	http.Error(w, `{"erro":"rota não encontrada"}`, http.StatusNotFound)
}
