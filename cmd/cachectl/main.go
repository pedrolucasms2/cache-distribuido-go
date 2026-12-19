package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"text/tabwriter"
	"time"

	"github.com/pedrolucasms2/cache-distribuido-go/internal/adapters/nodehttp"
	"github.com/pedrolucasms2/cache-distribuido-go/internal/cache"
	"github.com/pedrolucasms2/cache-distribuido-go/internal/cluster"
)

func main() {
	registro := slog.New(slog.NewTextHandler(os.Stderr, nil))
	nos := flag.String("nos", nodehttp.NosPadrao, "endereços dos nós em ordem")
	prazo := flag.Duration("prazo", 500*time.Millisecond, "prazo por operação no cache")
	ttl := flag.Int64("ttl", 0, "TTL em segundos para put")
	flag.Parse()
	cliente, erro := nodehttp.Conectar(*nos, *prazo)
	if erro != nil {
		registro.Error("configuração inválida", "erro", erro)
		os.Exit(1)
	}
	argumentos := flag.Args()
	if len(argumentos) == 1 && argumentos[0] == "estatisticas" {
		os.Exit(exibirEstatisticas(cliente.Nos(), *prazo))
	}
	valor, erro := executar(cliente, argumentos, *ttl)
	if erro != nil {
		registro.Error("operação rejeitada", "erro", erro)
		os.Exit(codigoSaida(erro))
	}
	if argumentos[0] == "get" || argumentos[0] == "no" {
		fmt.Println(valor)
	}
}

func executar(cliente *cluster.Cliente, argumentos []string, ttl int64) (string, error) {
	ctx := context.Background()
	switch {
	case len(argumentos) == 2 && argumentos[0] == "get":
		return cliente.Get(ctx, argumentos[1])
	case len(argumentos) == 3 && argumentos[0] == "put":
		return "", cliente.Put(ctx, argumentos[1], argumentos[2], ttl)
	case len(argumentos) == 2 && argumentos[0] == "delete":
		return "", cliente.Delete(ctx, argumentos[1])
	case len(argumentos) == 2 && argumentos[0] == "no":
		return cliente.NoResponsavel(argumentos[1]), nil
	default:
		return "", errors.New("uso: cachectl [opções] get CHAVE | put CHAVE VALOR | delete CHAVE | no CHAVE | estatisticas")
	}
}

// exibirEstatisticas mostra os contadores de cada nó e devolve 1 se algum estiver indisponível.
func exibirEstatisticas(nos []string, prazo time.Duration) int {
	tabela := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tabela, "Nó\tItens\tCapacidade\tAcertos\tAusências\tExpirações\tRemoções LRU")
	codigo := 0
	for _, no := range nos {
		e, erro := nodehttp.Estatisticas(context.Background(), no, prazo)
		if erro != nil {
			fmt.Fprintf(tabela, "%s\tindisponível: %v\n", no, erro)
			codigo = 1
			continue
		}
		fmt.Fprintf(tabela, "%s\t%d\t%d\t%d\t%d\t%d\t%d\n", no, e.Itens, e.Capacidade, e.Acertos, e.Ausencias, e.Expiracoes, e.RemocoesLRU)
	}
	_ = tabela.Flush()
	return codigo
}

func codigoSaida(erro error) int {
	if errors.Is(erro, cache.ErrChaveAusente) {
		return 2
	}
	return 1
}
