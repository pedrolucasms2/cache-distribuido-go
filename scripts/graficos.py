#!/usr/bin/env python3
"""Gera as figuras a partir dos CSVs de scripts/demo.sh.

Uso: python3 scripts/graficos.py [pasta_dos_csv] [pasta_das_figuras] [tela|ieee]
  tela: SVGs largos para o README e a documentação (padrão);
  ieee: PDFs no tamanho de coluna do modelo IEEE, para o relatório em LaTeX.
Requer matplotlib.
"""
import csv
import sys
from decimal import ROUND_HALF_UP, Decimal
from pathlib import Path

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt  # noqa: E402
from matplotlib.ticker import FuncFormatter  # noqa: E402

# Mesmos parâmetros de scripts/demo.sh, etapa 3.
CAPACIDADE_TOTAL = 2 * 100
REQUISICOES_CAPACIDADE = 5000

AZUL, LARANJA, VERDE_AGUA = "#257de0", "#f47230", "#00b894"
TEXTO, TEXTO_SECUNDARIO, GRADE, SUPERFICIE = "#191919", "#666666", "#e6e6e6", "#ffffff"

# Tamanhos em polegadas. No IEEE, a coluna tem 3,5 in e a página útil, 7,16 in.
PERFIS = {
    "tela": {"formato": "svg", "fonte": 10, "rotulo": 9, "marcador": 6, "titulos": True,
             "concorrencia": (10, 3.8), "capacidade": (8, 4), "falha": (9, 3.6)},
    "ieee": {"formato": "pdf", "fonte": 7.5, "rotulo": 7, "marcador": 4, "titulos": False,
             "concorrencia": (7.0, 2.1), "capacidade": (3.45, 2.25), "falha": (3.45, 1.95)},
}


def configurar(perfil):
    plt.rcParams.update({
        "font.family": "DejaVu Sans",
        "font.size": perfil["fonte"],
        "text.color": TEXTO,
        "axes.labelcolor": TEXTO_SECUNDARIO,
        "axes.edgecolor": GRADE,
        "axes.facecolor": SUPERFICIE,
        "figure.facecolor": SUPERFICIE,
        "axes.grid": True,
        "grid.color": GRADE,
        "grid.linewidth": 0.8,
        "axes.spines.top": False,
        "axes.spines.right": False,
        "xtick.color": TEXTO_SECUNDARIO,
        "ytick.color": TEXTO_SECUNDARIO,
        "lines.linewidth": 2 if perfil["formato"] == "svg" else 1.5,
        "svg.hashsalt": "cache-distribuido",
        "pdf.fonttype": 42,
    })


def br(valor, casas=1):
    """Formata um número com vírgula decimal e ponto de milhar.

    Arredonda meio para cima (50,55 -> 50,6), como no texto do relatório; o
    formato de float do Python levaria 50,55 a 50,5.
    """
    arredondado = Decimal(repr(float(valor))).quantize(Decimal(1).scaleb(-casas), rounding=ROUND_HALF_UP)
    texto = f"{arredondado:,.{casas}f}"
    return texto.replace(",", "_").replace(".", ",").replace("_", ".")


def ler(pasta, nome):
    with open(Path(pasta) / nome, newline="", encoding="utf-8") as arquivo:
        return list(csv.DictReader(arquivo))


def linha(eixo, xs, ys, cor, perfil):
    eixo.plot(xs, ys, color=cor, marker="o", markersize=perfil["marcador"],
              markeredgecolor=SUPERFICIE, markeredgewidth=1.5, zorder=3)


def rotular_fim(eixo, x, y, texto, perfil):
    eixo.annotate(texto, (x, y), xytext=(6, 0), textcoords="offset points",
                  va="center", ha="left", color=TEXTO, fontsize=perfil["rotulo"])


