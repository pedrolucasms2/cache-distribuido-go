package benchmark

import (
	"context"
	"errors"
	"math/rand"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pedrolucasms2/cache-distribuido-go/internal/cache"
)

var errSimulado = errors.New("falha simulada")

// cacheFalso guarda valores em memória e pode falhar em chaves escolhidas.
type cacheFalso struct {
	mu                 sync.Mutex
	dados              map[string]string
	falhaLeitura       map[string]bool
	falhaPreenchimento bool
}

func (c *cacheFalso) Get(_ context.Context, chave string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.falhaLeitura[chave] {
		return "", errSimulado
	}
	valor, existe := c.dados[chave]
	if !existe {
		return "", cache.ErrChaveAusente
	}
	return valor, nil
}

func (c *cacheFalso) Put(_ context.Context, chave, valor string, _ int64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.falhaPreenchimento {
		return errSimulado
	}
	c.dados[chave] = valor
	return nil
}

// origemContada conta as leituras e falha quando a chave começa com "erro".
func origemContada(leituras *atomic.Int64) Origem {
	return func(_ context.Context, chave string) (string, error) {
		leituras.Add(1)
		if len(chave) >= 4 && chave[:4] == "erro" {
			return "", errSimulado
		}
		return "valor:" + chave, nil
	}
}

func TestExecutarDireto(t *testing.T) {
	var leituras atomic.Int64
	r := executar(t, nil, origemContada(&leituras), []string{"a", "b", "a", "c", "a"}, 2)
	if r.Requisicoes != 5 || r.LeiturasOrigem != 5 || leituras.Load() != 5 || r.Acertos != 0 {
		t.Fatalf("modo direto = %+v, esperado 5 leituras na origem", r)
	}
	if r.TaxaAcertos != nil || r.TaxaErrosLeitura != nil {
		t.Fatal("o modo direto não deve calcular taxas do cache")
	}
}

func TestExecutarComCache(t *testing.T) {
	var leituras atomic.Int64
	c := &cacheFalso{dados: map[string]string{}}
	r := executar(t, c, origemContada(&leituras), []string{"a", "b", "a", "b", "a"}, 1)
	if r.Acertos != 3 || r.Ausencias != 2 || r.LeiturasOrigem != 2 || leituras.Load() != 2 {
		t.Fatalf("com cache = %+v, esperado 3 acertos e 2 ausências", r)
	}
	verificarTaxa(t, "acertos", r.TaxaAcertos, 0.6)
	verificarTaxa(t, "erros de leitura", r.TaxaErrosLeitura, 0)
	if c.dados["a"] != "valor:a" || c.dados["b"] != "valor:b" {
		t.Fatalf("as ausências deveriam preencher o cache: %v", c.dados)
	}
}

func TestFalhaDeLeituraRecorreAOrigem(t *testing.T) {
	var leituras atomic.Int64
	c := &cacheFalso{dados: map[string]string{}, falhaLeitura: map[string]bool{"b": true}}
	r := executar(t, c, origemContada(&leituras), []string{"a", "b", "a", "b"}, 1)
	if r.Acertos != 1 || r.Ausencias != 1 || r.ErrosLeitura != 2 || r.LeiturasOrigem != 3 || r.ErrosPreenchimento != 0 {
		t.Fatalf("com falha de leitura = %+v", r)
	}
	if _, existe := c.dados["b"]; existe {
		t.Fatal("uma falha de leitura não deve tentar preencher o nó")
	}
	verificarTaxa(t, "acertos", r.TaxaAcertos, 0.5)
	verificarTaxa(t, "erros de leitura", r.TaxaErrosLeitura, 0.5)
}

func TestErrosDePreenchimentoEDaOrigem(t *testing.T) {
	var leituras atomic.Int64
	c := &cacheFalso{dados: map[string]string{}, falhaPreenchimento: true}
	r := executar(t, c, origemContada(&leituras), []string{"a", "erro-1", "a"}, 1)
	if r.Ausencias != 3 || r.ErrosPreenchimento != 2 || r.ErrosOrigem != 1 || r.LeiturasOrigem != 3 {
		t.Fatalf("com falhas de preenchimento e origem = %+v", r)
	}
}

func TestConcorrenciaMedeTodasAsChaves(t *testing.T) {
	for _, trabalhadores := range []int{1, 7, 64, 500} {
		var leituras atomic.Int64
		chaves := make([]string, 103)
		for i := range chaves {
			chaves[i] = strconv.Itoa(i)
		}
		r := executar(t, nil, origemContada(&leituras), chaves, trabalhadores)
		if r.Requisicoes != 103 || leituras.Load() != 103 {
			t.Fatalf("%d trabalhadores: %d leituras, esperado 103", trabalhadores, leituras.Load())
		}
	}
}

func TestResumirPercentisMediaEVazao(t *testing.T) {
	amostras := make([]amostra, 20)
	for i := range amostras {
		amostras[i].latencia = time.Duration(i+1) * time.Millisecond
	}
	rand.New(rand.NewSource(1)).Shuffle(len(amostras), func(i, j int) { amostras[i], amostras[j] = amostras[j], amostras[i] })
	r := resumir(amostras, 2*time.Second)
	if r.P50MS != 10 || r.P95MS != 19 || r.MediaMS != 10.5 || r.VazaoRPS != 10 {
		t.Fatalf("resumo = p50 %.2f, p95 %.2f, média %.2f, vazão %.2f; esperado 10, 19, 10,5 e 10", r.P50MS, r.P95MS, r.MediaMS, r.VazaoRPS)
	}
}

func TestExecutarValidaEntradas(t *testing.T) {
	var leituras atomic.Int64
	origem := origemContada(&leituras)
	ctx := context.Background()
	if _, erro := Executar(ctx, nil, nil, []string{"a"}, 1); erro == nil {
		t.Error("Executar aceitou origem nil")
	}
	if _, erro := Executar(ctx, nil, origem, nil, 1); erro == nil {
		t.Error("Executar aceitou uma carga vazia")
	}
	if _, erro := Executar(ctx, nil, origem, []string{"a"}, 0); erro == nil {
		t.Error("Executar aceitou concorrência zero")
	}
}

func executar(t *testing.T, c Cache, origem Origem, chaves []string, trabalhadores int) Resultado {
	t.Helper()
	r, erro := Executar(context.Background(), c, origem, chaves, trabalhadores)
	if erro != nil {
		t.Fatal(erro)
	}
	return r
}

func verificarTaxa(t *testing.T, nome string, obtida *float64, esperada float64) {
	t.Helper()
	if obtida == nil || *obtida != esperada {
		t.Fatalf("taxa de %s = %v, esperado %v", nome, obtida, esperada)
	}
}
