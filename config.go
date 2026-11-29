package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
)

// Config é o arquivo portaria.json.
type Config struct {
	LimitePorMinuto int      `json:"limite_por_minuto"`
	Chaves          []string `json:"chaves"`
	Rotas           []Rota   `json:"rotas"`
	// ConfiaProxy: usa X-Forwarded-For para identificar o cliente quando a portaria
	// roda atrás de outro proxy. Só ligue se o proxy da frente for seu.
	ConfiaProxy bool `json:"confia_proxy"`
}

// Rota leva requisições com um prefixo para um serviço de destino.
type Rota struct {
	Prefixo string `json:"prefixo"`
	Destino string `json:"destino"`
}

// CarregarConfig lê e valida o arquivo. Campos desconhecidos são recusados
// para pegar erros de digitação (ex.: "limite_por_minuto" escrito errado).
func CarregarConfig(caminho string) (Config, error) {
	var c Config
	dados, err := os.ReadFile(caminho)
	if err != nil {
		return c, err
	}
	dec := json.NewDecoder(bytes.NewReader(dados))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("%s: %w", caminho, err)
	}
	if c.LimitePorMinuto <= 0 {
		c.LimitePorMinuto = 60
	}
	return c, c.Validar()
}

// Validar confere rotas, destinos e chaves.
func (c Config) Validar() error {
	if len(c.Rotas) == 0 {
		return errors.New("nenhuma rota configurada")
	}
	vistos := map[string]bool{}
	for _, r := range c.Rotas {
		if !strings.HasPrefix(r.Prefixo, "/") {
			return fmt.Errorf("prefixo %q deve começar com /", r.Prefixo)
		}
		if vistos[r.Prefixo] {
			return fmt.Errorf("prefixo %q repetido", r.Prefixo)
		}
		vistos[r.Prefixo] = true
		u, err := url.Parse(r.Destino)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("destino inválido para %s: %q", r.Prefixo, r.Destino)
		}
	}
	for _, k := range c.Chaves {
		if len(k) < 16 {
			return fmt.Errorf("chave de API muito curta (mínimo 16 caracteres)")
		}
	}
	return nil
}
