package nodehttp

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pedrolucasms2/cache-distribuido-go/internal/adapters/cachehttp"
	"github.com/pedrolucasms2/cache-distribuido-go/internal/cache"
	"github.com/pedrolucasms2/cache-distribuido-go/internal/cluster"
)

func TestDoisNosEFalha(t *testing.T) {
	a, armazenamentoA := iniciarNo(t)
	b, armazenamentoB := iniciarNo(t)
	cliente, erro := Conectar(a.URL+","+b.URL, time.Second)
	if erro != nil {
		t.Fatal(erro)
	}
	ctx := context.Background()
	verificarErro(t, cliente.Put(ctx, "chave-0", "A", 0))
	verificarErro(t, cliente.Put(ctx, "chave-4", "B", 0))
	verificarLeitura(t, armazenamentoA.Get, "chave-0", "A", nil)
	verificarLeitura(t, armazenamentoA.Get, "chave-4", "", cache.ErrChaveAusente)
	verificarLeitura(t, armazenamentoB.Get, "chave-4", "B", nil)
	ler := func(chave string) (string, error) { return cliente.Get(ctx, chave) }
	verificarLeitura(t, ler, "chave-4", "B", nil)
	verificarErro(t, cliente.Delete(ctx, "chave-4"))
	verificarLeitura(t, ler, "chave-4", "", cache.ErrChaveAusente)
	b.Close()
	verificarLeitura(t, ler, "chave-0", "A", nil)
	_, erro = cliente.Get(ctx, "chave-4")
	var falha *cluster.ErroNo
	if !errors.As(erro, &falha) || falha.No != b.URL || errors.Is(erro, cache.ErrChaveAusente) {
		t.Fatalf("Get após falha = %v, esperado erro de nó para %s", erro, b.URL)
	}
}

func TestEstatisticasDoNo(t *testing.T) {
	no, _ := iniciarNo(t)
	cliente, erro := Conectar(no.URL, time.Second)
	verificarErro(t, erro)
	ctx := context.Background()
	verificarErro(t, cliente.Put(ctx, "a", "1", 0))
	_, _ = cliente.Get(ctx, "a")
	_, _ = cliente.Get(ctx, "b")
	obtido, erro := Estatisticas(ctx, no.URL, time.Second)
	esperado := cache.Estatisticas{Itens: 1, Capacidade: 10, Acertos: 1, Ausencias: 1}
	if erro != nil || obtido != esperado {
		t.Fatalf("Estatisticas = %+v, %v, esperado %+v", obtido, erro, esperado)
	}
	no.Close()
	if _, erro := Estatisticas(ctx, no.URL, time.Second); erro == nil {
		t.Fatal("Estatisticas de um nó encerrado deveria falhar")
	}
}

func TestConectarValidaEnderecos(t *testing.T) {
	for _, enderecos := range []string{"127.0.0.1:8081", "ftp://no", "http://", "http://no/caminho", "http://u:s@no", "http://no?x=1", "http://a,http://a"} {
		if _, erro := Conectar(enderecos, time.Second); erro == nil {
			t.Errorf("Conectar(%q) aceitou um endereço inválido", enderecos)
		}
	}
	if _, erro := Conectar("http://a", 0); erro == nil {
		t.Error("Conectar aceitou prazo zero")
	}
	if _, erro := Conectar(" http://a/ , https://b:9000 ", time.Second); erro != nil {
		t.Errorf("Conectar rejeitou endereços válidos: %v", erro)
	}
}

func TestReutilizaConexoesSobConcorrencia(t *testing.T) {
	armazenamento, erro := cache.Novo(10)
	verificarErro(t, erro)
	var conexoes atomic.Int64
	no := httptest.NewUnstartedServer(cachehttp.Novo(armazenamento))
	no.Config.ConnState = func(_ net.Conn, estado http.ConnState) {
		if estado == http.StateNew {
			conexoes.Add(1)
		}
	}
	no.Start()
	defer no.Close()
	cliente, erro := Conectar(no.URL, time.Second)
	verificarErro(t, erro)

	const tarefas, leituras = 16, 50
	var wg sync.WaitGroup
	for i := 0; i < tarefas; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < leituras; j++ {
				_, _ = cliente.Get(context.Background(), "chave")
			}
		}()
	}
	wg.Wait()
	if abertas := conexoes.Load(); abertas > 2*tarefas {
		t.Fatalf("%d conexões TCP para %d leituras de %d tarefas; esperado reaproveitamento", abertas, tarefas*leituras, tarefas)
	}
}

func TestPrazoTransporte(t *testing.T) {
	bloqueado := httptest.NewServer(http.HandlerFunc(aguardarCancelamento))
	defer bloqueado.Close()
	cliente, erro := Conectar(bloqueado.URL, 20*time.Millisecond)
	if erro != nil {
		t.Fatal(erro)
	}
	_, erro = cliente.Get(context.Background(), "chave")
	var prazo net.Error
	if !errors.As(erro, &prazo) || !prazo.Timeout() || errors.Is(erro, cache.ErrChaveAusente) {
		t.Fatalf("Get = %v, esperado prazo de rede excedido", erro)
	}
}

func aguardarCancelamento(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }

func iniciarNo(t *testing.T) (*httptest.Server, *cache.Cache) {
	t.Helper()
	armazenamento, erro := cache.Novo(10)
	verificarErro(t, erro)
	servidor := httptest.NewServer(cachehttp.Novo(armazenamento))
	t.Cleanup(servidor.Close)
	return servidor, armazenamento
}

func verificarLeitura(t *testing.T, ler func(string) (string, error), chave, valor string, erroEsperado error) {
	t.Helper()
	obtido, erro := ler(chave)
	if obtido != valor || !errors.Is(erro, erroEsperado) {
		t.Fatalf("Get(%q) = %q, %v, esperado %q, %v", chave, obtido, erro, valor, erroEsperado)
	}
}

func verificarErro(t *testing.T, erro error) {
	t.Helper()
	if erro != nil {
		t.Fatal(erro)
	}
}
