package cluster

import (
	"context"
	"errors"
	"math"
	"strconv"
	"testing"

	"github.com/pedrolucasms2/cache-distribuido-go/internal/cache"
)

// transporteFalso guarda as chaves por nó e pode falhar em um nó escolhido.
type transporteFalso struct {
	dados map[string]map[string]string
	falho string
}

var errNoForaDoAr = errors.New("conexão recusada")

func novoTransporteFalso() *transporteFalso {
	return &transporteFalso{dados: map[string]map[string]string{}}
}

func (t *transporteFalso) Get(_ context.Context, no, chave string) (string, error) {
	if no == t.falho {
		return "", errNoForaDoAr
	}
	valor, existe := t.dados[no][chave]
	if !existe {
		return "", cache.ErrChaveAusente
	}
	return valor, nil
}

func (t *transporteFalso) Put(_ context.Context, no, chave, valor string, _ int64) error {
	if no == t.falho {
		return errNoForaDoAr
	}
	if t.dados[no] == nil {
		t.dados[no] = map[string]string{}
	}
	t.dados[no][chave] = valor
	return nil
}

func (t *transporteFalso) Delete(_ context.Context, no, chave string) error {
	if no == t.falho {
		return errNoForaDoAr
	}
	delete(t.dados[no], chave)
	return nil
}

func TestNovoValidaEntradas(t *testing.T) {
	transporte := novoTransporteFalso()
	casos := map[string]struct {
		nos        []string
		transporte Transporte
	}{
		"sem nós":           {nil, transporte},
		"sem transporte":    {[]string{"a"}, nil},
		"endereço vazio":    {[]string{"a", ""}, transporte},
		"endereço repetido": {[]string{"a", "a"}, transporte},
	}
	for nome, caso := range casos {
		if _, erro := Novo(caso.nos, caso.transporte); erro == nil {
			t.Errorf("%s: Novo aceitou uma configuração inválida", nome)
		}
	}
}

func TestRoteamentoDeterministico(t *testing.T) {
	nos := []string{"A", "B"}
	cliente, erro := Novo(nos, novoTransporteFalso())
	if erro != nil {
		t.Fatal(erro)
	}
	nos[0] = "alterado"
	esperado := map[string]string{"chave-0": "A", "chave-3": "A", "chave-4": "B", "chave-7": "B"}
	for chave, no := range esperado {
		for i := 0; i < 3; i++ {
			if obtido := cliente.NoResponsavel(chave); obtido != no {
				t.Fatalf("NoResponsavel(%q) = %q, esperado %q", chave, obtido, no)
			}
		}
	}
	if lista := cliente.Nos(); len(lista) != 2 || lista[0] != "A" || lista[1] != "B" {
		t.Fatalf("Nos() = %v, esperado [A B]", lista)
	}
}

func TestDistribuicaoEquilibrada(t *testing.T) {
	const chaves = 10000
	for _, quantidade := range []int{2, 3, 4, 5} {
		nos := make([]string, quantidade)
		for i := range nos {
			nos[i] = "no-" + strconv.Itoa(i)
		}
		cliente, erro := Novo(nos, novoTransporteFalso())
		if erro != nil {
			t.Fatal(erro)
		}
		contagem := map[string]int{}
		for i := 0; i < chaves; i++ {
			contagem[cliente.NoResponsavel("chave-"+strconv.Itoa(i))]++
		}
		ideal := float64(chaves) / float64(quantidade)
		for _, no := range nos {
			if desvio := math.Abs(float64(contagem[no])-ideal) / ideal; desvio > 0.05 {
				t.Errorf("%d nós: %s recebeu %d chaves, desvio de %.1f%%", quantidade, no, contagem[no], desvio*100)
			}
		}
	}
}

func TestOperacoesNoNoResponsavel(t *testing.T) {
	transporte := novoTransporteFalso()
	cliente, erro := Novo([]string{"A", "B"}, transporte)
	if erro != nil {
		t.Fatal(erro)
	}
	ctx := context.Background()
	if erro := cliente.Put(ctx, "chave-4", "valor", 0); erro != nil {
		t.Fatal(erro)
	}
	if transporte.dados["B"]["chave-4"] != "valor" || len(transporte.dados["A"]) != 0 {
		t.Fatalf("Put gravou fora do nó responsável: %v", transporte.dados)
	}
	if valor, erro := cliente.Get(ctx, "chave-4"); valor != "valor" || erro != nil {
		t.Fatalf("Get = %q, %v", valor, erro)
	}
	if erro := cliente.Delete(ctx, "chave-4"); erro != nil {
		t.Fatal(erro)
	}
	if _, erro := cliente.Get(ctx, "chave-4"); !errors.Is(erro, cache.ErrChaveAusente) {
		t.Fatalf("Get após Delete = %v, esperado ausência sem erro de nó", erro)
	}
	var falha *ErroNo
	if _, erro := cliente.Get(ctx, "chave-4"); errors.As(erro, &falha) {
		t.Fatalf("ausência não deve ser tratada como falha do nó: %v", erro)
	}
}

func TestFalhaDeUmNo(t *testing.T) {
	transporte := novoTransporteFalso()
	cliente, erro := Novo([]string{"A", "B"}, transporte)
	if erro != nil {
		t.Fatal(erro)
	}
	ctx := context.Background()
	_ = cliente.Put(ctx, "chave-0", "a", 0)
	transporte.falho = "B"
	if valor, erro := cliente.Get(ctx, "chave-0"); valor != "a" || erro != nil {
		t.Fatalf("chave do nó ativo: Get = %q, %v", valor, erro)
	}
	operacoes := map[string]func() error{
		"get":    func() error { _, erro := cliente.Get(ctx, "chave-4"); return erro },
		"put":    func() error { return cliente.Put(ctx, "chave-4", "b", 0) },
		"delete": func() error { return cliente.Delete(ctx, "chave-4") },
	}
	for operacao, executar := range operacoes {
		erro := executar()
		var falha *ErroNo
		if !errors.As(erro, &falha) || falha.Operacao != operacao || falha.No != "B" || !errors.Is(erro, errNoForaDoAr) {
			t.Errorf("%s com B fora do ar = %v, esperado ErroNo em B", operacao, erro)
		}
	}
}
