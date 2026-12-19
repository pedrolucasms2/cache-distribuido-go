#!/usr/bin/env bash
# Executa a demonstração completa com dois nós locais:
#   1. operações GET, PUT e DELETE, roteamento por hash e expiração por TTL;
#   2. tempo de resposta com e sem cache sob concorrências diferentes;
#   3. taxa de acertos com espaço de chaves maior que a capacidade (LRU);
#   4. queda e recuperação de um nó.
# Os resultados ficam em $SAIDA (padrão: resultados/).
set -euo pipefail

cd "$(dirname "$0")/.."
PORTA_A=${PORTA_A:-8081}
PORTA_B=${PORTA_B:-8082}
SAIDA=${SAIDA:-resultados}
NOS="http://127.0.0.1:$PORTA_A,http://127.0.0.1:$PORTA_B"

if ! command -v go >/dev/null 2>&1; then
	echo "Go 1.22+ não encontrado no PATH. Instale-o ou use: docker compose run --rm demo" >&2
	exit 1
fi

mkdir -p "$SAIDA"
rm -f "$SAIDA"/*.csv
exec > >(tee "$SAIDA/saida.txt") 2>&1

PID_A=""
PID_B=""

encerrar() {
	# Espera só pelos nós: um "wait" sem argumentos também esperaria o tee acima e nunca terminaria.
	for pid in $PID_A $PID_B; do
		kill "$pid" 2>/dev/null || true
		wait "$pid" 2>/dev/null || true
	done
}
trap encerrar EXIT

titulo() { printf '\n==== %s ====\n' "$*"; }
comando() {
	printf '$ %s\n' "$*"
	"$@"
}
esperar_no() {
	for _ in $(seq 1 50); do
		if ./bin/cachectl -nos "http://127.0.0.1:$1" estatisticas >/dev/null 2>&1; then
			return 0
		fi
		sleep 0.1
	done
	echo "o nó na porta $1 não respondeu" >&2
	exit 1
}
iniciar_a() {
	./bin/cached -endereco "127.0.0.1:$PORTA_A" -capacidade "$1" 2>>"$SAIDA/no-a.log" &
	PID_A=$!
	esperar_no "$PORTA_A"
}
iniciar_b() {
	./bin/cached -endereco "127.0.0.1:$PORTA_B" -capacidade "$1" 2>>"$SAIDA/no-b.log" &
	PID_B=$!
	esperar_no "$PORTA_B"
}
parar_a() { kill -KILL "$PID_A" 2>/dev/null || true; wait "$PID_A" 2>/dev/null || true; PID_A=""; }
parar_b() { kill -KILL "$PID_B" 2>/dev/null || true; wait "$PID_B" 2>/dev/null || true; PID_B=""; }
reiniciar_cluster() { parar_a; parar_b; iniciar_a "$1"; iniciar_b "$1"; }
ctl() { ./bin/cachectl -nos "$NOS" "$@"; }
bench() { ./bin/cachebench -nos "$NOS" "$@"; }

titulo "Ambiente"
go version
uname -sm
date -u +"%Y-%m-%dT%H:%M:%SZ"
comando go build -o bin/ ./cmd/...

titulo "1. Operações, roteamento e TTL"
reiniciar_cluster 1000
comando ctl no chave-0
comando ctl no chave-4
comando ctl put exemplo valor
comando ctl get exemplo
comando ctl delete exemplo
comando ctl get exemplo || echo "(código de saída $?: chave ausente)"
comando ctl -ttl 2 put sessao ativa
comando ctl get sessao
echo "aguardando o TTL de 2 s..."
sleep 3
comando ctl get sessao || echo "(código de saída $?: a entrada expirou)"
comando ctl estatisticas

titulo "2. Com e sem cache sob concorrências diferentes"
reiniciar_cluster 1000
for concorrencia in 1 4 16 64; do
	comando bench -prefixo "carga-c$concorrencia" -concorrencia "$concorrencia" \
		-requisicoes 2000 -chaves 100 -csv "$SAIDA/concorrencia.csv"
done

titulo "3. Taxa de acertos com capacidade limitada (100 entradas por nó)"
for distribuicao in uniforme zipf; do
	for chaves in 50 100 200 400 800 1600; do
		reiniciar_cluster 100
		comando bench -modo cache -distribuicao "$distribuicao" -prefixo "lru" -chaves "$chaves" \
			-requisicoes 5000 -concorrencia 8 -cenario "$distribuicao-$chaves" -csv "$SAIDA/capacidade.csv"
		ctl estatisticas
	done
done

titulo "4. Queda e recuperação do nó B"
reiniciar_cluster 1000
carga=(-modo cache -prefixo chave -chaves 100 -requisicoes 2000 -concorrencia 4 -csv "$SAIDA/falha.csv")
comando bench "${carga[@]}" -cenario "aquecimento"
comando bench "${carga[@]}" -cenario "dois nós ativos"
comando ctl estatisticas
echo "encerrando o nó B (SIGKILL)..."
parar_b
comando ctl get chave-0 || true
comando ctl get chave-4 || echo "(código de saída $?: o nó B está fora do ar)"
comando ctl estatisticas || true
comando bench "${carga[@]}" -cenario "B fora do ar"
echo "reiniciando o nó B vazio..."
iniciar_b 1000
comando ctl get chave-4 || echo "(código de saída $?: B voltou sem a chave)"
comando bench "${carga[@]}" -cenario "B reiniciado"
comando bench "${carga[@]}" -cenario "B repovoado"
comando ctl estatisticas

titulo "Arquivos gerados"
ls -1 "$SAIDA"
