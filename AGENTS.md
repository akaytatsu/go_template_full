# AGENTS.md — Aplicação Web SSR em Go

## Visão geral

Este é um template de **aplicação web full-stack em Go**: o mesmo binário expõe
o back-end e renderiza o front-end no servidor com `html/template`. Não há API
JSON: todas as respostas são páginas HTML. A única exceção são os endpoints
`/webauthn/*` e `/mfa/webauthn/*`, que falam JSON porque a API
`navigator.credentials` é assíncrona e não tem equivalente em formulário HTML.
A persistência é PostgreSQL (GORM), a autenticação é feita com JWT num cookie
`HttpOnly`, os formulários são protegidos por CSRF e o acesso exige segundo
fator (TOTP ou WebAuthn).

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
make test-slowest   # Sem cache: tempo total + os 20 testes mais lentos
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
| GET/HEAD | `/static/{hash}/*filepath` | CSS/JS/fontes/SVG embutidos; hash de conteúdo do build e `Cache-Control: public, max-age=31536000, immutable`. Hash antigo com arquivo existente → `302` para o hash atual; inválido → `404` em texto puro. |
| GET | `/` | Autenticado → `303 /dashboard`; anônimo → `303 /login`. |
| GET | `/login` | Formulário de login (ou redirect se já autenticado). |
| POST | `/login` | Valida a senha, grava o token pendente (`mfa`, 5 min) e vai ao setup ou à verificação. **Nunca** emite sessão. Com senha temporária, vai a `/password/change`. |
| GET | `/activate?token=...` | Valida o convite **sem consumir**; formulário para definir a senha. Token inválido/expirado → estado de link inválido. |
| POST | `/activate` | Consome o token (campo oculto), define a senha, ativa a conta e emite token pendente de MFA. |
| GET | `/reset-password?token=...` | Valida o link de redefinição **sem consumir**. |
| POST | `/reset-password` | Consome o token, troca a senha, incrementa o `MFAEpoch` e volta ao login com flash. |
| GET/POST | `/password/change` | Troca obrigatória antes do MFA no primeiro login com senha temporária. |
| GET/POST | `/account/password` | Troca voluntária da própria senha (sessão com MFA): pede a senha atual, encerra as outras sessões e mantém a atual. |
| GET | `/mfa/setup` | Cadastro de TOTP/WebAuthn (pendente ou sessão verificada). |
| GET | `/mfa/verify` | Segundo fator por TOTP ou WebAuthn. |
| GET | `/mfa/totp/setup` | QR e segredo manual do TOTP pendente. |
| GET | `/mfa/totp/qr` | PNG do QR (`no-store`). |
| POST | `/mfa/totp/confirm` | Confirma o primeiro código e emite a sessão. |
| POST | `/mfa/verify/totp` | Verifica o TOTP no segundo fator. |
| POST | `/webauthn/login/begin` \| `/finish` | Login sem senha por passkey descobrível (JSON). |
| POST | `/mfa/webauthn/verify/begin` \| `/finish` | WebAuthn como segundo fator (JSON). |
| POST | `/mfa/webauthn/register/begin` \| `/finish` | Cadastro de credencial WebAuthn (JSON). |
| GET | `/dashboard` | Painel autenticado, exige `mfa_verified=true`. |
| GET | `/admin/users` | Lista usuários com busca, filtro de status e MFA (admin). |
| GET | `/admin/users/new` | Formulário de criação de usuário (admin). |
| POST | `/admin/users` | Cria o usuário com a senha inicial informada (admin). |
| GET | `/admin/users/:id` | Console do usuário com as ações administrativas (admin). |
| GET/POST | `/admin/users/:id/edit` | Edição de nome, e-mail, papel e status (admin). |
| GET/POST | `/admin/users/:id/deactivate` | Confirmação e desativação da conta (admin). |
| POST | `/admin/users/:id/activate` | Reativa a conta (admin). |
| GET/POST | `/admin/users/:id/delete` | Confirmação e exclusão, incluindo os fatores de MFA (admin). |
| GET/POST | `/admin/users/:id/password` | Confirmação e geração de senha temporária exibida uma única vez; força a troca no primeiro login (admin). |
| GET/POST | `/admin/users/:id/password-email` | Confirmação e envio do link de redefinição por e-mail, válido por 1 h (admin). |
| POST | `/admin/users/:id/activation/resend` | Reenvia o convite de ativação de uma conta pendente (admin). |
| GET/POST | `/admin/users/:id/mfa/reset` | Confirmação e reset de MFA (admin). |
| POST | `/logout` | Limpa cookies (`session`, `mfa`, `wa_session`, `csrf`), grava flash e volta ao login. |
| — | demais | `404`/`405` com página HTML. |

