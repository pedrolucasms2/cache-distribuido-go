package cachehttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pedrolucasms2/cache-distribuido-go/internal/cache"
)

func TestContratoHTTP(t *testing.T) {
	armazenamento, erro := cache.Novo(2)
	if erro != nil {
		t.Fatal(erro)
	}
	h := Novo(armazenamento)
	verificarHTTP(t, h, "GET", "/cache/chave", "", 404)
	verificarHTTP(t, h, "PUT", "/cache/chave?ttl=2", "valor", 204)
	verificarHTTP(t, h, "PUT", "/cache/chave?ttl=-1", "alterado", 400)
	verificarHTTP(t, h, "PUT", "/cache/chave?ttl=9223372037", "alterado", 400)
	verificarHTTP(t, h, "PUT", "/cache/chave", strings.Repeat("x", maxBytesValor+1), 413)
	verificarHTTP(t, h, "GET", "/cache/chave", "", 200)
	verificarHTTP(t, h, "GET", "/cache/chave/invalida", "", 400)
	verificarHTTP(t, h, "POST", "/cache/chave", "", 405)
	verificarHTTP(t, h, "DELETE", "/cache/chave", "", 204)
	verificarHTTP(t, h, "DELETE", "/cache/chave", "", 204)
	verificarHTTP(t, h, "GET", "/cache/chave", "", 404)
}

func TestEstatisticasHTTP(t *testing.T) {
	armazenamento, erro := cache.Novo(1)
	if erro != nil {
		t.Fatal(erro)
	}
	h := Novo(armazenamento)
	verificarHTTP(t, h, "PUT", "/cache/a", "1", 204)
	verificarHTTP(t, h, "PUT", "/cache/b", "2", 204)
	verificarHTTP(t, h, "GET", "/cache/b", "", 200)
	verificarHTTP(t, h, "GET", "/cache/a", "", 404)
	verificarHTTP(t, h, "POST", "/estatisticas", "", 405)

	resposta := httptest.NewRecorder()
	h.ServeHTTP(resposta, httptest.NewRequest("GET", "/estatisticas", nil))
	var obtido cache.Estatisticas
	if erro := json.NewDecoder(resposta.Body).Decode(&obtido); erro != nil || resposta.Code != 200 {
		t.Fatalf("GET /estatisticas = %d, %v", resposta.Code, erro)
	}
	esperado := cache.Estatisticas{Itens: 1, Capacidade: 1, Acertos: 1, Ausencias: 1, RemocoesLRU: 1}
	if obtido != esperado {
		t.Fatalf("GET /estatisticas = %+v, esperado %+v", obtido, esperado)
	}
}

func verificarHTTP(t *testing.T, h http.Handler, metodo, caminho, corpo string, status int) {
	t.Helper()
	resposta := httptest.NewRecorder()
	h.ServeHTTP(resposta, httptest.NewRequest(metodo, caminho, strings.NewReader(corpo)))
	if resposta.Code != status {
		t.Errorf("%s %s = %d, esperado %d", metodo, caminho, resposta.Code, status)
	}
}
