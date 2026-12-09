# Product

<!-- impeccable:product-schema 1 -->

> Este arquivo descreve o **template**, não um produto real. Ele é um ponto de
> partida genérico e deve ser reescrito quando o produto do adotante existir.
> As premissas adotadas na ausência de um produto concreto estão marcadas com
> **(premissa)**.

## Platform

web

## Users

O público deste repositório é o **time que adota o template**, não o usuário
final de um produto específico **(premissa)**. Três perfis se beneficiam:

- **Times pequenos ou solo** que precisam colocar no ar rapidamente um painel
  administrativo, uma ferramenta interna ou qualquer tela protegida por login.
- **Desenvolvedores Go** que querem um ponto de partida full-stack sem montar
  autenticação, sessão, CSRF, banco e renderização do zero.
- **Agentes de IA e pessoas** que darão manutenção ao front-end e precisam de um
  sistema visual coerente e documentado para seguir.

O usuário final do produto construído sobre o template é quem faz login e usa o
painel. Esse público varia por adoção e deve ser definido pelo adotante.

## Product Purpose

Fornecer uma base pronta para aplicações web SSR autenticadas em Go, em que o
mesmo binário serve o back-end e renderiza o front-end. O sucesso do template é
medido pela velocidade com que um time consegue partir para o domínio do seu
produto, sem reimplementar infraestrutura de sessão, segurança e layout básico.

## Positioning

O template assume a simplicidade radical de um front-end renderizado no servidor
com `html/template` e CSS próprio embutido: sem API JSON, sem framework de
front-end, sem CDN. A única exceção é um arquivo JavaScript (`webauthn.js`,
same-origin e sem inline) para as cerimônias `navigator.credentials` do
WebAuthn, que não têm equivalente em formulário HTML. Segurança (JWT em cookie
`HttpOnly`, CSRF double-submit, MFA obrigatório, rate limit, headers
restritivos) e acessibilidade fazem parte do esqueleto, não são um extra
opcional.

## Operating Context

O adotante cria um `src/.env` a partir do sample, sobe os serviços com Docker
Compose (app, PostgreSQL e Mailpit) e acessa o login em `http://localhost:8080`.
O fluxo padrão é: login → dashboard autenticado → logout. Novas telas são
adicionadas criando um template em `src/web/templates/pages/`, registrando-o em
`src/web/render.go` e ligando a rota em `src/api/api.go`.

O front-end é editado à mão em `src/web/static/css/app.css` e nos templates
`.html`; não há etapa de build de assets.

## Capabilities and Constraints

**Já vem pronto:**

- Login funcional com `DEFAULT_ADMIN_*` e seed idempotente.
- Convite de ativação por e-mail (24 h) e redefinição de senha por link (1 h),
  com tokens de uso único e troca obrigatória no primeiro login com senha
  temporária. Mailpit recebe as mensagens no desenvolvimento.
- MFA obrigatório: TOTP (QR no servidor) e WebAuthn (Touch ID/chave), com login
  sem senha pelo botão “Login with WebAuth”; qualquer fator confirmado conclui o
  segundo passo.
- Reset de MFA apenas por administrador, sem códigos de recuperação.
- Dashboard autenticado com dados do perfil, da sessão e do status de MFA.
- Sessão JWT HS256 de 24 h em cookie `HttpOnly`, `SameSite=Lax` e `Secure` em
  produção; token pendente `typ=mfa` de 5 min separado.
- CSRF double-submit em todos os POSTs HTML, com rotação no login/logout e
  suporte a header nos endpoints WebAuthn.
- PostgreSQL + GORM com migrations e repositório.
- Headers de segurança (CSP estrita, `nosniff`, `X-Frame-Options`, HSTS em
  produção) e rate limit no login.
- Páginas `404`/`405`/`500` em HTML, CSS embutido via `go:embed`.
- Testes com `httptest`, mocks e `embed.FS`, sem depender de banco real.

