# AGENTS.md — Aplicação Web SSR em Go

## Visão geral

Este é um template de **aplicação web full-stack em Go**: o mesmo binário expõe
o back-end e renderiza o front-end no servidor com `html/template`. Não há API
JSON: todas as respostas são páginas HTML. A persistência é PostgreSQL (GORM),
a autenticação é feita com JWT num cookie `HttpOnly` e os formulários são
protegidos por CSRF.

O projeto segue os princípios da Clean Architecture: `entity` (domínio),
`usecase` (regras de negócio), `infrastructure` (banco/repositórios) e `api`
(handlers HTTP + middlewares), com `web` concentrando templates e assets.

## Versão do Go

- **Requerida:** Go 1.27.4+
- **Imagem Docker:** `golang:1.27.4-trixie`
- Fixada no host em `mise.toml`; mantenha em sincronia com `src/go.mod`,
  `src/Dockerfile` e `src/Dockerfile-dev`.

## Comandos principais

```bash
make help           # Lista todos os targets (target padrão)
make init           # Cria src/.env a partir do sample + instala o gopls
make up             # Sobe app, db e mail (dev, com hot reload)
make up-prod        # Sobe só o app com o Dockerfile de produção
make stop           # Para os serviços
make down           # Para e remove os containers
make logs           # Segue o log de todos os serviços
make log            # Últimas 200 linhas do app
make sh             # Shell no container (ex.: make sh app)
make generate       # Regenera os mocks (go generate ./...)
make test           # Roda os testes no container
make coverage       # Cobertura
make fmt            # [container] Formata com gofumpt + goimports
make lint-fix       # [container] Formata e aplica as correções automáticas
make lint-check     # [container] Verifica sem alterar arquivos (somente leitura)
make lint           # [container] Formata + corrige + valida (falha se algo mudar)
make vulncheck      # govulncheck
```

Os targets `[container]` rodam no serviço `app` com a imagem de
desenvolvimento (`src/Dockerfile-dev`); construa-a antes do primeiro uso com
`docker compose build app` (ou `make _rebuild`). O lint não depende de
golangci-lint/gofumpt instalados no host.

## Rotas

| Método | Rota | Comportamento |
|---|---|---|
| GET | `/health` | `200 text/plain` com corpo `ok`. Fora de autenticação/CSRF; usado pelo `HEALTHCHECK`. |
| GET | `/static/*filepath` | CSS/SVG embutidos, `Cache-Control: public, max-age=3600`. |
| GET | `/` | Autenticado → `303 /dashboard`; anônimo → `303 /login`. |
| GET | `/login` | Formulário de login (ou redirect se já autenticado). |
| POST | `/login` | Autentica, grava o cookie de sessão e redireciona. |
| GET | `/dashboard` | Painel autenticado (perfil + sessão). |
| POST | `/logout` | Limpa cookies, grava flash e volta ao login. |
| — | demais | `404`/`405` com página HTML. |

## Arquitetura

```
src/
├── main.go                     # config → validate → db → migrations → seed → servidor
├── api/
│   ├── api.go                  # NewRouter, StartWebServer, Healthcheck, static, 404/405
│   ├── handlers/               # handlers_auth.go, handlers_dashboard.go
│   └── middleware/             # auth (LoadUser/RequireAuth), csrf.go, headers.go, login_limiter.go
├── entity/                     # EntityUser, validadores, JWT
├── usecase/user/               # regras de negócio (login, CRUD interno)
├── infrastructure/
│   ├── postgres/               # conexão e migrations
│   ├── repository/             # implementação do repositório
│   └── bootstrap/seed.go       # seed idempotente do admin inicial
├── web/
│   ├── embed.go                # //go:embed de templates e static
│   ├── render.go               # Renderer, PageData, UserView, SafeNext
│   ├── cookies.go, flash.go    # cookies de sessão/CSRF/flash
│   ├── templates/              # layouts, partials e pages
│   └── static/                 # css/app.css, favicon.svg
├── config/                     # env + validação
├── pkg/logger/                 # logging estruturado do GORM
├── cron/                       # agendador reservado (sem jobs)
├── mocks/                      # mocks gerados (go.uber.org/mock)
└── certs/                      # certificado público reservado
```

## Sistema de templates

- **Engine:** `html/template` da stdlib, com autoescape. Sem framework de
  front-end, sem CDN e sem JavaScript.
- **Embutido:** `//go:embed templates/layouts templates/partials templates/pages static`.
  `layouts/base.html` define `base`; os partials definem `head`, `header`,
  `flash` e `footer`; cada página define `content`.
- **Renderização:** `Renderer.Render` executa a página num buffer antes de
  escrever status/corpo. Erro de template vira página `500` estática (detalhe só
  no log). `Cache-Control: no-store` em HTML.
- **Dados:** templates recebem `web.UserView` (sem o hash bcrypt), nunca a
  entidade.
- **Funções:** `formatDate`, `formatDateTime`, `year`, `initials`, `isZeroTime`.

### Adicionando uma página

