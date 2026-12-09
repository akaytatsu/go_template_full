---
version: 1
slug: "src-web-templates-pages-dashboard-html"
primary_target: "src/web/templates/pages/dashboard.html"
related_targets: ["src/web/static/css/app.css","src/api/handlers/handlers_dashboard.go"]
---

# Dashboard — cockpit de segurança

## Superfície

- Modo: Operate (área autenticada).
- Alvo: `src/web/templates/pages/dashboard.html`.
- Relacionados: `src/web/static/css/app.css`, `src/api/handlers/handlers_dashboard.go`.

## Público, tarefa e restrições

Todo usuário autenticado chega aqui depois do segundo fator. Precisa confirmar
em segundos que a conta está protegida, ver quais métodos de segundo fator
existem, entender a sessão aberta e, se houver lacuna, ir para `/mfa/setup`.
Admin também precisa de um atalho para `/admin/users`. Frequência: primeira tela
após o login e retornos ao painel. Restrições: SSR, sem JavaScript novo, dark
only, CSP estrita e tokens do Cortex DS. A tela `/mfa/setup` continua sendo a
gestão profunda; o dashboard é leitura e roteamento.

## Direção escolhida

"Console de acesso": um painel de instrumento, não um perfil. A assinatura é a
cadeia horizontal Credencial → Segundo fator → Painel, com marcas de estado e a
postura em dois slots. Abaixo, um grid assimétrico: fatores como controles
compactos à esquerda; sessão e administração no rail à direita. Momento
memorável: a cadeia e a barra de postura dizem "você está protegido?" antes do
resto da página.

## Direction contract

THESIS: Transformar o dashboard de perfil em um cockpit de acesso: a resposta
"estou protegido?" vem antes da identidade, e a única ação pendente fica óbvia.

OWN-WORLD: Cortex obsidiana (surface-dim, container-lowest e container-low), azul
interativo, verde de sucesso, Inter 13 px, rótulos 11 px em caixa alta, JetBrains
Mono para dados, raio máximo de 6 px e profundidade tonal. Nenhum acento novo,
nenhum gradiente ornamental, nenhuma sombra pesada.

STORY: O usuário entende que a sessão passou por credencial e segundo fator, vê
quantos métodos tem e o que falta; se não há lacuna, sai tranquilo; se há, segue
para a segurança; o admin segue para usuários.

FIRST VIEWPORT: Hero em `surface-container-lowest` com "Olá, [nome]." em
display, sentença de postura, meta de identidade (avatar, e-mail, papel, status,
membro desde) e, à direita, o bloco de postura com dois slots; abaixo, a cadeia
horizontal de três passos. O grid de fatores (1.2fr) e o rail de sessão/admin
(0.8fr) começa ainda no primeiro viewport em desktop.

FORM: Console de acesso — posição 1 de 3 (2: split com trilha vertical; 3:
passaporte da conta). Ação primária: "Gerenciar" em fatores; ação de admin:
"Gerenciar usuários". seed: none (pinned) — "reformule/melhor/evolua
completamente a tela: /dashboard. Pode ser criativo e ousado"; foco "Cockpit de
segurança".

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance.

## Pendências

Nenhuma decisão de produto em aberto; o foco e o atalho de admin foram fixados
nas respostas do usuário.
