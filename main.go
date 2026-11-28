// portaria: gateway de API com roteamento por prefixo, limite de requisições
// por cliente (token bucket) e validação de chave de API.
//
//	portaria -config portaria.json -addr :8000
//
// portaria.json:
//
//	{"limite_por_minuto": 60, "chaves": ["abc123"],
//	 "rotas": [{"prefixo": "/usuarios", "destino": "http://localhost:9001"}]}
package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"os"
)

type Config struct {
	LimitePorMinuto int      `json:"limite_por_minuto"`
	Chaves          []string `json:"chaves"`
	Rotas           []Rota   `json:"rotas"`
}

func carregarConfig(caminho string) (Config, error) {
	var c Config
	dados, err := os.ReadFile(caminho)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(dados, &c); err != nil {
		return c, err
	}
	if c.LimitePorMinuto <= 0 {
		c.LimitePorMinuto = 60
	}
	return c, nil
}

func main() {
	caminho := flag.String("config", "portaria.json", "arquivo de configuração")
	addr := flag.String("addr", ":8000", "endereço de escuta")
	flag.Parse()

	cfg, err := carregarConfig(*caminho)
	if err != nil {
		log.Fatal(err)
	}
	p, err := NovaPortaria(cfg.Rotas, cfg.LimitePorMinuto, cfg.Chaves)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("portaria em %s com %d rota(s)", *addr, len(cfg.Rotas))
	log.Fatal(http.ListenAndServe(*addr, p))
}
