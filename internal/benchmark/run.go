// O pacote benchmark mede leituras diretas e com cache sobre a mesma origem.
package benchmark

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/pedrolucasms2/cache-distribuido-go/internal/cache"
)

// Cache define as operações de leitura e preenchimento usadas na medição.
type Cache interface {
	Get(context.Context, string) (string, error)
	Put(context.Context, string, string, int64) error
}

// Origem lê o valor de uma chave na fonte de dados.
type Origem func(context.Context, string) (string, error)

// Resultado resume a carga medida. As taxas são frações entre zero e um.
type Resultado struct {
	Requisicoes        int
	P50MS              float64
	P95MS              float64
	Acertos            int
	Ausencias          int
	ErrosLeitura       int
	ErrosPreenchimento int
	LeiturasOrigem     int
	ErrosOrigem        int
	TaxaAcertos        *float64
	TaxaErrosLeitura   *float64
}

type amostra struct {
	latencia                                     time.Duration
	acerto, ausencia, erroLeitura                bool
	erroPreenchimento, leituraOrigem, erroOrigem bool
}

// Executar mede uma lista fixa de chaves. Um cache nil consulta a origem diretamente.
func Executar(ctx context.Context, cliente Cache, origem Origem, chaves []string, trabalhadores int) (Resultado, error) {
	if origem == nil || len(chaves) == 0 || trabalhadores <= 0 {
		return Resultado{}, errors.New("a medição exige origem, chaves e concorrência positiva")
	}
	amostras := make([]amostra, len(chaves))
	trabalhadores = min(trabalhadores, len(chaves))
	lote, extra := len(chaves)/trabalhadores, len(chaves)%trabalhadores
	var wg sync.WaitGroup
	wg.Add(trabalhadores)
	for i := 0; i < trabalhadores; i++ {
		inicio := i*lote + min(i, extra)
		fim := (i+1)*lote + min(i+1, extra)
		go medirLote(ctx, cliente, origem, chaves[inicio:fim], amostras[inicio:fim], &wg)
	}
	wg.Wait()
	return resumir(amostras), ctx.Err()
}

func medirLote(ctx context.Context, cliente Cache, origem Origem, chaves []string, amostras []amostra, wg *sync.WaitGroup) {
	defer wg.Done()
	for i, chave := range chaves {
		amostras[i] = medir(ctx, cliente, origem, chave)
	}
}

func medir(ctx context.Context, cliente Cache, origem Origem, chave string) (s amostra) {
	inicio := time.Now()
	defer func() { s.latencia = time.Since(inicio) }()
	if cliente != nil {
		_, erro := cliente.Get(ctx, chave)
		s.acerto, s.ausencia = erro == nil, errors.Is(erro, cache.ErrChaveAusente)
		s.erroLeitura = !s.acerto && !s.ausencia
	}
	if s.acerto {
		return s
	}
	valor, erro := origem(ctx, chave)
	s.leituraOrigem, s.erroOrigem = true, erro != nil
	s.erroPreenchimento = s.ausencia && erro == nil && cliente.Put(ctx, chave, valor, 0) != nil
	return s
}

func resumir(amostras []amostra) Resultado {
	resultado := Resultado{Requisicoes: len(amostras)}
	latencias := make([]time.Duration, len(amostras))
	for i, s := range amostras {
		latencias[i] = s.latencia
		resultado.Acertos += contar(s.acerto)
		resultado.Ausencias += contar(s.ausencia)
		resultado.ErrosLeitura += contar(s.erroLeitura)
		resultado.ErrosPreenchimento += contar(s.erroPreenchimento)
		resultado.LeiturasOrigem += contar(s.leituraOrigem)
		resultado.ErrosOrigem += contar(s.erroOrigem)
	}
	slices.Sort(latencias)
	n := len(latencias)
	resultado.P50MS = float64(latencias[(n-1)/2]) / float64(time.Millisecond)
	resultado.P95MS = float64(latencias[n-n/20-1]) / float64(time.Millisecond)
	respostas := resultado.Acertos + resultado.Ausencias
	resultado.TaxaAcertos = taxa(resultado.Acertos, respostas)
	resultado.TaxaErrosLeitura = taxa(resultado.ErrosLeitura, respostas+resultado.ErrosLeitura)
	return resultado
}

func contar(valor bool) int {
	if valor {
		return 1
	}
	return 0
}

func taxa(numerador, denominador int) *float64 {
	if denominador == 0 {
		return nil
	}
	valor := float64(numerador) / float64(denominador)
	return &valor
}
