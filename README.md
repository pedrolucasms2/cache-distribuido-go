# Cache distribuído em Go

O cliente usa o hash da chave para escolher o servidor. Cada servidor mantém um cache em memória com expiração por TTL e substituição por LRU.

## Estrutura

| Pasta | Responsabilidade |
|---|---|
| `cmd/cached` | Ler a configuração, montar as dependências e executar um nó de cache. Duas portas permitem subir duas instâncias do mesmo binário. |
| `cmd/cachectl` | Executar uma operação de cada vez a partir do terminal, usando o cliente distribuído. |
| `cmd/cachebench` | Configurar o cenário, disparar o experimento e emitir os resultados. |
| `internal/cache` | Implementar `Get`, `Put`, `Delete`, expiração, capacidade e LRU de um nó. O pacote possui o mapa, a lista e a sincronização necessária para mantê-los consistentes. |
| `internal/cluster` | Selecionar o nó pelo hash da chave. Encaminhar a operação por meio de um contrato definido no próprio pacote, com a falha de comunicação propagada ao chamador. |
| `internal/adapters/cachehttp` | Receber `GET`, `PUT` e `DELETE` por HTTP, validar a entrada do protocolo e traduzir os resultados do núcleo em respostas HTTP. |
| `internal/adapters/nodehttp` | Implementar o contrato do cliente distribuído usando HTTP, com propagação de `context.Context`, prazo para a requisição e interpretação do status e do corpo. |
| `internal/benchmark` | Executar cargas reproduzíveis e calcular latência, taxa de acertos e taxa de erros. A fonte de dados deve ser a mesma nos cenários com e sem cache. |
| `docs` | Guardar o relatório, as instruções da demonstração e os resultados que o grupo decidir versionar. |

## Fronteiras da arquitetura

`cached` conecta o adaptador HTTP de entrada ao núcleo `cache`. No cliente, `cachectl` conecta `cluster` ao adaptador HTTP de saída. A dependência entre os pacotes aponta para os contratos internos. Os comandos montam tipos concretos, e o pacote que consome um contrato define a interface mínima que usa.

O cache em memória faz parte do núcleo porque TTL, LRU e capacidade precisam ser aplicados à mesma estrutura. Uma leitura bem-sucedida altera a ordem do LRU. Mapa, lista e expiração são atualizados sob a mesma proteção, e o bloqueio é liberado antes de escrever a resposta HTTP. A política de rede fica nos adaptadores. Durante a demonstração de falha, a lista de nós permanece na mesma ordem para preservar o mapeamento das chaves.

## Convenções de Go

### Pacotes e APIs

- Dê a cada pacote uma responsabilidade que caiba em uma frase. Use nomes curtos em minúsculas e específicos da função. Coloque a regra de expiração em `cache`, o destino da chave em `cluster` e os detalhes HTTP nos adaptadores. Evite pacotes genéricos como `utils`.
- Mantenha a API pequena. Prefira nomes que façam sentido junto ao pacote, como `cache.New`, e deixe campos e funções auxiliares privados. Comente declarações exportadas com o nome da declaração seguido do contrato que o chamador precisa conhecer.
- Retorne tipos concretos de construtores. Defina interfaces pequenas no pacote consumidor quando houver uma fronteira concreta, como a comunicação de `cluster` com um nó. Use um construtor para validar invariantes, como capacidade positiva e lista de nós configurada.
- Mantenha os `main` focados em configuração e composição. Cada comando executa uma tarefa. Resultados vão para `stdout`, diagnósticos para `stderr` e falhas retornam um código de saída diferente de zero.

### Fluxo e erros

- Trate erros onde aparecem e use retornos antecipados para manter o caminho de sucesso legível. Devolva erros esperados ao chamador e traduza-os na borda para status HTTP ou código de saída. Preserve a distinção entre *cache miss*, entrada inválida e falha de comunicação.
- Use um erro sentinela, como `ErrNotFound`, quando o chamador só precisa identificar a condição com `errors.Is`. Use um tipo de erro quando ele precisar de campos como operação e endereço do nó, consultáveis com `errors.As`. Use `%w` ou implemente `Unwrap` quando a causa fizer parte do contrato do pacote.

### Concorrência e desempenho

- Proteja mapa e lista LRU com o mesmo `sync.Mutex`, inclusive durante um `Get` que atualiza a recência. Limite o bloqueio à operação em memória. Faça I/O e logging fora da seção crítica.
- Passe `ctx context.Context` como primeiro argumento nas operações de rede e propague cancelamento até o HTTP. Use canais quando houver trabalho a distribuir ou resultados a coletar, como no benchmark. Toda goroutine criada pelo projeto precisa de uma condição de saída clara.
- Comece com a biblioteca padrão e meça antes de otimizar. Compare mudanças com a mesma carga e acompanhe p50, p95, acertos e erros. Preserve as garantias de TTL e LRU ao alterar o caminho de leitura.

### Revisão de mudanças

- Formate com `go fmt ./...` e revise o diff para manter a mudança focada. Com código Go presente, use `go vet ./...` e `go test ./...` antes de integrar a mudança.
- Escreva testes `_test.go` junto ao pacote que possui o comportamento. Use relógio controlável para TTL, `httptest` para os adaptadores e cargas com semente fixa para o benchmark. Exercite acessos concorrentes com `go test -race ./...`.
