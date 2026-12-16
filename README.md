# Cache distribuído em Go

Use Go 1.22 ou superior no `PATH`.

```sh
go test -race ./...
go build -o bin/ ./cmd/...
```

Suba os nós em terminais separados.

```sh
./bin/cached -endereco 127.0.0.1:8081
./bin/cached -endereco 127.0.0.1:8082
```

Em um terceiro terminal, teste as operações e compare as duas cargas.

```sh
./bin/cachectl -ttl 60 put exemplo valor
./bin/cachectl get exemplo
./bin/cachectl delete exemplo
./bin/cachebench -prefixo carga-1 -concorrencia 1
./bin/cachebench -prefixo carga-16 -concorrencia 16
```

[Demonstração de falha e resultados](docs/relatorio.md#queda-e-recuperação-do-nó-b)
