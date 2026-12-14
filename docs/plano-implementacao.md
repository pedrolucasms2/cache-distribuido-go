# Plano de implementação do cache distribuído

O trabalho consiste em construir um cache chave–valor em Go, com pelo menos dois servidores independentes. O cliente escolhe o servidor pelo hash da chave. Cada servidor aplica TTL e LRU no próprio armazenamento em memória. Para o projeto, a proposta é usar HTTP entre cliente e servidor, capacidade por número de entradas e LRU exato por nó.

## 1. Núcleo local

**Onde:** `internal/cache`.

- Implementar `Get`, `Put` e `Delete` com uma capacidade configurável por instância. `Put` sobrescreve valor e TTL quando a chave já existe. Definir TTL zero como sem expiração e rejeitar TTL negativo.
- Guardar o instante de expiração e tratar a entrada como vencida a partir desse instante. O `Get` remove a entrada vencida quando a encontra e devolve ausência. Usar um relógio controlável nos testes de TTL.
- Usar `map` para localizar entradas e `container/list` para ordenar o uso. Uma leitura válida ou uma gravação move a entrada para a frente. Uma inserção acima da capacidade remove a cauda. Proteger mapa e lista com o mesmo mutex.
- Distinguir ausência com um erro sentinela. Reservar erros tipados para casos em que o chamador precisa de contexto estruturado, como uma falha de comunicação com um nó na etapa 3.

**Pronto quando:** testes cobrirem leitura, sobrescrita, exclusão, expiração no instante limite, TTL zero, capacidade e concorrência. Com capacidade 2, `PUT A → PUT B → GET A → PUT C` mantém A e C e remove B.

## 2. Servidor HTTP

**Onde:** `internal/adapters/cachehttp` e `cmd/cached`.

- Expor `GET`, `PUT` e `DELETE` em `/cache/{chave}`. Definir o formato do valor e do TTL, a unidade em segundos e os limites de entrada no contrato da API. Proposta de status: `200` para leitura encontrada, `204` para gravação ou exclusão concluída, `404` para leitura ausente e `400` para entrada inválida. A exclusão de chave ausente pode retornar `204` para manter a operação idempotente.
- Deixar o adaptador validar e traduzir o protocolo. O núcleo continua decidindo validade por TTL, recência e capacidade. O `main` lê configuração e conecta o servidor ao cache.
- Usar o mesmo binário para subir os nós A e B, por exemplo nas portas `8081` e `8082`, cada um com memória própria.

**Pronto quando:** testes com `httptest` verificarem o contrato e for possível gravar uma chave diretamente em A e demonstrar que B continua sem essa chave.

## 3. Cliente distribuído e CLI

**Onde:** `internal/cluster`, `internal/adapters/nodehttp` e `cmd/cachectl`.

- Configurar uma lista ordenada de nós e calcular `CRC32(chave) % quantidadeDeNós`. O cliente usa o mesmo nó para ler, gravar e excluir a chave. Validar a configuração e testar o roteamento com endereços simulados.
- Definir no pacote `cluster` a interface mínima de comunicação que ele consome. O adaptador de saída implementa essa interface com um cliente HTTP reutilizável e respeita contexto e timeout. O roteamento opera sobre endereços configurados e permanece independente de HTTP.
- Traduzir `404` de leitura em miss. Preservar a causa de falhas de rede com um erro tipado que carregue a operação e o endereço do nó. Um timeout precisa ser distinguível de uma chave ausente.
- Expor `get`, `put` e `delete` na CLI. Enviar o resultado para `stdout` e diagnósticos para `stderr`.

**Pronto quando:** a CLI fizer as três operações pela rede e o teste de integração comprovar que chaves diferentes podem ser endereçadas aos dois nós, com cada chave sempre chegando ao mesmo destino.

## 4. Experimento com e sem cache

**Onde:** `internal/benchmark` e `cmd/cachebench`.

- Definir uma fonte de dados determinística, por exemplo um catálogo de teste consultado por HTTP. Se a origem simular uma latência para a demonstração, expor esse valor na configuração e registrá-lo junto com os resultados.
- Implementar dois modos. No modo direto, o cliente lê a origem. No modo com cache, ele tenta o cache, consulta a mesma origem em caso de miss e preenche a entrada. Medir a latência do fluxo inteiro, inclusive a consulta à origem e as operações síncronas de preenchimento.
- Usar a mesma sequência de chaves, semente, concorrência e origem em cada par de testes. Fazer pelo menos dois níveis de carga e registrar o estado inicial do cache. Se houver aquecimento, controlar sua duração e indicar se ele entra na medição.
- Reportar número de consultas, p50 e p95, hits, misses e erros de cache. Calcular `hits / (hits + misses)` quando houver respostas do cache. Registrar separadamente as consultas à origem e a taxa de erros sobre as tentativas de acesso ao cache.

**Pronto quando:** o mesmo comando e configuração permitirem repetir o experimento e produzir resultados comparáveis para os dois modos. O relatório deve registrar o resultado observado, inclusive se o cache piorar a latência em alguma carga.

## 5. Falha de um nó

- Aquecer chaves mapeadas para A e B, medir o cenário saudável e interromper B. Manter os dois endereços na configuração. Com hashing por módulo, retirar B mudaria o destino das chaves e confundiria a análise.
- Repetir a mesma sequência de leituras. Mostrar que as chaves de A continuam disponíveis no cache e que as leituras destinadas a B produzem erro. Reiniciar B e observar os misses das entradas perdidas, antes de repovoar o cache.
- Se a aplicação consultar a origem após uma falha de rede, mostrar as métricas do cache e as da operação da aplicação. A leitura da origem pode manter a aplicação funcionando enquanto o cache daquele nó está indisponível.

**Pronto quando:** o roteiro reproduzir o comportamento antes, durante e depois da falha, com as chaves usadas e as medições registradas.

## 6. Entrega reproduzível

- Documentar no README os requisitos de execução, a configuração dos nós e os comandos de build, teste, benchmark e demonstração. Verificar os passos em um checkout limpo. Rodar `go test ./...` e `go test -race ./...` em um ambiente com o suporte necessário.
- Escrever o relatório com arquitetura, decisões, método de medição, resultados e análise da falha. Preparar o material de apresentação com o fluxo de uma chave, a comparação de desempenho e a queda do nó B.

**Pronto quando:** outra pessoa conseguir executar o cenário documentado e interpretar os resultados a partir do relatório.