def figura_concorrencia(linhas, destino, perfil):
    concorrencias = sorted({int(l["concorrencia"]) for l in linhas})
    serie = {modo: {int(l["concorrencia"]): l for l in linhas if l["modo"] == modo} for modo in ("direto", "cache")}
    nomes = {"direto": "Sem cache", "cache": "Com cache"}
    cores = {"direto": AZUL, "cache": LARANJA}
    posicoes = list(range(len(concorrencias)))

    figura, (eixo_lat, eixo_vazao) = plt.subplots(1, 2, figsize=perfil["concorrencia"])
    for modo in ("direto", "cache"):
        p50 = [float(serie[modo][c]["p50_ms"]) for c in concorrencias]
        vazao = [float(serie[modo][c]["vazao_rps"]) for c in concorrencias]
        linha(eixo_lat, posicoes, p50, cores[modo], perfil)
        linha(eixo_vazao, posicoes, vazao, cores[modo], perfil)
        rotular_fim(eixo_lat, posicoes[-1], p50[-1], nomes[modo], perfil)
        rotular_fim(eixo_vazao, posicoes[-1], vazao[-1], nomes[modo], perfil)

    eixo_lat.set_yscale("log")
    eixo_lat.set_yticks([0.05, 0.1, 0.2, 0.5, 1, 2, 5, 10])
    eixo_lat.set_ylim(0.05, 12)
    eixo_lat.minorticks_off()
    eixo_lat.yaxis.set_major_formatter(FuncFormatter(lambda v, _: br(v, 2 if v < 1 else 0)))
    eixo_vazao.yaxis.set_major_formatter(FuncFormatter(lambda v, _: br(v, 0)))
    prefixos = ("", "") if perfil["titulos"] else ("(a) ", "(b) ")
    eixo_lat.set_title(prefixos[0] + "Latência mediana (p50, ms, escala log)", loc="left", fontsize=perfil["fonte"])
    eixo_vazao.set_title(prefixos[1] + "Vazão (requisições por segundo)", loc="left", fontsize=perfil["fonte"])
    for eixo in (eixo_lat, eixo_vazao):
        eixo.set_xticks(posicoes, [str(c) for c in concorrencias])
        eixo.set_xlabel("Tarefas concorrentes")
        eixo.set_xlim(-0.2, len(concorrencias) - 0.2)
        eixo.grid(axis="x", visible=False)
    figura.tight_layout()
    figura.savefig(destino)
    plt.close(figura)


def figura_capacidade(linhas, destino, perfil):
    figura, eixo = plt.subplots(figsize=perfil["capacidade"])
    nomes = {"uniforme": "Uniforme", "zipf": "Zipf"}
    cores = {"uniforme": AZUL, "zipf": LARANJA}
    for distribuicao in ("uniforme", "zipf"):
        pontos = sorted((int(l["chaves"]), float(l["taxa_acertos"]) * 100) for l in linhas if l["distribuicao"] == distribuicao)
        xs, ys = zip(*pontos)
        linha(eixo, xs, ys, cores[distribuicao], perfil)
        rotular_fim(eixo, xs[-1], ys[-1], f"{nomes[distribuicao]}: {br(ys[-1])}%", perfil)

    chaves = sorted({int(l["chaves"]) for l in linhas})
    estimativa = [100 * (1 - k / REQUISICOES_CAPACIDADE if k <= CAPACIDADE_TOTAL else CAPACIDADE_TOTAL / k) for k in chaves]
    eixo.plot(chaves, estimativa, color=TEXTO_SECUNDARIO, linestyle=(0, (4, 3)), linewidth=1.2, zorder=2)
    meio = chaves.index(2 * CAPACIDADE_TOTAL)
    eixo.annotate("Estimativa C/K", (chaves[meio], estimativa[meio]), xytext=(8, 4),
                  textcoords="offset points", ha="left", va="bottom", color=TEXTO_SECUNDARIO,
                  fontsize=perfil["rotulo"])
    eixo.axvline(CAPACIDADE_TOTAL, color=TEXTO_SECUNDARIO, linewidth=0.8, zorder=1)
    eixo.annotate(f"C = {CAPACIDADE_TOTAL}", (CAPACIDADE_TOTAL, 4), xytext=(4, 0),
                  textcoords="offset points", color=TEXTO_SECUNDARIO, fontsize=perfil["rotulo"])

    eixo.set_xscale("log", base=2)
    eixo.set_xticks(chaves, [str(k) for k in chaves])
    eixo.minorticks_off()
    eixo.set_xlim(chaves[0] / 1.2, chaves[-1] * 2.6)
    eixo.set_ylim(0, 105)
    eixo.yaxis.set_major_formatter(FuncFormatter(lambda v, _: f"{v:.0f}%"))
    eixo.set_xlabel("Chaves distintas na carga (K), escala log")
    if perfil["titulos"]:
        eixo.set_title("Taxa de acertos com 100 entradas por nó", loc="left", fontsize=perfil["fonte"])
    else:
        eixo.set_ylabel("Taxa de acertos")
    eixo.grid(axis="x", visible=False)
    figura.tight_layout()
    figura.savefig(destino)
    plt.close(figura)