## Arquitetura

```
src/
├── main.go                     # config → validate → db → migrations → seed → servidor
├── api/
│   ├── api.go                  # NewRouter, StartWebServer, Healthcheck, 404/405
│   ├── static.go               # /static/{hash}/*filepath: hash, cache, MIME, 302/404
│   ├── handlers/               # handlers_auth.go, handlers_account.go, handlers_dashboard.go, handlers_mfa.go, handlers_admin.go
│   └── middleware/             # auth (LoadUser/RequireAuth), csrf.go, headers.go, login_limiter.go, mfa.go
├── entity/                     # EntityUser, EntityUserActionToken, EntityUserTOTP, EntityWebAuthnCredential, JWT
├── usecase/user/               # regras de negócio (login, CRUD interno, senha temporária)
├── usecase/account/            # convite, redefinição e troca obrigatória (tokens de ação)
├── usecase/mfa/                # TOTP + WebAuthn, cifra dos segredos, verificação
├── infrastructure/
│   ├── mailer/                 # SMTP (net/smtp) e notifier dos e-mails transacionais
│   ├── postgres/               # conexão e migrations
│   ├── repository/             # implementação do repositório e dos tokens de ação
│   └── bootstrap/seed.go       # seed idempotente do admin inicial
├── web/
│   ├── embed.go                # //go:embed de templates e static
│   ├── assets.go               # hash de conteúdo de static + func asset
│   ├── build.go                # BuildView: versão/hora no rodapé logado
│   ├── render.go               # Renderer, PageData, UserView, MFAView, SafeNext
│   ├── email.go                # EmailRenderer e EmailView (HTML + texto puro)
│   ├── cookies.go, flash.go    # cookies de sessão/CSRF/flash/mfa/wa_session
│   ├── webauthn_session.go     # cookie assinado do desafio WebAuthn
│   ├── templates/              # layouts, partials, pages e emails
│   └── static/                 # css/app.css, js/webauthn.js, js/local-time.js, favicon.svg
├── config/                     # env + validação
├── pkg/buildinfo/              # versão e hora do build (ldflags + fallback VCS)
├── pkg/logger/                 # logging estruturado do GORM
├── cron/                       # agendador reservado (sem jobs)
├── mocks/                      # mocks gerados (go.uber.org/mock)
└── certs/                      # certificado público reservado
```

## Sistema de templates

- **Engine:** `html/template` da stdlib, com autoescape. Sem framework de
  front-end e sem CDN. Há dois scripts same-origin com `defer`, sem inline:
  `static/js/webauthn.js` (cerimônias `navigator.credentials`) e
  `static/js/local-time.js` (converte a hora do build para o fuso do
  navegador). A CSP `script-src 'self'` os permite.
- **Embutido:** `//go:embed templates/layouts templates/partials templates/pages templates/emails static`.
  `layouts/base.html` define `base`; os partials definem `head`, `header`,
  `flash` e `footer`; cada página define `content`.
- **E-mails:** `templates/emails/` tem `base.html` (layout de tabela, CSS
  inline, 600 px), `activation.html`/`password_reset.html` e as versões
  `.txt`. `web.EmailRenderer` executa `email_base` + `email_content` e usa
  `text/template` para o texto puro.
- **Assets:** servidos em `/static/{hash}/<arquivo>`. O hash (16 hex) é um
  SHA-256 do conteúdo embutido, calculado no boot; templates usam
  `{{asset "css/app.css"}}` e a URL canônica recebe cache imutável de 1 ano.
  Nenhum passo de build/CI é necessário.
