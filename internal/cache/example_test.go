package cache_test

import (
	"fmt"
	"time"

	"github.com/pedrolucasms2/cache-distribuido-go/internal/cache"
)

// A leitura de A a torna a chave mais recente, então a gravação de C remove B.
func Example_lru() {
	c, _ := cache.Novo(2)
	_ = c.Put("A", "1", 0)
	_ = c.Put("B", "2", 0)
	_, _ = c.Get("A")
	_ = c.Put("C", "3", 0)

	for _, chave := range []string{"A", "B", "C"} {
		valor, erro := c.Get(chave)
		fmt.Printf("%s: %q %v\n", chave, valor, erro)
	}
	fmt.Printf("%+v\n", c.Estatisticas())
	// Output:
	// A: "1" <nil>
	// B: "" cache: chave ausente
	// C: "3" <nil>
	// {Itens:2 Capacidade:2 Acertos:3 Ausencias:1 Expiracoes:0 RemocoesLRU:1}
}

// Uma entrada gravada com TTL deixa de ser servida quando o prazo termina.
func Example_ttl() {
	c, _ := cache.Novo(10)
	_ = c.Put("sessao", "ativa", 50*time.Millisecond)
	antes, _ := c.Get("sessao")
	time.Sleep(60 * time.Millisecond)
	_, depois := c.Get("sessao")

	fmt.Println(antes)
	fmt.Println(depois)
	fmt.Println(c.Estatisticas().Expiracoes)
	// Output:
	// ativa
	// cache: chave ausente
	// 1
}
