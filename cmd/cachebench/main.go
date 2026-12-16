package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"math/rand"
	"os"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/pedrolucasms2/cache-distribuido-go/internal/adapters/nodehttp"
	"github.com/pedrolucasms2/cache-distribuido-go/internal/benchmark"
)

type configuracao struct {
	Modo, Nos, Prefixo                string
	Requisicoes, Chaves, Concorrencia int
	Semente                           int64
}

type medicao struct {
	modo      string
	resultado benchmark.Resultado
}

func main() {
	var cfg configuracao
	flag.StringVar(&cfg.Modo, "modo", "ambos", "ambos, direto ou cache")
	flag.StringVar(&cfg.Nos, "nos", nodehttp.NosPadrao, "endereços dos nós em ordem")
	flag.StringVar(&cfg.Prefixo, "prefixo", "carga", "prefixo das chaves da carga")
	flag.IntVar(&cfg.Requisicoes, "requisicoes", 200, "quantidade de leituras")
	flag.IntVar(&cfg.Chaves, "chaves", 20, "quantidade de chaves possíveis")
	flag.IntVar(&cfg.Concorrencia, "concorrencia", 1, "quantidade de tarefas concorrentes")
	flag.Int64Var(&cfg.Semente, "semente", 42, "semente usada para gerar a carga")
	atraso := flag.Duration("atraso-origem", 5*time.Millisecond, "latência simulada da origem")
	prazo := flag.Duration("prazo", 500*time.Millisecond, "prazo por operação no cache")
	flag.Parse()
	registro := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if erro := executar(cfg, *atraso, *prazo, registro); erro != nil {
		registro.Error("benchmark encerrado", "erro", erro)
		os.Exit(1)
	}
}

func executar(cfg configuracao, atraso, prazo time.Duration, registro *slog.Logger) error {
	if cfg.Requisicoes <= 0 || cfg.Chaves <= 0 || cfg.Concorrencia <= 0 || atraso < 0 || prazo <= 0 {
		return errors.New("tamanho da carga, concorrência, atraso da origem ou prazo inválido")
	}
	if cfg.Modo != "ambos" && cfg.Modo != "direto" && cfg.Modo != "cache" {
		return errors.New("o modo deve ser ambos, direto ou cache")
	}
	registro.Info("carga do benchmark", "modo", cfg.Modo, "nos", cfg.Nos, "prefixo", cfg.Prefixo,
		"requisicoes", cfg.Requisicoes, "chaves", cfg.Chaves, "concorrencia", cfg.Concorrencia,
		"semente", cfg.Semente, "atraso_origem", atraso, "prazo_cache", prazo)
	chaves := make([]string, cfg.Requisicoes)
	aleatorio := rand.New(rand.NewSource(cfg.Semente))
	for i := range chaves {
		chaves[i] = cfg.Prefixo + "-" + strconv.Itoa(aleatorio.Intn(cfg.Chaves))
	}
	resultados, erro := comparar(cfg, atraso, prazo, chaves)
	if erro != nil {
		return erro
	}
	return exibir(resultados)
}

func exibir(resultados []medicao) error {
	tabela := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tabela, "Modo\tConsultas\tp50 (ms)\tp95 (ms)\tAcertos\tAusências\t% Acertos\tOrigem\tErros L/P/O\t% Erros L")
	for _, linha := range resultados {
		fmt.Fprintln(tabela, formatarLinha(linha))
	}
	fmt.Fprintln(tabela, "\nErros L/P/O = leitura do cache / preenchimento do cache / leitura da origem.")
	return tabela.Flush()
}

func formatarLinha(linha medicao) string {
	r := linha.resultado
	return fmt.Sprintf("%s\t%d\t%.2f\t%.2f\t%d\t%d\t%s\t%d\t%d/%d/%d\t%s", linha.modo,
		r.Requisicoes, r.P50MS, r.P95MS, r.Acertos, r.Ausencias, porcentagem(r.TaxaAcertos),
		r.LeiturasOrigem, r.ErrosLeitura, r.ErrosPreenchimento, r.ErrosOrigem, porcentagem(r.TaxaErrosLeitura))
}

func porcentagem(taxa *float64) string {
	if taxa == nil {
		return "—"
	}
	return fmt.Sprintf("%.2f%%", *taxa*100)
}

func comparar(cfg configuracao, atraso, prazo time.Duration, chaves []string) ([]medicao, error) {
	ctx, origem := context.Background(), catalogo(atraso)
	resultados := make([]medicao, 0, 2)
	var resultado benchmark.Resultado
	var erro error
	if cfg.Modo != "cache" {
		resultado, erro = benchmark.Executar(ctx, nil, origem.ler, chaves, cfg.Concorrencia)
		resultados = append(resultados, medicao{"direto", resultado})
	}
	if erro != nil || cfg.Modo == "direto" {
		return resultados, erro
	}
	cliente, erro := nodehttp.Conectar(cfg.Nos, prazo)
	if erro != nil {
		return nil, erro
	}
	resultado, erro = benchmark.Executar(ctx, cliente, origem.ler, chaves, cfg.Concorrencia)
	return append(resultados, medicao{"cache", resultado}), erro
}

type catalogo time.Duration

func (c catalogo) ler(ctx context.Context, chave string) (string, error) {
	if c == 0 {
		return "valor:" + chave, ctx.Err()
	}
	temporizador := time.NewTimer(time.Duration(c))
	defer temporizador.Stop()
	select {
	case <-temporizador.C:
		return "valor:" + chave, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