- **Renderização:** `Renderer.Render` executa a página num buffer antes de
  escrever status/corpo. Erro de template vira página `500` estática (detalhe só
  no log). `Cache-Control: no-store` em HTML.
- **Dados:** templates recebem `web.UserView` (sem o hash bcrypt), nunca a
  entidade.
- **Build no rodapé:** `Renderer.Render` injeta `PageData.Build` apenas quando
  `User != nil` (área logada). Em dev o rodapé mostra `dev`; em produção mostra
  a versão (SHA de 8 caracteres) e a hora do build, convertida para o fuso do
  navegador por `local-time.js`. Sem JavaScript, a hora permanece em UTC.
  Login, MFA pendente e páginas de erro não exibem o bloco.
- **Funções:** `formatDate`, `formatDateTime`, `year`, `initials`, `isZeroTime`,
  `asset`.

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

O `mail` recebe os e-mails de ativação e redefinição no desenvolvimento; a
aplicação lê `EMAIL_*` e envia SMTP para ele.

## Ferramentas de desenvolvimento

| Ferramenta | Versão | Uso |
|---|---|---|
| air | v1.67.4 | Hot reload (observa go/html/css/js/svg/woff2/txt) |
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
- `MFA_ENCRYPTION_KEY` (cifra dos segredos TOTP; em dev deriva de
  `JWT_SECRET_KEY`; obrigatória e ≥ 32 caracteres em produção).
- `MFA_TOTP_ISSUER` (padrão: `APP_NAME`).
- `WEBAUTHN_RP_ID` (domínio apenas; padrão `localhost` em dev; obrigatório em
  produção).
- `WEBAUTHN_RP_DISPLAY_NAME` (padrão: `APP_NAME`).
- `WEBAUTHN_RP_ORIGINS` (origens exatas separadas por vírgula; padrão
  `http://localhost:8080` em dev; obrigatórias e HTTPS em produção).
- `EMAIL_HOST`, `EMAIL_HOST_USER`, `EMAIL_HOST_PASSWORD`, `EMAIL_PORT`
  (padrão 587 com TLS/25 sem), `EMAIL_USE_TLS` (STARTTLS), `EMAIL_FROM`.
  Em produção: host, remetente e STARTTLS obrigatórios; usuário e senha
  precisam ser definidos juntos.
- `APP_BASE_URL` (origem pública dos links de e-mail; sem caminho/query; HTTPS
  em produção; vazio = primeira origem de `WEBAUTHN_RP_ORIGINS`).

`localhost` sobre HTTP é contexto seguro para WebAuthn; `127.0.0.1` ou um IP de
LAN não funcionam como RP ID. Trocar `MFA_ENCRYPTION_KEY` invalida os segredos
TOTP existentes; a recuperação é o reset pelo administrador.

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
- **MFA obrigatório:** a senha emite apenas um JWT pendente `typ=mfa` (5 min) no
  cookie `mfa`; nenhuma sessão de painel existe antes do segundo fator.
  `RequireMFAVerified` bloqueia `/dashboard` e `/admin`.
- **Fatores:** TOTP (segredo `otpauth://` cifrado com AES-256-GCM, AAD com o
  user ID, janela ±1 período, anti-replay por contador) e WebAuthn
  (`UserVerification=required`, resident key, exclusões explícitas, checagem de
  `CloneWarning`, atualização condicional do sign count).
- **Revogação:** `MFAEpoch` é incrementado no reset; sessões e tokens pendentes
  emitidos antes passam a ser rejeitados.
- **Reset:** apenas admin, via POST + CSRF + página de confirmação, com log de
  auditoria (`admin_id`/`target_id`) sem segredos. Não há códigos de recuperação
  de MFA.
- **Links de conta:** ativação (24 h) e redefinição (1 h) usam 32 bytes de
  `crypto/rand`, guardados apenas como SHA-256 em `user_action_tokens`, com
  propósito explícito, uso único e consumo transacional. O GET valida sem
  consumir; o token viaja no campo oculto do POST, nunca na URL. Os tokens são
  invalidados na troca de senha, desativação, troca de e-mail e exclusão, e o
  reenvio tem cooldown de 60 s. `/activate` e `/reset-password` ficam fora do
  access log do Gin para não registrar o token.
