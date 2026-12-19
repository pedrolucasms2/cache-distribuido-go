package cache

import (
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestRemocaoLRUEExclusao(t *testing.T) {
	c := novoCacheDeTeste(t, 2)
	gravar(t, c, "A", "a", 0)
	gravar(t, c, "B", "b", 0)
	verificarValor(t, c, "A", "a")
	gravar(t, c, "C", "c", 0)
	verificarAusencia(t, c, "B")
	verificarValor(t, c, "A", "a")
	verificarValor(t, c, "C", "c")
	c.Delete("C")
	c.Delete("C")
	gravar(t, c, "D", "d", 0)
	verificarAusencia(t, c, "C")
	verificarValor(t, c, "A", "a")
	verificarValor(t, c, "D", "d")
}

func TestExpiracaoESobrescrita(t *testing.T) {
	c := novoCacheDeTeste(t, 2)
	agora := time.Unix(0, 0)
	c.agora = func() time.Time { return agora }
	gravar(t, c, "A", "a", time.Second)
	gravar(t, c, "B", "antigo", time.Second)
	agora = agora.Add(time.Second - time.Nanosecond)
	verificarValor(t, c, "A", "a")
	gravar(t, c, "B", "novo", 0)
	agora = agora.Add(time.Nanosecond)
	verificarAusencia(t, c, "A")
	verificarValor(t, c, "B", "novo")
	gravar(t, c, "B", "novo", time.Second)
	agora = agora.Add(time.Second)
	verificarAusencia(t, c, "B")
}

func TestEntradasInvalidas(t *testing.T) {
	if _, erro := Novo(0); !errors.Is(erro, ErrCapacidadeInvalida) {
		t.Fatalf("Novo(0) = %v, esperado %v", erro, ErrCapacidadeInvalida)
	}
	c := novoCacheDeTeste(t, 1)
	gravar(t, c, "A", "a", 0)
	if erro := c.Put("A", "alterado", -time.Second); !errors.Is(erro, ErrTTLInvalido) {
		t.Fatalf("Put com TTL negativo = %v, esperado %v", erro, ErrTTLInvalido)
	}
	verificarValor(t, c, "A", "a")
}

func TestEstatisticas(t *testing.T) {
	c := novoCacheDeTeste(t, 2)
	agora := time.Unix(0, 0)
	c.agora = func() time.Time { return agora }
	gravar(t, c, "A", "a", time.Second)
	gravar(t, c, "B", "b", 0)
	verificarValor(t, c, "B", "b")
	verificarAusencia(t, c, "X")
	agora = agora.Add(time.Second)
	verificarAusencia(t, c, "A")
	gravar(t, c, "C", "c", 0)
	gravar(t, c, "D", "d", 0)
	esperado := Estatisticas{Itens: 2, Capacidade: 2, Acertos: 1, Ausencias: 2, Expiracoes: 1, RemocoesLRU: 1}
	if obtido := c.Estatisticas(); obtido != esperado {
		t.Fatalf("Estatisticas() = %+v, esperado %+v", obtido, esperado)
	}
}

func TestUsoConcorrente(t *testing.T) {
	const trabalhadores = 32
	c := novoCacheDeTeste(t, trabalhadores)
	var wg sync.WaitGroup
	trabalhar := func(chave string) {
		defer wg.Done()
		gravar(t, c, chave, chave, 0)
		verificarValor(t, c, chave, chave)
		c.Delete(chave)
		verificarAusencia(t, c, chave)
	}
	for i := 0; i < trabalhadores; i++ {
		wg.Add(1)
		go trabalhar(strconv.Itoa(i))
	}
	wg.Wait()
}

func novoCacheDeTeste(t *testing.T, capacidade int) *Cache {
	t.Helper()
	c, erro := Novo(capacidade)
	if erro != nil {
		t.Fatal(erro)
	}
	return c
}

func gravar(t *testing.T, c *Cache, chave, valor string, ttl time.Duration) {
	t.Helper()
	if erro := c.Put(chave, valor, ttl); erro != nil {
		t.Errorf("Put(%q): %v", chave, erro)
	}
}

func verificarValor(t *testing.T, c *Cache, chave, esperado string) {
	t.Helper()
	if obtido, erro := c.Get(chave); erro != nil || obtido != esperado {
		t.Errorf("Get(%q) = %q, %v, esperado %q, nil", chave, obtido, erro, esperado)
	}
}

func verificarAusencia(t *testing.T, c *Cache, chave string) {
	t.Helper()
	if _, erro := c.Get(chave); !errors.Is(erro, ErrChaveAusente) {
		t.Errorf("Get(%q): %v, esperado %v", chave, erro, ErrChaveAusente)
	}
}
