package main

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Portaria é o gateway: roteia por maior prefixo, valida chaves e limita por cliente.
type Portaria struct {
	rotas       []Rota
	proxies     map[string]*httputil.ReverseProxy
	limite      *Limitador
	chaves      [][]byte
	confiaProxy bool
}

// NovaPortaria monta o gateway a partir de uma configuração já validada.
func NovaPortaria(c Config) (*Portaria, error) {
	if err := c.Validar(); err != nil {
		return nil, err
	}
	p := &Portaria{
		proxies:     map[string]*httputil.ReverseProxy{},
		limite:      NovoLimitador(c.LimitePorMinuto),
		confiaProxy: c.ConfiaProxy,
	}
	for _, k := range c.Chaves {
		p.chaves = append(p.chaves, []byte(k))
	}
	for _, r := range c.Rotas {
		u, _ := url.Parse(r.Destino)
		p.proxies[r.Prefixo] = proxyPara(u)
	}
	p.rotas = append([]Rota(nil), c.Rotas...)
	sort.Slice(p.rotas, func(i, j int) bool { return len(p.rotas[i].Prefixo) > len(p.rotas[j].Prefixo) })
	return p, nil
}

// proxyPara cria o reverse proxy com timeouts e resposta JSON quando o destino falha.
func proxyPara(u *url.URL) *httputil.ReverseProxy {
	rp := httputil.NewSingleHostReverseProxy(u)
	rp.Transport = &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		ResponseHeaderTimeout: 30 * time.Second,
		MaxIdleConnsPerHost:   32,
		IdleConnTimeout:       90 * time.Second,
	}
	rp.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("destino %s indisponível: %v", u.Host, err)
		responderErro(w, http.StatusBadGateway, "serviço indisponível")
	}
	return rp
}

func responderErro(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"erro": msg})
}

// chaveValida compara em tempo constante para não vazar chaves por tempo de resposta.
func (p *Portaria) chaveValida(chave string) bool {
	for _, k := range p.chaves {
		if subtle.ConstantTimeCompare([]byte(chave), k) == 1 {
			return true
		}
	}
	return false
}

// identificar devolve a chave de API ou o IP do cliente, sem a porta.
func (p *Portaria) identificar(r *http.Request) string {
	if p.confiaProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			return strings.TrimSpace(strings.Split(xff, ",")[0])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (p *Portaria) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/_portaria/health" {
		responderErro(w, http.StatusOK, "ok")
		return
	}
	chave := r.Header.Get("X-API-Key")
	if len(p.chaves) > 0 && !p.chaveValida(chave) {
		responderErro(w, http.StatusUnauthorized, "chave de API inválida")
		return
	}
	id := chave
	if id == "" {
		id = "ip:" + p.identificar(r)
	}
	ok, espera := p.limite.Permitir(id)
	if !ok {
		w.Header().Set("Retry-After", fmt.Sprint(int(espera.Seconds())+1))
		responderErro(w, http.StatusTooManyRequests, "limite de requisições excedido")
		return
	}
	for _, rota := range p.rotas {
		if strings.HasPrefix(r.URL.Path, rota.Prefixo) {
			p.proxies[rota.Prefixo].ServeHTTP(w, r)
			return
		}
	}
	responderErro(w, http.StatusNotFound, "rota não encontrada")
}
