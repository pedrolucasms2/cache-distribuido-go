# Cache distribuído em Go

[![CI](https://github.com/pedrolucasms2/cache-distribuido-go/actions/workflows/ci.yml/badge.svg)](https://github.com/pedrolucasms2/cache-distribuido-go/actions/workflows/ci.yml)

Servidor de cache em memória distribuído entre vários nós. Cada nó guarda pares chave-valor com expiração por TTL e substituição LRU. O cliente escolhe o nó de cada chave por hashing (CRC32) e conversa com ele por HTTP. O repositório inclui um benchmark que compara o tempo de resposta com e sem cache, mede a taxa de acertos sob cargas diferentes e simula a queda de um servidor.

Trabalho final da disciplina, avaliado pelo Prof. Dr. Diego Nunes Molinos.

**Equipe:** Felype Henrique Hilário de Araujo, Iago Ferreira Germano, Leonardo Saraiva, Matheus Filipe Barcelos Balbino, Pedro Guagneli Furlan e Pedro Lucas Miranda Souza.

📄 **[Relatório técnico (PDF, formato IEEE)](docs/relatorio/relatorio.pdf)**: fundamentação, arquitetura, experimentos e discussão em 6 páginas. O código LaTeX está em [`docs/relatorio/`](docs/relatorio/) e abre direto no Overleaf.

📘 **[Documentação técnica](docs/documentacao-tecnica.md)**: versão estendida do relatório, com todos os detalhes de implementação e medição.

## Requisitos atendidos

| Requisito | Como foi implementado | Onde verificar |
|---|---|---|
| Operações GET, PUT e DELETE | Rotas `GET`, `PUT` e `DELETE` em `/cache/{chave}` | [`cachehttp/handler.go`](internal/adapters/cachehttp/handler.go), `TestContratoHTTP` |
| Pelo menos dois servidores | Processos `cached` independentes (portas 8081 e 8082, ou contêineres `no-a` e `no-b`) | [`cmd/cached`](cmd/cached/main.go), `TestDoisNosEFalha` |
| Distribuição por hashing | `CRC32(chave) mod N` escolhe o nó na lista ordenada | [`cluster/client.go`](internal/cluster/client.go), `TestDistribuicaoEquilibrada` |
| Expiração (TTL) | Prazo por entrada, verificado a cada leitura | [`cache/cache.go`](internal/cache/cache.go), `TestExpiracaoESobrescrita`, `Example_ttl` |
| Substituição LRU | Mapa + lista duplamente encadeada, remoção da cauda em O(1) | [`cache/cache.go`](internal/cache/cache.go), `TestRemocaoLRUEExclusao`, `Example_lru` |
| Acesso pela rede | HTTP/1.1 com a biblioteca padrão; cliente com prazo por operação | [`nodehttp/transport.go`](internal/adapters/nodehttp/transport.go) |
| Tempo com e sem cache | `cachebench` mede a mesma carga lendo direto da origem e via cache | [Relatório, V-A](docs/relatorio/relatorio.pdf) · [detalhes](docs/documentacao-tecnica.md#61-tempo-de-resposta-com-e-sem-cache) |
| Taxa de acertos sob cargas diferentes | Concorrência de 1 a 64; 50 a 1.600 chaves; carga uniforme e Zipf | [Relatório, V-B](docs/relatorio/relatorio.pdf) · [detalhes](docs/documentacao-tecnica.md#62-taxa-de-acertos-com-capacidade-limitada) |
| Falha de um servidor | O nó B é encerrado e reiniciado durante a carga | [Relatório, V-C](docs/relatorio/relatorio.pdf) · [detalhes](docs/documentacao-tecnica.md#63-queda-e-recuperação-de-um-servidor) |

## Arquitetura

```mermaid
flowchart LR
    subgraph cliente["Processo cliente (cachectl / cachebench)"]
        R["cluster.Cliente<br/>CRC32(chave) mod N"] --> T["nodehttp<br/>transporte HTTP"]
    end
    T -- "chaves com resto 0" --> A
    T -- "chaves com resto 1" --> B
    subgraph A["Nó A · 127.0.0.1:8081"]
        HA["cachehttp"] --> CA["cache.Cache<br/>mapa + lista LRU + TTL"]
    end
    subgraph B["Nó B · 127.0.0.1:8082"]
        HB["cachehttp"] --> CB["cache.Cache<br/>mapa + lista LRU + TTL"]
    end
```

Os nós não se comunicam entre si: cada chave tem um único dono, e o cliente decide qual é. É o mesmo modelo dos clientes do Memcached. Detalhes na [documentação técnica](docs/documentacao-tecnica.md#4-arquitetura-e-implementação).

## Como executar

### Opção 1: tudo com um comando (Go 1.22+)

```sh
./scripts/demo.sh
```

O script compila o projeto, sobe dois nós locais e executa as quatro etapas da demonstração: operações e TTL, com e sem cache, capacidade e LRU, e queda de um nó. Leva cerca de 1 minuto. A saída completa e os CSVs ficam em `resultados/`. A execução usada no relatório está em [`docs/resultados/`](docs/resultados/).

### Opção 2: Docker, sem instalar Go

```sh
docker compose up -d --build                       # sobe os nós A (8081) e B (8082)
docker compose run --rm cachectl put cidade Goiania
docker compose run --rm cachectl get cidade
docker compose run --rm cachectl no cidade         # mostra o nó responsável pela chave
docker compose run --rm cachebench -concorrencia 16
docker compose stop no-b                           # simula a queda do nó B
docker compose run --rm --no-deps cachectl estatisticas
docker compose start no-b
docker compose down
```

A demonstração completa também roda em um contêiner: `docker compose run --rm demo`.

### Opção 3: passo a passo

```sh
make testes        # gofmt, go vet e go test -race
make compilar      # gera bin/cached, bin/cachectl e bin/cachebench
```

Suba os nós em dois terminais:

```sh
./bin/cached -endereco 127.0.0.1:8081 -capacidade 1000
./bin/cached -endereco 127.0.0.1:8082 -capacidade 1000
```

Em um terceiro terminal:

```sh
./bin/cachectl -ttl 60 put exemplo valor   # grava com TTL de 60 s
./bin/cachectl get exemplo                 # imprime "valor"
./bin/cachectl no exemplo                  # nó responsável pela chave
./bin/cachectl delete exemplo
./bin/cachectl estatisticas                # acertos, ausências, expirações e remoções LRU por nó
./bin/cachebench -concorrencia 16          # compara leitura direta e com cache
```

O `cachectl` termina com código 0 em caso de sucesso, 2 quando a chave está ausente e 1 em caso de erro, por exemplo um nó fora do ar.

## API HTTP de cada nó

| Método | Rota | Corpo | Respostas |
|---|---|---|---|
| `GET` | `/cache/{chave}` | — | `200` com o valor; `404` se ausente ou expirada |
| `PUT` | `/cache/{chave}?ttl=SEGUNDOS` | valor (até 1 MiB) | `204`; `400` para TTL inválido; `413` para valor grande |
| `DELETE` | `/cache/{chave}` | — | `204`, mesmo se a chave não existir |
| `GET` | `/estatisticas` | — | `200` com JSON: itens, capacidade, acertos, ausências, expirações, remoções LRU |

A chave aceita de 1 a 128 caracteres `[A-Za-z0-9_-]`; outras chaves recebem `400`. `ttl=0` ou ausente significa sem expiração. Métodos não listados recebem `405`.

```sh
curl -X PUT --data 'ola' 'http://127.0.0.1:8081/cache/saudacao?ttl=30'
curl http://127.0.0.1:8081/cache/saudacao
curl http://127.0.0.1:8081/estatisticas
# {"itens":1,"capacidade":1000,"acertos":1,"ausencias":0,"expiracoes":0,"remocoes_lru":0}
```

O `curl` fala com um nó específico. O `cachectl` e o `cachebench` aplicam o hashing e escolhem o nó sozinhos.

## Benchmark

O `cachebench` sorteia uma sequência de chaves com semente fixa e a lê de duas formas sobre a mesma origem simulada, que leva 5 ms por leitura:

- **direto**: toda leitura vai à origem;
- **cache** (*cache-aside*): consulta o nó responsável; em caso de ausência, lê a origem e grava no cache.

| Opção | Padrão | Descrição |
|---|---|---|
| `-modo` | `ambos` | `ambos`, `direto` ou `cache` |
| `-requisicoes` | `200` | leituras por modo |
| `-chaves` | `20` | chaves distintas possíveis |
| `-distribuicao` | `uniforme` | `uniforme` ou `zipf` (peso da chave k proporcional a (k+1)^-1,1) |
| `-concorrencia` | `1` | tarefas simultâneas |
| `-atraso-origem` | `5ms` | latência simulada da origem |
| `-csv` | — | acrescenta os resultados a um arquivo CSV |

Para gerar as figuras a partir dos CSVs da execução de referência, rode `make graficos`; para usar uma execução nova, `make graficos RESULTADOS=resultados`. É preciso Python com matplotlib. O PDF do relatório é compilado com `make relatorio` (requer pdfLaTeX com a classe IEEEtran) ou enviando a pasta `docs/relatorio/` ao Overleaf.

## Principais resultados

Medidos em um Apple M5 com macOS e Go 1.27; os detalhes estão no [relatório](docs/relatorio/relatorio.pdf) (seção V) e na [documentação técnica](docs/documentacao-tecnica.md#6-resultados-e-discussão).

- **Com cache, a latência média caiu 14,8 vezes** com 1 tarefa (5,62 ms → 0,38 ms) e 4,8 vezes com 64 tarefas, com taxa de acertos entre 95% e 89,8%.
- **Com capacidade limitada, a taxa de acertos segue C/K na carga uniforme** (48,6% com 400 chaves para 200 vagas). **Na carga Zipf, o LRU mantém as chaves quentes:** 70,5% de acertos com 1.600 chaves.
- **Com o nó B fora do ar, 50,6% das leituras falharam no cache e recorreram à origem.** As chaves do nó A continuaram com 100% de acertos. Ao voltar, B recomeçou vazio e se repovoou em uma rodada.

![Latência e vazão com e sem cache](docs/img/concorrencia.svg)

## Testes

```sh
go test -race -cover ./...
```

São 27 testes e exemplos executáveis, com 93,8% de cobertura dos pacotes em `internal/`. Eles cobrem LRU, TTL, estatísticas, contrato HTTP, roteamento e equilíbrio do hashing, falha de nó, prazo de rede, reutilização de conexões e as métricas do benchmark. A CI ([`.github/workflows/ci.yml`](.github/workflows/ci.yml)) roda os testes com Go 1.22 e com a versão estável mais recente e executa a demonstração completa a cada push.

## Estrutura

```
cmd/
  cached/       servidor de um nó
  cachectl/     cliente de linha de comando
  cachebench/   benchmark com e sem cache
internal/
  cache/        cache em memória com TTL, LRU e estatísticas
  cluster/      roteamento das chaves por hashing
  adapters/
    cachehttp/  servidor HTTP do nó
    nodehttp/   transporte HTTP do cliente
  benchmark/    medição de latência, vazão e taxa de acertos
scripts/
  demo.sh       demonstração completa
  graficos.py   figuras (SVG para a documentação, PDF para o relatório)
docs/
  relatorio/    relatório no formato IEEE: relatorio.tex, figuras/ e o PDF
  documentacao-tecnica.md   versão estendida do relatório
  resultados/   saída e CSVs da execução de referência
  img/          figuras da documentação
Dockerfile, compose.yaml   execução sem Go instalado
Makefile                   atalhos: testes, cobertura, compilar, demo, graficos, relatorio
```