- **Troca obrigatória:** a senha temporária marca `MustChangePassword`; o login
  emite um token pendente com a claim `PasswordChangeRequired` e vai a
  `/password/change` antes do MFA. `RequireMFAStage` recusa esse token.
- **Troca voluntária:** `/account/password` exige sessão verificada por MFA,
  CSRF e a senha atual (rate limit de 10/min por IP, como o login). A troca
  incrementa o `MFAEpoch` (encerra as outras sessões), invalida os links de
  conta pendentes e emite uma sessão nova para o navegador atual. Quem esqueceu
  a senha atual usa o link de redefinição enviado pelo administrador.
- **Administração de usuários:** criação, edição, desativação, exclusão, senha
  temporária, link de redefinição e reenvio de convite seguem POST + CSRF; as
  ações destrutivas passam por confirmação. A senha temporária é renderizada
  diretamente na resposta (`no-store`), sem cookie, flash ou redirect. A
  criação sempre dispara o convite e não recebe senha inicial. O próprio
  administrador não pode executar ações de segurança, status ou exclusão sobre a
  própria conta, nem enviar link/convite para ela.
- **Rate limit:** 10 tentativas/minuto por IP no login e no TOTP; 20/minuto nos
  endpoints WebAuthn. Mapa limitado a 10.000 entradas. Múltiplas réplicas exigem
  limitador compartilhado.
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

### Limitações conhecidas de MFA

- Se o único administrador perder o MFA, não há recuperação pelo app (o reset
  exige um admin autenticado e não há códigos de recuperação). O break-glass é
  manual no banco: apagar as linhas de `user_totp` e `webauthn_credentials` do
  usuário e incrementar `entity_users.mfa_epoch`.
- O desafio WebAuthn vive num cookie por instância; duas abas no mesmo fluxo
  invalidam o desafio da primeira (basta recomeçar).
- A página de admin lista, cria, edita, desativa, reativa, exclui e redefine
  senha/MFA. O administrador não pode desativar, excluir, rebaixar, resetar o
  MFA nem gerar senha temporária para a própria conta; para ajustar os próprios
  fatores, usa o painel.
- A senha temporária é gerada com `crypto/rand` (16 caracteres base64url),
  gravada como bcrypt e exibida uma única vez numa página `no-store`. A geração
  incrementa o `MFAEpoch`, encerrando as sessões ativas do alvo.
- Rate limiter em memória e por réplica, como o login.

## Build

- `CGO_ENABLED=0`, build estático:
  `go build -trimpath -tags netgo,osusergo -ldflags="-s -w"`.
- **Versão e hora do build:** injetadas no link com
  `-X app/pkg/buildinfo.Version=<sha8>` e
  `-X app/pkg/buildinfo.BuildTime=<RFC3339 UTC>` e exibidas no rodapé da área
  logada. O `Makefile` define `BUILD_VERSION` e `BUILD_TIME` (sobrescrevíveis
  pelo ambiente), o `docker-compose.yml` os repassa como build args e
  `make build-prod` constrói a imagem de produção. Como o contexto Docker é
  `./src` e não inclui `.git`, dentro da imagem não há fallback VCS; builds
  feitos no host usam `vcs.revision`/`vcs.time` quando os `-X` estão vazios.
- Imagem final: `gcr.io/distroless/static-debian13:nonroot`.
- `HEALTHCHECK` chama `app_bin -healthcheck` (a imagem não tem shell).
- `GOWORK=off` nos builds Docker.

### SteerAI CD (quando existir)

Este template não tem CI/CD. Quando um **SteerAI CD** for criado, ele passa a
ser o responsável por informar `BUILD_VERSION` (SHA curto de 8 caracteres) e
`BUILD_TIME` (RFC3339 em UTC) à imagem, via build args ou `-ldflags -X`, usando
os metadados do commit/build do pipeline — nunca dados de entrada do usuário.
Os valores calculados pelo `Makefile` são apenas o placeholder local e devem
ser sobrescritos pelo pipeline. Não remova a exibição do rodapé nem troque a
origem dos dados sem atualizar esta seção.

