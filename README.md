# Template Go — Aplicação Web SSR

Template de aplicação web **full-stack em Go**: o binário é o back-end e
renderiza o front-end no servidor com `html/template`. Inclui login funcional,
painel autenticado, PostgreSQL/GORM, sessão JWT em cookie `HttpOnly` e proteção
CSRF. Não há API JSON: todas as respostas são páginas HTML renderizadas no
servidor.

## Stack

- **Go 1.27.4** + **Gin**
- **PostgreSQL 16** com **GORM**
- **html/template** (stdlib) + CSS próprio embutido (`//go:embed`)
- **JWT HS256** em cookie + **CSRF** double-submit
- **bcrypt** (custo 12)
- **Testes:** `go test` + Testify + GoConvey + mocks (`go.uber.org/mock`)
- **Docker** multi-stage → distroless static, binário estático

## Como rodar

Pré-requisitos: Go 1.27.4+, Docker e Docker Compose v2.

```bash
make init     # cria src/.env a partir do sample
make up       # sobe app, db e mail (hot reload)
make logf     # acompanha o log do app
```

Acesse **http://localhost:8080**. O serviço de e-mail fica em
**http://localhost:8025** (Mailpit, reservado para fluxos futuros).

### Credenciais de exemplo

O `src/.env.sample` define um administrador criado no primeiro boot:

```
DEFAULT_ADMIN_MAIL=admin@example.com
DEFAULT_ADMIN_PASSWORD=ChangeMe123!
```

O seed é **idempotente**: se o e-mail já existir, nada é alterado. Em produção,
essa senha é rejeitada — troque `DEFAULT_ADMIN_PASSWORD` e `JWT_SECRET_KEY`
(≥ 32 caracteres) antes de subir.

## Rotas

| Método | Rota | Descrição |
|---|---|---|
| GET | `/health` | `200` com `ok` (usado pelo HEALTHCHECK) |
| GET | `/static/*` | CSS e favicon embutidos |
| GET | `/` | Redireciona para `/dashboard` ou `/login` |
| GET | `/login` | Tela de login |
| POST | `/login` | Autentica e cria a sessão |
| GET | `/dashboard` | Painel autenticado |
| POST | `/logout` | Encerra a sessão |

Rotas inexistentes retornam `404` HTML e métodos errados, `405` HTML. As antigas
rotas de API e de documentação não existem mais.

## Sistema de templates

Os templates vivem em `src/web/templates` e os assets em `src/web/static`, tudo
embutido no binário via `go:embed`:

- `layouts/base.html` — documento base, com o bloco `content`;
- `partials/` — `head`, `header`, `flash`, `footer`;
- `pages/` — `login`, `dashboard`, `error`.

O `web.Renderer` parseia o conjunto comum uma vez e clona por página. A
renderização acontece num buffer: erros de template viram uma página `500`
genérica, sem vazar detalhes.

Para adicionar uma página: crie o arquivo em `pages/`, registre o nome em
`pageNames` (`src/web/render.go`) e adicione a rota no grupo HTML
(`src/api/api.go`). O grupo já aplica `LoadUser` e `CSRF`.

## Design de interface (Impeccable)

