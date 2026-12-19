GO ?= go
RESULTADOS ?= docs/resultados

.PHONY: testes cobertura compilar demo graficos relatorio limpar

## testes: verifica a formatação, executa o go vet e os testes com o detector de corridas
testes:
	@test -z "$$(gofmt -l .)" || (echo "arquivos sem gofmt:"; gofmt -l .; exit 1)
	$(GO) vet ./...
	$(GO) test -race ./...

## cobertura: gera o relatório de cobertura em resultados/cobertura.html
cobertura:
	@mkdir -p resultados
	$(GO) test -coverprofile=resultados/cobertura.out ./internal/...
	$(GO) tool cover -func=resultados/cobertura.out | tail -1
	$(GO) tool cover -html=resultados/cobertura.out -o resultados/cobertura.html

## compilar: gera cached, cachectl e cachebench em bin/
compilar:
	$(GO) build -o bin/ ./cmd/...

## demo: executa todos os experimentos e grava os resultados em resultados/
demo:
	./scripts/demo.sh

## graficos: gera as figuras a partir de $(RESULTADOS)/*.csv (requer Python e matplotlib)
graficos:
	python3 scripts/graficos.py $(RESULTADOS) docs/img tela
	python3 scripts/graficos.py $(RESULTADOS) docs/relatorio/figuras ieee

## relatorio: compila docs/relatorio/relatorio.pdf (requer pdfLaTeX com IEEEtran; ou use o Overleaf)
relatorio:
	cd docs/relatorio && pdflatex -interaction=nonstopmode relatorio.tex && pdflatex -interaction=nonstopmode relatorio.tex

limpar:
	rm -rf bin resultados
	rm -f docs/relatorio/*.aux docs/relatorio/*.log docs/relatorio/*.out
