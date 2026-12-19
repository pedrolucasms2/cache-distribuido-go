# Servidor de Cache Distribuído

**Documentação técnica do trabalho final**

> Esta é a versão estendida do relatório, com todos os detalhes de implementação e medição. O relatório entregue, no formato IEEE, está em [`relatorio/relatorio.pdf`](relatorio/relatorio.pdf).

**Professor avaliador:** Prof. Dr. Diego Nunes Molinos

**Equipe:**

- Felype Henrique Hilário de Araujo
- Iago Ferreira Germano
- Leonardo Saraiva
- Matheus Filipe Barcelos Balbino
- Pedro Guagneli Furlan
- Pedro Lucas Miranda Souza

**Repositório:** <https://github.com/pedrolucasms2/cache-distribuido-go>

Dezembro de 2026

---

## Resumo

Este trabalho apresenta um sistema de cache distribuído escrito em Go. O sistema armazena pares chave-valor em memória em dois ou mais servidores e reduz o tempo de acesso a uma fonte de dados lenta. Cada servidor (nó) atende `GET`, `PUT` e `DELETE` por HTTP, expira entradas pelo TTL (*time to live*) e, quando atinge a capacidade, remove a entrada usada há mais tempo (LRU, *least recently used*). O cliente distribui as chaves entre os nós calculando `CRC32(chave) mod N`. Três experimentos avaliaram o sistema com uma origem simulada de 5 ms por leitura.

- **Com cache, a latência média caiu de 5,62 ms para 0,38 ms (14,8 vezes)** com uma tarefa. Com 64 tarefas concorrentes, o ganho foi de 4,8 vezes.
- **Com capacidade limitada, a taxa de acertos acompanhou o modelo teórico C/K** na carga uniforme. Na carga com distribuição de Zipf, chegou a 70,5% mesmo com oito vezes mais chaves que vagas.
- **Com a queda de um dos dois nós, 50,6% das leituras perderam o cache** e foram atendidas pela origem, sem perda de dados para a aplicação. As chaves do nó ativo não foram afetadas.

O projeto inclui 27 testes automatizados com 93,8% de cobertura, um script que reproduz todos os experimentos com um comando, uma configuração Docker e integração contínua.

**Palavras-chave:** cache distribuído; LRU; TTL; hashing; tolerância a falhas; Go.

---

## 1. Introdução

Aplicações que consultam bancos de dados, serviços remotos ou cálculos caros repetem muitas vezes as mesmas leituras. Um cache guarda o resultado dessas leituras em memória, perto de quem consulta, e evita refazer o trabalho na fonte original. Quando um único servidor não comporta todos os dados ou toda a carga, o cache é dividido entre vários servidores: é o **cache distribuído**, usado em larga escala por sistemas como o Memcached e o Redis (NISHTALA et al., 2013).

Um cache distribuído precisa resolver quatro problemas:

- decidir em qual servidor cada dado fica;
- limitar a validade dos dados, para não servir informação velha indefinidamente;
- escolher o que descartar quando a memória acaba;
- continuar útil quando um servidor falha.

### 1.1 Objetivo

Desenvolver um sistema de cache distribuído que permita armazenar e recuperar informações em diferentes servidores, reduzindo o tempo de acesso aos dados, com os seguintes requisitos:

1. implementar as operações `GET`, `PUT` e `DELETE`;
2. utilizar pelo menos dois servidores de cache;
3. distribuir os dados entre os servidores utilizando hashing;
4. implementar uma política de expiração de dados (TTL);
5. implementar uma política de substituição (LRU);
6. permitir que clientes acessem os dados pela rede.

A avaliação experimental deveria:

1. comparar o tempo de resposta com e sem cache;
2. avaliar a taxa de acertos e o tempo de resposta sob cargas diferentes;
3. simular a falha de um servidor e analisar o impacto na disponibilidade dos dados.

### 1.2 Organização do relatório

- A seção 2 apresenta os conceitos usados.
- A seção 3 relaciona cada requisito à sua implementação e à forma de verificação.
- A seção 4 descreve a arquitetura e as decisões de projeto.
- A seção 5 descreve o método dos experimentos.
- A seção 6 apresenta e discute os resultados.
- A seção 7 trata dos testes e da garantia de qualidade.
- A seção 8 lista as limitações e os trabalhos futuros.
- A seção 9 conclui.

---

## 2. Fundamentação teórica

### 2.1 Cache e o padrão *cache-aside*

Um **acerto** (*hit*) acontece quando o dado pedido está no cache. Uma **ausência** (*miss*) acontece quando não está, e o dado precisa ser buscado na origem. A eficácia do cache é medida pela **taxa de acertos**, a fração das consultas respondidas pelo próprio cache. Se uma leitura na origem custa *t*<sub>o</sub> e uma consulta ao cache custa *t*<sub>c</sub>, o tempo médio de leitura com taxa de acertos *h* é aproximadamente

> *t*<sub>médio</sub> ≈ *t*<sub>c</sub> + (1 − *h*) · *t*<sub>o</sub>

Por isso, pequenas variações em *h* têm grande efeito quando a origem é lenta.

Neste trabalho, a aplicação usa o padrão ***cache-aside*** (também chamado de *lazy loading*), o mesmo descrito para o Memcached no Facebook (NISHTALA et al., 2013):

1. a aplicação consulta o cache;
2. em caso de ausência, lê a origem;
3. grava o valor no cache para as próximas leituras.

O cache não conhece a origem. Ele é um acelerador opcional, e a origem continua sendo a fonte da verdade.