## Testes

```bash
cd src && go test ./... -count=1
```

Os testes usam `httptest` + mocks (`go.uber.org/mock`) e `embed.FS`; não exigem
Docker nem banco real. O mailer é testado contra um servidor SMTP falso em
`127.0.0.1`, e os templates de e-mail são renderizados por `web.EmailRenderer`.

### Testes rápidos — regra inegociável

**Os testes devem ser os mais rápidos possíveis, sem nenhum gargalo.** Teste
lento deixa de ser rodado, e teste que não roda não protege nada. Isto vale
para todo código novo e para projetos derivados deste template.

**Orçamento de tempo** (medido com `make test-slowest`, sem cache, cache de
build aquecido): suíte completa em **até 5 s** de relógio (hoje ~2,5 s, quase
tudo compilação/linkedição); **nenhum teste acima de 100 ms** e nenhum pacote
acima de 1 s de execução. Estourou? Otimize, divida ou remova o teste no mesmo
PR; não há exceção "porque é de integração".

Regras concretas:

- **Proibido `time.Sleep` real** (e `time.After`/timers longos) em testes.
  Sincronize com canais, `sync.WaitGroup`, `require.Eventually` com intervalo de
  poucos ms, ou injete um relógio/`now func() time.Time` falso. Intervalos,
  TTLs e backoffs de produção nunca valem em teste: injete valores curtos.
- **Proibida rede externa.** Nada de internet, APIs de terceiros ou DNS real.
  Use `httptest`, mocks (`go.uber.org/mock`) e servidores falsos em
  `127.0.0.1` (como o do mailer). Retries/backoff reais também são mockados.
- **Escopo de setup:** o que é caro roda uma vez por processo (`TestMain` ou
  `sync.Once`), não por teste: migração/AutoMigrate, carga de templates, chaves
  e segredos gerados. Prefira construir dependências baratas dentro do teste a
  compartilhar estado mutável. Se um teste precisar de Postgres, use
  transação com rollback por teste (ou schema temporário), nunca recriar o
  banco; o Postgres de teste roda com `fsync=off`/`synchronous_commit=off`.
- **Proibido `TRUNCATE`/`DROP`/`DELETE` sem `WHERE` em tabelas compartilhadas**
  e qualquer escrita destrutiva no banco de desenvolvimento (`db` do compose).
  Teste só mexe em dados que ele mesmo criou, dentro de transação com rollback.
- **Paralelismo:** use `t.Parallel()` sempre que o teste não toque estado
  global. Não combine com `t.Setenv` (panica) nem com escrita em globais como
  `config.EnvironmentVariables`; quando precisar de global, não paralelize
  aquele teste e restaure o valor com `t.Cleanup`.
- **bcrypt barato em teste:** `entity` usa `bcrypt.MinCost` automaticamente
  quando o binário é de teste (`testing.Testing()`), avaliado na inicialização
  do pacote; produção segue com custo 12 (`productionBcryptCost`), protegido por
  um único teste. Não crie outro hash de custo real em teste e não gere hashes
  por teste quando uma constante serve. O mesmo vale para chaves RSA/JWT:
  gere uma vez ou use fixtures.
- **Sem inicialização cara em nível de pacote** que o teste não precise.
- Testes lentos devem ser **otimizados, divididos ou removidos** (justifique a
  remoção no PR); nunca marcados com `t.Skip` para ganhar tempo, e sem reduzir
  cobertura real.

Como medir:

```bash
make test-slowest   # sem cache: tempo total + 20 testes mais lentos (>=50ms)
```

O compose de dev mantém o cache de build do Go em um volume
(`go-build-cache`); sem ele cada container recompilava tudo (~65 s contra
~2,5 s com o cache). Meça sempre com `-count=1`: o cache de resultados do Go
esconde a lentidão. Ao revisar um PR, rode `make test-slowest` e confira o
orçamento.
