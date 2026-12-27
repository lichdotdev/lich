<div align="center">
  <img src="docs/media/appicon.svg" alt="lich" width="88" height="88" />
  <h1>lich</h1>
  <p><a href="README.md">English</a> · <strong>Português (Brasil)</strong> · <a href="README.es.md">Español</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.ru.md">Русский</a></p>
  <p>
    <a href="https://github.com/lichdotdev/lich/releases"><img alt="Release" src="https://img.shields.io/github/v/release/lichdotdev/lich?color=4285F4&label=release" /></a>
    <img alt="Platform" src="https://img.shields.io/badge/platform-Linux%20%7C%20macOS%20%7C%20Windows-333" />
    <a href="LICENSE"><img alt="License" src="https://img.shields.io/badge/license-AGPL--3.0-blue" /></a>
    <a href="https://github.com/sponsors/omartelo"><img alt="Sponsor" src="https://img.shields.io/github/sponsors/omartelo?color=ea4aaa&logo=githubsponsors&label=sponsors" /></a>
  </p>
  <p>
    <strong>O ambiente de desenvolvimento agêntico.</strong><br/>
    Claude Code, Codex, opencode e mais cinco agentes de código em paralelo, uma git worktree por sessão, num chat ou num terminal, com um editor, o diff e o pull request numa única janela.
  </p>
  <h3><a href="#instalação">Baixar o lich</a> · <a href="https://lichdotdev.github.io/lich/index.pt-BR.html">lichdotdev.github.io/lich</a></h3>
  <picture><source media="(prefers-color-scheme: light)" srcset="docs/media/window/chat-light.gif" /><img src="docs/media/window/chat-dark.gif" alt="Uma sessão de chat trabalhando: a tarefa digitada num chat novo, as chamadas de ferramenta do agente recolhidas numa linha, as edições listadas com a contagem de linhas e o painel Revisão se enchendo com o diff" width="1000" /></picture>
  <!-- sponsor-logos: company logos go here, between the screenshot and Features -->
</div>

## Recursos

<table>
<tr>
<td width="50%" valign="middle">

### Converse com o agente

Cada sessão é um chat: as chamadas de ferramenta se recolhem numa linha, cada edição é uma linha que você abre no diff, e uma permissão ou uma pergunta espera um clique ou uma tecla. Digite `/` para os comandos do agente, `@` para um arquivo, `!` para uma linha de shell. Prefere a TUI da CLI? A chave **GUI | TUI** leva a mesma conversa para o terminal e de volta.

</td>
<td width="50%"><picture><source media="(prefers-color-scheme: light)" srcset="docs/media/window/waiting-light.webp" /><img src="docs/media/window/waiting-dark.webp" alt="Um chat cujo agente espera permissão para rodar um comando, com Permitir e Negar, e o arquivo que ele acabou de gravar aberto no painel Revisão" width="100%" /></picture></td>
</tr>
<tr>
<td width="50%" valign="middle">

### Um editor que conhece o seu código

Abra qualquer arquivo no palco inteiro. Erros, autocompletar, documentação e ir para a definição vêm do language server no seu `PATH`, a linha sob o cursor diz quem a mudou por último, e o modo Vim roda o Neovim com a sua config.

</td>
<td width="50%"><picture><source media="(prefers-color-scheme: light)" srcset="docs/media/window/editor-light.gif" /><img src="docs/media/window/editor-dark.gif" alt="O editor com o gopls sublinhando um erro de digitação e o diagnóstico num tooltip" width="100%" /></picture></td>
</tr>
<tr>
<td width="50%" valign="middle">

### Uma worktree por tarefa, com o diff ao lado

Crie uma sessão a partir de qualquer branch e o lich copia seus arquivos `.env` e reserva uma porta livre para o servidor de desenvolvimento. Leia o que o agente mudou ao lado do chat, comente as linhas que precisam de ajuste e mande todas as notas de volta num único prompt.

</td>
<td width="50%"><picture><source media="(prefers-color-scheme: light)" srcset="docs/media/window/review-light.webp" /><img src="docs/media/window/review-dark.webp" alt="Um chat com os arquivos editados e um diff na linha, e o painel Revisão mostrando todas as mudanças da worktree" width="100%" /></picture></td>
</tr>
<tr>
<td width="50%" valign="middle">

### Instale e entre pela tela de boas-vindas

Na primeira execução, o lich instala os agentes que você escolher com o instalador de cada fornecedor e faz login em cada um. O lich não tem conta nem chave de API.

</td>
<td width="50%"><picture><source media="(prefers-color-scheme: light)" srcset="docs/media/window/welcome-light.webp" /><img src="docs/media/window/welcome-dark.webp" alt="A tela de boas-vindas: cada agente como um livro, com Instalar ou Entrar" width="100%" /></picture></td>
</tr>
</table>

E mais:

- **Pull requests sem abrir o navegador.** Acompanhe, revise linha a linha e faça o merge de pull requests do GitHub e merge requests do GitLab em Pulls, e peça ao agente da branch para escrever um.
- **Um navegador que o agente pilota.** Ele abre uma página ao lado da sessão, e você aponta o que está errado, desenha em cima e deixa notas que ele lê de volta num prompt só.
- **Sessões que delegam.** Um agente passa uma tarefa para outra sessão e recebe a resposta de volta; um subagente ganha um card na barra lateral. O mesmo funciona do seu shell com o comando `lich` ([docs](docs/cli.md)).
- **Saiba quando precisam de você.** O card da sessão fica âmbar no momento em que o agente passa a esperar por você, com uma notificação no desktop dizendo qual é.
- **Layouts.** Coloque várias sessões numa só visão e o lich escolhe a grade pelo número delas e pelo espaço que a janela tem.
- **Seus servidores de desenvolvimento na barra lateral.** Salve o que o projeto mantém rodando e ligue ou desligue com um clique.
- **Seu plano à vista.** Contexto, cache de prompt, custo e quanto resta do seu plano, com um perfil para cada conta em que você entra.
- **Ache qualquer coisa.** `Ctrl`/`Cmd`+`P` pula para uma sessão pelo nome ou por algo que foi dito nela, e retoma conversas que você começou fora do lich.
- **Agentes em sandbox.** Deixe um agente pular os pedidos de permissão dentro de uma sandbox que não enxerga suas chaves, suas credenciais nem seus outros repositórios ([limites](docs/ceilings.md)).
- **Do seu jeito.** Experimente um tema do catálogo na janela inteira antes de ficar com ele, ou escreva um em JSON ([docs](docs/themes.md)); adicione a tela que falta no lich com uma [extensão](docs/extensions.md).