def figura_falha(linhas, destino, perfil):
    if perfil["titulos"]:
        nomes = ("Acerto no cache", "Ausência (origem)", "Nó indisponível (origem)")
    else:
        nomes = ("Acerto", "Ausência", "Nó indisponível")
    partes = list(zip(("acertos", "ausencias", "erros_leitura"), nomes, (AZUL, LARANJA, VERDE_AGUA)))
    figura, eixo = plt.subplots(figsize=perfil["falha"])
    eixo.set_axisbelow(True)
    for indice, linha_csv in enumerate(reversed(linhas)):
        total = int(linha_csv["requisicoes"])
        inicio = 0.0
        for campo, _, cor in partes:
            largura = 100 * int(linha_csv[campo]) / total
            if largura == 0:
                continue
            eixo.barh(indice, largura, left=inicio, height=0.6, color=cor, edgecolor=SUPERFICIE, linewidth=1.5)
            if largura >= 8:
                eixo.text(inicio + largura / 2, indice, f"{br(largura)}%", ha="center", va="center",
                          color="#ffffff" if cor == AZUL else TEXTO, fontsize=perfil["rotulo"])
            inicio += largura
        if perfil["titulos"]:
            eixo.text(103, indice, f"p50 {br(float(linha_csv['p50_ms']), 2)} ms · {br(float(linha_csv['vazao_rps']), 0)} req/s",
                      va="center", ha="left", color=TEXTO_SECUNDARIO, fontsize=perfil["rotulo"])
    cenarios = [l["cenario"] for l in reversed(linhas)]
    eixo.set_yticks(range(len(cenarios)), [c[:1].upper() + c[1:] for c in cenarios])
    eixo.set_xlim(0, 100)
    eixo.xaxis.set_major_formatter(FuncFormatter(lambda v, _: f"{v:.0f}%"))
    eixo.set_xlabel(f"Parcela das {br(int(linhas[0]['requisicoes']), 0)} leituras")
    eixo.grid(axis="y", visible=False)
    eixo.tick_params(axis="y", length=0, labelcolor=TEXTO)
    eixo.legend(handles=[plt.Rectangle((0, 0), 1, 1, color=cor) for _, _, cor in partes],
                labels=[nome for _, nome, _ in partes], loc="lower center", bbox_to_anchor=(0.5, 1.0),
                ncol=3, frameon=False, fontsize=perfil["rotulo"], handlelength=1, columnspacing=1)
    figura.tight_layout()
    if perfil["titulos"]:
        figura.subplots_adjust(right=0.76)
    figura.savefig(destino)
    plt.close(figura)


def main():
    origem = sys.argv[1] if len(sys.argv) > 1 else "resultados"
    destino = Path(sys.argv[2] if len(sys.argv) > 2 else "docs/img")
    perfil = PERFIS[sys.argv[3] if len(sys.argv) > 3 else "tela"]
    configurar(perfil)
    destino.mkdir(parents=True, exist_ok=True)
    extensao = perfil["formato"]
    figura_concorrencia(ler(origem, "concorrencia.csv"), destino / f"concorrencia.{extensao}", perfil)
    figura_capacidade(ler(origem, "capacidade.csv"), destino / f"capacidade.{extensao}", perfil)
    figura_falha(ler(origem, "falha.csv"), destino / f"falha.{extensao}", perfil)
    print(f"figuras gravadas em {destino}/")


if __name__ == "__main__":
    main()
