---
version: 1
slug: "src-web-templates-pages-mfa-setup-html"
primary_target: "src/web/templates/pages/mfa_setup.html"
related_targets: ["src/web/static/css/app.css","src/api/handlers/handlers_mfa.go","src/web/render.go"]
---

# /mfa/setup — Segurança da conta

Modo: Operate. Escopo: o passo pendente de onboarding e a página de segurança logada, renderizados pelo mesmo template. Público: quem acabou de provar a senha e precisa de um segundo fator; e quem já entrou e gerencia os fatores. Tarefa: escolher e ativar um fator, ou ler o estado de proteção. Restrições: SSR, nenhum JavaScript novo além da cerimônia WebAuthn existente, sistema obsidiana dark-only, um único acento azul, teto de raio de 6 px, pt-BR.

## Direction contract

THESIS: O login é um checkpoint, não uma tela de configurações: a senha já ficou para trás, o segundo fator é o passo atual e o painel espera do outro lado. Recusa o padrão de cartão centralizado com uma lista indiferenciada de métodos.

OWN-WORLD: Superfície Obsidiana — fundo obsidiana, camadas tonais, hairlines fantasma, Inter 13 px, um único azul, raios de 4/6 px, marcadores quadrados, sombra máxima xs. Componentes novos: trilha de proteção (etapas e conector, somente no modo logado), painel de fator (ícone, estado, ação) e rótulo de estado com quadrado preenchido ou vazado.

STORY: No modo pendente, o visitante entende por que o painel está bloqueado e ativa um método com uma única ação clara; ao concluir, o painel abre. Na página logada, a mesma tela lê como estado de proteção — a trilha mostra senha definida, segundo fator e sessão — e, com os dois fatores, vira manutenção silenciosa.

FIRST VIEWPORT: A 1440 px, o modo pendente é uma coluna única centralizada de 760 px sob a topbar pública: manchete de 36 px "Falta um passo para entrar.", lede, dois painéis de fator empilhados (autenticador com CTA gradiente, WebAuthn secundário) e nota discreta; sem trilha lateral e sem bloco de conta. Na página logada, a sidebar de 248 px e a trilha "Proteção" de 272 px (Senha, Segundo fator, Sessão) ladeiam o conteúdo. Até 1100 px, a trilha logada vira faixa horizontal acima da manchete; o modo pendente permanece uma coluna única.

FORM: Coluna única no modo pendente — a trilha de acesso sai de cena e a tarefa fica no centro; a trilha de proteção existe apenas no modo logado. seed:3b328863c70251ce.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance.
