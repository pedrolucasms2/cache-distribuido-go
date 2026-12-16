package cachehttp

import (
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

func verificarHTTP(t *testing.T, h http.Handler, metodo, caminho, corpo string, status int) {
	t.Helper()
	resposta := httptest.NewRecorder()
	h.ServeHTTP(resposta, httptest.NewRequest(metodo, caminho, strings.NewReader(corpo)))
	if resposta.Code != status {
		t.Errorf("%s %s = %d, esperado %d", metodo, caminho, resposta.Code, status)
	}
}