### 2.2 Expiração por TTL

O TTL define por quanto tempo uma entrada é válida. Ele limita o tempo em que o cache pode servir um dado desatualizado depois de uma mudança na origem. A expiração pode ser:

- **passiva** (*lazy*): a entrada é verificada e descartada quando alguém a lê;
- **ativa**: uma rotina varre periodicamente as entradas vencidas.

O Redis combina as duas formas (REDIS, 2025). Este trabalho usa a expiração passiva, e a seção 4.6 discute essa escolha.

### 2.3 Substituição LRU

Quando o cache está cheio, uma nova entrada exige descartar outra. A política **LRU** descarta a entrada usada há mais tempo, apostando na **localidade temporal**: o que foi usado recentemente tende a ser usado de novo. A implementação clássica combina um mapa (chave → nó da lista) com uma lista duplamente encadeada ordenada por recência. Assim, consulta, inserção, promoção e remoção custam O(1).

Sob acesso **uniforme** a *K* chaves com capacidade *C* < *K*, nenhuma política consegue mais que *C*/*K* de acertos, porque todas as chaves são igualmente prováveis. O LRU só se destaca quando há chaves mais populares que outras. Cargas reais da Web seguem aproximadamente a **distribuição de Zipf**, em que a *k*-ésima chave mais popular tem frequência proporcional a 1/*k*<sup>s</sup> (BRESLAU et al., 1999).

### 2.4 Distribuição por hashing

Para dividir as chaves entre *N* servidores sem uma tabela central, aplica-se uma função de hash à chave e usa-se o resto da divisão por *N* (**hashing modular**). Com uma boa função de hash, cada nó recebe cerca de 1/*N* das chaves, e qualquer cliente calcula o destino sozinho.

A limitação do hashing modular aparece quando *N* muda: a maioria das chaves troca de nó. O **hashing consistente** (KARGER et al., 1997) posiciona nós e chaves em um anel, de modo que a entrada ou a saída de um nó move apenas cerca de 1/*N* das chaves. Essa técnica é usada no Amazon Dynamo (DECANDIA et al., 2007). A seção 6.4 quantifica essa diferença para o sistema construído.

### 2.5 Falhas em caches distribuídos

Em um cache sem replicação, cada chave tem um único dono. Se esse servidor cai, as chaves dele ficam indisponíveis até a volta, e voltam vazias, porque o armazenamento é volátil. No *cache-aside*, isso não significa perda de dados: a aplicação lê da origem. O custo aparece em latência e em carga extra sobre a origem (COULOURIS et al., 2011; VAN STEEN; TANENBAUM, 2023). Outro efeito conhecido é a ***cache stampede***: várias consultas concorrentes à mesma chave ausente vão todas à origem antes que a primeira preencha o cache (NISHTALA et al., 2013).

---

## 3. Requisitos e rastreabilidade

A Tabela 1 relaciona cada requisito à implementação e à evidência de que ele é cumprido. Os nomes em `monoespaçado` são testes automatizados (seção 7).

**Tabela 1.** Requisitos, implementação e verificação.

| Requisito | Implementação | Verificação |
|---|---|---|
| R1. `GET`, `PUT`, `DELETE` | Rotas HTTP em `/cache/{chave}` (`internal/adapters/cachehttp`); métodos `Get`, `Put` e `Delete` do cliente (`internal/cluster`) e do `cachectl` | `TestContratoHTTP`, `TestOperacoesNoNoResponsavel`; demonstração, etapa 1 |
| R2. Dois ou mais servidores | Cada nó é um processo `cached` independente (portas 8081 e 8082, ou contêineres `no-a` e `no-b`) | `TestDoisNosEFalha`; demonstração e `compose.yaml` |
| R3. Distribuição por hashing | `CRC32-IEEE(chave) mod N` sobre a lista ordenada de nós | `TestRoteamentoDeterministico`, `TestDistribuicaoEquilibrada`, `ExampleCliente_NoResponsavel` |
| R4. Expiração (TTL) | Instante de expiração por entrada, verificado a cada leitura; parâmetro `?ttl=` em segundos | `TestExpiracaoESobrescrita`, `Example_ttl`; demonstração, etapa 1 |
| R5. Substituição LRU | Mapa + `container/list`; promoção no acesso e remoção da cauda ao exceder a capacidade | `TestRemocaoLRUEExclusao`, `Example_lru`, `TestEstatisticas`; seção 6.2 |
| R6. Acesso pela rede | HTTP/1.1 (`net/http`); cliente com prazo por operação e reutilização de conexões | Testes de `nodehttp` com servidores reais; execução em contêineres separados |
| D1. Com e sem cache | `cachebench` mede a mesma carga nos modos direto e com cache | Seção 6.1 |
| D2. Cargas diferentes | Concorrência de 1 a 64; de 50 a 1.600 chaves; distribuições uniforme e Zipf | Seções 6.1 e 6.2 |
| D3. Falha de um servidor | O nó B é encerrado com `SIGKILL` e reiniciado durante a carga | Seção 6.3; `TestDoisNosEFalha`, `TestFalhaDeUmNo` |

---

## 4. Arquitetura e implementação

### 4.1 Visão geral

O sistema segue o modelo de **roteamento no cliente**, como os clientes do Memcached. Os nós não se conhecem nem trocam mensagens. Cada chave tem exatamente um dono, e quem decide qual é o cliente (Figura 1). Esse modelo dispensa coordenador, não tem ponto único de falha no caminho dos dados e custa um único salto de rede por operação.

**Figura 1.** Componentes e fluxo de uma operação.

```mermaid
flowchart LR
    subgraph cliente["Processo cliente (cachectl / cachebench)"]
        R["cluster.Cliente<br/>CRC32(chave) mod N"] --> T["nodehttp<br/>transporte HTTP"]
    end
    T -- "chaves com resto 0" --> A
    T -- "chaves com resto 1" --> B
    subgraph A["Nó A · :8081"]
        HA["cachehttp"] --> CA["cache.Cache<br/>mapa + lista LRU + TTL"]
    end
    subgraph B["Nó B · :8082"]
        HB["cachehttp"] --> CB["cache.Cache<br/>mapa + lista LRU + TTL"]
    end
```

O código separa o domínio dos adaptadores de rede:

| Pacote | Responsabilidade |
|---|---|
| `internal/cache` | Armazenamento local: TTL, LRU e estatísticas. Não conhece HTTP. |
| `internal/cluster` | Escolhe o nó de cada chave e identifica falhas por nó. Depende só da interface `Transporte`. |
| `internal/adapters/cachehttp` | Servidor HTTP de um nó: traduz requisições em chamadas ao cache. |
| `internal/adapters/nodehttp` | Implementa `Transporte` com um cliente HTTP. |
| `internal/benchmark` | Mede latência, vazão e taxa de acertos de uma carga. |
| `cmd/cached`, `cmd/cachectl`, `cmd/cachebench` | Executáveis do nó, do cliente e do benchmark. |

Com essa separação, o roteamento e o benchmark são testados com transportes falsos, e o cache é testado sem rede (seção 7).

### 4.2 Nó de cache: TTL e LRU

O tipo `cache.Cache` combina:

- um **mapa** `chave → *list.Element`, que localiza a entrada em O(1);
- uma **lista duplamente encadeada** (`container/list`), em que a frente é a entrada usada mais recentemente e a cauda é a candidata à remoção;
- um **mutex**, porque as duas estruturas mudam juntas e o servidor HTTP atende requisições concorrentes.

Cada entrada guarda chave, valor e instante de expiração (zero = sem prazo). As operações funcionam assim:

- **`Get`:** se a chave não existe, retorna ausência. Se existe, mas o instante atual já alcançou a expiração, remove a entrada e retorna ausência (expiração passiva). Caso contrário, move a entrada para a frente da lista e devolve o valor.
- **`Put`:** se a chave existe, substitui valor e TTL e move a entrada para a frente. Se é nova, insere na frente e, quando o total passa da capacidade, remove a entrada da cauda (substituição LRU).
- **`Delete`:** remove a entrada se ela existir. A operação é idempotente.

Todas as operações custam O(1). O cache também conta acertos, ausências, expirações e remoções por LRU. Esses contadores ficam expostos em `GET /estatisticas` e serviram para confirmar, nos experimentos, que as remoções ocorreram onde o modelo previa.

O relógio é injetável (`agora func() time.Time`). Assim, os testes de TTL avançam o tempo artificialmente e verificam a fronteira exata da expiração: válida 1 ns antes, expirada no instante do prazo.

### 4.3 Protocolo HTTP

**Tabela 2.** Interface HTTP de cada nó.

| Método e rota | Corpo | Respostas |
|---|---|---|
| `GET /cache/{chave}` | — | `200` com o valor; `404` se ausente ou expirada |
| `PUT /cache/{chave}?ttl=S` | valor (até 1 MiB) | `204`; `400` para TTL inválido; `413` para valor acima do limite |
| `DELETE /cache/{chave}` | — | `204`, mesmo se a chave não existir |
| `GET /estatisticas` | — | `200` com JSON dos contadores |

A semântica segue o HTTP (FIELDING; NOTTINGHAM; RESCHKE, 2022): `PUT` e `DELETE` são idempotentes, e a ausência é um `404`, não um erro do servidor. O nó valida as entradas para se proteger de clientes defeituosos:

- a chave aceita de 1 a 128 caracteres `[A-Za-z0-9_-]`;
- o TTL é um inteiro não negativo, limitado para não estourar a conversão em nanossegundos;
- o corpo é lido até 1 MiB + 1 byte, para detectar excesso sem ler tudo;
- o servidor tem prazos de leitura, escrita e ociosidade.

### 4.4 Cliente e roteamento

`cluster.Cliente` recebe a lista ordenada de nós e uma implementação de `Transporte`. O nó de uma chave é

```go
c.nos[uint64(crc32.ChecksumIEEE([]byte(chave))) % uint64(len(c.nos))]
```

O CRC32 foi escolhido por estar na biblioteca padrão, ser rápido e espalhar bem chaves parecidas. Em 10.000 chaves `chave-0` a `chave-9999`, a divisão foi de 5.000/5.000 com 2 nós, e o desvio máximo foi de 3,2% com 5 nós. O teste `TestDistribuicaoEquilibrada` exige desvio abaixo de 5% para 2 a 5 nós.

O cliente separa dois tipos de resultado negativo:

- **ausência** (`cache.ErrChaveAusente`): o nó respondeu e não tem a chave;
- **falha do nó** (`*cluster.ErroNo`): conexão recusada, prazo esgotado ou status inesperado. O erro informa operação, endereço do nó e causa.

Essa separação permite que a aplicação trate a queda de um nó de forma diferente de uma simples ausência (seção 6.3).

**Transporte HTTP.** O transporte (`nodehttp`) monta as URLs, aplica um prazo por operação (500 ms por padrão) e não segue redirecionamentos. Durante os experimentos, encontramos aqui um defeito real (seção 7.3). O cliente HTTP padrão do Go mantém só duas conexões ociosas por servidor. Sob concorrência, as demais eram abertas e fechadas a cada requisição, até esgotar as portas efêmeras do sistema operacional. O transporte passou a manter até 128 conexões ociosas por nó.

### 4.5 Ferramentas

- **`cached`**: sobe um nó (`-endereco`, `-capacidade`).

- **`cachectl`**: cliente de linha de comando. Subcomandos:
    - `get`, `put` (com `-ttl`) e `delete`;
    - `no`, que mostra o nó responsável por uma chave;
    - `estatisticas`, que mostra os contadores de todos os nós e indica os indisponíveis.

    O código de saída distingue sucesso (0), ausência (2) e erro (1).

- **`cachebench`**: gera uma sequência de chaves com semente fixa, nas distribuições uniforme ou Zipf, e a executa em dois modos sobre a mesma origem simulada:
    - **direto**: toda leitura vai à origem;
    - **cache**: segue o *cache-aside* da Figura 2.

    Ele mede latência (p50, p95 e média), vazão, acertos, ausências e erros, e grava CSV.

- **`scripts/demo.sh`**: executa todas as etapas da avaliação com um comando (seção 5).

**Figura 2.** Leitura no modo com cache (*cache-aside*), como implementada no `cachebench`.

```mermaid
sequenceDiagram
    participant App as Aplicação (cachebench)
    participant N as Nó responsável
    participant O as Origem (5 ms)
    App->>N: GET /cache/{chave}
    alt acerto
        N-->>App: 200 + valor
    else ausência
        N-->>App: 404
        App->>O: leitura
        O-->>App: valor
        App->>N: PUT /cache/{chave}
    else nó indisponível
        N--xApp: erro de conexão ou prazo
        App->>O: leitura (sem preencher o cache)
        O-->>App: valor
    end
```

### 4.6 Decisões de projeto

**Tabela 3.** Principais decisões e alternativas consideradas.

| Decisão | Alternativa | Motivo da escolha | Custo assumido |
|---|---|---|---|
| Roteamento no cliente | Proxy ou coordenador central | Um salto de rede; sem ponto único de falha | Todo cliente precisa da mesma lista de nós |
| Hashing modular (CRC32 mod N) | Hashing consistente | Simples, determinístico, distribuição uniforme | Mudar *N* remapeia a maioria das chaves (seção 6.4) |
| HTTP com valores em texto | TCP com protocolo binário, gRPC | Biblioteca padrão; depuração com `curl` | Cabeçalhos HTTP em cada operação |
| Um mutex por nó | Travas por partição do mapa | Operações curtas, O(1); código simples | Contenção sob concorrência muito alta |
| Expiração passiva | Varredura periódica | Sem rotina extra; custo só na leitura | Entradas vencidas e nunca lidas ocupam espaço até a remoção pelo LRU |
| Sem replicação | Réplicas por chave | No *cache-aside*, perder o cache não perde dados | Chaves do nó caído ficam sem cache até ele voltar |

---

## 5. Metodologia experimental

### 5.1 Ambiente

| Item | Valor |
|---|---|
| Máquina | Apple M5, 10 núcleos, 16 GiB de memória |
| Sistema | macOS 27.0.1 (Darwin arm64) |
| Go | 1.27.5 |
| Topologia | 2 nós e o cliente na mesma máquina, comunicando por *loopback* (127.0.0.1) |
| Data | 16/12/2026 |

### 5.2 Origem simulada e métricas

A origem é um catálogo em memória que espera **5 ms** antes de responder, simulando um banco de dados ou serviço remoto. A mesma sequência de chaves (semente 42) é usada nos dois modos. O tempo de cada leitura cobre o caminho completo: a consulta ao cache e, em caso de ausência, a leitura da origem e o preenchimento.

| Métrica | Definição |
|---|---|
| p50, p95 | Percentis 50 e 95 da latência por leitura, pelo método do posto mais próximo |
| Média | Média aritmética das latências |
| Vazão | Leituras concluídas por segundo de execução |
| Taxa de acertos | acertos ÷ (acertos + ausências), ou seja, entre as respostas dadas pelos nós |
| Taxa de erros de leitura | erros ÷ (acertos + ausências + erros), ou seja, entre todas as tentativas de ler o cache |

### 5.3 Cenários

O script `scripts/demo.sh` executa quatro etapas e reinicia os nós entre elas para partir de um cache vazio.

1. **Operações e TTL.** São executados `put`, `get` e `delete`, além da consulta do nó de duas chaves. Uma entrada é gravada com TTL de 2 s e lida antes e depois do prazo.
2. **Com e sem cache sob concorrências diferentes.** Capacidade de 1.000 entradas por nó, 2.000 leituras uniformes sobre 100 chaves, com 1, 4, 16 e 64 tarefas concorrentes.
3. **Capacidade limitada.** Capacidade de **100 entradas por nó** (*C* = 200 no total), 5.000 leituras com 8 tarefas, de *K* = 50 a 1.600 chaves, nas distribuições uniforme e Zipf (peso da chave *k* proporcional a (*k*+1)<sup>−1,1</sup>). Os nós são reiniciados a cada combinação.
4. **Queda e recuperação.** Carga de 2.000 leituras sobre 100 chaves com 4 tarefas, executada em cinco estados:
    1. aquecimento;
    2. dois nós ativos;
    3. nó B encerrado com `SIGKILL`;
    4. B reiniciado (vazio);
    5. B repovoado.

A saída completa e os CSVs da execução de referência estão em `docs/resultados/`. As figuras são geradas a partir deles por `scripts/graficos.py`.

---

## 6. Resultados e discussão

### 6.1 Tempo de resposta com e sem cache

**Tabela 4.** Comparação com 2.000 leituras sobre 100 chaves (latências em ms).

| Concorrência | Modo | p50 | p95 | Média | Vazão (req/s) | Taxa de acertos | Leituras na origem |
|---:|---|---:|---:|---:|---:|---:|---:|
| 1 | sem cache | 5,65 | 5,67 | 5,62 | 178 | — | 2.000 |
| 1 | com cache | 0,07 | 0,40 | 0,38 | 2.623 | 95,0% | 100 |
| 4 | sem cache | 5,65 | 5,68 | 5,65 | 708 | — | 2.000 |
| 4 | com cache | 0,09 | 5,18 | 0,40 | 9.856 | 94,7% | 106 |
| 16 | sem cache | 5,65 | 5,69 | 5,61 | 2.854 | — | 2.000 |
| 16 | com cache | 0,22 | 5,65 | 0,65 | 23.755 | 93,8% | 125 |
| 64 | sem cache | 5,65 | 5,69 | 5,64 | 11.067 | — | 2.000 |
| 64 | com cache | 0,42 | 6,44 | 1,17 | 50.672 | 89,8% | 204 |

**Figura 3.** Latência mediana e vazão com e sem cache.

![Latência mediana e vazão com e sem cache por número de tarefas concorrentes](img/concorrencia.svg)

**O cache reduziu o tempo de resposta em todas as cargas:**

- Com uma tarefa, a mediana caiu de 5,65 ms para 0,07 ms. Um acerto custa uma ida e volta HTTP local, enquanto a leitura direta paga os 5 ms da origem.
- A **média caiu 14,8 vezes** (5,62 → 0,38 ms), e a vazão subiu na mesma proporção.
- A origem recebeu 100 leituras em vez de 2.000, uma redução de 95%.

**Com mais concorrência, o ganho relativo diminuiu** (14,8 vezes com 1 tarefa e 4,8 vezes com 64). Há dois motivos:

1. **Contenção.** A mediana com cache subiu de 0,07 para 0,42 ms, porque 64 tarefas disputam o mutex de cada nó, o escalonador e a pilha de rede da mesma máquina. A leitura direta não sofre esse efeito: a espera de 5 ms da origem não consome CPU, e a vazão sem cache cresce quase linearmente (178 → 11.067 req/s).
2. **Ausências concorrentes** (*cache stampede*, seção 2.5). O número mínimo de ausências é 100, uma por chave. Com 64 tarefas, houve 204: em 104 casos, duas ou mais tarefas pediram a mesma chave antes que a primeira terminasse o preenchimento, e todas foram à origem. Por isso, a taxa de acertos caiu de 95,0% para 89,8%.

**O p95 com cache fica perto de 5 ms a partir de 4 tarefas.** Esse percentil mostra a cauda da distribuição. Quando as ausências passam de 5% das leituras (5,3% com 4 tarefas), o p95 passa a ser uma leitura que foi à origem. Com uma tarefa, as ausências são exatamente 5% e o p95 ainda é um acerto (0,40 ms). Em resumo, o cache melhora muito a mediana e a média, mas não elimina a cauda: a primeira leitura de cada chave continua pagando o custo da origem.

### 6.2 Taxa de acertos com capacidade limitada

**Tabela 5.** Taxa de acertos com 100 entradas por nó (*C* = 200), 5.000 leituras e 8 tarefas.

| Chaves (*K*) | Uniforme | Estimativa uniforme | Zipf | Média uniforme (ms) | Média Zipf (ms) |
|---:|---:|---:|---:|---:|---:|
| 50 | 98,7% | 99,0% | 98,6% | 0,20 | 0,19 |
| 100 | 97,5% | 98,0% | 97,6% | 0,25 | 0,24 |
| 200 | 95,0% | 96,0% | 95,6% | 0,38 | 0,34 |
| 400 | 48,6% | 50,0% | 86,3% | 3,06 | 0,81 |
| 800 | 24,4% | 25,0% | 77,1% | 4,61 | 1,34 |
| 1.600 | 12,0% | 12,5% | 70,5% | 5,33 | 1,72 |

A estimativa uniforme é 1 − *K*/5.000 quando *K* ≤ *C* (só a primeira leitura de cada chave falha) e *C*/*K* quando *K* > *C*.

**Figura 4.** Taxa de acertos em função do número de chaves distintas.

![Taxa de acertos por número de chaves, cargas uniforme e Zipf, com a estimativa C/K](img/capacidade.svg)

**Enquanto as chaves cabem no cache (*K* ≤ 200), quase todas as leituras acertam.** As poucas ausências vêm da primeira leitura de cada chave e de leituras concorrentes antes do preenchimento.

**Quando *K* passa de *C*, a carga uniforme segue *C*/*K* a menos de 1,4 ponto percentual.** Como nenhuma política supera *C*/*K* sob acesso uniforme (seção 2.3), esse resultado confirma que a capacidade é respeitada e que as vagas são usadas por completo. Os contadores dos nós confirmam a substituição: com 1.600 chaves uniformes, os nós fizeram 2.097 e 2.085 remoções por LRU e terminaram com exatamente 100 itens cada.

**Na carga Zipf, o LRU mostra seu valor.** Com 1.600 chaves, oito vezes a capacidade, a taxa de acertos ficou em 70,5%, contra 12,0% na uniforme. A latência média foi de 1,72 ms, contra 5,33 ms. As chaves populares são lidas com frequência, ficam sempre na frente da lista e quase nunca são removidas; as remoções caem sobre as chaves raras.

Os contadores mostraram ainda que **o hashing equilibra as chaves, mas não a carga.** Com 200 chaves uniformes, o nó A recebeu um pouco mais de 100 chaves e precisou remover 20, enquanto B não removeu nenhuma. Na carga Zipf com 50 chaves, os nós guardaram 26 e 24 itens, mas A respondeu 3.588 acertos contra 1.342 de B, porque as chaves mais quentes calharam de estar em A. Em sistemas reais, esse desequilíbrio por popularidade (*hot keys*) costuma ser tratado com réplicas das chaves quentes em mais de um servidor (NISHTALA et al., 2013).

### 6.3 Queda e recuperação de um servidor

**Tabela 6.** Cinco estados consecutivos, com 2.000 leituras sobre 100 chaves e 4 tarefas (50 chaves em cada nó).

| Estado | Acertos | Ausências | Nó indisponível | Leituras na origem | p50 (ms) | Média (ms) | Vazão (req/s) |
|---|---:|---:|---:|---:|---:|---:|---:|
| Aquecimento | 1.894 | 106 | 0 | 106 | 0,09 | 0,40 | 10.022 |
| Dois nós ativos | 2.000 | 0 | 0 | 0 | 0,09 | 0,10 | 41.008 |
| B fora do ar | 989 | 0 | 1.011 | 1.011 | 5,11 | 2,91 | 1.294 |
| B reiniciado | 1.944 | 56 | 0 | 56 | 0,10 | 0,26 | 15.397 |
| B repovoado | 2.000 | 0 | 0 | 0 | 0,09 | 0,10 | 39.902 |

**Figura 5.** Destino das leituras em cada estado.

![Parcela das leituras atendidas pelo cache, por ausência e por nó indisponível, em cada estado](img/falha.svg)

**Impacto na disponibilidade.** Com B fora do ar, todas as leituras de chaves de B (1.011 de 2.000, ou **50,6%**) falharam no cache com conexão recusada. As chaves de A não foram afetadas: as 989 leituras restantes acertaram (100% entre as respostas dos nós). O `cachectl` confirmou o comportamento:

- `get chave-0` (nó A) devolveu o valor;
- `get chave-4` (nó B) terminou com erro de conexão;
- `estatisticas` marcou B como indisponível.

**Disponibilidade do cache × disponibilidade dos dados.** O cache perdeu metade das chaves, mas os dados continuaram 100% disponíveis para a aplicação, porque cada falha de leitura recorreu à origem (zero erros de origem). O custo apareceu em desempenho:

- a vazão caiu **96,8%** (41.008 → 1.294 req/s);
- a latência média subiu de 0,10 para 2,91 ms;
- a origem passou de 0 para 1.011 leituras.

Se a aplicação não tivesse esse recurso, 50,6% das leituras teriam falhado. Com *N* nós, a queda de um afeta cerca de 1/*N* das chaves.

**Recuperação.** B voltou vazio, porque o armazenamento é só em memória: a primeira consulta a `chave-4` retornou ausência (código 2), não erro. Na rodada seguinte, houve 56 ausências (as 50 chaves de B e 6 leituras concorrentes antes do preenchimento), e a taxa de acertos foi de 97,2%. Na rodada seguinte, já com B repovoado, ela voltou a 100%. As estatísticas finais mostram 50 itens em cada nó. O nó A não perdeu nada durante todo o episódio.

**Falhas lentas.** A queda foi simulada com `SIGKILL`, e as conexões foram recusadas imediatamente. Se o nó travasse ou a rede descartasse pacotes, cada leitura das chaves de B esperaria o prazo do cliente (500 ms) antes de recorrer à origem, e o impacto na latência seria muito maior. O teste `TestPrazoTransporte` confirma que o prazo é respeitado. Um disjuntor (*circuit breaker*), que pararia de consultar o nó depois de algumas falhas, reduziria esse custo (seção 8).

### 6.4 Remapeamento das chaves com hashing modular

Nos experimentos, a lista de nós é fixa: quando B cai, as chaves dele continuam apontando para B e simplesmente falham. Isso evita uma migração em massa, mas mantém 1/*N* das chaves sem cache até a volta do nó. Se o cliente retirasse B da lista para redistribuir as chaves, o hashing modular moveria muito mais do que as chaves perdidas. Calculamos a fração de 100.000 chaves que trocam de nó quando *N* muda:

| Mudança de *N* | Chaves que trocam de nó (modular) | Hashing consistente (ideal) |
|---|---:|---:|
| 2 → 1 | 50,0% | 50,0% |
| 3 → 2 | 66,7% | 33,3% |
| 4 → 3 | 74,9% | 25,0% |
| 2 → 3 | 66,7% | 33,3% |

Com hashing modular, a fração movida tende a 100% conforme *N* cresce; com hashing consistente, ela fica perto de 1/*N* (KARGER et al., 1997). Para um cache com membros dinâmicos, o hashing consistente é necessário. Para a lista fixa deste trabalho, o hashing modular é suficiente e mais simples.

### 6.5 Ameaças à validade

- **Uma única máquina.** Os nós e o cliente compartilham CPU, e a comunicação é por *loopback*. Em uma rede real, cada operação somaria de 0,1 a 1 ms de ida e volta, o que diminuiria o ganho relativo do cache. O ganho permaneceria grande enquanto a origem custar bem mais que a rede.
- **Origem simulada.** O atraso fixo de 5 ms não reproduz a variabilidade de um banco de dados real.
- **Variabilidade entre execuções.** Repetimos todos os experimentos. As taxas de acertos e as contagens de ausências e erros diferiram em no máximo 0,5 ponto percentual, porque a carga é determinística. Já as latências e a vazão variaram até 2,4 vezes entre as duas execuções, por causa do escalonamento e dos temporizadores do macOS: na primeira, o p95 da leitura direta chegou a 12 ms. Por isso, as comparações deste relatório são sempre feitas dentro da mesma execução. A conclusão qualitativa foi a mesma nas duas.
- **Outro ambiente.** Uma terceira execução, em contêiner Linux com Go 1.22 (`docker compose run --rm demo`), reproduziu as taxas de acertos com diferença máxima de 0,5 ponto percentual e um ganho de latência média de 14,1 vezes com uma tarefa, contra 14,8 vezes no macOS.

---

## 7. Testes e garantia de qualidade

### 7.1 Testes automatizados

São **27 testes e exemplos executáveis** em cinco pacotes, executados com o detector de condições de corrida (`go test -race`). A cobertura dos pacotes em `internal/` é de **93,8%** das instruções: 100% em `cache` e `benchmark`, 96,2% em `cluster`, 87,5% em `cachehttp` e 84,8% em `nodehttp`.

**Tabela 7.** O que cada grupo de testes verifica.

| Pacote | Testes | O que verificam |
|---|---|---|
| `cache` | `TestRemocaoLRUEExclusao`, `TestExpiracaoESobrescrita`, `TestEntradasInvalidas`, `TestEstatisticas`, `TestUsoConcorrente`, `Example_lru`, `Example_ttl` | Ordem de remoção do LRU, promoção na leitura, fronteira exata do TTL com relógio simulado, sobrescrita de TTL, validação, contadores e acesso concorrente |
| `cachehttp` | `TestContratoHTTP`, `TestEstatisticasHTTP` | Status de cada rota, TTL negativo ou grande demais, valor acima de 1 MiB, chave inválida, método não aceito, `DELETE` idempotente e JSON de estatísticas |
| `cluster` | `TestNovoValidaEntradas`, `TestRoteamentoDeterministico`, `TestDistribuicaoEquilibrada`, `TestOperacoesNoNoResponsavel`, `TestFalhaDeUmNo`, `ExampleCliente_NoResponsavel` | Roteamento estável, desvio abaixo de 5% para 2 a 5 nós, operações no nó certo, ausência distinta de falha, `ErroNo` com operação e nó |
| `nodehttp` | `TestDoisNosEFalha`, `TestEstatisticasDoNo`, `TestConectarValidaEnderecos`, `TestReutilizaConexoesSobConcorrencia`, `TestPrazoTransporte` | Dois servidores HTTP reais, um deles encerrado durante o teste; validação de endereços; prazo de rede; número de conexões TCP sob concorrência |
| `benchmark` | `TestExecutarDireto`, `TestExecutarComCache`, `TestFalhaDeLeituraRecorreAOrigem`, `TestErrosDePreenchimentoEDaOrigem`, `TestConcorrenciaMedeTodasAsChaves`, `TestResumirPercentisMediaEVazao`, `TestExecutarValidaEntradas` | Contagem de acertos, ausências e erros; recurso à origem quando o nó falha; divisão da carga entre tarefas; cálculo de p50, p95, média e vazão |

Os exemplos executáveis (`Example_lru`, `Example_ttl` e `ExampleCliente_NoResponsavel`) funcionam também como documentação: a saída esperada fica no código e é conferida a cada execução dos testes.

### 7.2 Integração contínua e reprodutibilidade

O arquivo `.github/workflows/ci.yml` executa a cada *push* ou *pull request*:

1. verificação de formatação (`gofmt`), análise estática (`go vet`) e testes com `-race`, com o Go 1.22 (versão mínima declarada) e com a versão estável mais recente;
2. a demonstração completa (`scripts/demo.sh`), publicando os resultados como artefato.

Há três formas de reproduzir os experimentos:

- `./scripts/demo.sh`, com Go instalado;
- `docker compose run --rm demo`, só com Docker;
- passo a passo, pelos comandos do README.

Os testes também foram executados em um contêiner com Go 1.22 para confirmar a compatibilidade com a versão mínima.

### 7.3 Defeito encontrado durante os experimentos

Na primeira execução da etapa 3 (1.600 chaves, 8 tarefas), 322 leituras falharam com `connect: can't assign requested address`. A causa era o cliente HTTP padrão do Go: ele mantém só 2 conexões ociosas por servidor (`DefaultMaxIdleConnsPerHost`). Com 8 tarefas, as conexões excedentes eram fechadas depois de cada requisição e ficavam em `TIME_WAIT`, até esgotar as portas efêmeras do macOS.

Antes de corrigir o defeito, escrevemos o teste `TestReutilizaConexoesSobConcorrencia`: 16 tarefas fazem 50 leituras cada, e o servidor conta as conexões novas. O teste falhou com **266 conexões TCP para 800 leituras**. Depois que o transporte passou a manter até 128 conexões ociosas por nó, o teste passou, e as etapas 2 a 4 rodaram sem nenhum erro de leitura. Esse defeito também inflava a cauda de latência: antes da correção, o p95 com cache e 64 tarefas foi de 36 ms; depois, de 6,4 ms.

---

## 8. Limitações e trabalhos futuros

1. **Hashing consistente com nós virtuais.** Permitiria adicionar e remover nós movendo cerca de 1/*N* das chaves (seção 6.4).
2. **Replicação.** Gravar cada chave em dois nós manteria o cache disponível durante a queda de um deles, ao custo de mais memória e de coordenação nas gravações.
3. **Detecção de falhas e disjuntor.** Depois de algumas falhas seguidas, o cliente pararia de consultar o nó por um tempo e iria direto à origem, evitando esperar o prazo em falhas lentas.
4. **Coalescência de ausências.** Agrupar leituras concorrentes da mesma chave ausente em uma única ida à origem, por exemplo com `golang.org/x/sync/singleflight`, eliminaria o *cache stampede* observado na seção 6.1.
5. **Expiração ativa.** Uma varredura periódica, por amostragem como no Redis, liberaria entradas vencidas que nunca são lidas.
6. **Segurança.** Os nós não têm autenticação nem criptografia e devem ser usados apenas em rede confiável. TLS e um segredo compartilhado seriam o próximo passo.
7. **Persistência.** Um nó reiniciado volta vazio. Um *snapshot* periódico reduziria o tempo de reaquecimento.

---

## 9. Conclusão

O sistema cumpre todos os requisitos propostos:

- operações `GET`, `PUT` e `DELETE` acessíveis pela rede;
- dois ou mais servidores independentes;
- distribuição das chaves por hashing;
- expiração por TTL;
- substituição LRU.

Cada requisito tem implementação localizada e verificação automatizada.

Os experimentos mostraram que o cache reduz a latência média em até 14,8 vezes e a carga sobre a origem em até 95%. O ganho diminui com a concorrência por causa da contenção e das ausências simultâneas. Com capacidade limitada, a taxa de acertos seguiu o limite teórico *C*/*K* na carga uniforme, e o LRU preservou as chaves populares na carga Zipf (70,5% de acertos com oito vezes mais chaves que vagas). A falha de um dos dois servidores tirou do cache 50,6% das leituras, sem perda de dados para a aplicação graças ao padrão *cache-aside*, e o servidor se repovoou em uma rodada ao voltar.

