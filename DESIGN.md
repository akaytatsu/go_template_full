---
name: Go Template — Aplicação Web SSR
description: Base de aplicação web SSR em Go com login, MFA (TOTP/WebAuthn), painel autenticado e o Cortex Design System em CSS vanilla.
colors:
  surface-dim: "#111319"
  surface-container-lowest: "#0C0E14"
  surface-container-low: "#191B22"
  surface-container-high: "#282A30"
  surface-container-highest: "rgba(40, 42, 48, 0.70)"
  k-primary: "#ADC6FF"
  k-primary-container: "#4D8EFF"
  k-primary-tint: "rgba(77, 142, 255, 0.08)"
  on-surface: "#E2E2E5"
  on-surface-variant: "#C2C6D6"
  k-secondary: "#4ADE80"
  k-error: "#F87171"
  k-warning: "#FBBF24"
  k-accent-violet: "#A78BFA"
  k-accent-teal: "#22D3EE"
  ghost-border-10: "rgba(194, 198, 214, 0.10)"
  ghost-border: "rgba(194, 198, 214, 0.15)"
  ghost-border-20: "rgba(194, 198, 214, 0.20)"
  chart-1: "#4D8EFF"
  chart-2: "#A78BFA"
  chart-3: "#22D3EE"
  chart-4: "#F472B6"
  chart-5: "#FBBF24"
  chart-6: "#4ADE80"
  chart-7: "#FB923C"
  chart-8: "#94A3B8"
typography:
  display-sm:
    fontFamily: 'Inter, system-ui, sans-serif'
    fontSize: "2.25rem"
    fontWeight: 700
    lineHeight: 1.1
    letterSpacing: "-0.02em"
  display-sm-mobile:
    fontFamily: 'Inter, system-ui, sans-serif'
    fontSize: "1.625rem"
    fontWeight: 700
    lineHeight: 1.1
    letterSpacing: "-0.02em"
  title-sm:
    fontFamily: 'Inter, system-ui, sans-serif'
    fontSize: "1rem"
    fontWeight: 600
    lineHeight: 1.2
    letterSpacing: "-0.02em"
  body-sm:
    fontFamily: 'Inter, system-ui, sans-serif'
    fontSize: "0.8125rem"
    fontWeight: 400
    lineHeight: 1.5
  label-sm:
    fontFamily: 'Inter, system-ui, sans-serif'
    fontSize: "0.6875rem"
    fontWeight: 500
    lineHeight: 1.3
    letterSpacing: "0.05em"
  code-sm:
    fontFamily: 'JetBrains Mono, ui-monospace, SFMono-Regular, Menlo, monospace'
    fontSize: "0.75rem"
    fontWeight: 400
    lineHeight: 1.5
rounded:
  xs: "2px"
  sm: "4px"
  md: "6px"
  full: "999px"
spacing:
  xs: "8px"
  sm: "12px"
  md: "16px"
  lg: "24px"
  xl: "32px"
components:
  button-primary:
    backgroundColor: "{colors.k-primary-container}"
    textColor: "{colors.surface-container-lowest}"
    typography: "{typography.label-sm}"
    rounded: "{rounded.sm}"
    height: "36px"
    padding: "0 16px"
  button-primary-hover:
    backgroundColor: "{colors.k-primary}"
    textColor: "{colors.surface-container-lowest}"
    rounded: "{rounded.sm}"
  button-secondary:
    backgroundColor: "transparent"
    textColor: "{colors.on-surface}"
    typography: "{typography.body-sm}"
    rounded: "{rounded.sm}"
    height: "36px"
    padding: "0 16px"
  button-ghost:
    backgroundColor: "transparent"
    textColor: "{colors.on-surface-variant}"
    typography: "{typography.body-sm}"
    rounded: "{rounded.sm}"
    height: "32px"
    padding: "0 12px"
  button-destructive:
    backgroundColor: "rgba(248, 113, 113, 0.20)"
    textColor: "{colors.k-error}"
    typography: "{typography.body-sm}"
    rounded: "{rounded.sm}"
    height: "36px"
    padding: "0 16px"
  input:
    backgroundColor: "{colors.surface-dim}"
    textColor: "{colors.on-surface}"
    typography: "{typography.body-sm}"
    rounded: "{rounded.sm}"
    height: "36px"
    padding: "0 12px"
  card:
    backgroundColor: "{colors.surface-container-low}"
    textColor: "{colors.on-surface}"
    rounded: "{rounded.md}"
    padding: "20px"
  topbar:
    backgroundColor: "{colors.surface-dim}"
    textColor: "{colors.on-surface}"
    rounded: "0"
    height: "48px"
  sidebar:
    backgroundColor: "{colors.surface-container-lowest}"
    textColor: "{colors.on-surface-variant}"
    rounded: "0"
    width: "248px"
  badge-success:
    backgroundColor: "rgba(74, 222, 128, 0.20)"
    textColor: "{colors.k-secondary}"
    typography: "{typography.label-sm}"
    rounded: "{rounded.sm}"
    padding: "2px 8px"
  badge-destructive:
    backgroundColor: "rgba(248, 113, 113, 0.20)"
    textColor: "{colors.k-error}"
    typography: "{typography.label-sm}"
    rounded: "{rounded.sm}"
    padding: "2px 8px"
