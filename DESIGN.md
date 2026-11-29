---
name: Template Go — Aplicação Web SSR
description: Base de aplicação web SSR em Go com login, painel autenticado e CSS próprio.
colors:
  accent: "#4f46e5"
  accent-strong: "#4338ca"
  accent-soft: "rgba(79, 70, 229, 0.12)"
  danger: "#b91c1c"
  danger-soft: "rgba(185, 28, 28, 0.1)"
  success: "#15803d"
  success-soft: "rgba(21, 128, 61, 0.12)"
  background: "#f5f6fa"
  surface: "#ffffff"
  surface-muted: "#f9fafb"
  border: "#e2e5ec"
  text: "#111827"
  text-muted: "#5b6472"
  accent-dark: "#818cf8"
  accent-strong-dark: "#a5b4fc"
  accent-soft-dark: "rgba(129, 140, 248, 0.16)"
  danger-dark: "#fca5a5"
  danger-soft-dark: "rgba(248, 113, 113, 0.16)"
  success-dark: "#86efac"
  success-soft-dark: "rgba(74, 222, 128, 0.14)"
  background-dark: "#0b0f19"
  surface-dark: "#151a26"
  surface-muted-dark: "#1b2130"
  border-dark: "#2a3242"
  text-dark: "#f3f4f6"
  text-muted-dark: "#9aa4b2"
typography:
  display-xl:
    fontFamily: 'system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "3rem"
    fontWeight: 800
    lineHeight: 1.1
    letterSpacing: "-0.03em"
  display:
    fontFamily: 'system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "1.75rem"
    fontWeight: 700
    lineHeight: 1.2
    letterSpacing: "-0.02em"
  headline:
    fontFamily: 'system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "1.6rem"
    fontWeight: 700
    lineHeight: 1.2
    letterSpacing: "-0.02em"
  title:
    fontFamily: 'system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "1.4rem"
    fontWeight: 700
    lineHeight: 1.25
  subtitle:
    fontFamily: 'system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "1.1rem"
    fontWeight: 600
    lineHeight: 1.25
  brand:
    fontFamily: 'system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "1.05rem"
    fontWeight: 700
    lineHeight: 1.2
    letterSpacing: "-0.01em"
  body:
    fontFamily: 'system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "16px"
    fontWeight: 400
    lineHeight: 1.55
  body-sm:
    fontFamily: 'system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "0.92rem"
    fontWeight: 400
    lineHeight: 1.5
  nav:
    fontFamily: 'system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "0.9rem"
    fontWeight: 700
    lineHeight: 1.2
  label:
    fontFamily: 'system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "0.88rem"
    fontWeight: 600
    lineHeight: 1.3
  caption:
    fontFamily: 'system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "0.85rem"
    fontWeight: 400
    lineHeight: 1.4
  meta:
    fontFamily: 'system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "0.8rem"
    fontWeight: 400
    lineHeight: 1.3
  micro:
    fontFamily: 'system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "0.78rem"
    fontWeight: 600
    lineHeight: 1.3
    letterSpacing: "0.05em"
rounded:
  sm: "8px"
  marker: "10px"
  md: "14px"
  lg: "20px"
  pill: "999px"
  circle: "50%"
components:
  button-primary:
    backgroundColor: "{colors.accent}"
    textColor: "#ffffff"
    rounded: "{rounded.sm}"
    padding: "10px 18px"
  button-primary-hover:
    backgroundColor: "{colors.accent-strong}"
    textColor: "#ffffff"
    rounded: "{rounded.sm}"
  button-ghost:
    backgroundColor: "transparent"
    textColor: "{colors.text}"
    rounded: "{rounded.sm}"
    padding: "10px 18px"
  card:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.text}"
    rounded: "{rounded.md}"
    padding: "28px"
  field:
    backgroundColor: "{colors.surface-muted}"
    textColor: "{colors.text}"
    rounded: "{rounded.sm}"
    padding: "11px 13px"
---

# Design System: Template Go — Aplicação Web SSR