## Instalação

```bash
curl -fsSL https://raw.githubusercontent.com/lichdotdev/lich/main/install.sh | sh
```

Um comando só: ele detecta a sua distro, confere o download e instala o lich pelo gerenciador de pacotes.

| Plataforma | Como instalar |
| --- | --- |
| **Linux** | O `install.sh` acima, ou o AUR [`lich-bin`](https://aur.archlinux.org/packages/lich-bin) (`yay -S lich-bin`). Precisa do `zenity` e da glibc 2.34 ou mais nova (Debian 12, Ubuntu 22.04, RHEL 9 em diante). |
| **macOS** | `brew install --cask lichdotdev/tap/lich` |
| **Windows** | Instalador ou zip portátil em [Releases](https://github.com/lichdotdev/lich/releases), ou `scoop install https://github.com/lichdotdev/lich/releases/latest/download/lich.json` |

Os builds de macOS e Windows ainda não são assinados, então o Gatekeeper e o
SmartScreen avisam num download pela página de Releases; pelo Homebrew, o aviso
do Gatekeeper não aparece. Pacotes por distro, o tarball para Linux, como tirar
a flag de quarentena e como atualizar a partir da fórmula antiga do Homebrew
estão no [INSTALL.md](INSTALL.md).

## Primeiros passos

1. **Abra um projeto.** O `+` na barra de abas lista o que você fechou
   recentemente e abre o seletor de pastas. Escolha um repositório git.
2. **Escolha o seu agente.** Na primeira execução, o lich lista os agentes que
   encontrou na máquina. Em Configurações › Provedores você define o padrão e o
   caminho de cada binário.
3. **Inicie uma sessão.** *Nova* abre o seu agente no projeto como chat,
   ou no terminal se Configurações › Provedores pedir. O `+` no cabeçalho de um
   checkout abre qualquer agente, ou um terminal comum, naquele checkout.
4. **Dê uma worktree para ela** *(opcional)*. Crie uma a partir de qualquer
   branch base e o lich abre uma sessão nova nela.

## Suporte por provedor

Todo agente roda num terminal, e também como chat; cada um
retoma a conversa, funciona na sandbox e fala com as suas outras sessões. O que muda de um para outro é o que
o lich consegue ler de volta, porque cada CLI registra coisas diferentes.

<details>
<summary>Veja o que cada agente suporta</summary>

| Recurso | Claude Code | Codex | Antigravity | opencode | oh-my-pi | Crush | Cursor CLI | Kiro CLI |
| --- | :-: | :-: | :-: | :-: | :-: | :-: | :-: | :-: |
| Instalar pela tela de boas-vindas, ou por Configurações › Provedores aqui ou num servidor | sim | sim | sim | sim; não no Windows | sim | com npm, ou Homebrew no macOS | sim | Linux e macOS |
| Entrar pela tela de boas-vindas | sim | sim | num terminal, com um projeto aberto | num terminal, com um projeto aberto | num terminal, com um projeto aberto | não, na primeira execução | num terminal, com um projeto aberto; não no macOS | num terminal, com um projeto aberto; só Linux |
| Entrar num servidor lich, pelo escopo dele nas Configurações | sim | sim, com um código de dispositivo | num terminal de lá | num terminal de lá; não um provedor cujo login volta para localhost | num terminal de lá; não um provedor cujo login volta para localhost | não, na primeira execução lá; não verificado | num terminal de lá | num terminal de lá, com um código de dispositivo |
| Janela de contexto no rodapé | sim | sim | sim | não | não | não | não | sim |
| Um agente que passa uma tarefa a uma sessão com mais de 200k tokens de contexto fica sabendo que uma sessão nova sairia mais barata | sim | sim | sim | não | não | não | não | sim |
| Quanto do último turno veio do cache de prompt, no rodapé | sim | sim | sim | no tooltip de custo | no tooltip de custo | não | não | não |
| Quantos tokens a sessão leu de volta do cache de prompt em todas as chamadas, no tooltip de contexto | sim | não | não | não | não | não | não | não |
| O tooltip do card mostra o modelo em uso, e com qual abriu se ele mudou | sim | sim | sim | não | não | não | não | sim |
| Custo no rodapé | sim | sim | sim | sim | sim | sim | não | créditos |
| Tokens guardados no histórico de uso do lich, dia a dia | sim; num chat, só com o custo oculto | sim | não | não | sim | não | não | não |
| Custo por dia, projeto, modelo e bot na tela Uso | sim | sim | sim | sim | sim | sim | não | não |
| Uma conversa com fork feito dentro do próprio terminal do agente cobra uma vez só o histórico que copia | sim, a não ser quando o custo é o que o próprio Claude Code mediu | não | não verificado | sim | sim, menos um turno gravado sem id de resposta | não faz fork | sem leitura de custo | sem leitura de custo |
| Quanto ainda resta do seu plano | sim | sim | sim | só OpenCode Go | não | não | sim | não |
| Num chat, um aviso na caixa de mensagem diz quanto do limite do seu plano já foi usado quando passa de 80%, com um link para o uso do plano | sim | sim | sim | só OpenCode Go | não | não | não verificado | não |
| Num canal, o card de um membro mostra quanto do contexto dele está em uso ali | sim | sim | sim | não | não | não | não | sim |
| Num canal, passados 80% do limite de um plano, uma linha acima da caixa de mensagem, uma por conta, e o card do membro avisam | sim | sim | no perfil Personal | só OpenCode Go, no perfil Personal | não | não | no perfil Personal | não |
| Um chat aberto depois de iniciar o lich mostra a conversa antes de o agente subir | sim | quando o agente sobe | quando o agente sobe | quando o agente sobe | quando o agente sobe | quando o agente sobe | quando o agente sobe | quando o agente sobe |
| No chat, voltar a uma das suas mensagens, editá-la e seguir dali | sim; também pode desfazer o que as ferramentas de edição do Claude Code mudaram nos arquivos desde então, não o que um comando mudou | não | não | não | não | não | não | não |
| O que você gastou além do plano e o teto disso, no tooltip de uso | sim | não | não | não | não | não | não | não |
| Usar um reset de limite que o seu plano dá, pelo painel do perfil na barra lateral | sim | não | não | não | não | não | não | não |
| Os resets sob demanda que a sua conta tem, no tooltip de uso | não | sim | não | não | não | não | não | não |
| Um turno interrompido pelo limite de uso do plano continua quando o limite renova | sim | sim | não | retenta sozinho | retenta sozinho | não | não | não |
| Se o lich fecha ou cai no meio de um turno, a sessão avisa e Continuar retoma o turno | sim | sim | sim | sim | sim | a partir do Crush 0.99.0 | sim | sim |
| O card marca a sessão cujo agente deixou trabalho em segundo plano | no chat | não | não | não | aparece trabalhando, em um terminal | não | aparece trabalhando, no chat | não |
| Se outro perfil seu ainda tem cota, um aviso oferece continuar nele na hora | sim | sim | não | não | não | não | não | não |
| Ao passar o trabalho, um agente pode sugerir um perfil seu para a sucessora, e um aviso deixa você decidir se ela muda | sim | sim | sim | não | sim | não | Linux e Windows | só Linux |
| As sessões de canal e as rotinas de um bot rodam no login do chat dele e o acompanham quando você move o chat; o seletor de agente lista cada login | sim | sim | sim | nasce nesse login, mas o chat dele não muda de login | sim | não | sim | sim |
| Quando o chat de um bot bate o limite de uso e outro login ainda tem cota, um aviso oferece mover o bot, as sessões de canal e as rotinas para lá | sim | sim | não | não | não | não | não | não |
| Um bot sobe para o topo da lista Bots quando trabalha | sim | sim | sim | sim | sim | a partir do Crush 0.99.0 | sim | sim |
| Spinner enquanto o turno roda, anel quando termina | sim | sim | sim | sim | sim | a partir do Crush 0.99.0 | sim | sim |
| O card ganha o nome da conversa | sim | pelo seu primeiro prompt | pelo seu primeiro prompt | sim | sim, a partir do segundo turno | quando o primeiro turno termina, a partir do Crush 0.99.0 | sim, quando o primeiro turno termina | pelo seu primeiro prompt, quando o primeiro turno termina |
| Escrever a mensagem de commit pela tela Mudanças com o agente da sessão | sim | sim | não | sim | sim | não | não | não |
| Pedir ao agente da sessão o título e a descrição de um pull request pela tela Mudanças | sim | sim | não | sim | sim | não | não | não |
| Um pull request aberto pelo agente aparece no card quando o turno termina | sim | sim | sim | sim | sim | a partir do Crush 0.99.0; nas versões anteriores, só quando a janela volta ao foco | sim | sim |
| Uma tarefa que você entrega a um agente volta sozinha quando o turno dele termina | sim | sim | sim | sim | sim | a partir do Crush 0.99.0; nas versões anteriores, ele responde com reply_to_session | no chat; no terminal ele responde com reply_to_session | sim |
| A rotina de um bot que não achou nada termina quieta, pela tool routine_quiet do lich ou por uma última linha [[quiet]] | sim | sim | sim | sim | sim | a partir do Crush 0.99.0; antes, a execução conta como falha depois de 3 horas | no chat; no terminal só com routine_quiet | sim |
| A rotina de um bot cujo turno terminou em erro conta como falha, com o motivo que o agente deu, e cinco seguidas pausam o bot | sim | no chat; no terminal só o limite de uso, sem o motivo | no chat; no terminal aparece como concluída | no chat; no terminal aparece como concluída | no chat; no terminal aparece como concluída | no chat; no terminal aparece como concluída | no chat; no terminal aparece como concluída | no chat; no terminal aparece como concluída |
| Um bot sem login pausa na primeira rotina que falha, e um que bateu no limite de uso do plano espera a renovação | sim | o limite, sim; o login, no chat | o login, no chat, não verificado; o limite só conta como falha | o login, no chat, não verificado; o limite só conta como falha | o login, no chat, não verificado; o limite só conta como falha | o login, no chat, não verificado; o limite só conta como falha | o login, no chat, não verificado; o limite só conta como falha | o login, no chat, não verificado; o limite só conta como falha |
| As rotinas de um bot pausam até a meia-noite quando ele gasta o limite diário que você definiu | em tokens; em um chat com o custo visível, em dólares | em tokens | em dólares, com o custo visível | em dólares, com o custo visível | em tokens | em dólares, com o custo visível | não, só um número de execuções | não, só um número de execuções |
| Escolher o agente, o modelo e o esforço em que um bot roda, e um modelo e um esforço para cada rotina dele | sim | sim | sim | só o modelo | sim | não, roda no padrão dele | só o modelo; o esforço vem no nome do modelo | sim |
| Trocar o modelo ou o esforço de um bot sem perder a conversa dele; um bot no terminal é recusado | sim | sim; o modelo ou o esforço vale a partir da sua próxima mensagem | sim | só o modelo | sim | não, roda no padrão dele | não verificado | sim, sem esforço, e o modelo só entre um turno e outro |
| Servidores MCP da biblioteca do lich ligados só para um bot (aba Bot › ⚙), no chat, nas cadeiras de canal e nas sessões de rotina dele | sim | sim | só no chat | sim | só no chat | sim, exceto no Windows | só no chat | sim |
| Chaves de git de um bot (aba Bot › ⚙): push de branches, push de tags e merge de pull requests desligados para ele são recusados no chat, nas cadeiras de canal, nas sessões de rotina e nas sessões que os agentes dele abrem | sim | sim | sim | sim | sim | sim | num terminal, onde o Claude Code tem o lich-plugin | sim |
| Num canal, um membro que não posta nada tem a mensagem final dele postada lá, a não ser que termine com [[quiet]] | sim | sim | sim | sim | sim | a partir do Crush 0.99.0; antes, ele posta com channel_post e é chamado no máximo uma vez a cada 10 minutos | no chat; no terminal ele posta com channel_post | sim |
| Num canal, um membro trabalhando mostra o passo em que está e as sessões que abriu | sim | sim | sim | sim | sim | a partir do Crush 0.99.0 | o passo; as sessões que abriu só no terminal | sim |
| Num canal, um membro, ou uma sessão que ele abriu, esperando por você aparece: um ponto âmbar no rosto do membro e Aguardando você no Trabalho | sim | sim | no chat | sim | no chat | a partir do Crush 0.99.0 | no chat | no chat |
| O sino diz o que uma sessão em espera pede; um bot que espera por você desde uma mensagem mostra a primeira linha dela, em todos os agentes | sim | no chat; no terminal, o nome da ferramenta | no chat | no chat; no terminal, o nome da ferramenta | no chat | no chat; no terminal, o nome da ferramenta, a partir do Crush 0.99.0 | no chat | no chat |
| Num canal, os arquivos que o turno de um membro mudou ficam embaixo da última mensagem dele, cada um com o diff | no chat | no chat | no chat | no chat | no chat | no chat | no chat | no chat |
| Num canal, você responde ali a permissão, a pergunta ou o plano de um membro, e para o turno dele pelo card; no terminal, a linha de espera abre a sessão | no chat | no chat | no chat | no chat | no chat | no chat | no chat | no chat |
| Num canal, um membro que só lê fica fora da conversa, só no rosto dele no trilho, até fazer outra coisa | sim | não, entra na primeira leitura: o Codex lê pelo shell | sim no terminal; no chat, não verificado | sim no terminal; no chat, não verificado | sim no terminal; no chat, não verificado | no chat; no terminal a partir do Crush 0.99.0, entra na primeira leitura de arquivo | sim no terminal; no chat, não verificado | sim no terminal; no chat, não verificado |
| Num canal, uma imagem que você anexa chega a cada membro que ela acorda como imagem onde o chat dele aceita uma, e como o caminho dela nos outros casos | sim no chat; no terminal, o caminho | enviada como imagem no chat; no terminal, o caminho | enviada como imagem no chat; no terminal, o caminho | enviada como imagem no chat; no terminal, o caminho | enviada como imagem no chat; no terminal, o caminho | enviada como imagem no chat; no terminal, o caminho | não verificado no chat; no terminal, o caminho | enviada como imagem no chat; no terminal, o caminho |
| Num canal, um membro cuja conversa ali chega a 120 mil tokens de contexto começa a próxima resposta numa nova, com as notas dele e as últimas 20 mensagens | sim | sim | não, só depois de 30 minutos parado | não, só depois de 30 minutos parado | não, só depois de 30 minutos parado | não, só depois de 30 minutos parado | não, só depois de 30 minutos parado | sim |
| Num canal, um modelo pequeno escolhe quais membros sua mensagem acorda, além do que você marca | sim | não, todos respondem | não, todos respondem | não, todos respondem | não, todos respondem | não, todos respondem | não, todos respondem | não, todos respondem |
| Uma tarefa espera os comandos e subagentes que o agente deixou rodando em segundo plano, em vez de voltar com uma resposta pela metade | no chat; no terminal a partir da próxima versão do lich-plugin | não | não | não | no terminal | não | comandos em segundo plano, no chat | não |
| Se redesenha com o novo visual quando você troca o lich entre tema claro e escuro | sim | não | não | sim | sim | não | sim | não |
| Sino quando o agente depende de você para continuar | sim | sim | sim | sim | não | a partir do Crush 0.99.0 | não | não |
| Ctrl+Shift+I pula para a próxima sessão esperando por você | sim | sim | sim | sim | não | a partir do Crush 0.99.0 | não | não |
| Um programa no terminal do agente pode definir o card (OSC 7501) enquanto o agente roda | não | não | não | não | não | antes do Crush 0.99.0 | não | não |
| De volta a um shell sem marcas de prompt depois de sair do agente, um programa pode definir o card de novo | sim | não | não | não | não | sim | sim | não |
| A bandeja lista as sessões esperando por você e as que estão trabalhando, e o ícone ganha um ponto | sim | sim | sim | sim | só as que trabalham | a partir do Crush 0.99.0 | só as que trabalham | só as que trabalham |
| O card avisa quando a conversa está sendo compactada | no chat | no chat | no chat: só um /compact que você digita | no chat: só um /compact ou /summarize que você digita | no chat: só um /compact que você digita | no chat | não verificado | no chat |
| No chat, uma chamada a uma ferramenta do lich diz o que fez com ícone próprio, e a sessão que ela alcançou fica a um clique | sim | sim | não | não | não | não | não | não |
| Filtro da barra lateral por estado: Aguardando, Rodando, Não lidas | sim | sim | sim | sim | sem Aguardando | a partir do Crush 0.99.0; nas versões anteriores, sempre Ociosas | sem Aguardando | sem Aguardando |
| Rodado pelo seu agente dentro de outra sessão (`claude -p`, `cursor-agent -p`), não aparece no card dessa sessão | sim | sim | sim | sim | sim | sim | sim | não |
| Além das ferramentas para falar com as suas outras sessões, o agente é avisado de quando usá-las (passar trabalho para uma sessão na própria worktree) | sim | sim, a não ser que o seu `config.toml` defina `developer_instructions` | sim | sim | sim | sim | não medido | sim |
| Impede a máquina de suspender por inatividade enquanto um turno roda | sim | sim | sim | sim | sim | a partir do Crush 0.99.0 | sim | sim |
| Sessões trocando mensagens sem trabalho entre elas, duas ou num ciclo de várias, são paradas | sim | sim | sim | sim | sim | a partir do Crush 0.99.0 | sim | sim |
| **Último turno** em Mudanças, com o resumo do agente | sim | sim | sim | sim | sim | não | sim | sim |
| O sino e a dica da barra lateral mostram o começo da última mensagem do agente quando um turno termina | sim | sim | sim | sim | sim | em um chat; no terminal, a partir do Crush 0.99.0 enquanto o processo dele está rodando | só em um chat | sim |
| Buscar na conversa pela paleta | sim | sim | sim | sim | sim | sim | não | sim |
| Retomar, pela aba Histórico da paleta, uma conversa iniciada fora do lich | sim | sim | sim | sim | sim | Linux; macOS e Windows sem teste | sim | sim; não uma iniciada no motor V3 do Kiro |
| Um paste longo pode entrar como texto editável em vez de um placeholder recolhido (Configurações › Provedores, desligado por padrão) | sim | não | não | sim | não medido | não, vira o anexo `paste_N.txt` | não | sim |
| Fazer fork de uma conversa para uma nova worktree, ou no mesmo checkout | sim | sim | sim | sim | não | não | não | não |
| Um agente faz fork da própria conversa (`lich open --fork`); numa worktree nova ele começa no último commit, sem as mudanças não commitadas | sim | sim | sim | sim | não | não | não | não |
| Um fork fica pendurado na sessão de origem, na árvore da barra lateral | sim | sim | sim | sim | não | não | não | não |
| Aviso quando você retoma, pelo app do próprio agente, uma conversa que já está aberta em outro card | sim | no seu próximo prompt | no seu próximo prompt, sem teste | não | sim | no seu próximo prompt a partir do Crush 0.99.0; nas versões anteriores, na próxima chamada de tool | não | sim |
| Avisado quando edita um arquivo que outra sessão editou minutos antes, e qual sessão foi | sim | sim | sim | sim | sim | a partir do Crush 0.99 | sim | com a sua próxima mensagem |
| Avisado, na próxima edição ou comando, quando um pull request mergeado a partir do checkout de outra sessão conflita com o trabalho dele | sim | sim | sim | sim | sim | a partir do Crush 0.99 | no terminal | com a sua próxima mensagem |
| Abrir uma sessão com o esforço de raciocínio escolhido | sim | sim | sim | não | sim | não | no nome do modelo | sim |
| Abrir uma sessão com ultracode ligado | sim | não | não | não | não | não | não | não |
| Várias contas lado a lado como perfis, cada uma com login completo próprio, e uma sessão que muda de conta continua no mesmo card (Configurações › Provedores) | sim, com plugins, modelo e esforço padrão próprios em cada perfil e as demais configurações do Pessoal compartilhadas por todos | sim, com plugins, modelo e esforço padrão próprios em cada perfil e as demais configurações do Pessoal compartilhadas por todos | sim, com login feito num card de terminal, e plugins, hooks, skills e servidores MCP em `~/.gemini/config` compartilhados por todos os perfis | sim, com login feito num card de terminal; a sessão não muda de perfil, porque as conversas ficam no mesmo banco que guarda o login; o último modelo escolhido vira o padrão de todos os perfis | sim, com login feito num card de terminal, modelos padrão próprios em cada perfil e as demais configurações compartilhadas por todos os perfis | não medido | Linux e Windows (no macOS o login fica no Keychain), com login feito num card de terminal e `mcp.json`, hooks e skills compartilhados por todos os perfis | só Linux (o macOS guarda o login no Keychain, e no Windows nada consegue mudá-lo de lugar), com login feito num card de terminal e as conversas e o modelo padrão compartilhados por todos os perfis |
| Uma pasta que você marcou como confiável na conta principal abre sem a pergunta "trust this folder?" em todos os outros perfis | sim | sim | sim | não pergunta nada | não pergunta nada | não medido | sim | não pergunta nada |
| Uma sessão na sandbox abre sem a pergunta "trust this folder?" | sim | sim | sim | não pergunta nada | não pergunta nada | sim, e não pede mais para inicializar o projeto | sim | não pergunta nada |
| Uma worktree de uma pasta confiável abre sem a pergunta "trust this folder?" | sim | sim | sim | não pergunta nada | não pergunta nada | sim, e não pede mais para inicializar o projeto | sim | não pergunta nada |
| Controlar uma sessão em chat por `lich control` ou por um agente: prompt, parar, modelo, esforço, compactar, conversa nova, slash command; uma sessão no terminal é recusada | sim | sim; o modelo ou o esforço vale a partir da sua próxima mensagem | sim | sim | sim | sim, menos compactar | não verificado | sim, sem esforço, e o modelo só entre um turno e outro |
| Um subagente iniciado pelo agente roda como sessão do lich com card próprio, no checkout da sessão que pediu, entrega o relatório completo e fecha ao terminar; os subagentes dele também ganham card, um nível abaixo | sim | sim | sim | sim | sim | sim | no terminal; o chat dele não roda hooks | sim |
| Um card de subagente começa com o lich e as instruções do projeto, e só leva o que você escolher em Settings › Subagents | servidores MCP, plugins e memória; seus hooks sempre vêm | não, o card leva tudo | não, o card leva tudo | servidores MCP e a configuração do Claude Code; os plugins sempre vêm | extensões, skills e regras; os servidores MCP sempre vêm | não, o card leva tudo | não, o card leva tudo | não, o card leva tudo |
| As cadeiras de canal e as sessões de rotina de um bot começam com os servidores MCP do lich e do bot, sem a sua configuração nem a sua memória | sim; seus hooks sempre vêm | servidores MCP e memórias; os plugins sempre vêm | não, levam tudo | servidores MCP e a configuração do Claude Code; os plugins sempre vêm | extensões, skills e regras; os servidores MCP sempre vêm | não, levam tudo | não, levam tudo | não, levam tudo |
| Contexto, custo e uso do plano medidos pela própria CLI | no chat; no terminal, só a janela de contexto, a partir do Claude Code 2.1.345 | contexto | contexto e custo; no terminal, o percentual que o próprio Antigravity mostra e o limite em que ele compacta, a partir da 1.5.30 | não | não | não | não | contexto |
| Delegar em privado a partir de um subagente ou etapa de workflow | sim | sim | sim | sim | sim | sim | sim | sim |
| Uma sessão retomada mantém o modelo e o esforço que estava usando | só o modelo | sim | não | modelo | sim | no chat | modelo | modelo; esforço sem teste |
| Um resultado continua esperando por você mesmo se você interromper a espera | sim | sim | sim | sim | não | sim | sim | sim |
| Uma tarefa passada para outra sessão volta como "sem resposta" assim que aquele agente encerra o turno sem responder | sim | sim | sim | sim | sim | não, espera o prazo | sim | sim |
| Tarefas na fila de uma sessão ocupada voltam cada uma com a própria resposta | sim; no terminal, duas lidas no mesmo turno podem voltar como "sem resposta" até ele responder cada uma | sim no chat; terminal não verificado | sim no chat; terminal não verificado | sim no chat; terminal não verificado | sim no chat; terminal não verificado | sim no chat; terminal não verificado | sim no chat; no terminal, uma na fila atrás de outra mensagem pode voltar como "sem resposta" antes da hora | sim no chat; terminal não verificado |
| As mensagens do próprio lich para o agente (tarefas delegadas, resultados prontos, avisos) no idioma de prompt que você escolher | sim | sim | sim | sim | sim | sim | sim | sim |
| Instruído na criação, no idioma de prompt, a distribuir o trabalho em sessões do lich em vez de subagentes ocultos | sim | não | não | não | sim | não | não | não |
| O card da sessão abre um navegador que o agente dirige, ao lado do terminal da sessão | sim | sim | sim | sim | sim | sim | sim | sim |
| Uma página que o agente faz para te mostrar (um relatório, um diagrama, um mockup) abre nesse navegador a partir de uma pasta própria da sessão, fora do checkout, mantida enquanto a sessão existir | sim, mas o Claude Code ainda pode publicá-la no claude.ai com a própria ferramenta Artifact | sim | sim | sim | sim | sim | sim | sim |
| Uma skill para escrever uma extensão do lich, que só roda quando você chama (`/lich:extension`) | sim | sim, como `$lich:extension` | sim, mas o agente a vê em todo turno: o Antigravity não consegue deixar uma skill só para uso manual | sim, como `/lich-extension` (opencode 1) ou pelo `/skills` (opencode 2) | sim, como `/skill:lich-extension` | sim, pela paleta de comandos | sim, mas o agente a vê em todo turno: o Cursor mostra ao agente toda skill de um plugin | não: o Kiro não consegue tirar uma skill do contexto do agente |
| A sessão pode aparecer como chat em vez do terminal, alternando entre os dois na mesma conversa | sim | sim | sim | sim | sim | a partir do Crush 1.2.0 | não verificado | sim |
| Uma sessão nova abre como chat, ou no terminal quando Configurações › Provedores pede | sim | sim | sim | sim | sim | a partir do Crush 1.2.0; antes, sempre no terminal | não verificado | sim |
| Um projeto sem sessão mostra a caixa de mensagem, e enviar a primeira abre a sessão | sim | sim | sim | sim | sim | a partir do Crush 1.2.0; antes, um botão Nova sessão | não verificado | sim |
| Uma sessão em chat recebe as tarefas e os avisos que outras sessões mandam | sim | sim; responder com as ferramentas do lich pelo chat não verificado | sim; responder com as ferramentas do lich pelo chat não verificado | sim; responder com as ferramentas do lich pelo chat não verificado | sim; responder com as ferramentas do lich pelo chat não verificado | sim | não verificado | sim; responder com as ferramentas do lich pelo chat não verificado |
| Um chat cujo turno espera respostas de outras sessões mostra quais, com Parar | sim | não verificado | não verificado | não verificado | não verificado | não verificado | não verificado | não verificado |
| No chat, escolher o modelo, o esforço e o modo que o agente oferece | sim, inclusive um modo que roda toda ferramenta sem perguntar | sim, inclusive um modo que roda todas as ferramentas sem perguntar; a mudança vale a partir da sua próxima mensagem | sim | sim | sim | sim | não verificado | modelo e modo, sem esforço |
| Settings › Providers define o modelo e o esforço com que um chat novo começa, para cada perfil e cada projeto, entre o que o último chat do agente ofereceu; um terminal segue a configuração do próprio agente | sim | sim | sim | sim | sim | sim | não verificado | só o modelo |
| No chat, um turno que o agente recusa por falta de login oferece Log in sobre o campo de mensagem, para o perfil da sessão na máquina dela | sim | sim | não verificado | não verificado | não verificado | não | não verificado | não verificado |
| Num chat reaberto depois de reiniciar o lich, cada mensagem sua mostra a hora em que você a enviou | sim | sim: a hora em que o turno começou | não: aparece com a hora da reinicialização | não: aparece com a hora da reinicialização | não: aparece com a hora da reinicialização | não: aparece com a hora da reinicialização | não: aparece com a hora da reinicialização | não: aparece com a hora da reinicialização |
| No chat, uma permissão que o agente marca para nenhuma tecla solta aprovar sugere Negar e não aceita tecla de número | sim | não: ele nunca marca | não: ele nunca marca | não: ele nunca marca | não: ele nunca marca | não: ele nunca marca | não: ele nunca marca | não: ele nunca marca |
| No chat, as perguntas do agente chegam num cartão que você responde com clique ou tecla | sim | não verificado | sim | sim no opencode 1; opencode 2 não verificado | sim | sim | não verificado | não: o Kiro pergunta em texto |
| No chat, um plano que o agente pede para começar chega num cartão com o plano, para começar aceitando todas as edições ou aprovando cada uma, ou continuar planejando dizendo o que mudar | sim; as opções do terminal de limpar o contexto, ignorar permissões, modo auto e Ultraplan não aparecem | não: o chat não tem modo plano | não verificado | não verificado; o opencode pergunta com a própria pergunta, que chega como cartão de pergunta | não verificado | não | não verificado | não verificado |
| No chat, digitar / no começo de uma linha lista os comandos e as skills do agente para completar | sim, com as skills marcadas | só skills, digitadas como `$nome` | sim | sim | sim | sim | não verificado | sim |
| No chat, digitar @ no começo de uma palavra lista os arquivos e as pastas do projeto, para pôr um caminho na mensagem | sim; o Claude Code lê o arquivo sozinho | sim; o caminho vai como texto e o agente abre com as próprias ferramentas | sim; o caminho vai como texto, o que o agente faz com ele não verificado | sim; o caminho vai como texto, o que o agente faz com ele não verificado | sim; o caminho vai como texto, o que o agente faz com ele não verificado | sim; o caminho vai como texto, o que o agente faz com ele não verificado | não verificado | sim; o caminho vai como texto, o que o agente faz com ele não verificado |
| No chat, uma linha que começa com ! roda como comando de shell no projeto, sem o agente e sem pedir permissão | sim; o agente recebe a saída e responde, como no ! do próprio Claude Code | sim; o agente vê junto com a sua próxima mensagem, e o chat não mostra depois de reiniciar | não: a linha vai para o agente como foi digitada | sim no opencode 1, e o agente vê; o opencode 2 manda a linha como foi digitada | não: a linha vai para o agente como foi digitada | não: a linha vai para o agente como foi digitada | não: a linha vai para o agente como foi digitada | não: a linha vai para o agente como foi digitada |
| No chat, uma compactação aparece enquanto roda e deixa uma linha com os tokens de antes e de depois | sim | sim | só um /compact que você digita | só um /compact ou /summarize que você digita | só um /compact que você digita | as que ele faz sozinho, não um /compact que você digita | não verificado | sim, sem a contagem de tokens |
| No chat, Shift+Tab passa para o próximo modo que o agente oferece, nunca para um que roda toda ferramenta sem perguntar | sim, na ordem do próprio Claude Code | sim | sim | sim | sim | sim | não verificado | sim |
| No chat, /mcp lista os servidores MCP do agente com as ferramentas de cada um, para desligar ou ligar, reconectar ou fazer login, e /skills lista as skills para ligar ou desligar | sim; uma skill que você desliga fica gravada no `.claude/settings.local.json` do checkout | sim; num perfil que não é o da sua conta principal, a mudança se desfaz na próxima vez que uma sessão abre nele | não | não | não | não | não | não |
| No chat, /plugin lista os plugins do agente para instalar, atualizar, desligar ou desinstalar, e os marketplaces para adicionar, atualizar ou remover | sim; uma atualização vale quando o chat reinicia | sim; instala só para você, a partir dos marketplaces da sua máquina, e não atualiza plugin | não | não | não | não | não | não |
| O plugin do lich roda em toda sessão que o lich abre, mesmo desligado ou removido na config do próprio agente | sim | volta a ser ligado quando cada sessão abre; uma sessão já aberta recebe na próxima conversa | volta a ser ligado quando cada sessão abre | sim | sim | não tem como desligar; se as linhas dele saírem do crushrc, o lich escreve de novo | sim | não tem como desligar; se o agente do lich for apagado, o lich escreve de novo |
| Skills e servidores MCP da biblioteca do lich (Configurações › Skills, Servidores MCP), ligados ou desligados por provedor e por perfil | sim, por sessão | skills gravadas na pasta de skills dele, uma chave para todos os perfis; servidores MCP por sessão | skills gravadas na pasta de skills dele; servidores MCP ainda não | sim, por sessão | skills por sessão; servidores MCP gravados no mcp.json dele, uma chave para todos os perfis | skills por sessão, exceto no Windows; servidores MCP ainda não | skills por sessão; servidores MCP gravados no ~/.cursor/mcp.json, uma chave para todos os perfis | skills gravadas na pasta de skills dele, uma chave para todos os perfis; servidores MCP ainda não |
| Uma skill ou servidor MCP instalado no provedor aparece nas Configurações para mover para a biblioteca do lich, desligado onde estava, nunca apagado | sim; os servidores MCP pela própria CLI, exceto um que envia cabeçalhos próprios | sim; os servidores MCP pela própria CLI, exceto um que envia cabeçalhos próprios | sim | sim | sim | sim | sim | sim |
| Os servidores MCP do próprio projeto aparecem em Configurações › Servidores MCP desse projeto, nunca movidos | sim, .mcp.json e o escopo local | sim, .codex/config.toml | não | sim, opencode.json | não, ainda não lidos | sim, crush.json | sim, .cursor/mcp.json | sim, .kiro/settings/mcp.json |
| Configurações › Plugins lista os plugins que o provedor carrega e liga ou desliga cada um | sim, por perfil; num projeto, gravado em .claude/settings.local.json | sim, por perfil | sim | listados, sem chave: o opencode só desliga um removendo-o | sim, uma chave para todos os perfis | não: não aceita plugins | carrega os do Claude Code, que aparecem lá | não: não aceita plugins |
| No chat, /permissions lista as regras de permitir, perguntar e negar do agente e as pastas em que ele pode trabalhar, para adicionar uma regra a um arquivo de configuração ou remover uma | sim; as pastas aparecem, mas não se adicionam nem removem | lista os modos para escolher um, já que o Codex não tem regras | não | não | não | não | não | não |
| No chat, /hooks lista os hooks do agente por evento | sim; só para ler, como no /hooks dele | sim; para confiar num hook, ou desligar e ligar | não | não | não | não | não | não |
| No chat, /memory lista os arquivos de instruções que o agente carrega e as memórias que ele salvou, para abrir e editar, e liga ou desliga a memória automática; /agents lista os subagentes, para abrir o arquivo de um ou adicionar outro | sim | sim; /memory lista os AGENTS.md que a conversa carregou e /agents os papéis que o seu `config.toml` declara, sem os nativos e sem como adicionar um | não | não | não | não | não | não |
| No chat, a chamada de ferramenta aparece assim que começa, com o tempo correndo, e guarda quanto durou | sim | sim; uma conversa relida não mostra tempos | não verificado | não verificado | não verificado | sim | não verificado | não verificado |
| No chat, a mensagem escrita enquanto o agente trabalha espera numa fila que entra no turno quando o agente começa a próxima ferramenta, ou quando o turno termina, ou é forçada dentro do turno em andamento | sim | sim | na fila; forçar para o turno e manda depois | na fila; forçar para o turno e manda depois | na fila; forçar para o turno e manda depois | na fila; forçar para o turno e manda depois | não verificado | na fila; forçar para o turno e manda depois |
| No chat, a lista de tarefas do agente fica sobre a caixa de mensagem enquanto falta alguma tarefa | sim; um `CLAUDE_CODE_ENABLE_TODO_TOOLS` que você exporta é mantido, e com 0 a lista some nos modelos Claude 5 | sim; uma conversa retomada mostra a lista quando o agente a atualiza | não verificado | não verificado | sim | não verificado | não verificado | não verificado |
| No chat, cada comando que o agente deixou rodando em segundo plano tem uma linha acima da caixa de mensagem; abra para ler a saída e parar um | sim; eles param com o processo do chat, ao trocar para TUI, no /new ou ao passar para o modo YOLO | não | não | não | não | não | não | não |
| No chat, Ctrl+B manda para segundo plano um comando que o agente está esperando, que segue rodando enquanto o agente continua | sim; a linha que mostra o agente trabalhando avisa quando dá | não | não | não | não | não | não | não |
| No chat, um workflow que o agente deixou rodando fica sobre a caixa de mensagem, com quantos agentes já terminaram e quais estão rodando, e abre para mostrar cada agente | sim; só para acompanhar, e ele termina junto com o processo do chat | não | não | não | não | não | não | não |
| No chat, a imagem que você anexa chega ao agente como imagem, e qualquer outro arquivo como o caminho dele na mensagem | sim | vai como imagem; não verificado se o agente a vê | vai como imagem; não verificado se o agente a vê | vai como imagem; não verificado se o agente a vê | vai como imagem; não verificado se o agente a vê | sim, em um modelo que aceita imagens; a enviada sem texto vai como o caminho | não verificado | vai como imagem; não verificado se o agente a vê |
| No chat, quando um turno que você começou termina, a caixa de mensagem vazia sugere o que você escreveria em seguida, e Tab põe a sugestão na caixa | sim | sim; o lich pergunta ao mesmo modelo com esforço baixo, o que gasta um pouco do seu plano | não | não | não | não | não | não |
| No chat, quando sua primeira mensagem é respondida, a sessão ganha nome a partir dela, com uma chamada ao mesmo agente com esforço baixo, o que gasta um pouco do seu plano | sim | sim; não verificado em conta real | não: deixaria uma conversa no histórico dele | sim; só opencode 1, e a sessão descartável é apagada | sim; não verificado em conta real | não: o próprio Crush dá o nome | não: deixaria um chat no histórico e mudaria seu modelo padrão | não: deixaria uma conversa no histórico dele |
| No chat, uma linha acima da caixa de mensagem conta os subagentes que o agente roda dentro dele e os lista | sim | não | não | sim | sim | sim | sim | sim |
| No chat, o menu de modos diz o que cada modo faz naquele agente | sim | sim | o modo padrão; os outros só quando o agente os descreve | Plan; os outros com as palavras do agente, se houver | o modo padrão; os outros com as palavras do agente, se houver | só quando o agente os descreve | só quando o agente os descreve | só quando o agente os descreve |
| Uma mensagem que você para antes de o agente responder volta para a caixa de mensagem e sai do chat | sim | sim | até o chat ser aberto de novo | até o chat ser aberto de novo | até o chat ser aberto de novo | até o chat ser aberto de novo | não verificado | até o chat ser aberto de novo |

</details>

Toda lacuna é proposital, e o [`docs/ceilings.md`](docs/ceilings.md) diz o que
foi medido em cada uma.

## Configuração

- **Provedores.** Em Configurações › Provedores você define o binário de cada
  agente e o padrão de todos os projetos; um projeto pode sobrescrevê-lo. Sem
  caminho definido, o lich roda o primeiro binário do `PATH` do seu shell de
  login, e o `lich doctor` avisa quando há mais de uma versão.
- **Chat.** Em Configurações › Chat você define até que largura um chat cresce e
  as palavras que ele mostra enquanto o agente trabalha.
- **Editor.** Um arquivo cujo language server está no seu `PATH` já o usa, sem
  nada para configurar. Configurações › Editor liga o modo Vim (Neovim 0.10 ou
  mais novo) e os números de linha relativos.
- **Rodapé.** Em Configurações › Aparência, arraste os itens para escolher o que
  ele mostra. O custo começa oculto, porque só faz sentido se você paga por
  token.
- **Worktrees.** Um arquivo `.worktreeinclude` no projeto escolhe quais arquivos
  ignorados pelo git vão para cada worktree nova.
- **Hooks de sessão.** Instale o [plugin do lich](https://github.com/lichdotdev/lich-plugin)
  pelas Configurações e a sessão dá nome ao card e atualiza o git assim
  que grava um arquivo.
- **Scripts.** O [docs/stability.md](docs/stability.md) diz quais partes do lich
  são seguras para usar em scripts.

## Privacidade e atualizações

Tudo roda na sua máquina: sem conta, sem login, sem telemetria. O lich só acessa
a rede para:

- **Atualizações**: verificação de versão no GitHub Releases ao iniciar e a
  cada hora, e a lista de releases do plugin do lich ao iniciar.
- **Uso do plano**: o endpoint de uso de cada provedor (Anthropic, OpenAI,
  Cursor, OpenCode Go), com o login que o agente já usa, no máximo a cada cinco
  minutos. O plano do Antigravity é lido do próprio `agy`.
- **Preços**: a tabela pública de preços do LiteLLM no GitHub, uma vez, quando
  a tabela embutida não conhece o modelo.

O instalador do Windows se atualiza sozinho; Homebrew, Scoop, AUR e os pacotes
Linux atualizam pelo gerenciador de pacotes, e o lich mostra o comando.
Algo quebrou? O `lich doctor` confere a sua instalação e o `lich rage` junta um
bug report num único arquivo, sem enviar nada. Configurações › Ajuda mostra o
que vai no log (caminhos, nomes de projeto e de branch, seu login do gh, nunca
um token de sessão) antes de você anexá-lo. Bugs e pedidos vão nas
[Issues](https://github.com/lichdotdev/lich/issues); o que mudou em cada versão
está no [CHANGELOG.md](CHANGELOG.md).

## Compilar a partir do código-fonte

O lich são dois binários: o `lich`, um backend estático em Go puro, e o
`lich-native`, a janela, compilada com cgo a partir de `native/`. Você precisa
de **Go 1.27.0+** e do **[Task](https://taskfile.dev)**; a janela pede também um
toolchain C, os pacotes de sistema do Gio, a `libturbojpeg` do libjpeg-turbo no Linux e
uma `libghostty-vt` compilada a
partir do commit em `native/GHOSTTY_COMMIT`. O [`native/slice.sh`](native/slice.sh)
explica como, e o [`docs/native-window.md`](docs/native-window.md) descreve a
janela.

```bash
task build          # binário do backend -> bin/lich
task build:native   # janela -> bin/lich-native
task run            # compila + roda
task test           # suítes Go
task package        # .deb + .rpm + Arch .pkg.tar.zst em bin/ (precisa do nfpm)
```

Adicionar outro agente mexe em uma dúzia de arquivos de dois repositórios, e o
mapa está em [`docs/adding-a-provider.md`](docs/adding-a-provider.md).

## Patrocinadores

O lich é escrito e mantido por uma pessoa só. O patrocínio paga o tempo
investido nele e mantém o projeto independente: o app não tem plano pago e não
vai ter.

[**Patrocine o lich**](https://github.com/sponsors/omartelo)

<!-- sponsor-names: monthly sponsors go here -->

### Apoiadores

<!-- backers: one-time supporters go here -->

Ainda ninguém.

## Licença

[AGPL-3.0-only](LICENSE) © 2026 omartelo

O lich é software livre: você pode usar, estudar, modificar e redistribuir o
lich nos termos da GNU Affero General Public License v3. Qualquer derivado
distribuído ou disponibilizado pela rede precisa ser publicado sob a mesma
licença. As versões até a v0.9.0, inclusive, continuam sob licença MIT.