1. Crie `src/web/templates/pages/minha_pagina.html` com
   `{{define "content"}}...{{end}}`.
2. Adicione `"minha_pagina"` a `pageNames` em `src/web/render.go`.
3. Crie o handler e registre a rota no grupo HTML em `src/api/api.go`
   (o grupo já aplica `LoadUser` e `CSRF`; use `RequireAuth`/`RequireAdmin`
   quando necessário).
4. Envie `web.PageData` com `Title`, `AppName`, `CSRF` e os dados da tela.

## Serviços (docker-compose)

| Serviço | Imagem | Porta (loopback) |
|---|---|---|
| app | build local | 8080 (HTTP), 2345 (Delve) |
| db | postgres:16-trixie | 5432 |
| mail | axllent/mailpit:v1.31.1 | 8025 (UI), 1025 (SMTP) |

`mail`/`EMAIL_*` ficam reservados para fluxos futuros.

## Ferramentas de desenvolvimento

| Ferramenta | Versão | Uso |
|---|---|---|
| air | v1.67.4 | Hot reload (observa go/html/css/svg) |
| dlv | v1.27.2 | Debugger |
| gotestsum | v1.13.0 | Runner de testes |
| mockgen | v0.6.0 | Geração de mocks |
| goconvey | v1.8.1 | Testes BDD |
| govulncheck | v1.10.0 | Vulnerabilidades |
| golangci-lint | v2.15.0 | Lint e formatação, instalado na imagem de dev (`src/Dockerfile-dev`) |
| gofumpt/goimports | v0.12.0 | Embutidos no golangci-lint; não há binário separado no host |
| Impeccable | v4.12.0 | Skill de design do Claude Code e detector de anti-padrões de UI |
| DBHub | 2.1.0 | MCP do Postgres somente leitura (`.mcp.json` + `dbhub.toml`) |
| Playwright MCP | 0.0.86 | Automação de navegador para validar as telas |

`.mcp.json` e `dbhub.toml` são versionados de propósito: os servidores MCP são
project-scoped e vêm com o clone. O read-only do DBHub é um **guardrail** de
ferramenta (statement, `max_rows`, `query_timeout`), não uma permissão de banco:
o DSN usa o `postgres` do `src/.env.sample`, que é superusuário de
desenvolvimento. Para produção, use um papel dedicado com `pg_read_all_data`.

## Design de interface (Impeccable)

