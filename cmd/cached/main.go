package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/pedrolucasms2/cache-distribuido-go/internal/adapters/cachehttp"
	"github.com/pedrolucasms2/cache-distribuido-go/internal/cache"
)

func main() {
	registro := slog.New(slog.NewTextHandler(os.Stderr, nil))
	endereco := flag.String("endereco", "127.0.0.1:8081", "endereço de escuta")
	capacidade := flag.Int("capacidade", 1000, "quantidade máxima de entradas")
	flag.Parse()
	armazenamento, erro := cache.Novo(*capacidade)
	if erro != nil {
		registro.Error("configuração inválida", "erro", erro)
		os.Exit(1)
	}
	servidor := &http.Server{Addr: *endereco, Handler: cachehttp.Novo(armazenamento), ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
	registro.Info("iniciando nó", "endereco", *endereco, "capacidade", *capacidade)
	if erro := servidor.ListenAndServe(); erro != nil {
		registro.Error("servidor encerrado", "erro", erro)
		os.Exit(1)
	}
}