Também ficaram claros os limites do projeto. O hashing modular remapearia a maioria das chaves se a lista de nós mudasse; não há replicação; e o desempenho em falhas lentas depende do prazo do cliente. Essas limitações apontam os próximos passos: hashing consistente, replicação, disjuntor e coalescência de ausências. Por fim, o trabalho mostrou o valor de medir, porque foi o benchmark sob carga que revelou o defeito de reutilização de conexões, invisível nos testes funcionais iniciais.

---

## Referências

BRESLAU, L.; CAO, P.; FAN, L.; PHILLIPS, G.; SHENKER, S. Web caching and Zipf-like distributions: evidence and implications. In: IEEE INFOCOM, 1999, New York. *Proceedings* [...]. IEEE, 1999. p. 126–134.

COULOURIS, G.; DOLLIMORE, J.; KINDBERG, T.; BLAIR, G. *Distributed systems: concepts and design*. 5. ed. Boston: Addison-Wesley, 2011.

DECANDIA, G. et al. Dynamo: Amazon's highly available key-value store. In: ACM SYMPOSIUM ON OPERATING SYSTEMS PRINCIPLES (SOSP), 21., 2007, Stevenson. *Proceedings* [...]. ACM, 2007. p. 205–220.

FIELDING, R.; NOTTINGHAM, M.; RESCHKE, J. *RFC 9110: HTTP semantics*. Internet Engineering Task Force, 2022. Disponível em: <https://www.rfc-editor.org/rfc/rfc9110>.

