package main

import (
	"sync"
	"time"
)

// Limitador é um token bucket por chave (ex.: API key ou IP).
type Limitador struct {
	mu         sync.Mutex
	capacidade float64
	taxa       float64 // tokens por segundo
	baldes     map[string]*balde
	agora      func() time.Time
}

type balde struct {
	tokens float64
	ultimo time.Time
}

// NovoLimitador permite `porMinuto` requisições por chave, com rajada de até o mesmo valor.
func NovoLimitador(porMinuto int) *Limitador {
	return &Limitador{
		capacidade: float64(porMinuto),
		taxa:       float64(porMinuto) / 60,
		baldes:     map[string]*balde{},
		agora:      time.Now,
	}
}

// limiteBaldes é o número máximo de chaves guardadas; acima disso, baldes ociosos são descartados.
const limiteBaldes = 10000

// ocioso é o tempo sem requisições após o qual um balde pode ser descartado.
const ocioso = 10 * time.Minute

// Permitir consome um token da chave. Se não houver, devolve quanto falta esperar.
func (l *Limitador) Permitir(chave string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	agora := l.agora()
	if len(l.baldes) >= limiteBaldes {
		l.descartarOciosos(agora)
	}
	b, ok := l.baldes[chave]
	if !ok {
		b = &balde{tokens: l.capacidade, ultimo: agora}
		l.baldes[chave] = b
	}
	b.tokens += agora.Sub(b.ultimo).Seconds() * l.taxa
	if b.tokens > l.capacidade {
		b.tokens = l.capacidade
	}
	b.ultimo = agora
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	falta := (1 - b.tokens) / l.taxa
	return false, time.Duration(falta * float64(time.Second))
}

// descartarOciosos remove baldes sem uso recente, para limitar o uso de memória
// quando há muitos clientes (por exemplo, IPs diferentes).
func (l *Limitador) descartarOciosos(agora time.Time) {
	for chave, b := range l.baldes {
		if agora.Sub(b.ultimo) > ocioso {
			delete(l.baldes, chave)
		}
	}
}