O projeto traz o [Impeccable](https://impeccable.style/), um skill de design
para o Claude Code, versionado em `.claude/`. Ele ajuda a manter a interface
coerente e detecta padrões genéricos de UI (espaçamento, tipografia, contraste,
cores etc.) sem usar LLM nem API key. O sistema visual existente está descrito
em `DESIGN.md` e o contexto do template em `PRODUCT.md`.

Requer **Node.js >= 18.19** apenas no host, para o `npx` (fixado no
`mise.toml`); a aplicação continua 100% Go.

```bash
make impeccable-install   # instala/atualiza o skill de design
make impeccable-detect    # detector de anti-padrões de UI
```

No Claude Code, use `/impeccable` (menu), `/impeccable audit`, `polish`,
`critique` ou `document`. O detector também pode analisar a página renderizada
com `make impeccable-detect-url IMPECCABLE_URL=http://localhost:8080/login`
(exige `make up`); ele retorna código 2 quando há achados.

## MCP (Claude Code)

O projeto versiona a configuração de MCP project-scoped do Claude Code na raiz:
`.mcp.json` declara os servidores e `dbhub.toml` configura a conexão do Postgres.
Qualquer clone ganha os mesmos servidores, sem configuração local.

| Servidor | Pacote | Para quê |
|---|---|---|
| `postgres` | `@bytebase/dbhub@2.1.0` (DBHub) | Explorar schema e rodar consultas **somente leitura** no banco de dev. |
| `playwright` | `@playwright/mcp@0.0.86` | Navegar e validar a aplicação em `http://localhost:8080` (login, dashboard, formulários). |

**Pré-requisitos:** `make init` (cria `src/.env`) e `make up` (publica o banco em
`127.0.0.1:5432`). Node.js **>= 22.5** para o `npx` — o `mise.toml` já fixa
Node 22. Os dois servidores rodam via `npx`; nada é adicionado às dependências
do projeto.

**Primeiro uso:** por serem project-scoped, os servidores exigem aprovação.
Rode `/mcp` no Claude Code e aprove `postgres` e `playwright`; para reaprovar
depois, use `claude mcp reset-project-choices`.

**Somente leitura:** o DBHub expõe `execute_sql` com `readonly = true`,
`max_rows = 1000` e `query_timeout = 15`, além de `search_objects`,
`explain_sql` e `health_check`. Esse é um **guardrail**, não um limite de
permissão: a conexão usa o usuário `postgres` do `src/.env.sample`, que continua
sendo superusuário da aplicação. Para apontar o MCP a outro ambiente, crie um
papel dedicado com `pg_read_all_data` e troque o DSN em `dbhub.toml`. As
credenciais ali são de desenvolvimento; não reutilize em produção.

**Playwright:** o navegador é baixado no primeiro uso. Se falhar no seu
ambiente, rode
`npx -y @playwright/mcp@0.0.86 install-browser chrome`. O servidor sobe headless
e isolado (sem perfil persistente).

**Atualizar as versões:** consulte `npm view <pacote> version`, altere a versão
fixada em `.mcp.json` e revalide (o projeto evita `@latest`). Confira o schema
vigente do DBHub em <https://dbhub.ai/config/toml> antes de mudar `dbhub.toml`:
`readonly` e `max_rows` são configuração de ferramenta no TOML, não flags de
linha de comando.

## Variáveis de ambiente

| Variável | Descrição |
|---|---|
| `ENV` | `dev` ou `prod` |
| `APP_NAME` | Nome exibido na interface |
| `IS_RELEASE` | `true`/`1` ativa o modo produção (case-insensitive) |
| `COOKIE_SECURE` | Força a flag `Secure` dos cookies (padrão: produção) |
| `TRUSTED_PROXIES` | CIDRs/IPs de proxies confiáveis, separados por vírgula |
| `JWT_SECRET_KEY` | Segredo HS256, mínimo de 32 caracteres (placeholders são rejeitados em produção) |
| `POSTGRES_*` | Conexão com o banco (`POSTGRES_SSLMODE` padrão: `require` em produção) |
| `DEFAULT_ADMIN_NAME` | Nome do administrador inicial |
| `DEFAULT_ADMIN_MAIL` | E-mail do administrador inicial |
| `DEFAULT_ADMIN_PASSWORD` | Senha do administrador inicial |
| `LOG_LEVEL`, `GIN_MODE`, `GORM_LOG_LEVEL` | Logging |
| `EMAIL_*` | Reservado para fluxos futuros |

## Comandos úteis

```bash
make test          # testes (no container)
make coverage      # cobertura
make generate      # regenera mocks
make fmt           # formata (gofumpt + goimports, no container)
make lint-check    # verifica sem alterar arquivos (no container)
make lint          # formata, corrige e valida (no container)
make vulncheck     # govulncheck
make impeccable-install   # instala/atualiza o skill de design
make impeccable-detect    # detector de anti-padrões de UI
make up-prod       # app com a imagem de produção
make down          # remove os containers
```

Os comandos de lint/format rodam no container de desenvolvimento e usam os
formatadores embutidos no golangci-lint. `make lint-check` é somente leitura;
`make lint` formata e corrige. Ambos exigem a imagem de dev construída
(`docker compose build app` ou `make _rebuild`).

No host, sem Docker:

```bash
cd src
go build ./...
go vet ./...
go test ./... -count=1
```

## Segurança

- Sessão JWT de **24 h** em cookie `HttpOnly`/`SameSite=Lax` (`Secure` em
  produção), com `iss`, `typ`, `iat`, `exp` e `jti` aleatório.
- **CSRF** double-submit com HMAC em todos os POSTs HTML, com rotação no
  login/logout.
- **CSP** estrita, `nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy`,
  `Permissions-Policy` e HSTS em produção/TLS.
- **Rate limit** de 10 tentativas/minuto por IP no login.
- **Open redirect** bloqueado por `web.SafeNext`.
- bcrypt custo 12, teto de 72 bytes e tempo de resposta equalizado para
  e-mails inexistentes.
- Proxies não são confiáveis por padrão; configure `TRUSTED_PROXIES` se estiver
  atrás de um proxy reverso.

O TLS deve ser terminado no **proxy reverso** (nginx, Traefik, load balancer).
A aplicação serve HTTP e, em produção, emite cookies `Secure` e HSTS.

## Deploy

```bash
make up-prod
# ou
docker build -f src/Dockerfile -t template_golang-app:prod src
```

A imagem final é `distroless/static-debian13:nonroot`: sem shell, rodando como
`nonroot`, com healthcheck via `app_bin -healthcheck`. Para produção, defina
`ENV=prod`, `JWT_SECRET_KEY` forte, senha de admin forte e `POSTGRES_SSLMODE`
adequado.

## Estrutura

```
src/
├── api/           # router, handlers HTML e middlewares
├── web/           # templates, CSS embutido, cookies, renderer
├── entity/        # domínio e JWT
├── usecase/       # regras de negócio
├── infrastructure/# postgres, repositórios, seed
├── config/        # variáveis de ambiente
├── pkg/logger/    # logging do GORM
├── cron/          # agendador reservado
├── mocks/         # mocks gerados
└── main.go
```
