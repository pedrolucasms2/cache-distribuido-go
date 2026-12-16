// O pacote cachehttp expõe o cache local via HTTP.
package cachehttp

import (
	"errors"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pedrolucasms2/cache-distribuido-go/internal/cache"
)

const maxBytesValor = 1 << 20

var chaveValida = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

type tratador struct{ armazenamento *cache.Cache }

// Novo atende GET, PUT e DELETE em /cache/{chave}.
func Novo(armazenamento *cache.Cache) http.Handler {
	return tratador{armazenamento}
}

func (h tratador) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	chave, encontrada := strings.CutPrefix(r.URL.Path, "/cache/")
	if !encontrada || !chaveValida.MatchString(chave) {
		http.Error(w, "chave de cache inválida", http.StatusBadRequest)
		return
	}
	switch r.Method {
	case http.MethodGet:
		consultar(w, h.armazenamento, chave)
	case http.MethodPut:
		gravar(w, r, h.armazenamento, chave)
	case http.MethodDelete:
		h.armazenamento.Delete(chave)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		http.Error(w, "método não aceito", http.StatusMethodNotAllowed)
	}
}

func consultar(w http.ResponseWriter, armazenamento *cache.Cache, chave string) {
	valor, erro := armazenamento.Get(chave)
	if errors.Is(erro, cache.ErrChaveAusente) {
		http.Error(w, "chave ausente", http.StatusNotFound)
		return
	}
	if erro != nil {
		http.Error(w, "falha ao ler o cache", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = io.WriteString(w, valor)
}

func gravar(w http.ResponseWriter, r *http.Request, armazenamento *cache.Cache, chave string) {
	ttl := r.URL.Query().Get("ttl")
	if ttl == "" {
		ttl = "0"
	}
	segundos, erro := strconv.ParseInt(ttl, 10, 64)
	if erro != nil || segundos < 0 || segundos > math.MaxInt64/int64(time.Second) {
		http.Error(w, "TTL em segundos inválido", http.StatusBadRequest)
		return
	}
	valor, erro := io.ReadAll(io.LimitReader(r.Body, maxBytesValor+1))
	if erro != nil {
		http.Error(w, "corpo da requisição inválido", http.StatusBadRequest)
		return
	}
	if len(valor) > maxBytesValor {
		http.Error(w, "o valor excede 1 MiB", http.StatusRequestEntityTooLarge)
		return
	}
	if erro := armazenamento.Put(chave, string(valor), time.Duration(segundos)*time.Second); erro != nil {
		http.Error(w, "falha ao gravar no cache", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
