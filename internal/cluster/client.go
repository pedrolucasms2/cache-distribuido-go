// O pacote cluster encaminha cada chave ao nó correspondente em uma lista ordenada.
package cluster

import (
	"context"
	"errors"
	"fmt"
	"hash/crc32"

	"github.com/pedrolucasms2/cache-distribuido-go/internal/cache"
)

// Transporte executa uma operação no nó selecionado.
type Transporte interface {
	Get(ctx context.Context, no, chave string) (string, error)
	Put(ctx context.Context, no, chave, valor string, ttlSegundos int64) error
	Delete(ctx context.Context, no, chave string) error
}

// ErroNo informa a operação, o nó e a causa da falha.
type ErroNo struct {
	Operacao, No string
	Causa        error
}

func (e *ErroNo) Error() string {
	return fmt.Sprintf("falha em %s no nó %s: %v", e.Operacao, e.No, e.Causa)
}
func (e *ErroNo) Unwrap() error { return e.Causa }

// Cliente se comunica com o nó responsável por cada chave.
type Cliente struct {
	nos        []string
	transporte Transporte
}

// Novo cria um cliente com uma cópia da lista ordenada de nós.
func Novo(nos []string, transporte Transporte) (*Cliente, error) {
	if len(nos) == 0 || transporte == nil {
		return nil, errors.New("cluster: informe os nós e o transporte")
	}
	vistos := make(map[string]bool, len(nos))
	for _, no := range nos {
		vistos[no] = true
	}
	if len(vistos) != len(nos) || vistos[""] {
		return nil, errors.New("cluster: os endereços dos nós devem ser preenchidos e únicos")
	}
	return &Cliente{nos: append([]string(nil), nos...), transporte: transporte}, nil
}

// Get consulta o valor no nó responsável pela chave.
func (c *Cliente) Get(ctx context.Context, chave string) (string, error) {
	no := c.no(chave)
	valor, erro := c.transporte.Get(ctx, no, chave)
	if erro != nil && !errors.Is(erro, cache.ErrChaveAusente) {
		return "", &ErroNo{Operacao: "get", No: no, Causa: erro}
	}
	return valor, erro
}

// Put grava o valor no nó responsável pela chave.
func (c *Cliente) Put(ctx context.Context, chave, valor string, ttlSegundos int64) error {
	no := c.no(chave)
	if erro := c.transporte.Put(ctx, no, chave, valor, ttlSegundos); erro != nil {
		return &ErroNo{Operacao: "put", No: no, Causa: erro}
	}
	return nil
}

// Delete exclui o valor do nó responsável pela chave.
func (c *Cliente) Delete(ctx context.Context, chave string) error {
	no := c.no(chave)
	if erro := c.transporte.Delete(ctx, no, chave); erro != nil {
		return &ErroNo{Operacao: "delete", No: no, Causa: erro}
	}
	return nil
}

// NoResponsavel informa o endereço do nó que guarda a chave.
func (c *Cliente) NoResponsavel(chave string) string { return c.no(chave) }

// Nos devolve uma cópia da lista ordenada de nós.
func (c *Cliente) Nos() []string { return append([]string(nil), c.nos...) }

func (c *Cliente) no(chave string) string {
	return c.nos[uint64(crc32.ChecksumIEEE([]byte(chave)))%uint64(len(c.nos))]
}
