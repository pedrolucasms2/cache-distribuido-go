package main

import (
	"context"
	"encoding/csv"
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

// expoenteZipf define a assimetria da carga zipf: a chave de índice k tem peso (k+1)^-1,1.
const expoenteZipf = 1.1

type configuracao struct {
	Modo, Nos, Prefixo, Distribuicao  string
	Cenario, CSV                      string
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
	flag.StringVar(&cfg.Distribuicao, "distribuicao", "uniforme", "uniforme ou zipf")
	flag.StringVar(&cfg.Cenario, "cenario", "", "rótulo gravado no CSV (padrão: o prefixo)")
	flag.StringVar(&cfg.CSV, "csv", "", "arquivo CSV ao qual os resultados são acrescentados")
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
	if cfg.Distribuicao != "uniforme" && cfg.Distribuicao != "zipf" {
		return errors.New("a distribuição deve ser uniforme ou zipf")
	}
	if cfg.Cenario == "" {
		cfg.Cenario = cfg.Prefixo
	}
	registro.Info("carga do benchmark", "modo", cfg.Modo, "nos", cfg.Nos, "prefixo", cfg.Prefixo,
		"distribuicao", cfg.Distribuicao, "requisicoes", cfg.Requisicoes, "chaves", cfg.Chaves,
		"concorrencia", cfg.Concorrencia, "semente", cfg.Semente, "atraso_origem", atraso, "prazo_cache", prazo)
	resultados, erro := comparar(cfg, atraso, prazo, gerarCarga(cfg))
	if erro != nil {
		return erro
	}
	if cfg.CSV != "" {
		if erro := acrescentarCSV(cfg, resultados); erro != nil {
			return erro
		}
	}
	return exibir(resultados)
}

// gerarCarga sorteia a sequência de chaves com a semente informada.
func gerarCarga(cfg configuracao) []string {
	aleatorio := rand.New(rand.NewSource(cfg.Semente))
	proxima := func() int { return aleatorio.Intn(cfg.Chaves) }
	if cfg.Distribuicao == "zipf" && cfg.Chaves > 1 {
		zipf := rand.NewZipf(aleatorio, expoenteZipf, 1, uint64(cfg.Chaves-1))
		proxima = func() int { return int(zipf.Uint64()) }
	}
	chaves := make([]string, cfg.Requisicoes)
	for i := range chaves {
		chaves[i] = cfg.Prefixo + "-" + strconv.Itoa(proxima())
	}
	return chaves
}

func acrescentarCSV(cfg configuracao, resultados []medicao) error {
	arquivo, erro := os.OpenFile(cfg.CSV, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if erro != nil {
		return erro
	}
	defer arquivo.Close()
	escritor := csv.NewWriter(arquivo)
	if info, erro := arquivo.Stat(); erro == nil && info.Size() == 0 {
		_ = escritor.Write([]string{"cenario", "distribuicao", "chaves", "requisicoes", "concorrencia", "modo",
			"p50_ms", "p95_ms", "media_ms", "vazao_rps", "acertos", "ausencias", "erros_leitura",
			"erros_preenchimento", "erros_origem", "leituras_origem", "taxa_acertos", "taxa_erros_leitura"})
	}
	for _, linha := range resultados {
		r := linha.resultado
		_ = escritor.Write([]string{cfg.Cenario, cfg.Distribuicao, strconv.Itoa(cfg.Chaves), strconv.Itoa(cfg.Requisicoes),
			strconv.Itoa(cfg.Concorrencia), linha.modo, decimal(r.P50MS), decimal(r.P95MS), decimal(r.MediaMS),
			decimal(r.VazaoRPS), strconv.Itoa(r.Acertos), strconv.Itoa(r.Ausencias), strconv.Itoa(r.ErrosLeitura),
			strconv.Itoa(r.ErrosPreenchimento), strconv.Itoa(r.ErrosOrigem), strconv.Itoa(r.LeiturasOrigem),
			fracao(r.TaxaAcertos), fracao(r.TaxaErrosLeitura)})
	}
	escritor.Flush()
	return escritor.Error()
}

func decimal(valor float64) string { return strconv.FormatFloat(valor, 'f', 3, 64) }

func fracao(taxa *float64) string {
	if taxa == nil {
		return ""
	}
	return strconv.FormatFloat(*taxa, 'f', 4, 64)
}

func exibir(resultados []medicao) error {
	tabela := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tabela, "Modo\tConsultas\tp50 (ms)\tp95 (ms)\tMédia (ms)\tVazão (req/s)\tAcertos\tAusências\t% Acertos\tOrigem\tErros L/P/O\t% Erros L")
	for _, linha := range resultados {
		fmt.Fprintln(tabela, formatarLinha(linha))
	}
	fmt.Fprintln(tabela, "\nErros L/P/O = leitura do cache / preenchimento do cache / leitura da origem.")
	return tabela.Flush()
}

func formatarLinha(linha medicao) string {
	r := linha.resultado
	return fmt.Sprintf("%s\t%d\t%.2f\t%.2f\t%.2f\t%.0f\t%d\t%d\t%s\t%d\t%d/%d/%d\t%s", linha.modo,
		r.Requisicoes, r.P50MS, r.P95MS, r.MediaMS, r.VazaoRPS, r.Acertos, r.Ausencias, porcentagem(r.TaxaAcertos),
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
