# Cache distribuído em Go

## Arquitetura

```mermaid
flowchart LR
    C[Cliente] --> H[CRC32 da chave]
    H -->|resto 0| A[Nó A]
    H -->|resto 1| B[Nó B]
```

O cliente consulta uma lista ordenada de endereços. O resto da divisão do CRC32 pelo número de nós identifica o destino de `GET`, `PUT` e `DELETE`. Cada nó guarda suas próprias chaves em memória. O adaptador HTTP traduz resultados em status e o cliente preserva o endereço e a causa nos erros de operação.

Cada cache limita a quantidade de entradas. O mapa indexa as chaves e a lista duplamente encadeada registra a recência. Um `GET` válido ou `PUT` move o item para o início da lista. Ao atingir a capacidade, uma nova chave força a remoção da cauda. A consulta de uma entrada expirada remove a entrada e retorna ausência. Um mutex protege as alterações coordenadas nas duas estruturas.

## Método do experimento

Os dois nós locais podem ser iniciados com os comandos do [README](../README.md). O benchmark usa um catálogo determinístico em processo, com atraso configurado de 5 ms por leitura. No modo direto, cada consulta lê o catálogo. No modo com cache, o cliente consulta o nó e, em caso de ausência, lê o catálogo e preenche a chave. O cronômetro cobre o caminho inteiro, incluindo o preenchimento síncrono.

Cada nível de concorrência usa 200 leituras, 20 chaves possíveis, semente 42 e um prefixo novo para começar sem chaves daquele cenário no cache. Cada par de modos usa a mesma lista de chaves e a mesma concorrência. A ordem observada de conclusão pode variar entre tarefas concorrentes. A taxa de acertos é calculada sobre acertos e ausências. A taxa de erros de leitura usa todas as tentativas de ler o cache como denominador.

## Resultados

Medições de uma execução em macOS ARM64 com Go 1.26. Os tempos absolutos variam com a máquina e com o escalonamento das tarefas concorrentes.

| Concorrência | Modo | p50 (ms) | p95 (ms) | Acertos | Leituras na origem |
|---|---|---|---|---|---|
| 1 | Direto | 5,68 | 5,75 | — | 200 |
| 1 | Com cache | 0,16 | 6,42 | 90% | 20 |
| 16 | Direto | 5,65 | 5,69 | — | 200 |
| 16 | Com cache | 0,60 | 9,03 | 83,5% | 33 |

O cache reduziu a mediana e as leituras na origem nas duas cargas. O p95 aumentou nas duas cargas. Em uma consulta sem acerto, o tempo inclui a consulta ao cache, a leitura da origem e o preenchimento. Sob concorrência, duas consultas à mesma chave podem receber uma resposta de ausência antes do primeiro preenchimento.

### Queda e recuperação do nó B

1. Com os dois nós ativos, execute duas vezes `./bin/cachebench -modo cache -prefixo chave -chaves 8 -requisicoes 80`. A primeira execução preenche o cache e a segunda mede o cenário saudável.
2. Encerre o nó B com `Ctrl+C`. Execute `./bin/cachectl get chave-0` e `./bin/cachectl get chave-4`. A primeira consulta retorna o valor e a segunda informa a falha de conexão. Repita o benchmark com os mesmos argumentos.
3. Reinicie o nó B com `./bin/cached -endereco 127.0.0.1:8082`. Consulte `chave-4` novamente para observar a ausência e repita o benchmark para medir o repovoamento.

Cada estado usa 80 leituras sobre a mesma sequência. O primeiro começa aquecido. No último, o nó A conserva suas chaves e B recomeça vazio.

| Estado | Acertos | Ausências | Erros de leitura | Leituras na origem | p95 (ms) |
|---|---|---|---|---|---|
| Dois nós ativos | 80 | 0 | 0 | 0 | 0,17 |
| B fora do ar | 41 | 0 | 39 | 39 | 6,12 |
| B reiniciado | 76 | 4 | 0 | 4 | 0,68 |

Durante a queda, 39 das 80 consultas ao cache falharam e puderam recorrer ao catálogo. A taxa de acertos entre as respostas do cache ficou em 100% porque as 41 respostas vieram do nó ativo. A taxa de erros de 48,75% mostra o impacto sobre todas as tentativas. Após o reinício, as chaves de B voltaram a ser preenchidas à medida que foram solicitadas.
