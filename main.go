// portaria: gateway de API com roteamento por prefixo, chaves de API e limite
// de requisições por cliente (token bucket).
//
//	portaria -config portaria.json -addr :8000
//
// Envie SIGHUP para recarregar o arquivo de configuração sem derrubar conexões.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"
)

const versao = "1.0.0"

// gateway troca a configuração atomicamente no SIGHUP.
type gateway struct {
	atual atomic.Pointer[Portaria]
}

func (g *gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	inicio := time.Now()
	rw := &gravadorStatus{ResponseWriter: w, status: http.StatusOK}
	g.atual.Load().ServeHTTP(rw, r)
	log.Printf("%s %s %s %d %s", r.RemoteAddr, r.Method, r.URL.Path, rw.status, time.Since(inicio).Round(time.Millisecond))
}

type gravadorStatus struct {
	http.ResponseWriter
	status int
}

func (g *gravadorStatus) WriteHeader(code int) {
	g.status = code
	g.ResponseWriter.WriteHeader(code)
}

func main() {
	if err := executar(); err != nil {
		log.Fatal(err)
	}
}

func executar() error {
	caminho := flag.String("config", "portaria.json", "arquivo de configuração")
	addr := flag.String("addr", ":8000", "endereço de escuta")
	mostrarVersao := flag.Bool("versao", false, "mostra a versão e sai")
	flag.Parse()
	if *mostrarVersao {
		log.Println("portaria", versao)
		return nil
	}

	cfg, err := CarregarConfig(*caminho)
	if err != nil {
		return fmt.Errorf("configuração: %w", err)
	}
	p, err := NovaPortaria(cfg)
	if err != nil {
		return err
	}
	g := &gateway{}
	g.atual.Store(p)

	srv := &http.Server{
		Addr:              *addr,
		Handler:           g,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	erroServ := make(chan error, 1)
	go func() { erroServ <- srv.ListenAndServe() }()
	log.Printf("portaria %s em %s com %d rota(s)", versao, *addr, len(cfg.Rotas))

	sinais := make(chan os.Signal, 1)
	signal.Notify(sinais, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	for {
		select {
		case err := <-erroServ:
			if !errors.Is(err, http.ErrServerClosed) {
				return err
			}
			return nil
		case s := <-sinais:
			if s == syscall.SIGHUP {
				novo, err := CarregarConfig(*caminho)
				if err == nil {
					var p2 *Portaria
					p2, err = NovaPortaria(novo)
					if err == nil {
						g.atual.Store(p2)
						log.Printf("configuração recarregada: %d rota(s)", len(novo.Rotas))
						continue
					}
				}
				log.Printf("recarga recusada, mantendo a configuração anterior: %v", err)
				continue
			}
			log.Println("encerrando...")
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			return srv.Shutdown(ctx)
		}
	}
}