> Este documento descreve o sistema visual **já existente** no template. Ele é
> genérico e reutilizável: um projeto adotante pode rebrandar mudando os tokens
> descritos aqui, sem reescrever a estrutura do CSS. Nada neste arquivo altera
> `src/web/static/css/app.css`; ele apenas o documenta.

## Overview

**Creative North Star: "A Base Serena"**

O sistema visual é uma base funcional e discreta para aplicações autenticadas.
A interface some a favor da tarefa: superfícies claras, um único acento índigo,
tipografia de sistema e espaçamento generoso. É o ponto de partida de um painel
administrativo ou ferramenta interna, não uma declaração de marca.

O layout é centrado e previsível (container de 1080 px), com cartões de raio
suave sobre um fundo levemente acinzentado. O contraste entre superfície e fundo,
aliado a uma sombra baixa e difusa, cria profundidade sem ornamento. O dark mode
não inverte as cores mecanicamente: ele troca os tokens para um fundo azul-noite
e um acento mais claro, preservando a mesma hierarquia.

O sistema evita JavaScript, CDNs e frameworks de front-end. A interação vem de
links, formulários e estados nativos do navegador; o acabamento vem dos tokens,
não de efeitos.

**Key Characteristics:**

- Um único acento índigo, usado em ações, links e destaques.
- Superfícies brancas sobre fundo acinzentado, com borda fina e sombra baixa.
- Tipografia de sistema, sem fontes externas.
- Raios suaves (8/14/20 px) e nenhum ângulo decorativo.
- Dark mode automático via `prefers-color-scheme`.
- Movimento mínimo e desligável via `prefers-reduced-motion`.

## Colors

A paleta é neutra com um único acento índigo, mais cores semânticas de sucesso e
erro. No dark mode, os mesmos papéis são remapeados para valores mais claros.

### Primary

- **Índigo de Ação** (`#4f46e5`): acento único do sistema. Usado em links, botão
  primário, foco visível, ícone da marca e realce informativo. No dark mode vira
  `#818cf8`.
- **Índigo Profundo** (`#4338ca`): estado hover/ativo do acento e texto sobre
  fundos suaves. No dark mode vira `#a5b4fc`.
- **Índigo Névoa** (`rgba(79, 70, 229, 0.12)`): fundo suave de avatar, flash
  informativo e anel de foco. No dark mode vira
  `rgba(129, 140, 248, 0.16)`.

### Neutral

- **Papel Frio** (`#f5f6fa`): fundo geral da página. No dark mode, `#0b0f19`.
- **Superfície** (`#ffffff`): cartões, topbar e superfícies elevadas. No dark
  mode, `#151a26`.
- **Superfície Suave** (`#f9fafb`): fundo de inputs e hover de botão fantasma.
  No dark mode, `#1b2130`.
- **Borda** (`#e2e5ec`): divisores, contorno de cartões e inputs. No dark mode,
  `#2a3242`.
- **Tinta** (`#111827`): texto principal. No dark mode, `#f3f4f6`.
- **Tinta Atenuada** (`#5b6472`): texto secundário, legendas e metadados. No
  dark mode, `#9aa4b2`.
- **Vermelho de Erro** (`#b91c1c`) e **Verde de Sucesso** (`#15803d`): cores
  semânticas para alertas e badges, com variantes suaves de fundo.

### Named Rules

**The One Accent Rule.** O índigo é o único acento. Não introduza uma segunda cor
de marca; cores fora da paleta só entram como semântica de estado (erro,
sucesso) ou como conteúdo do adotante.

**The Contrast Pair Rule.** Cada cor de primeiro plano vem acompanhada do seu par
de fundo (`--text`/`--bg`, `--danger`/`--danger-soft`). Ao rebrandar, troque os
dois juntos e valide o contraste.

## Typography

**Display Font:** system-ui (com `-apple-system`, `Segoe UI`, `Roboto`,
`Helvetica Neue`, `Arial`, `sans-serif`)
**Body Font:** a mesma pilha de sistema
**Label/Mono Font:** não há fonte monoespaçada

