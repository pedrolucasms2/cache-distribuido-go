// O pacote cache implementa um cache em memória com TTL e LRU.
package cache

import (
	"container/list"
	"errors"
	"sync"
	"time"
)

// Erros retornados pelas operações do cache.
var (
	ErrChaveAusente       = errors.New("cache: chave ausente")
	ErrCapacidadeInvalida = errors.New("cache: a capacidade deve ser positiva")
	ErrTTLInvalido        = errors.New("cache: o TTL deve ser maior ou igual a zero")
)

type entrada struct {
	chave, valor string
	expiraEm     time.Time
}

// Cache guarda entradas em memória e permite acesso concorrente após a criação com Novo.
type Cache struct {
	mu         sync.Mutex
	capacidade int
	entradas   map[string]*list.Element
	ordem      list.List
	agora      func() time.Time
}

// Novo cria um cache com a capacidade indicada.
func Novo(capacidade int) (*Cache, error) {
	if capacidade <= 0 {
		return nil, ErrCapacidadeInvalida
	}
	return &Cache{capacidade: capacidade, entradas: make(map[string]*list.Element), agora: time.Now}, nil
}

// Get devolve o valor e atualiza a recência. Chaves expiradas são tratadas como ausentes.
func (c *Cache) Get(chave string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	elemento := c.entradas[chave]
	if elemento == nil {
		return "", ErrChaveAusente
	}
	item := elemento.Value.(entrada)
	if !item.expiraEm.IsZero() && !c.agora().Before(item.expiraEm) {
		c.remover(elemento)
		return "", ErrChaveAusente
	}
	c.ordem.MoveToFront(elemento)
	return item.valor, nil
}

// Put grava o valor e substitui o TTL anterior. Zero indica validade sem prazo.
func (c *Cache) Put(chave, valor string, ttl time.Duration) error {
	if ttl < 0 {
		return ErrTTLInvalido
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	item := entrada{chave: chave, valor: valor}
	if ttl > 0 {
		item.expiraEm = c.agora().Add(ttl)
	}
	if elemento := c.entradas[chave]; elemento != nil {
		elemento.Value = item
		c.ordem.MoveToFront(elemento)
		return nil
	}
	c.entradas[chave] = c.ordem.PushFront(item)
	if len(c.entradas) > c.capacidade {
		c.remover(c.ordem.Back())
	}
	return nil
}

// Delete exclui a chave se ela existir.
func (c *Cache) Delete(chave string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if elemento := c.entradas[chave]; elemento != nil {
		c.remover(elemento)
	}
}

func (c *Cache) remover(elemento *list.Element) {
	delete(c.entradas, elemento.Value.(entrada).chave)
	c.ordem.Remove(elemento)
}