GO AUTHORS. *Package net/http*. Disponível em: <https://pkg.go.dev/net/http>. Acesso em: 16 dez. 2026.

KARGER, D.; LEHMAN, E.; LEIGHTON, T.; PANIGRAHY, R.; LEVINE, M.; LEWIN, D. Consistent hashing and random trees: distributed caching protocols for relieving hot spots on the World Wide Web. In: ACM SYMPOSIUM ON THEORY OF COMPUTING (STOC), 29., 1997, El Paso. *Proceedings* [...]. ACM, 1997. p. 654–663.

NISHTALA, R. et al. Scaling Memcache at Facebook. In: USENIX SYMPOSIUM ON NETWORKED SYSTEMS DESIGN AND IMPLEMENTATION (NSDI), 10., 2013, Lombard. *Proceedings* [...]. USENIX, 2013. p. 385–398.

REDIS. *EXPIRE*. Documentação do Redis. Disponível em: <https://redis.io/docs/latest/commands/expire/>. Acesso em: 16 dez. 2026.

VAN STEEN, M.; TANENBAUM, A. S. *Distributed systems*. 4. ed. distributed-systems.net, 2023.

---

## Apêndice A. Como reproduzir

Com Go 1.22 ou superior:

```sh
git clone https://github.com/pedrolucasms2/cache-distribuido-go
cd cache-distribuido-go
go test -race -cover ./...       # testes
./scripts/demo.sh                # experimentos; saída em resultados/
python3 scripts/graficos.py      # figuras em docs/img/ (requer matplotlib)
```

Somente com Docker:

```sh
docker compose run --rm demo     # mesma demonstração em um contêiner
```

Os valores absolutos de latência e vazão variam com a máquina. As taxas de acertos, as contagens de ausências e os erros de leitura devem se repetir, salvo pequenas diferenças causadas pela ordem das tarefas concorrentes.
