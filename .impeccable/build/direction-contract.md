# /mfa/setup — Segurança da conta

Modo: Operate. Escopo: o passo pendente de onboarding e a página de segurança logada, renderizados pelo mesmo template. Público: quem acabou de provar a senha e precisa de um segundo fator; e quem já entrou e gerencia os fatores. Tarefa: escolher e ativar um fator, ou ler o estado de proteção. Restrições: SSR, nenhum JavaScript novo além da cerimônia WebAuthn existente, sistema obsidiana dark-only, um único acento azul, teto de raio de 6 px, pt-BR.

## Direction contract

THESIS: O login é um checkpoint, não uma tela de configurações: a senha já ficou para trás, o segundo fator é o passo atual e o painel espera do outro lado. Recusa o padrão de cartão centralizado com uma lista indiferenciada de métodos.

OWN-WORLD: Superfície Obsidiana — fundo obsidiana, camadas tonais, hairlines fantasma, Inter 13 px, um único azul, raios de 4/6 px, marcadores quadrados, sombra máxima xs. Componentes novos: trilha de acesso (etapas, conector, conta ancorada), painel de fator (ícone, estado, ação) e rótulo de estado com quadrado preenchido ou vazado.

STORY: O visitante entende por que o painel está bloqueado, vê a senha concluída, reconhece o segundo fator como o passo que falta e ativa um método com uma única ação clara. Depois de ativar, a mesma tela lê como estado de proteção; com os dois fatores, vira manutenção silenciosa.

FIRST VIEWPORT: A 1440 px: topbar pública; trilha de 272 px à esquerda com "Acesso", Senha concluída, Segundo fator em andamento e Painel bloqueado, conta root@root.com ancorada no rodapé; à direita, manchete de 36 px "Falta um passo para entrar.", lede, dois painéis de fator empilhados (autenticador com CTA gradiente, WebAuthn secundário) e nota discreta. Em telas estreitas, a trilha vira faixa horizontal acima da manchete e a conta desce para o rodapé do bloco.

FORM: Trilha de acesso — 7ª de 7 na minha ordenação; a rolagem a designou como lead. seed:3b328863c70251ce.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance.