---

# Design System: Go Template — Aplicação Web SSR

> Este documento descreve o sistema visual **entregue** em
> `src/web/static/css/app.css`. Ele é um porte fiel do
> [Cortex Design System](https://github.com/cortex-ai-inc/cortex-design-system)
> para CSS vanilla, templates HTML e um binário Go estático. A origem é
> React/Tailwind/shadcn/ui; aqui só a camada visual e as receitas CSS foram
> portadas. Não há React, Tailwind, shadcn/ui nem CDN. Os únicos scripts são
> `static/js/webauthn.js` (cerimônias WebAuthn) e `static/js/local-time.js`
> (hora do build no fuso do navegador), same-origin e sem inline; o visual
> continua todo em templates e CSS.
>
> **Fonte de verdade:** os documentos canônicos do repositório oficial
> (princípios, tokens, guia de instalação e receitas de componentes) vencem a
> folha do site de documentação quando os dois divergem. A divergência é de
> plumbing, nunca de valores visuais.

## Overview

**Creative North Star: "A Superfície Obsidiana"**

O Go Template é uma interface **dark-only** desenhada para trabalho denso:
fundo obsidiana, superfícies em camadas tonais e um único acento azul que
carrega ação, link, foco e seleção. A profundidade não vem de sombras pesadas —
vem da diferença entre `surface-dim`, `surface-container-low` e
`surface-container-high`, delimitada por bordas fantasma quase invisíveis.

A tipografia é compacta e funcional: Inter em 13 px para o corpo, 11 px em
caixa alta para rótulos e JetBrains Mono para código e dados. Os títulos
apertam o espaçamento em `-0.02em`; os controles compartilham 36 px de altura.
O resultado é uma interface escaneável, precisa e silenciosa, em que a marca
aparece no gradiente azul do CTA e nos detalhes — não em ornamento.

A área autenticada vive num shell próprio: uma **sidebar obsidiana** de 248 px
organiza a navegação em grupos e guarda a identidade da conta no rodapé; o
conteúdo respira numa coluna de até 1180 px. A topbar de 48 px fica reservada
às telas públicas (login, erro e MFA pendente), onde não há sessão.

O sistema rejeita explicitamente o modo claro, o segundo acento interativo,
raios acima de 6 px, pílulas em badges e texto claro sobre o gradiente. A
fidelidade ao Cortex DS é o contrato: qualquer tela nova nasce dentro dessas
leis.

**Key Characteristics:**

- Dark only, com `color-scheme: dark` e nenhum seletor de tema.
- Superfícies obsidiana em camadas tonais, sem sombra pesada em cartões.
- Gradiente azul `#ADC6FF → #4D8EFF` com texto escuro e rótulo em caixa alta.
- Corpo em Inter 13 px; rótulos em 11 px caixa alta; código em JetBrains Mono.
- Raio máximo de 6 px; controles e badges em 4 px; avatar retangular.
- Foco azul de 2 px, com offset em controles compactos e sem offset em campos.
- Movimento sóbrio de 150–300 ms, sempre `ease-out`, com redução de movimento.
- Shell autenticado com sidebar de 248 px em `surface-container-lowest`, grupos
  de navegação e página com cabeçalho próprio (título, descrição e ações).
- Tabelas administrativas convertidas em cartões empilhados abaixo de 720 px,
  sem JavaScript.

## Colors

A paleta é obsidiana e azul, com cores semânticas estritas e dois acentos de
apoio subordinados. Não existe paleta clara paralela.

### Primary

- **Azul Cortex** (`--k-primary`): início do gradiente, links, ícone de avatar e
  indicadores ativos. É a cor de marca em estado claro.
- **Azul Profundo** (`--k-primary-container`): fim do gradiente, foco, borda de
  informação e destaque de ação. É o azul interativo.
- **Tinta Azul** (`--k-primary-tint`): token de tinta a 8% reservado a fundos
  informativos; os callouts atuais usam a tinta azul a 10%.

### Semantic

- **Verde Sinal** (`--k-secondary`): sucesso, ativo, resolvido.
- **Vermelho Alerta** (`--k-error`): erro, destrutivo, inativo.
- **Âmbar Atenção** (`--k-warning`): pendência, atenção.
- **Violeta IA** (`--k-accent-violet`) e **Turquesa Dados** (`--k-accent-teal`):
  vozes de apoio para rótulos e categorias. Nunca em botões, links, foco,
  seleção ou navegação ativa; no máximo ~10% da tela.

### Neutral

- **Obsidiana** (`--surface-dim`): fundo do app, topbar e fundo de inputs.
- **Obsidiana Profunda** (`--surface-container-lowest`): sidebar e texto escuro
  sobre o gradiente.
- **Grafite Elevado** (`--surface-container-low`): cartões e painéis.
- **Grafite Ativo** (`--surface-container-high`): hover, itens ativos e
  tooltips.
- **Vidro** (`--surface-container-highest`): overlays translúcidos a 70%.
- **Névoa de Texto** (`--on-surface`): texto principal e títulos.
- **Névoa Secundária** (`--on-surface-variant`): texto secundário, rótulos,
  placeholders e metadados.
- **Bordas Fantasma** (`--ghost-border-10`, `--ghost-border` e
  `--ghost-border-20`): sublinhas, divisores e bordas de input. A opacidade
  cresce com a ênfase, nunca com a cor.

### Named Rules

**The Dark-Only Rule.** Não existe modo claro nem seletor de tema. O documento
declara `color-scheme: dark` e todos os tokens vivem em `:root`.

**The One Accent Rule.** O azul é o único acento interativo. Botões, links,
foco, seleção e navegação ativa usam exclusivamente azul; violeta e turquesa são
rótulos passivos, nunca controles.

**The Gradient-Dark-Text Rule.** Texto sobre o gradiente é sempre
`--surface-container-lowest` (`#0C0E14`), nunca `--on-surface`. Texto claro
sobre o gradiente reprova no contraste.

## Typography

**Display Font:** Inter (com `system-ui, sans-serif`)
**Body Font:** Inter (com `system-ui, sans-serif`)
**Label/Mono Font:** JetBrains Mono (com `ui-monospace, SFMono-Regular, Menlo,
monospace`)

**Character:** Inter compacta e neutra carrega a interface; JetBrains Mono
marca código e dados sem virar fantasia técnica. Ambas são auto-hospedadas em
`.woff2`, com `font-display: swap`, servidas sob `/static/{hash}/fonts/` com a
CSP `font-src 'self'`.

### Hierarchy

- **Display** (700, `2.25rem`/36 px, `1.1`, `-0.02em`; 26 px abaixo de 640 px):
  título de login, boas-vindas do dashboard e código de erro.
- **Title** (600, `1rem`/16 px, `1.2`, `-0.02em`): título de cartão, marca e
  título de erro.
- **Body** (400, `0.8125rem`/13 px, `1.5`): texto corrente e padrão de toda a
  interface.
- **Label** (500, `0.6875rem`/11 px, `1.3`, `0.05em`, caixa alta): rótulos de
  formulário, `dt` de detalhes, badges, avatar e e-mail do usuário.
- **Code** (400, `0.75rem`/12 px): JetBrains Mono para código, `kbd` e dados.

### Named Rules

**The Compact Type Rule.** O corpo é 13 px. Não aumente a escala para preencher
espaço; aumente o respiro do layout.

**The Uppercase Label Rule.** Rótulos e badges usam 11 px, peso 500 e
`0.05em` de espaçamento em caixa alta. O texto acessível continua no casing
natural no HTML; a transformação é visual.

## Layout

Há dois shells. As telas públicas (login, erro e MFA pendente) continuam numa
coluna de altura total com topbar sticky de 48 px, conteúdo flexível e footer,
com container de até **1280 px** e padding lateral de 24 px.

A área autenticada usa um shell em duas colunas:

- **Sidebar** de **248 px**, sticky e de altura total, em
  `--surface-container-lowest`, com borda direita fantasma. Ela organiza a
  marca no topo, a navegação em grupos (`Geral`, `Conta`, `Administração`) e,
  fixa no rodapé, a identidade da conta com avatar, nome, e-mail e o botão
  “Sair” em ícone.
- **Conteúdo** com largura máxima de **1180 px**, centralizado, padding
  `32px 40px` (28/32 px até 1100 px; 20/16 px abaixo de 640 px). O footer do
  app alinha à mesma coluna e o `main` ocupa a altura restante.

Cada página começa por um cabeçalho próprio: título em `display-sm`, descrição
curta e ações à direita. Não há kicker nem rótulo decorativo acima do título.
Páginas internas usam breadcrumb em caixa alta como navegação real.

O dashboard combina um painel de identidade em largura total com dois cartões
lado a lado (`1.1fr / 0.9fr`): Segurança (dois fatores em lista) e Sessão. O
console administrativo usa `1.1fr / 0.9fr` para Conta e Segurança e uma Zona de
risco em largura total. Tudo colapsa em uma coluna abaixo de **960 px**.

Listas administrativas usam um painel único com toolbar, tabela e rodapé de
paginação. Abaixo de **960 px**, a sidebar encolhe para uma barra superior
sticky: marca e conta na primeira linha, navegação horizontal na segunda, com
os rótulos de grupo ocultos. Abaixo de **720 px**, a tabela vira cartões
empilhados com rótulos `data-label`, sem rolagem horizontal. Abaixo de
**767 px**, `input`, `select` e `textarea` passam a 16 px para impedir o zoom
automático do iOS. Não há overflow horizontal em 390 px.

### MFA e administração

O painel autenticado de segurança usa `.factor-list`: cada fator é uma linha
com ícone, título, descrição, badge de estado e ação alinhada sob o texto. O
fluxo pendente mantém o cartão de introdução centralizado. O QR do TOTP usa
`.mfa-qr` com fundo **branco obrigatório** para leitura, e `.secret-code` mostra
o segredo manual em monoespaçado. A verificação reutiliza o cartão central de
login e separa TOTP e WebAuthn com `.auth-divider`.

A listagem administrativa combina `.panel`, `.table-toolbar` e `.data-table`;
usuário, papel, status, MFA e ações ficam escaneáveis numa linha, e o cartão de
console separa segurança e acesso da zona de risco. Nenhum estado depende de
JavaScript: só a cerimônia WebAuthn em si.

### E-mail transacional

Os e-mails de ativação e redefinição são uma superfície própria: layout de
tabela de 600 px, CSS inline e alternativa em texto puro, porque clientes de
e-mail não carregam a folha do app. O mundo é o mesmo: fundo `#111319`, cartão
`#191b22`, borda sólida `#282a30`, texto `#e2e2e5`/`#c2c6d6` e o azul Cortex
`#adc6ff`. O CTA é sólido (gradientes não são confiáveis) com texto
`#0c0e14`; o bloco de validade usa borda completa e rótulo em caixa alta, nunca
uma borda lateral. A escala de leitura sobe para 15–16 px no corpo e 26–28 px no
título: a regra dos 13 px descreve o app operado, não a mensagem lida no
cliente de e-mail. Não há imagens externas, fontes remotas ou JavaScript.

## Elevation & Depth

A profundidade é **tonal**, não projetada. Cartões e painéis usam
`--surface-container-low` com borda fantasma e, no máximo, `--shadow-xs` —
quase invisível. Sombras existem apenas para elementos que flutuam acima da
página.

### Shadow Vocabulary

- **shadow-xs** (`0 1px 2px 0 rgb(0 0 0 / 0.05)`): detalhe mínimo em cartões e
  controles.
- **shadow-overlay** (`0 8px 24px rgba(0, 0, 0, 0.40)`): dropdowns, selects,
  tooltips e popovers; também no `.skip-link`.
- **shadow-ambient** (`0 32px 64px rgba(0, 0, 0, 0.12)`): modais e diálogos.
- **shadow-glow-primary** (`0 0 24px 0 rgba(77, 142, 255, 0.25)`): halo azul
  exclusivo de elementos com `gradient-primary`, no máximo um por viewport.

### Named Rules

**The Tonal Depth Rule.** Cartões e painéis não usam sombra pesada. A hierarquia
vem de `surface-dim` → `surface-container-low` → `surface-container-high` e da
borda fantasma.

## Shapes

A linguagem de forma é retangular e contida. O raio base é `--radius: 0.5rem`;
as variantes efetivas são **2 px** (`xs`), **4 px** (`sm`) e **6 px** (`md`).
Botões, inputs, selects, badges e avatar usam 4 px; cartões usam 6 px. `lg` e
`xl` não existem como valores maiores — o teto de 6 px é uma lei.

Não há pílulas: `--radius-full: 999px` fica reservado a elementos
intrinsecamente circulares, e nenhum existe nesta UI. O avatar é retangular de
4 px, não circular. Bordas são sempre fantasma (`rgba(194, 198, 214, 0.10 →
0.20)`), nunca cinza sólido.

### Named Rules

**The Six-Pixel Ceiling Rule.** Nenhum elemento retangular excede 6 px de raio.
Badges e avatar não são pílulas nem círculos.

## Components

### Buttons

- **Shape:** 36 px de altura, raio de 4 px, padding `0 16px`, gap de 8 px,
  Inter 500.
- **Primary:** fundo `--gradient-primary`, texto
  `--surface-container-lowest` e rótulo em `text-label-sm` (11 px, caixa alta,
  `0.05em`). Hover com `brightness(1.1)`; ativo com `brightness(0.95)`.
- **Secondary:** transparente com borda `--ghost-border-20` e texto
  `--on-surface`; hover `rgba(40, 42, 48, 0.5)`.
- **Ghost:** transparente, texto `--on-surface-variant`; hover em
  `--surface-container-high`.
- **Outline:** transparente com borda `--ghost-border`.
- **Destructive:** tinta de erro a 20%, texto `--k-error` e borda a 40%.
- **Link:** texto `--k-primary`, sublinhado no hover, `text-underline-offset`
  de 4 px.
- **Sizes:** `btn-sm` 32 px/`0 12px`; `btn-lg` 40 px/`0 24px`; `btn-icon`
  32 × 32 px; `btn-block` 100%.
- **Hover / Focus:** transição de 150 ms `ease-out`; foco via
  `box-shadow: var(--focus-ring)`, anel azul de 2 px com offset de 2 px.

### Cards / Containers

- **Corner Style:** 6 px (`--radius-md`).
- **Background:** `--surface-container-low`.
- **Shadow Strategy:** no máximo `--shadow-xs`; sem sombra ambiente.
- **Border:** 1 px `--ghost-border`.
- **Internal Padding:** 20 px.
- **Title / Body:** título em 16 px/600 `-0.02em`; corpo em 13 px
  `--on-surface-variant`.
- **Card head:** título e subtítulo à esquerda, ação curta (`btn-ghost btn-sm`)
  à direita, com 16 px antes do conteúdo.
- **Panel:** variação sem padding para toolbar + tabela + rodapé; mantém 6 px de
  raio, borda fantasma e `--shadow-xs`.

### Page header

- **Structure:** `h1` em `display-sm` (36 px; 26 px abaixo de 640 px), descrição
  em 13 px `--on-surface-variant` com medida de até 64ch, ações à direita.
- **Spacing:** 28 px até o conteúdo; ações com `gap` de 12 px. Em telas
  estreitas, o cabeçalho empilha e os botões ocupam 100%.
- **Breadcrumb:** 11 px/500 caixa alta `--on-surface-variant`, ícones de 14 px;
  usado apenas para navegação real em páginas internas, nunca como kicker.

### Data table

- **Structure:** `thead` com rótulos 11 px/500 caixa alta; linhas com 12/16 px
  de padding, divisores fantasma e hover em `rgba(40, 42, 48, 0.35)`.
- **Identity cell:** avatar 28 px + nome em 13 px/500 (link para o console) e
  e-mail em 11 px `--on-surface-variant`.
- **Toolbar:** busca com ícone embutido (36 px de altura), filtro de status e
  botão “Filtrar”; rótulos acessíveis ficam em `.sr-only`.
- **Footer:** resumo de intervalo à esquerda e paginação à direita.
- **Mobile:** abaixo de 720 px, cada linha vira um cartão empilhado; o `thead`
  permanece apenas para leitores de tela e os rótulos visuais vêm de
  `data-label`.

### Action list

- **Structure:** linhas com ícone de 32 px em tinta azul, título em 13 px/600,
  descrição em 13 px `--on-surface-variant` e ação alinhada à direita.
- **Danger:** ícone em tinta de erro e card com borda `rgba(248, 113, 113,
  0.25)`; o título “Zona de risco” usa `--k-error`.
- **Mobile:** a ação desce para baixo do texto, alinhada à coluna da descrição.

### Inputs / Fields

- **Style:** 36 px de altura, raio de 4 px, borda `--ghost-border-20`, fundo
  `--surface-dim`, padding `0 12px`, Inter 13 px, texto `--on-surface`.
- **Placeholder:** `rgba(194, 198, 214, 0.5)`.
- **Focus:** sem `outline`; borda `rgba(77, 142, 255, 0.5)` e anel
  `--focus-ring-tight` de 2 px **sem offset**.
- **Hover / Disabled:** sem hover; desabilitado com `opacity: 0.5` e
  `cursor: not-allowed`.
- **Textarea:** mesmo tratamento, `min-height: 80px`.
- **Labels:** 11 px/500, caixa alta, `0.05em`, cor `--on-surface`.

### Navigation

- **Topbar pública:** sticky, `z-index: 20`, fundo `--surface-dim`, altura
  48 px, borda inferior `--ghost-border`, sem sombra. Só marca.
- **Brand:** marca de 36 px com raio de 4 px e `--gradient-primary`; glifo em
  `--surface-container-lowest` com `stroke-width: 1.5`. Nome em 16 px/600,
  truncado com reticências.
- **Sidebar:** 248 px, fundo `--surface-container-lowest`, borda direita
  fantasma. Rótulos de grupo em 11 px/500 caixa alta, `0.05em`, cor
  `--on-surface-variant`. Cada link tem 34 px de altura, ícone SVG de 18 px com
  `stroke-width: 1.5` e texto em 13 px/500.
- **Item ativo:** fundo `--k-primary-tint` e texto/ícone `--k-primary`, marcado
  por `aria-current="page"`. Hover em `--surface-container-high`; foco com
  `--focus-ring`.
- **Conta na sidebar:** avatar 28 px retangular, nome em 13 px/500, e-mail em
  11 px `--on-surface-variant` e botão de logout `btn-ghost btn-icon` com
  `aria-label="Sair"`. Abaixo de 960 px, nome e e-mail são ocultados e restam
  avatar e o botão de sair na barra superior.
- **Navegação móvel:** abaixo de 960 px, a sidebar vira uma barra sticky com
  duas linhas — marca/conta e links horizontais — mantendo `aria-current` e sem
  ocultar nenhum destino.

### Alerts e Flash

- **Style:** padding `12px 16px`, raio de 6 px, borda esquerda de 3 px na cor
  semântica, fundo tinta a 10%, texto `--on-surface-variant`, 13 px.
- **Variants:** info (azul), success (verde), warning (âmbar) e error
  (vermelho).
- **Semantics:** `.alert` usa `role="alert"` acima do formulário; `.flash` usa
  `role="status"`, margem inferior de 24 px e aparece no início do conteúdo.
- **Icons:** opcionais no DS; não há biblioteca de ícones neste template.

### Badges

- **Style:** inline-flex, gap de 6 px, raio de 4 px, padding `2px 8px`,
  11 px/500, caixa alta, `0.05em`, `white-space: nowrap`.
- **Variants:** default (`surface-container-high`), primary (azul a 20%),
  success (verde a 20%), warning (âmbar a 20%), destructive (vermelho a 20%),
  outline (borda fantasma) e accent-violet/accent-teal somente como rótulos.
- **Dashboard:** `Ativo` usa `badge-success`; `Inativo` usa
  `badge-destructive`.

### Details

- **Style:** lista em coluna com `gap` de 12 px; cada item tem
  `padding-bottom: 12px` e borda inferior fantasma, exceto o último.
- **Labels / Values:** `dt` em 11 px/500 caixa alta `--on-surface-variant`;
  `dd` em 13 px `--on-surface` com `overflow-wrap: anywhere`.

### Error Page

- **Card:** até 440 px, centralizado, com `--surface-container-low`,
  borda fantasma e raio de 6 px.
- **Code:** 36 px/700 `--k-primary` (`-0.02em`).
- **Title / Message:** 16 px/600 `--on-surface`; 13 px
  `--on-surface-variant`.
- **Actions:** primário “Ir para o painel” e secundário “Entrar”
  (`btn-secondary`).

## Do's and Don'ts

### Do:

- **Do** usar os tokens de `:root` como contrato único: cores, raios, fontes,
  sombras, movimento e camadas.
- **Do** manter o contraste AA: texto principal e secundário sobre
  `--surface-dim`/`--surface-container-low`, links e o CTA primário.
- **Do** garantir foco visível: `:focus-visible` de 2 px em azul, `--focus-ring`
  em controles compactos e `--focus-ring-tight` sem offset em campos.
- **Do** respeitar `prefers-reduced-motion`; toda transição nova continua
  coberta pela regra global de redução.
- **Do** preferir HTML semântico e os componentes existentes (card, form, btn,
  alert, flash, details, badge) antes de criar novos.
- **Do** manter o dark only: `html { color-scheme: dark }` e
  `<meta name="color-scheme" content="dark">`.
- **Do** manter o rótulo visual do CTA primário em caixa alta via CSS,
  preservando o texto acessível no HTML.

### Don't:

- **Don't** criar modo claro, seletor de tema ou media query de cor; o dark é
  fixo em `:root` e no `color-scheme: dark` do documento.
- **Don't** adicionar framework de front-end, CDN, Tailwind, React, shadcn/ui
  ou JavaScript de terceiros; a aplicação é SSR com CSP estrita e binário
  estático. Os únicos scripts são `webauthn.js` e `local-time.js`, same-origin
  e sem inline.
- **Don't** introduzir um segundo acento de marca ou usar violeta/turquesa em
  botões, links, foco, seleção ou navegação ativa.
- **Don't** usar texto claro sobre o gradiente; o contraste só passa com
  `--surface-container-lowest`.
- **Don't** ultrapassar 6 px de raio em elementos retangulares nem transformar
  avatar e badges em círculos/pílulas.
- **Don't** usar sombras pesadas, vidro decorativo ou gradiente como ornamento;
  profundidade é tonal e sombra é para o que flutua.
- **Don't** adicionar uma biblioteca de ícones; os SVGs existentes seguem
  `stroke-width: 1.5`.

### Checklist de rebranding

1. Confira os tokens Cortex em `:root`: superfícies, azul, texto, semânticas,
   bordas fantasma, raios, sombras e movimento.
2. Verifique as fontes auto-hospedadas em `src/web/static/fonts/` (Inter
   400–700 e JetBrains Mono 400/500) e os `@font-face` no topo do CSS. Nenhuma
   URL externa.
3. Atualize `APP_NAME`, o título do `<head>`, o `<meta name="theme-color">` e o
   texto do rodapé.
4. Substitua `src/web/static/favicon.svg` e os SVGs da marca no header e no
   login, mantendo o glifo escuro sobre o gradiente e `stroke-width: 1.5`.
5. Revise os textos de interface em `src/web/templates/`; eles são genéricos e
   presumem português (pt-BR).
6. Regenerar `.impeccable/design.json` após mudanças de token e rodar
   `make impeccable-detect` (e `make impeccable-detect-url` com o app no ar).
