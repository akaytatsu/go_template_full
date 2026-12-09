---
version: 1
slug: "src-web-templates-pages-admin-users-html"
primary_target: "src/web/templates/pages/admin_users.html"
related_targets: ["src/web/static/css/app.css","src/api/handlers/handlers_admin.go","src/web/render.go","src/infrastructure/repository/repository_user.go","src/entity/entity_user.go"]
---

# /admin/users — Registro de contas

Modo: Operate. Escopo: a listagem administrativa de usuários. Público: administradores do ambiente, em sessão verificada. Tarefa: ler a saúde da base (total, ativas, inativas, sem segundo fator), localizar contas por busca ou status, agir rápido em ativar/desativar e abrir o console para as ações sensíveis. Restrições: SSR sem JavaScript novo, CSRF em POST, dark-only Obsidiana, um único acento azul, teto de raio de 6 px, pt-BR, base alvo de dezenas até ~200 contas.

## Direction contract

THESIS: A base de contas abre como um balanço e continua como um registro: números reais no topo, cada conta na sua linha, a ação no fim da linha. Recusa o padrão de cabeçalho + painel único com tabela genérica e status em pílulas.

OWN-WORLD: Superfície Obsidiana — fundo #111319, painéis #191B22 com hairline fantasma, Inter 13 px e rótulos 11 px em caixa alta, JetBrains Mono para números e datas, azul único para ação, verde/vermelho/âmbar apenas em estado, raios 4/6 px, sombra máxima xs. Componentes: faixa de balanço, gutter de estado por linha, registro com números tabulares e ações inline.

STORY: O administrador entende em segundos o tamanho e a saúde da base, localiza uma conta pela busca ou pelo status, lê papel/acesso/proteção na mesma linha e age — desativar com confirmação, reativar direto — ou abre o console para reset de MFA, senha temporária e exclusão.

FIRST VIEWPORT: A 1440 px: sidebar de 248 px; conteúdo de até 1180 px; título "Usuários" em 36 px e "Novo usuário" à direita; faixa de balanço em largura total com quatro números tabulares (contas, ativas, inativas, sem 2º fator em âmbar) separados por hairlines; painel de registro com busca, filtro de status e "Filtrar"; cabeçalho de sete colunas e oito linhas de 46 px com gutter de estado à esquerda, número de conta em mono, identidade, papel, acesso, proteção, atualizada e ações inline. Paginação abaixo da dobra. Em telas estreitas a faixa vira 2×2 e a tabela vira cartões com data-labels.

FORM: Balanço + registro — 6ª de 7 na minha ordenação; a rolagem a designou como lead. seed:245648e973989a2b.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance.