O [Impeccable](https://impeccable.style/) é um skill de design para agentes de
código, com um detector determinístico de anti-padrões de UI (sem LLM e sem API
key). Ele é **versionado no repositório** para que qualquer clone tenha
`/impeccable` disponível no Claude Code.

- **Skill:** `.claude/skills/impeccable/` (inclui `reference/`, `scripts/` e
  `scripts/VERSION`). Subagentes: `.claude/agents/impeccable-*.md`.
- **Versão fixada:** `IMPECCABLE_VERSION` no `Makefile` (atualmente `4.12.0`).
- **Pré-requisito:** Node.js >= 18.19 para o `npx`; o major está fixado em
  `mise.toml` (`node = "22"`). O binário da aplicação continua 100% Go.
- **Reinstalar/atualizar:** `make impeccable-install` baixa a versão do npm e
  regrava `.claude/`. Não há lockfile; revise o diff e confira a versão
  instalada em `.claude/skills/impeccable/scripts/VERSION`.
- **Detectar anti-padrões:**
  `make impeccable-detect` (templates + CSS) ou
  `make impeccable-detect-url IMPECCABLE_URL=http://localhost:8080/login`
  (página renderizada; exige `make up`). O detector sai com **código 2** quando
  encontra achados — isso é esperado e serve de gate de qualidade; não mascare
  com `|| true`.
- **Uso no Claude Code:** `/impeccable` abre o menu; há comandos como
  `/impeccable audit`, `polish`, `critique`, `document` e `init`.
- **Hooks automáticos:** são opt-in e locais. Habilite com
  `/impeccable hooks on` e aprove em `/hooks`; eles são gravados em
  `.claude/settings.local.json` (ignorado). Sem hooks, o skill continua
  utilizável via `/impeccable`.
- **Contexto de produto e design:** `PRODUCT.md` e `DESIGN.md` são genéricos do
  template e incluem guias de adaptação/rebranding. Os metadados
  compartilhados de `.impeccable/` (`config.json`, `design.json`,
  `live/config.json`, `surfaces/*.md`, `critique/ignore.md`) são versionados;
  estado de execução (`config.local.json`, caches, `review/`, `questions/`,
  `history/`) é ignorado. O binário do engine em
  `.claude/skills/impeccable/scripts/bin/` também é ignorado.
- **Limite conhecido:** o Live Mode oficial não é documentado para SSR em Go.
  Use `detect` nos templates ou em URLs do app no ar.
- **Telemetria:** anônima e ligada por padrão. Opt-out com
  `npx impeccable telemetry off` ou `IMPECCABLE_NO_TELEMETRY=1`.

## Estilo de código

- **Fonte única de formatação:** os formatadores embutidos no golangci-lint
  (`gofumpt` + `goimports`), configurados em `src/.golangci.yml` e executados
  pelos targets do Makefile. `make fmt` formata, `make lint-fix` formata e
  aplica correções automáticas, `make lint-check` só verifica e `make lint`
  formata, corrige e termina com uma passada somente leitura — se a correção
  não for idempotente, o comando falha em vez de esconder o problema.
- **Não use gofumpt externo** nem `gopls.formatting.gofumpt` (desligado em
  `.vscode/settings.json`) enquanto o módulo se chamar `app`. O gofumpt externo
  lê o `go.mod` e detecta o module path, enquanto o gofumpt/goimports do
  golangci-lint (sem `module-path`/`local-prefixes`) usa outra regra de
  agrupamento de imports. Os dois discordam e reescrevem os imports em sentidos
  opostos a cada execução. Pelo mesmo motivo, não defina
  `formatters.settings.gofumpt.module-path` nem
  `formatters.settings.goimports.local-prefixes` no `.golangci.yml`.
- **Agentes:** verifique com `make lint-check`; use `make lint` apenas quando a
  intenção for corrigir arquivos.
- Linters (`src/.golangci.yml`): bodyclose, errorlint, gocritic,
  goprintffuncname, gosec, misspell, nilerr, noctx, nolintlint, rowserrcheck,
  sqlclosecheck, testifylint, thelper, tparallel, unconvert, wastedassign,
  whitespace, mais o conjunto padrão (errcheck, govet, ineffassign,
  staticcheck, unused). `//nolint` só para falso positivo verificado, sempre
  com o linter nomeado e o motivo.
- Comentários e mensagens de UI em português.

## Variáveis de ambiente

- `ENV` (`dev`/`prod`), `APP_NAME`, `IS_RELEASE` (case-insensitive),
  `COOKIE_SECURE`, `TRUSTED_PROXIES`.
- `LOG_LEVEL`, `GIN_MODE`, `GORM_LOG_LEVEL`.
- `POSTGRES_*` (incluindo `POSTGRES_SSLMODE`/`POSTGRES_SSLROOTCERT`).
- `JWT_SECRET_KEY` (≥ 32 caracteres; placeholders são rejeitados em produção).
- `DEFAULT_ADMIN_NAME`, `DEFAULT_ADMIN_MAIL`, `DEFAULT_ADMIN_PASSWORD`.
- `EMAIL_*` (reservado).

`IsProduction()` = `IS_RELEASE` verdadeiro ou `ENV=prod`. Ele controla modo do
Gin, cookie `Secure`, HSTS, validação de segredos e `sslmode` do Postgres.

## Segurança

- **Sessão:** JWT HS256 de 24 h em cookie `session` (`HttpOnly`,
  `SameSite=Lax`, `Secure` em produção), com `typ`, `iss`, `iat`, `exp` e `jti`.
  Sem refresh token. Validação exige expiração, emissor `app` e `typ=access`.
- **CSRF:** double-submit com HMAC-SHA256 derivado de `JWT_SECRET_KEY` em todos
  os POSTs HTML; comparação em tempo constante; rotação no login/logout.
- **Headers:** CSP estrita, `nosniff`, `X-Frame-Options: DENY`,
  `Referrer-Policy: no-referrer`, `Permissions-Policy`, COOP e HSTS em
  produção/TLS.
- **Rate limit:** 10 tentativas/minuto por IP no login, com mapa limitado a
  10.000 entradas. Múltiplas réplicas exigem limitador compartilhado.
- **Proxies:** `SetTrustedProxies(nil)` por padrão. Configure
  `TRUSTED_PROXIES` para usar `X-Forwarded-For`.
- **Open redirect:** `web.SafeNext` só aceita caminhos internos.
- **Senhas:** bcrypt custo 12, teto de 72 bytes, timing equalizado com bcrypt
  “dummy” para e-mails inexistentes/inativos.
- **Seed do admin:** idempotente, nunca reseta senha; `Email` tem `uniqueIndex`.
  Em uma base antiga com e-mails duplicados, a migration falha e a duplicata
  precisa ser corrigida manualmente.
- **Produção:** a validação de boot rejeita `GIN_MODE=debug`, segredo JWT
  placeholder e senha de admin de exemplo. `make up-prod` com o `.env` de
  desenvolvimento falha de propósito até esses valores serem trocados.
- **TLS:** terminado no proxy reverso. O binário serve HTTP; em produção os
  cookies usam `Secure` e o HSTS é enviado.

## Build

- `CGO_ENABLED=0`, build estático:
  `go build -trimpath -tags netgo,osusergo -ldflags="-s -w"`.
- Imagem final: `gcr.io/distroless/static-debian13:nonroot`.
- `HEALTHCHECK` chama `app_bin -healthcheck` (a imagem não tem shell).
- `GOWORK=off` nos builds Docker.

## Testes

```bash
cd src && go test ./... -count=1
```

Os testes usam `httptest` + mocks (`go.uber.org/mock`) e `embed.FS`; não exigem
Docker nem banco real.
