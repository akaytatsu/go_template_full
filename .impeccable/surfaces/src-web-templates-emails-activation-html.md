---
version: 1
slug: "src-web-templates-emails-activation-html"
primary_target: "src/web/templates/emails/activation.html"
related_targets: ["src/web/templates/emails/password_reset.html","src/web/templates/emails/base.html"]
---

## Escopo e modo

Superfície nova: e-mails transacionais (convite de ativação e redefinição de
senha) do template SSR. Modo Operate: o destinatário conclui uma tarefa —
definir ou trocar a senha — com o menor atrito possível.

## Público, trabalho e ação

Quem recebe é o usuário final da aplicação, muitas vezes em um cliente de
e-mail desktop ou móvel, em modo claro ou escuro. Ele precisa reconhecer o
remetente, entender por que recebeu a mensagem e tocar num único botão. O
sucesso é a pessoa abrir o link e concluir o fluxo; o fracasso é parecer
phishing, quebrar no cliente de e-mail ou esconder a validade do link.

## Restrições

Sem imagens externas, fontes externas, JavaScript ou CDN. Layout de tabela,
CSS inline, 600 px, alternativa em texto puro, `color-scheme` escuro, contraste
AA. O token só aparece no link; a mensagem não expõe senha, hash ou dados de
MFA. Português direto.

## Direction contract

THESIS: uma mensagem que pertence ao app obsidiana — superfície tonal, um único
azul de ação e copy precisa — e recusa o e-mail genérico branco de SaaS com
banner de logo e botão em gradiente.

OWN-WORLD: fundo #111319, cartão #191b22, borda fantasma sólida #282a30, azul
Cortex #adc6ff e #4d8eff, texto #e2e2e5 e #c2c6d6; Inter com fallback de
sistema; raios de 4–6 px; CTA sólido em azul claro com texto escuro; tabelas
com `role="presentation"`; sem imagens.

STORY: o destinatário entende que existe uma ação de conta esperando por ele,
confia no remetente, toca no botão e sabe por quanto tempo o link vale e como
ignorar a mensagem.

FIRST VIEWPORT: cartão de 600 px centralizado no obsidiana; marca textual no
topo com um bloco azul de 4 px; H1 de 26–28 px; uma frase de contexto; CTA
sólido de largura total no mobile; bloco de validade com borda completa e
rótulo "24 HORAS" / "1 HORA"; URL de fallback em monoespaçado; rodapé com o
motivo do envio. Em 390 px, padding de 24 px e CTA de 100%.

FORM: code-led (e-mail HTML não se beneficia de comps); `seed: none (pinned)`
"Obsidiana (dark)" — direção escolhida pelo solicitante para o layout de e-mail.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance.

## Decisões em aberto

Nenhuma de produto. O texto exato do convite e do reset é editável no template.
