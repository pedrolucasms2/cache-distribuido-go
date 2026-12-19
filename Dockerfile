# Imagem com os três binários: cached (nó), cachectl (cliente) e cachebench (benchmark).
FROM golang:1.22-alpine AS construcao
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -o /saida/ ./cmd/...

FROM alpine:3.20
COPY --from=construcao /saida/ /usr/local/bin/
EXPOSE 8080
CMD ["cached", "-endereco", ":8080"]