**Restrições técnicas:**

- Todas as respostas são HTML; a exceção são os endpoints JSON de WebAuthn
  (`/webauthn/*`, `/mfa/webauthn/*`), exigidos pela API do navegador.
- Sem dependências de front-end/CDN. Há dois scripts same-origin e sem inline:
  `webauthn.js` (cerimônias WebAuthn) e `local-time.js` (hora do build no fuso
  do navegador).
- O TLS é terminado no proxy reverso; o binário serve HTTP.
- O front-end precisa continuar compatível com a CSP estrita.

**Decisões do adotante (não resolvidas pelo template):**

- Domínio, nome do produto, identidade visual e conteúdo real.
- Papéis e permissões além de administrador/usuário.
- Conteúdo e identidade dos e-mails transacionais (o layout base já existe).
- Estratégia de deploy, observabilidade e limite de taxa compartilhado entre
  réplicas.

## Brand Commitments

Não há marca, logotipo ou tom de voz de produto — apenas o nome configurável
`APP_NAME` e um ícone genérico (`src/web/static/favicon.svg`). O adotante define
a identidade. O template mantém textos de interface em **português (pt-BR)** e
uma linguagem direta e funcional **(premissa)**.

## Evidence on Hand

A evidência disponível é o próprio código: templates em `src/web/templates/`,
estilos em `src/web/static/css/app.css`, rotas e middlewares em `src/api/`, e a
documentação em `README.md` e `AGENTS.md`. **Não existem** depoimentos, clientes,
benchmarks, preços ou capturas de um produto real; trabalho futuro não deve
inventá-los.

## Product Principles

- **Segurança por padrão.** Sessão, CSRF, headers e rate limit são parte da
  base; não devem ser removidos para simplificar uma tela.
- **HTML no servidor, sem cerimônia.** O caminho mais simples é uma rota, um
  handler e um template; evitar reintroduzir uma camada de API JSON.
- **Acessível e sem JavaScript.** Toda tela deve funcionar por teclado, com
  foco visível, contraste adequado e respeito a `prefers-reduced-motion`.
- **Consistência acima de novidade.** Componentes e tokens existentes vêm antes
  de padrões novos; o sistema visual documentado em `DESIGN.md` é o contrato.
- **Template, não produto.** O que é específico do domínio pertence ao adotante;
  o repositório mantém apenas a base reutilizável.

## Accessibility & Inclusion

O template adota HTML semântico, `lang="pt-BR"`, link de pular para o conteúdo,
foco visível, `aria-hidden` em elementos decorativos, `role="alert"`/`status`
nos avisos, suporte a dark mode e `prefers-reduced-motion`. O adotante deve
preservar esses comportamentos e validar contraste ao rebrandar as cores.

## Como adaptar este template

Ao iniciar um produto real, revise e reescreva:

1. **Identidade:** troque `APP_NAME`, `DEFAULT_ADMIN_NAME`, `DEFAULT_ADMIN_MAIL`
   e `DEFAULT_ADMIN_PASSWORD`; substitua o favicon e o texto do rodapé.
2. **Produto:** reescreva as seções *Users*, *Product Purpose*, *Positioning*,
   *Operating Context*, *Capabilities* e *Brand Commitments* deste arquivo com o
   domínio real. As seções atuais são genéricas e marcadas como premissa.
3. **Rotas e páginas:** renomeie ou remova `dashboard`, adicione as telas do
   domínio e atualize `pageNames` e o grupo HTML de rotas.
4. **Dados:** ajuste entidades, migrations, repositório e seed ao domínio.
5. **Segurança:** mantenha JWT, CSRF, headers e rate limit; revise a política de
   papéis e, se houver múltiplas réplicas, use um limitador compartilhado.
6. **Design:** siga o checklist de rebranding de `DESIGN.md` e só então rode o
   detector do Impeccable sobre as novas telas.
