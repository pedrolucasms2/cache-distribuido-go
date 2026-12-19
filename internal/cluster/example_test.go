package cluster_test

import (
	"context"
	"fmt"

	"github.com/pedrolucasms2/cache-distribuido-go/internal/cluster"
)

// transporteNulo atende qualquer operação sem guardar dados.
type transporteNulo struct{}

func (transporteNulo) Get(context.Context, string, string) (string, error)      { return "", nil }
func (transporteNulo) Put(context.Context, string, string, string, int64) error { return nil }
func (transporteNulo) Delete(context.Context, string, string) error             { return nil }

// O resto da divisão do CRC32 da chave pelo número de nós escolhe o destino.
func ExampleCliente_NoResponsavel() {
	cliente, _ := cluster.Novo([]string{"http://127.0.0.1:8081", "http://127.0.0.1:8082"}, transporteNulo{})
	for _, chave := range []string{"chave-0", "chave-4", "usuario-42"} {
		fmt.Println(chave, "->", cliente.NoResponsavel(chave))
	}
	// Output:
	// chave-0 -> http://127.0.0.1:8081
	// chave-4 -> http://127.0.0.1:8082
	// usuario-42 -> http://127.0.0.1:8081
}