**Character:** tipografia nativa e neutra. Não carrega arquivos de fonte, não
depende de rede e se adapta ao sistema operacional do usuário. O peso e o
espaçamento negativo fazem a hierarquia, não a família.

### Hierarchy

- **Display** (700, `1.75rem`, `1.2`, `-0.02em`): título de boas-vindas do
  dashboard.
- **Headline** (700, `1.6rem`, `1.2`, `-0.02em`): título da tela de login.
- **Title** (600–700, `1.1–1.4rem`, `1.25`): títulos de cartão e de erro.
- **Body** (400, `16px`, `1.55`): texto corrente, com largura confortável no
  container de 1080 px.
- **Label** (600, `0.78–0.88rem`, `1.3`): rótulos de formulário, `dt` de
  detalhes (caixa alta, `0.05em`) e metadados do usuário.
- **Steps auxiliares** (`0.78–1.05rem`, pesos 400–700): marca (`1.05rem`),
  navegação (`0.9rem`), texto pequeno (`0.85–0.92rem`) e micro-rótulos
  (`0.78–0.8rem`). Todos usam a mesma pilha de sistema.

### Named Rules

**The Native Stack Rule.** Use `var(--font)` para todo texto. Não adicione fontes
externas, `@font-face` remoto ou CDN: a CSP e o build estático não as preveem.

**The Hierarchy-Not-Weight Rule.** Diferencie níveis por tamanho, cor e
espaçamento antes de recorrer a pesos extremos; o sistema usa no máximo 800.

## Layout

O layout usa um container central de largura máxima **1080 px**, com padding
lateral de **24 px** (16 px abaixo de 640 px). A topbar ocupa a largura toda e
alinha marca e navegação do usuário; o conteúdo fica em uma coluna com cartões.

O dashboard usa `grid-template-columns: repeat(auto-fit, minmax(280px, 1fr))`
com `gap` de 24 px, colapsando para uma coluna em telas estreitas. Login e erro
são telas centradas verticalmente com cartão de até 400/440 px.

O ritmo vertical vem de margens consistentes (12–32 px) e do `gap` de 18 px nos
formulários. O breakpoint único é **640 px**; acima dele o layout é o mesmo, com
mais respiro.

## Elevation & Depth

O sistema usa profundidade híbrida: borda fina + sombra baixa e difusa. A sombra
é ambiental, não decorativa, e existe para separar cartões e a topbar do fundo.
No dark mode, a sombra fica mais escura e intensa para manter a separação.

### Shadow Vocabulary

- **Ambient Card** (`0 1px 2px rgba(16, 24, 40, 0.06), 0 10px 30px rgba(16, 24, 40, 0.08)`):
  cartões, topbar e o link de pular conteúdo.
- **Ambient Card — Dark** (`0 1px 2px rgba(0, 0, 0, 0.4), 0 12px 32px rgba(0, 0, 0, 0.45)`):
  mesma função no dark mode.

### Named Rules

**The Border-First Rule.** Todo cartão tem borda de 1 px. A sombra complementa a
borda; ela não substitui o contorno nem cria cartões flutuantes sem borda.

## Shapes

A linguagem de forma é suave e contida: raios de **8 px** (inputs, botões,
alertas), **10 px** (marca da topbar), **14 px** (cartões) e **20 px** (ícone de
login). Avatares usam raio total (`50%`) e badges de status usam pílula
(`999px`). Não há recortes, ângulos retos decorativos ou geometria agressiva.

## Components

### Buttons

- **Shape:** raio de 8 px (`var(--radius-sm)`), borda de 1 px transparente,
  padding `10px 18px`, tipografia herdada com peso 600.
- **Primary:** fundo `--accent`, texto branco; hover em `--accent-strong`. A
  variante `.btn-block` ocupa 100% da largura.
- **Ghost:** fundo transparente, texto `--text`, borda `--border`; hover com
  fundo `--surface-muted`.
- **Hover / Focus:** transição de 0,15 s em cor e fundo; foco via
  `:focus-visible` com contorno de 3 px em `--accent` e offset de 2 px.

### Cards / Containers

