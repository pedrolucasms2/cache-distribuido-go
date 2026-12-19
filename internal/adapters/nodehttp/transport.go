// O pacote nodehttp implementa o transporte HTTP entre o cliente e os nós.
package nodehttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pedrolucasms2/cache-distribuido-go/internal/cache"
	"github.com/pedrolucasms2/cache-distribuido-go/internal/cluster"
)

// NosPadrao são os endereços da demonstração local, em ordem de roteamento.
const NosPadrao = "http://127.0.0.1:8081,http://127.0.0.1:8082"

// maxConexoesOciosas limita as conexões mantidas abertas para reutilização em cada nó.
const maxConexoesOciosas = 128

// ErrEntradaInvalida indica que o nó rejeitou a chave, o valor ou o TTL.
var ErrEntradaInvalida = errors.New("o nó rejeitou a entrada do cache")

type transporte struct{ cliente *http.Client }

// Conectar configura o cliente com endereços HTTP separados por vírgulas.
func Conectar(enderecos string, prazo time.Duration) (*cluster.Cliente, error) {
	if prazo <= 0 {
		return nil, errors.New("o prazo deve ser positivo")
	}
	nos := strings.Split(enderecos, ",")
	for i, no := range nos {
		nos[i] = strings.TrimSuffix(strings.TrimSpace(no), "/")
	}
	if i := slices.IndexFunc(nos, origemInvalida); i >= 0 {
		return nil, fmt.Errorf("endereço de nó inválido %q", nos[i])
	}
	// O padrão do Go mantém só 2 conexões ociosas por host; sob concorrência, as demais seriam
	// abertas e fechadas a cada requisição, esgotando as portas efêmeras do cliente.
	conexoes := http.DefaultTransport.(*http.Transport).Clone()
	conexoes.MaxIdleConns = maxConexoesOciosas * len(nos)
	conexoes.MaxIdleConnsPerHost = maxConexoesOciosas
	return cluster.Novo(nos, transporte{&http.Client{Timeout: prazo, Transport: conexoes, CheckRedirect: recusarRedirecionamento}})
}

func origemInvalida(no string) bool {
	endereco, erro := url.Parse(no)
	return erro != nil || (endereco.Scheme != "http" && endereco.Scheme != "https") || endereco.Hostname() == "" ||
		endereco.User != nil || endereco.Path != "" || endereco.RawQuery != "" || endereco.ForceQuery || endereco.Fragment != ""
}

// Estatisticas consulta os contadores e a ocupação de um nó.
func Estatisticas(ctx context.Context, no string, prazo time.Duration) (cache.Estatisticas, error) {
	var estatisticas cache.Estatisticas
	requisicao, erro := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(no, "/")+"/estatisticas", nil)
	if erro != nil {
		return estatisticas, erro
	}
	resposta, erro := (&http.Client{Timeout: prazo, CheckRedirect: recusarRedirecionamento}).Do(requisicao)
	if erro != nil {
		return estatisticas, erro
	}
	defer resposta.Body.Close()
	if resposta.StatusCode != http.StatusOK {
		return estatisticas, fmt.Errorf("status HTTP inesperado %d", resposta.StatusCode)
	}
	return estatisticas, json.NewDecoder(io.LimitReader(resposta.Body, 4096)).Decode(&estatisticas)
}

func recusarRedirecionamento(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

func (t transporte) Get(ctx context.Context, no, chave string) (string, error) {
	return t.requisitar(ctx, http.MethodGet, no, chave, "", "", http.StatusOK)
}

func (t transporte) Put(ctx context.Context, no, chave, valor string, ttlSegundos int64) error {
	_, erro := t.requisitar(ctx, http.MethodPut, no, chave, "?ttl="+strconv.FormatInt(ttlSegundos, 10), valor, http.StatusNoContent)
	return erro
}

func (t transporte) Delete(ctx context.Context, no, chave string) error {
	_, erro := t.requisitar(ctx, http.MethodDelete, no, chave, "", "", http.StatusNoContent)
	return erro
}

func (t transporte) requisitar(ctx context.Context, metodo, no, chave, consulta, valor string, esperado int) (string, error) {
	requisicao, erro := http.NewRequestWithContext(ctx, metodo, no+"/cache/"+url.PathEscape(chave)+consulta, strings.NewReader(valor))
	if erro != nil {
		return "", erro
	}
	resposta, erro := t.cliente.Do(requisicao)
	if erro != nil {
		return "", erro
	}
	defer resposta.Body.Close()
	if resposta.StatusCode == esperado {
		corpo, erro := io.ReadAll(resposta.Body)
		return string(corpo), erro
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resposta.Body, 4096))
	if metodo == http.MethodGet && resposta.StatusCode == http.StatusNotFound {
		return "", cache.ErrChaveAusente
	}
	if resposta.StatusCode == http.StatusBadRequest || resposta.StatusCode == http.StatusRequestEntityTooLarge {
		return "", fmt.Errorf("HTTP %d: %w", resposta.StatusCode, ErrEntradaInvalida)
	}
	return "", fmt.Errorf("status HTTP inesperado %d", resposta.StatusCode)
}