- **Corner Style:** 14 px (`var(--radius)`).
- **Background:** `--surface`.
- **Shadow Strategy:** Ambient Card (ver Elevation & Depth).
- **Border:** 1 px `--border`.
- **Internal Padding:** 28 px (22 px abaixo de 640 px).

### Inputs / Fields

- **Style:** fundo `--surface-muted`, borda 1 px `--border`, raio 8 px, padding
  `11px 13px`, fonte herdada.
- **Focus:** borda `--accent` e anel externo de 3 px em `--accent-soft`, sem
  `outline` padrão.
- **Error / Disabled:** erros são comunicados por um bloco `.alert` acima do
  formulário, não por cor no input; não há estado desabilitado no template.

### Navigation

- **Topbar:** superfície `--surface`, borda inferior `--border`, container de
  1080 px, marca à esquerda e usuário/logout à direita.
- **Brand:** marca de 36 px com gradiente `--accent` → `--accent-strong`, nome em
  peso 700.
- **User nav:** avatar circular com `--accent-soft`/`--accent-strong` e
  iniciais; nome e e-mail em duas linhas. Abaixo de 640 px, o bloco de texto é
  ocultado e restam avatar e botão Sair.

### Alerts e Flash

- **Style:** raio 8 px, padding `12px 14px`, fundo suave e borda translúcida na
  cor semântica.
- **Semantics:** `.alert` usa `role="alert"`; `.flash` usa `role="status"` e
  aparece como faixa no topo do conteúdo.
- **Variants:** sucesso (verde), erro (vermelho) e informação (índigo).

### Details e Badges

- **Details:** lista `dt`/`dd` em coluna, com borda inferior entre itens; `dt`
  em caixa alta, `0.78rem`, `--text-muted`.
- **Badges:** pílula de raio total, `0.8rem`, peso 600, fundo suave de sucesso
  (ativo) ou erro (inativo).

## Do's and Don'ts

### Do:

- **Do** usar `var(--font)` e os tokens de cor/raio em `:root`; eles são o
  contrato do sistema e a única fonte de verdade.
- **Do** manter o contraste AA ao trocar tokens: valide texto principal, texto
  atenuado, botão primário e links no claro e no escuro.
- **Do** garantir foco visível com `:focus-visible` e manter o `.skip-link` como
  primeiro elemento focável.
- **Do** respeitar `prefers-reduced-motion`; toda transição nova deve continuar
  coberta pela regra global de redução.
- **Do** preferir HTML semântico e os componentes existentes (card, form, btn,
  alert, flash, details, badge) antes de criar novos.
- **Do** manter o dark mode completo: cada token claro precisa de um par escuro
  coerente dentro de `@media (prefers-color-scheme: dark)`.

### Don't:

- **Don't** adicionar JavaScript, CDN, framework de front-end ou fonte externa;
  a aplicação é SSR com CSP estrita e binário estático.
- **Don't** introduzir uma segunda cor de marca; use o acento único e as cores
  semânticas.
- **Don't** usar sombras fortes, brilhos, gradientes decorativos ou vidro
  (glassmorphism); a profundidade é baixa e a borda é obrigatória.
- **Don't** redesenhar a estrutura do CSS ao rebrandar; troque os valores dos
  tokens, não as classes.

### Checklist de rebranding

1. Ajuste `--accent`, `--accent-strong` e `--accent-soft` (claro e escuro) para a
   cor de marca, mantendo o contraste AA.
2. Troque `--font` apenas se a nova fonte estiver disponível localmente/por
   sistema; não adicione CDN.
3. Atualize `APP_NAME` (`src/.env`), o título do `<head>` e o texto do rodapé.
4. Substitua `src/web/static/favicon.svg` e o SVG da marca no header/login.
5. Revise os textos de interface em `src/web/templates/`; eles são genéricos e
   presumem português (pt-BR).
6. Revise os raios, espaçamentos e o breakpoint de 640 px apenas se a marca
   exigir; registre a mudança neste documento.
7. Rode `make impeccable-detect` (e, com o app no ar,
   `make impeccable-detect-url`) para conferir as telas alteradas.
