## [0.94.0] - 2026-11-28

> [!NOTE]
> **Se os seus agentes abrem cards de subagente, um card agora começa sem os seus servidores MCP, plugins e memória.** Religue o que um card precisa em Configurações › Subagentes.

### Added

- **Um chat avisa na caixa de mensagem quando o limite de uso do seu plano está perto.** A partir de 80%, uma nota diz quanto do limite foi usado e quando ele é redefinido, e Uso do plano abre o uso da sua conta; no limite, ela oferece continuar em outro perfil que ainda tenha cota. Não no oh-my-pi, no Crush ou no Kiro CLI, e no opencode só com OpenCode Go.
- **Escolha o que um card de subagente leva, ou mantenha os subagentes de um provedor dentro da sessão.** Configurações › Subagentes lista os seus agentes: desligue os cards de um, ou abra-o e escolha os servidores MCP, plugins e memória que um card também carrega além das instruções do lich e do projeto. Não no Codex, Crush, Cursor CLI, Kiro CLI ou Antigravity, cujos cards levam tudo.
- **Um agente que entrega uma tarefa a uma sessão com um contexto muito grande é avisado de que uma sessão nova faria isso por menos.** A tarefa é entregue mesmo assim; passando de 200k tokens de contexto, o resultado que o seu agente lê ganha uma linha dizendo isso. Não no Antigravity, opencode, oh-my-pi, Crush ou Cursor CLI.
- **Uma chamada a uma das ferramentas do próprio lich em um chat diz o que ela fez, com um ícone próprio, e leva à sessão que ela alcançou.** "Enviou para", "Fechou" ou "Reiniciou" abre a linha, e um clique na pílula da sessão abre o card dela. Não no Antigravity, opencode, oh-my-pi, Cursor CLI ou Kiro CLI.
- **O seu agente pode compactar a própria conversa, começar outra sessão em uma nova, ou fazer fork de si mesmo.** Peça a ele: `control_session` aceita compact e new, e `open_session` aceita fork. O fork precisa de Claude Code, Codex ou opencode.
- **Feche várias sessões de uma vez: as de uma pasta, as filhas de uma sessão, ou as que você escolher com Ctrl+clique.** Fechar todas as sessões está no menu de uma pasta, Fechar as sessões filhas no de uma sessão mãe, e Ctrl+clique (Cmd+clique no macOS) nos cards os seleciona para um único Fechar todas as sessões com o botão direito.
- **Guarde as suas skills e servidores MCP no lich, e escolha qual agente e qual perfil recebe cada um.** Configurações › Skills e Servidores MCP listam o que os seus agentes têm instalado, para trazer com um clique, depois as chaves de cada item, e no escopo de um projeto Servidores MCP também mostra os que o projeto declara; Plugins lista os do próprio lich e todos os plugins que os seus agentes carregam, cada um com a sua chave. Os servidores MCP ainda não chegam ao Antigravity, Crush ou Kiro CLI.
- **Numere as linhas do editor a partir da linha do cursor, como o relativenumber do Vim.** Ative em Configurações › Editor › Números de linha relativos; a linha do cursor mantém o próprio número.
- **Veja o diff de um commit, ou de uma sequência de commits, de um pull request.** Em Pulls, o chip sobre Arquivos os escolhe, Shift+clique estende a escolha, e Ver alterações em uma linha de Commits abre aquele commit; comentários e Visto ficam desligados enquanto uma escolha é exibida. No GitLab, só os commits que o seu clone tem.
- **Vincule um pull request a uma sessão à mão, e desvincule um que não pertence a ela.** Escolha Vincular pull request… no menu da sessão e digite #N ou a URL do pull request; ele aparece com um glifo de link onde quer que o pull request da sessão apareça, e Desvincular pull request o esconde, inclusive o da própria branch.
- **Ligue e desligue o Selecionar e o Desenhar do navegador pelo teclado.** Ctrl+Shift+X é Selecionar e Ctrl+Shift+D é Desenhar (Cmd no macOS) enquanto a página tem o foco; cada botão mostra as suas teclas.
- **O editor mostra os erros, completions, documentação e definições do seu language server.** Um arquivo cujo servidor está no seu PATH o recebe, com os erros e avisos contados no cabeçalho do editor; Ctrl+clique vai até uma definição. Um servidor ausente mostra Instalar no cabeçalho quando o lich sabe como instalá-lo.
- **O editor fecha parênteses, colchetes e aspas enquanto você digita, e Tab indenta.** Enter depois de `{` indenta a nova linha e um `}` digitado primeiro em uma linha recua um nível, nas tabs ou espaços do próprio arquivo. Com o Vim ligado, o Neovim continua fazendo isso do jeito dele.
- **Com o Vim ligado, o editor sublinha os erros e avisos que os language servers e linters do seu Neovim relatam.** O cabeçalho também os conta, e clicar em uma contagem leva o cursor do Vim ao próximo.
- **Alt+arrastar no editor seleciona um retângulo**, com um cursor em cada linha.
- **Edite arquivos com as teclas do próprio Vim, executadas pelo seu Neovim e pela config dele.** Ative em Configurações › Editor › Modo Vim, que precisa do Neovim 0.10 ou mais novo e abre a sua config com Editar config. Um arquivo cujo language server está no seu PATH o recebe, com completion enquanto você digita, mesmo quando a sua config não inicia nenhum.
- **Digite /resume em um chat para escolher uma das conversas do projeto dele para retomar.** Ele abre o Histórico da paleta restrito àquele projeto, com as sessões que você fechou e as conversas iniciadas fora do lich; clique no nome do projeto sobre a lista para ver todos os projetos.
- **Uma mensagem que você escreve enquanto o agente trabalha chega a ele no mesmo turno, assim que ele inicia a próxima ferramenta.** Até lá ela espera sobre a caixa de mensagem, ainda sua para editar ou descartar. Antigravity, opencode, oh-my-pi, Cursor CLI e Kiro CLI continuam a recebê-la quando o turno termina.
- **Um arquivo que o agente edita ou escreve aparece no chat como uma linha própria, com o nome, a pasta e quantas linhas ele adicionou e removeu.** Clique na linha para ler o diff abaixo dela ou Ctrl+clique para abrir o arquivo, e arquivos editados um após o outro se juntam sob uma linha com o total, a um clique da Revisão. Um arquivo alterado por um comando de shell que o agente rodou aparece do mesmo jeito, logo depois do comando, em todos os agentes.
- **Um workflow que o Claude Code deixa rodando em um chat continua à vista, com cada um dos agentes dele.** Uma linha sobre a caixa de mensagem diz quantos dos agentes terminaram e quais estão rodando, mesmo depois que o turno que o iniciou acabou; clique nela para listá-los por fase e abra um para ver o modelo, o tempo e a última chamada.
- **Um chat dá nome à sessão depois que a sua primeira mensagem é respondida.** O card recebe um título curto tirado dessa mensagem, a não ser que você mesmo o tenha nomeado. Não oferecido para Antigravity, Cursor CLI ou Kiro CLI, e no opencode só no 1.
- **A tooltip de contexto mostra quantos tokens uma sessão releu do cache de prompt.** Uma conversa longa é relida a cada chamada, e a linha Leituras de cache é a soma disso, então uma sessão que está gastando o seu plano se destaca mesmo com a barra de contexto baixa. Só Claude Code.
- **Escolha o modelo e o esforço com que todo chat novo de um agente começa, para cada perfil e cada projeto.** Cada perfil em Configurações › Provedores tem os seus, então uma conta em um plano menor nunca começa no modelo de um plano maior, e um projeto pode mudá-los no próprio escopo; uma sessão no terminal mantém a configuração do próprio agente.
- **Um agente que edita um arquivo que outra sessão do lich editou minutos antes é avisado de qual sessão foi, em todos os agentes.** Ele fica sabendo o nome da sessão e como alcançá-la logo depois da edição; no Kiro CLI, com a sua próxima mensagem.
- **Configurações › Controle de versão instala, faz login e configura o git, a GitHub CLI e a GitLab CLI para você.** O Instalar de uma ferramenta ausente abre um terminal rodando o comando do seu gerenciador de pacotes, uma CLI sem conta oferece Entrar, e o git sem nome ou email para commits os pede ali mesmo na linha dele.
- **Quando um turno que você iniciou termina, a caixa de mensagem vazia do chat sugere o que você pode escrever em seguida.** Tab coloca a sugestão na caixa para editar ou enviar, e ela volta se você digitar e apagar. Não oferecido para Antigravity, opencode, oh-my-pi, Cursor CLI ou Kiro CLI.
- **Veja e faça merge de merge requests do GitLab em Pulls, no gitlab.com ou em um GitLab seu.** Faça login nele com a GitLab CLI (glab), e um checkout cujo remoto está lá ganha o selo da branch, a lista, o diff, os jobs do pipeline, merge, criação no GitLab e uma sessão sobre um merge request. Reviews e comentários continuam só no GitHub.
- **Explore e instale temas de um catálogo em Configurações › Aparência › Temas.** Cada tema é desenhado nas próprias cores antes de você instalar, Experimentar o veste na janela inteira até você mantê-lo ou desfazer, e a aba Instalados abre no tema em uso e troca, atualiza e remove os demais.
- **O card de uma sessão terminada na barra lateral mostra há quanto tempo o último turno dela acabou.** O tempo fica à direita da linha, como "3 m" ou "2 h", e para enquanto o agente volta a trabalhar.
- **Escreva as suas próprias palavras para a linha que um chat mostra enquanto o agente trabalha.** Configurações › Chat › Palavras do turno aceita uma por linha; Voltar ao padrão traz de volta as do seu idioma.
- **Escolha quanto um chat cresce em uma janela larga.** Configurações › Chat › Largura do chat o mantém Confortável, deixa-o Larga ou permite que ocupe o painel inteiro com Total.
- **Ctrl+1 a Ctrl+9 vão para uma aba, Ctrl+= e Ctrl+- ajustam o tamanho do texto do terminal, e F6 leva você de volta ao terminal.** Ctrl+9 é a última aba e Ctrl+0 redefine o texto; em uma página no navegador, os três dão zoom na página. No macOS, os dígitos e os tamanhos usam Command.
- **O lich abre em Boas-vindas, uma tela que instala os seus agentes, faz o seu login e escolhe com qual deles as novas sessões começam.** Cada agente é um livro na própria célula: Instalar roda o instalador do próprio fornecedor, Entrar abre o login dele, e um clique em um que está pronto o torna o padrão. Boas-vindas no menu a abre de novo.
- **Clique no perfil no rodapé da barra lateral para ver o que a conta dele gastou, e use ali uma redefinição de limite.** O painel mostra cada janela que o provedor informa como uma barra com a redefinição dela, diz "Acaba em 1d 9h" quando uma janela semanal está a caminho de se esgotar primeiro, e adiciona o gasto do Claude Code além do plano e as redefinições de limite dele, com um botão Usar que pergunta antes de gastar uma, e os créditos de redefinição do Codex, onde a conta os tem. Os perfis entre os quais você alterna ficam abaixo, e a tooltip de uso do plano no rodapé mostra os mesmos blocos.
- **Converse com um agente em um chat em vez do terminal dele.** A chave GUI | TUI, à direita da faixa sobre o terminal de uma sessão ou do cabeçalho de um painel dividido, move a conversa entre os dois, quando o agente está entre turnos. O chat mostra quem fala, um brilho e um relógio correndo sobre o que o agente está fazendo, as chamadas de ferramenta penduradas sob o turno delas desde o momento em que cada uma começa, com quanto tempo cada uma levou, pede permissões na própria conversa, recebe as perguntas do agente em um card sobre a caixa de mensagem (escolher uma opção responde na hora, Esc ou o × recusa, uma mensagem enviada no lugar as recusa) e guarda a sua resposta na conversa como uma mensagem sua, mostra quando cada mensagem foi enviada e encerra o último turno com uma linha que diz como ele terminou; um seletor de modelo e esforço com busca e um menu de modo ficam na caixa de mensagem, com a branch e a contagem de alterações abaixo. Links são sublinhados, e um caminho ou um link do github.com em uma resposta ganha uma marca de arquivo, pasta ou GitHub.
- **Blocos de código que um agente escreve são coloridos pela linguagem, como a visualização de código os colore.** Um bloco que nomeia Go, TypeScript, Python, Rust, JSON ou outra linguagem que a visualização de código conhece recebe o realce do seu tema, em uma resposta de chat ou em qualquer Markdown que o lich mostra.
- **Copie um bloco de código que um agente escreve com um clique.** Aponte para o bloco, em uma resposta de chat ou em qualquer Markdown que o lich mostra, e aperte o botão de copiar no canto superior direito; ele vira um check quando o código está na área de transferência.
- **Notas, dicas e avisos que um agente escreve com o `> [!NOTE]` do GitHub se destacam com cor, ícone e nome próprios.** Os cinco tipos, Note, Tip, Important, Warning e Caution, são lidos assim em uma resposta de chat ou em qualquer Markdown que o lich mostra.
- **Um bloco de código longo mostra as primeiras 20 linhas, com Mostrar mais N linhas abaixo para o resto.** Clique de novo para recolher o bloco; o botão de copiar continua copiando tudo.
- **Um diff que um agente escreve em um bloco `diff` marca as linhas adicionadas e removidas em verde e vermelho, na linha inteira.** As linhas de cabeçalho e `@@` ficam esmaecidas, e copiar devolve o patch como foi escrito.
- **Selecione texto em um chat e copie com Ctrl+C.** Arraste pelos parágrafos, itens de lista, células de tabela e blocos de código de uma resposta ou de uma mensagem sua, ou dê um clique duplo em uma palavra, um clique triplo no parágrafo inteiro; Ctrl+C (Cmd+C no macOS) copia o que você lê e Escape solta. Uma seleção fica dentro de uma mensagem.
- **Cite parte de uma mensagem do chat na sua resposta.** Selecione texto em uma resposta ou em uma mensagem sua e clique em Citar sobre ele; o trecho espera acima do que você digita, e o agente o recebe como uma citação antes das suas palavras.
- **Uma mensagem que você envia em um chat sobe até perto do topo da visão, e a resposta preenche o espaço abaixo dela.** O fim da resposta anterior continua à vista acima da sua mensagem, e quando a resposta chega à caixa de mensagem o chat a acompanha como antes; role para cima e o espaço some.
- **Copie a conversa de um chat até qualquer mensagem, como Markdown, para levá-la a outro agente ou a uma issue.** Clique com o botão direito em uma mensagem e escolha Copiar a conversa até aqui; as chamadas de ferramenta vêm como as linhas que o chat mostra, sem a saída delas.
- **Ctrl+clique em um arquivo ou pasta que um agente nomeia em um chat para abri-lo.** Como em um terminal, um arquivo abre no editor e uma pasta na aba Código do dock; segure Ctrl (Cmd no macOS) para ver quais caminhos são links.
- **Um plano que o agente pede para começar chega ao chat como um card com o plano.** Comece com todas as edições aceitas ou cada uma aprovada, o que troca o modo do chat, ou escreva o que mudar para mantê-lo planejando.
- **Digite /new (ou /clear) em um chat para começar uma conversa vazia na mesma sessão.** Funciona em todos os agentes que o chat roda, mantém o modelo, o esforço e o modo, e a conversa que você deixa fica no Histórico da paleta.
- **Um chat mostra uma compactação enquanto ela roda e marca onde ela aconteceu.** A linha ao vivo diz que a conversa está sendo compactada, e uma linha deixada na conversa diz depois de quantos para quantos tokens ela foi, ou por que não conseguiu compactar; clique nela para ler o resumo. Antigravity, opencode, oh-my-pi e Cursor CLI mostram só um /compact que você digita.
- **Digite / em um chat para escolher um dos comandos ou skills do agente.** A lista abre sobre a caixa de mensagem e se estreita enquanto você digita; as setas e Enter ou Tab inserem o comando, e Escape a fecha.
- **Veja e pare os comandos que o Claude Code deixou rodando em segundo plano em um chat.** Uma pílula sobre a caixa de mensagem os conta enquanto rodam ("2 shells", a vigília de um Monitor à parte como "1 monitor"), e um clique nela, ou /tasks, lista os que estão rodando acima dos encerrados, com quanto tempo cada um rodou e o código de saída de um que falhou; abra um para ler o fim da saída dele e usar Parar.
- **As notas do Claude Code sobre o trabalho em segundo plano aparecem em um chat como uma linha recolhida cada, com a marca dele.** Um subagente terminado, um comando em segundo plano ou um evento de um Monitor se lê como o resumo, em vermelho quando falhou; clique na linha para ler o que um subagente relatou. Só Claude Code.
- **Digite /permissions ou /hooks em um chat para ver as regras de permissão e os hooks do agente.** /permissions lista as regras allow, ask e deny do Claude Code e adiciona ou remove uma no arquivo de configuração que você escolher, e lista os modos do Codex; /hooks lista os hooks por evento, e no Codex confia em um ou o desliga.
- **Aperte Ctrl+B em um chat do Claude Code para mover para o segundo plano o comando que o agente está esperando.** A linha que mostra o agente trabalhando diz quando você pode; o agente segue em frente, e o comando continua rodando na pílula de shells.
- **Digite @ em um chat para colocar na mensagem o caminho de um dos arquivos ou pastas do projeto.** A lista abre sobre a caixa de mensagem no começo de uma palavra e se estreita enquanto você digita, com os arquivos mais prováveis primeiro; as setas e Enter ou Tab inserem o caminho, e Escape a fecha.
- **Comece uma linha do chat com ! para rodá-la como comando de shell, e aperte Shift+Tab para ir ao próximo modo.** A caixa de mensagem assume a cor e o nome do modo shell enquanto a linha começa com !, e Enter roda o resto no projeto, sem agente e sem verificação de permissão, com a saída impressa abaixo do comando, à qual o agente do Claude Code então responde como no próprio terminal; Antigravity, oh-my-pi, Cursor CLI e Kiro CLI recebem a linha como foi digitada. Shift+Tab percorre os modos do menu de modo, nunca entrando em um que roda todas as ferramentas sem perguntar.
- **Anexe imagens e arquivos a uma mensagem do chat e veja-os antes de enviar.** Solte-os em um chat, cole uma imagem com Ctrl+V (Cmd+V no macOS) ou escolha um com o "+" dele: cada um fica sobre a caixa de mensagem como um card, uma imagem como a miniatura, que um clique abre inteiro e um × remove; uma imagem chega ao agente como imagem, qualquer outro arquivo como o caminho dele.
- **Um chat vazio abre com a caixa de mensagem no meio, sob a marca do lich e uma pergunta sobre o seu projeto.** A primeira mensagem a leva para o lugar de sempre, no rodapé.
- **As mudanças do chat acontecem no lugar em vez de saltar.** Linhas novas crescem para dentro, a linha ao vivo de um turno terminado vira a linha de encerramento, dobras abrem e fecham, e uma mensagem enviada com a rolagem para cima faz a conversa deslizar de volta ao fim. Alternar entre GUI e TUI faz a nova visão surgir em fade.
- **A barra lateral e o dock recolhidos aparecem quando você aponta para eles.** Descanse o ponteiro no trilho da barra lateral, ou toque a borda direita da janela com o dock recolhido pelo novo botão de recolher, e o painel abre sobre o terminal sem redimensioná-lo; ele volta quando o ponteiro sai.
- **Abra um arquivo e edite-o no palco inteiro.** Um arquivo escolhido na aba Código do dock, um caminho aberto com Ctrl+clique em um terminal ou um que um agente mostra abre em um editor que ocupa o palco e salva sozinho um segundo depois que você para de digitar, ou quando você sai dele; ele fica na barra lateral como uma linha sob uma sessão que trabalha naquele checkout até você fechá-lo com o × da linha. Se um agente muda o arquivo antes de as suas edições serem salvas, o editor mostra o que mudou no disco e deixa você recarregar ou manter as suas.
- **Veja quem mudou por último a linha em que você está.** No editor, o fim da linha do cursor nomeia o autor do commit, há quanto tempo e o resumo dele, ou diz que a linha é sua e não está commitada; passe o mouse sobre ela para ver a mensagem inteira.
- **Arquivos que você marcou como Visto em um pull request continuam marcados depois que o lich reinicia.** Ao reabrir a aba Arquivos dele, um arquivo cujo diff mudou desde que você o marcou volta aberto e diz "mudou desde a sua revisão", e a barra conta esses arquivos.
- **Uma aba do navegador mostra o ícone da página.** O ícone que o site declara, ou o /favicon.ico dele, toma o lugar do quadrado cinza; uma página sem ícone mantém o quadrado.
- **Uma aba do navegador mostra um spinner enquanto a página carrega.** Ele gira onde fica o ícone da aba, desde uma navegação, um recarregamento ou um link clicado até a página carregar ou falhar.
- **Os painéis de sessão ganham um campo de pontos que desliza devagar do topo até o meio.** Faixas de pontos na cor dos botões do tema fluem atrás do texto do terminal, e um chat que ainda não tem nada mostra o campo inteiro, calmo atrás da pergunta dele, com a marca do lich desenhada nos pontos e a caixa de mensagem na cor do tema. Ele se move enquanto o agente trabalha ou você digita, e para dez segundos depois; Nenhum em Configurações › Aparência › Fundo o desliga.
- **Escreva em um chat enquanto o agente trabalha: a mensagem espera em uma fila e vai quando o turno termina.** Enviar agora sobre a fila, ou Ctrl+Enter, envia tudo para dentro do turno em andamento, com o que você está digitando depois, e ↑ em uma caixa vazia retoma a fila para editar.
- **Um chat mostra a lista de tarefas do agente sobre a caixa de mensagem, em uma linha que nomeia a tarefa que ele está fazendo.** Clique na linha para ver todas as tarefas e quantas estão feitas; ela some quando todas estão feitas.
- **Digite /mcp, /skills ou /plugin em um chat do Claude Code ou do Codex para gerenciar os servidores MCP, skills e plugins dele.** /mcp lista cada servidor com o estado e as ferramentas, e abre um para reconectar, fazer login ou desligá-lo no projeto; /skills liga e desliga skills; /plugin encontra plugins para instalar, atualiza, desliga ou desinstala os instalados e adiciona marketplaces. Nos demais, os comandos continuam indo para o agente.
- **Digite /memory ou /agents em um chat do Claude Code ou do Codex para ver o que ele lembra e os subagentes que pode chamar.** /memory lista os arquivos de instruções que ele carrega e as memórias que salvou, abre um no editor e liga ou desliga a memória automática; /agents lista os subagentes por origem, abre o arquivo de um e adiciona um novo ao projeto ou a todos os seus projetos.
- **Aperte Esc em um chat para parar o turno do agente, e ↑ para trazer de volta uma mensagem que você enviou.** Esc para o turno como Parar faz, a não ser que uma lista, uma mensagem em espera ou uma permissão o capture primeiro, e deixa na caixa o que você digitou; ↑ e ↓ percorrem as suas mensagens anteriores, e Ctrl+R encontra a mais recente que contém o que você está digitando, e de novo para as mais antigas.
- **Aperte Esc logo depois de enviar uma mensagem no chat para pegá-la de volta.** Por dois segundos depois do Enter, a mensagem ainda não chegou ao agente: Esc, ou Parar, a devolve à caixa.
- **Uma nova aba do navegador abre em uma página com o que a sessão já tem, não em uma em branco.** Ela lista os serviços em execução do projeto e a porta do dev server do checkout, os artifacts da sessão e as páginas que o navegador dela visitou por último, e tem um campo de endereço que carrega como o da barra de ferramentas. Ela segue o tema e o idioma da janela.
- **A árvore Arquivos do dock colore cada arquivo alterado pelo estado dele no git.** Um arquivo modificado aparece em âmbar com um M, um não rastreado, adicionado ou renomeado em verde com U, A ou R, e um em conflito em vermelho com um !; uma pasta assume a cor do que mudou dentro dela e mostra um ponto.
- **O `lich doctor` avisa quando o jq está faltando, já que sem ele os subagentes do próprio agente nunca abrem como sessões do lich.** A linha nomeia o comando que instala o jq com o seu gerenciador de pacotes, ou a página de download do jq.
- **Um arquivo Markdown abre renderizado no editor, e você pode editá-lo com a pré-visualização ao lado do código-fonte.** O botão de livro no cabeçalho do editor alterna para o código-fonte e de volta, e o botão de colunas divide os dois; um arquivo aberto em uma linha ou com uma nota de um agente continua abrindo como código-fonte.

### Changed

- **O navegador ao lado de uma sessão roda no motor web do próprio sistema, e não mais no Chrome.** As páginas abrem no WebKitGTK no Linux, no WKWebView no macOS e no WebView2 no Windows, dentro da janela do lich, e as ferramentas de navegador do seu agente funcionam nelas como antes; os pacotes do Linux agora dependem do WebKitGTK 4.1.
- **A pergunta de um agente coloca a pergunta primeiro, em letra maior, com o que leva a ela recolhido acima.** O card sobre a caixa de mensagem diz qual agente pergunta; Mostrar tudo abre o resto do texto, e Continuar em uma pergunta com várias opções agora é um botão no rodapé do card.
- **O modelo e o esforço de um perfil saíram da linha dele, para Modelo e esforço… no menu do perfil.** A linha ainda os nomeia depois da conta; Configurações › o seu provedor › Perfis, depois ⋯ no perfil.
- **Um serviço em execução é fácil de notar: o ícone dele na barra lateral fica verde.** Ele fica vermelho quando o serviço falhou e continua cinza enquanto está parado.
- **O lich abre na hora, não importa quantas sessões de chat você tenha, e o agente de um chat inicia quando você o abre.** Um chat do Claude Code mostra a conversa na hora enquanto o agente inicia. Um chat que você não abriu desde a inicialização ainda recebe uma tarefa ou uma nota de outra sessão, e inicia para recebê-la.
- **Um card de subagente gasta menos tokens com as ferramentas do lich.** A lista de ferramentas dele deixa de fora pastas, projetos, serviços e handoff, cerca de um terço do que cada requisição dele carregava; uma sessão que você abre mantém todas.
- **Um relatório de outra sessão aparece no chat como uma linha fechada com a marca do agente dela, como ela terminou e as primeiras palavras.** Clique na linha para ler o relatório inteiro, ou na seta ao lado para abrir aquela sessão.
- **Uma tarefa que outra sessão entrega a um agente aparece à esquerda do chat dele, sob a marca e o nome do remetente.** O lado direito é sempre só das suas mensagens; a seta ao lado do nome abre a sessão que pediu.
- **Os botões têm um só tamanho em todo o lich.** Diálogos, threads e comentários de Pulls e as ações de todas as telas agora têm a mesma altura; só os botões pequenos dentro de linhas densas continuam menores.
- **As dicas de atalho aparecem como teclas de verdade, uma por tecla, e o atalho de um botão vem depois da palavra dele.** Responder em Pulls agora mostra a palavra, depois Ctrl e ↵ como duas teclas pequenas e esmaecidas, e todo botão com atalho faz o mesmo.
- **O lich instala e atualiza o próprio plugin sozinho, e ele roda em toda sessão que o lich inicia, mesmo depois que você o desligou ou removeu na config do próprio agente.** Configurações › Atualizações mostra a versão que as suas sessões rodam; um aviso com Tentar de novo aparece só quando o lich não conseguiu configurá-lo.
- **Menus, diálogos, tooltips e os painéis sobre a caixa de mensagem flutuam sobre uma sombra e crescem a partir de onde você os abriu.** Em toda a janela, as partes são separadas por espaço em vez de linhas, os estados são os próprios glifos, e a tecla que faz algo fica no botão dela. Os toasts ficam um pouco mais altos, para a sombra deles não encostar no rodapé.
- **No escopo de um projeto, as Configurações mostram só o que aquele projeto pode mudar.** As configurações que todos os projetos compartilham dão lugar a uma linha no pé da página, cujo Abrir o Global leva você até elas.
- **A caixa de mensagem de um chat guarda os arquivos em uma faixa própria sobre o texto, e mostra onde um arquivo que você arrasta vai cair.** A faixa termina com um quadrado que abre o seletor de arquivos, como faz o "+" que agora sempre inicia os controles da caixa. Arraste um arquivo sobre o chat e um card tracejado espera no fim da faixa até você soltá-lo.
- **Enter não responde mais a uma permissão em um chat, para que uma mensagem que você queria enviar não libere uma ferramenta.** Aperte o número de um botão para responder com ele, ou Esc para negar uma vez; o botão preenchido é a sugestão e nunca é um Sempre.
- **As abas de projeto mostram uma borda de um pixel quando selecionadas, sob o ponteiro ou arrastadas.** A aba selecionada usa a superfície da barra lateral; os controles de fechar se escondem durante o arraste, as abas têm um espaço de 5px, incluindo 5px de cada lado do divisor entre as abas fixadas e as comuns.
- **A Revisão se lê em um dock estreito: linhas longas quebram, o diff tem uma coluna de números de linha e Reverter fica nela.** Aponte para uma alteração para transformar o primeiro número de linha dela no botão de reverter. A partir de 820 px de largura, a Revisão oferece Dividido.
- **O estado de uma sessão na barra lateral é um 3x3 de pixels que passa de um estado a outro.** Uma cobra corre por ele enquanto o agente trabalha, contorna a borda em âmbar enquanto ele espera por você e o preenche de verde quando um turno termina sem ser lido; o turno em andamento do chat mostra a mesma cobra, a lista na caixa de mensagem das sessões que ele abriu mostra o 3x3 de cada uma, e a aba de um projeto diz o mesmo com três pontos que correm, vão e voltam, ou se acendem.
- **A barra lateral recolhida mostra o estado de cada sessão no canto da marca do provedor.** Os nós, a busca e o botão de nova sessão dela sumiram, já que apontar para o trilho traz a barra lateral com todos eles; o botão de perfil abre o mesmo painel de uso e logins da linha de conta da barra lateral aberta, e o botão Serviços conta o que está rodando, como faz o rodapé aberto.
- **Sessões que compartilham um checkout ficam juntas na barra lateral, sob a branch dele.** Quando duas ou mais sessões rodam na mesma worktree, um rótulo fino com a branch as encabeça e as linhas delas deixam de mostrar a branch; o que uma sessão abriu, uma filha ou um terminal, continua pendurado sob ela.
- **Uma pasta na barra lateral mostra o nome como você o digitou, e conta o trabalho que há nela.** O nome não aparece mais em versaletes com uma linha depois, e a contagem deixa de fora as filhas e os terminais pendurados sob uma sessão.
- **A paleta de comandos combina com o resto da janela.** Os filtros ficam em uma bandeja como as abas do dock, e as dicas de tecla no pé dela sumiram: a linha selecionada diz o que Enter faz, e Tab continua percorrendo os filtros.
- **Um arquivo Markdown se lê como um documento na pré-visualização do editor e na Revisão.** O frontmatter aparece como uma tabela de propriedades em vez de uma linha em negrito, os títulos ficam mais perto do texto que abrem, e as linhas param em uma largura de leitura em um painel largo. Chat e Pulls mantêm o tamanho, com o mesmo espaçamento sob os títulos e marcadores de lista mais leves.
- **A tooltip de um botão usa as cores de popover do tema.** O fundo era a cor de texto do tema, um balão branco em um tema escuro; agora é um popover com uma borda visível, o mesmo nas tooltips mais longas.
- **Uma aba de projeto tem a largura do nome.** Ela para em um limite, reserva espaço para o spinner, a marca de estado e o ×, e quando as abas não cabem todas, só os nomes mais longos encolhem.
- **Um chat lista as sessões que o agente dele abriu, e quais esperam por você.** Uma pílula sobre a caixa de mensagem as conta e diz quantas estão esperando; clique nela para ver o estado de cada uma, a branch e o que ela espera, e abra-a dali.
- **Com a rolagem para cima em um chat, uma pílula Mais recente leva você de volta ao fim.** Ela mostra Novidades enquanto o agente trabalha abaixo, e uma mensagem que você envia enquanto o agente trabalha agora também leva o chat ao fim.
- **O chat diz o que as chamadas de ferramenta do agente fizeram.** Uma sequência de chamadas se lê como "Executou 4 comandos, leu 2 arquivos" com quantas falharam, uma chamada única mostra o comando ou arquivo em que atuou, e uma sequência em andamento nomeia a chamada em curso; aberta, cada chamada é uma linha com o verbo e o alvo, e só uma falha diz mais.
- **As suas mensagens no chat são balões mais arredondados e espaçosos.** O canto junto à borda direita continua justo, apontando para você, e mensagens longas quebram mais cedo.
- **O diff de um arquivo no chat se lê como o do painel de Revisão.** Abra a linha de um arquivo alterado para ver os números de linha, o código com as cores dele e as palavras que mudaram, só com as linhas alteradas e algumas ao redor; um diff longo mostra as primeiras 20 linhas e Mostrar mais para o resto.
- **Configurações › Atualizações mostra só o que precisa de você.** Um único Buscar atualizações verifica o lich e o plugin juntos, e cada agente com o plugin em dia é uma marca ao lado da versão do plugin, com o que ele não consegue fazer na tooltip; um agente ganha uma linha própria só quando tem uma instalação, uma atualização ou um passo para você.
- **As chamadas de ferramenta de um turno ficam recolhidas até você abrir a linha que as conta.** Em um chat, um clique nessa linha mostra cada chamada, e ela fica como você a deixou enquanto o turno continua.
- **Uma página que um agente escreve para você usa a marca do lich na aba do navegador em vez de um quadrado em branco.** Uma página com ícone próprio o mantém.
- **Os cards do Crush mostram quando um turno está rodando, termina ou espera por você, e se nomeiam a partir da conversa.** Precisa do Crush 0.99.0 ou mais novo: instale ou atualize o plugin do lich para o Crush em Configurações › Atualizações depois de atualizar o Crush, e uma tarefa que você entrega a uma sessão do Crush então volta sozinha quando o turno termina.
- **O `lich control` controla um chat em todo agente que tem um.** Ele envia um prompt ou um comando de barra como a próxima mensagem do chat, para o turno dele, e define um modelo ou esforço que o seletor oferece; uma sessão no terminal, e o Crush, são recusados.
- **Um chat do Claude Code mostra a janela de contexto, o custo e o uso do plano que o próprio Claude Code mediu.** O rodapé e o uso do plano os pegam do chat no fim de cada turno.
- **O card de um chat diz Compactando… enquanto a conversa é compactada.** Claude Code, Codex e Kiro CLI o dizem em toda compactação, os outros agentes em um /compact que você digita.
- **Os arquivos mostram os ícones do Material Icon Theme, desenhados para fundos escuros.** A árvore Arquivos, a busca, a lista do @ no chat e os nomes de arquivo em código Markdown escolhem um pelo nome do arquivo, depois pela extensão, como faz o Material Icon Theme do VS Code, com as variantes claras dele em um tema claro.
- **Um subagente que o seu agente inicia vira um card do lich em todos os agentes, e a configuração que desligava isso sumiu.** O chat do Cursor CLI é a exceção, já que não roda hooks; no chat, a chamada nomeia o card, com o estado dele, e um clique nela abre o card; um toast avisa quando o Codex está pulando o hook do lich.
- **O que um botão pede a uma sessão aparece no chat dela como uma caixa compacta.** Resolver conflitos, Corrigir erros de CI, threads e comentários de review, notas do navegador e uma issue desenham cada um o título, os fatos e a lista na sua própria caixa de mensagem; a seta abre o texto completo que o agente leu.
- **O lich instala o lich-plugin 0.23.0, cujos textos ensinam aos seus agentes o envelope de notificação e cujo hook transforma os subagentes deles em cards.** O lich o coloca no lugar sozinho; um lich mais antigo mantém o plugin que tem.
- **O pull request de uma sessão mostra se está aberto, em rascunho, com merge feito ou fechado, e onde ele fica.** Ele fica sob a caixa de mensagem de um chat, onde um clique o abre, e na tooltip da sessão na barra lateral, não mais na linha. Mostra o logo do GitHub, o glifo do estado e o número na cor do estado, e um com merge feito ou fechado permanece enquanto o checkout está na branch dele.
- **Uma tarefa que você entrega a outra sessão volta sozinha quando o turno daquela sessão termina.** A mensagem final dela é a resposta, em todos os agentes no chat e em um terminal em todos menos Cursor CLI e Crush, que continuam respondendo com reply_to_session.
- **O que o lich entrega a um chat, uma tarefa, o resultado de uma sessão de trabalho ou um aviso, aparece como uma linha em vez de texto cru.** O desfecho de uma sessão de trabalho é uma linha com a marca do agente e o resultado abaixo, um clique abre o card dela, e uma tarefa abre o chat com a sessão que a enviou.
- **O uso do plano saiu do rodapé para a linha de conta no pé da barra lateral.** A linha agora aparece com um único login, e para agentes sem perfis, com a leitura de cinco horas ao lado do nome; clique nela para ver todas as janelas. O rodapé mantém anexar, alterações, branch e contexto, e os itens de PR, caminho e relógio sumiram: o card mostra o pull request e a aba nomeia o projeto.
- **Os atalhos de teclado agora são os que editores e terminais usam, e um terminal mantém as próprias teclas Ctrl.** Um atalho é Ctrl e uma letra, Ctrl+Shift e a letra enquanto um terminal está com as teclas, e Command e a letra no macOS: N inicia uma sessão, T abre um terminal, W a fecha, P abre a paleta, D e E dividem, Ctrl+Tab alterna entre sessões e F1 lista o resto. Um atalho que você mesmo gravou em Configurações › Atalhos continua como estava.
- **Adicione e edite um serviço em um diálogo, de onde estiver.** Novo serviço no rodapé Serviços da barra lateral, Editar no menu de um serviço e uma linha em Configurações › Serviços o abrem, com o nome ao lado do comando e Iniciar com o lich como uma chave.
- **O rodapé Serviços da barra lateral se parece com o resto da barra lateral.** Ele fica no pé, acima do perfil, sob um cabeçalho como o de uma pasta que conta o que está rodando e traz Iniciar todos, Parar todos e Novo serviço; cada serviço é uma linha como a de uma sessão, e as ações dele saíram dos botões que apareciam sob o ponteiro para o menu.
- **As Configurações ganham o novo visual da janela.** Os provedores usam as marcas em pixels, o menu de escopo lista o caminho de cada projeto e os agentes abertos nele, o uso do plano se lê como o menu de uso, e a prévia do Rodapé mostra os dois balões. Os controles ficam à direita de cada linha, e o Lado a lado do layout de diff agora é Dividido.
- **A barra lateral lista as suas sessões em vez de uma árvore de worktrees.** As sessões sem pasta vêm primeiro e as pastas depois, cada uma mantendo a ordem que você definiu. Uma linha mostra a marca em pixels do provedor, a branch no fim e, no canto, um spinner enquanto a sessão trabalha, uma ampulheta enquanto ela espera por você e um check quando um turno terminou e não foi lido; Nova sessão aqui, no menu de uma sessão, abre uma no mesmo checkout.
- **A aba Código do dock busca a partir de uma lupa no cabeçalho.** Clique nela, ou use o atalho de busca, para abrir um campo que lista os arquivos cujos nomes correspondem e as linhas do texto dos arquivos que correspondem, cada grupo sob o próprio título; Esc no campo vazio ou um segundo clique o recolhe, e a chave Nome | Texto sumiu.
- **O menu de modo do chat nomeia todos os modos no seu idioma, para todos os agentes.** Aceitar edições e Só pré-aprovados do Claude Code, e os modos nativos que Antigravity, oh-my-pi, Cursor, opencode e Kiro enviam, se leem do mesmo jeito em todos; um agente que você criou mantém o nome que você deu. YOLO, o modo que nunca pergunta, é desenhado em arco-íris com um raio preenchido.
- **As sessões do Kiro CLI mostram a marca do próprio Kiro.** O fantasma que a substituía em cards, menus e no rodapé sumiu.
- **Redimensione a barra lateral e o dock pelo vão entre eles e o terminal.** Arraste em qualquer ponto desse vão; o cursor o indica, e nada se acende sob o ponteiro.
- **Novas sessões abrem como chat.** Escolha Chat ou Terminal em Configurações › Provedores › Novas sessões abrem como; um provedor sem chat, e um fork, continuam abrindo o terminal deles.
- **As Configurações têm uma página para cada grupo de ajustes, sob grupos nomeados na barra lateral delas.** Geral se divide em Idioma, Janela e Notificações, e Aparência em Interface, Terminal e Rodapé, onde Copiar ao selecionar agora fica ao lado da fonte do terminal; a barra lateral organiza todas as páginas sob Geral, Aparência, Agentes e Espaço de trabalho. Ctrl+F (Cmd+F no macOS) coloca o cursor na busca enquanto as Configurações estão abertas.
- **Os controles do navegador estão mais leves e as abas dele sempre à vista.** As abas das páginas ficam no topo com um botão para uma nova, o endereço é uma pílula preenchida que mostra o host e o caminho e a URL inteira quando você a edita, e a página é um card arredondado. Abrir em janela foi para o menu do navegador na barra lateral.
- **Um painel em uma divisão não ganha mais uma moldura quando tem o foco.** O nome do painel em foco é mais claro que o dos outros.
- **Os painéis agora têm uma borda fraca de 1px.** A barra lateral, o palco, o dock e os painéis de Git e de extensão são contornados na cor `border` do tema, para se distinguirem do fundo da janela tanto em temas claros quanto escuros. Linhas, cards, botões e selos continuam sem caixa.
- **As abas do dock são ícones no pé dele.** Código, Revisão, Artifacts e as abas de uma extensão agora ficam em uma fileira de ícones na parte de baixo do dock; passe o mouse sobre um para ver o nome. Um ponto no ícone marca uma aba com alterações ou arquivos.
- **O rodapé flutua como dois balões sobre o pé do palco, e o dock não fecha mais.** O terminal mantém algumas linhas livres sob o prompt do agente para eles, e sobre ele uma faixa nomeia o provedor e a sessão, então nada cobre o banner do agente; um terminal comum não tem nenhum dos dois. Código e Artifacts abrem pelas abas do dock; o dock fica ancorado ou recolhido e abre na aba que você usou por último.
- **A caixa de uma nota do navegador se destaca da página e não adiciona uma nota vazia.** Adicionar nota fica desligado até você escrever algo, e o × no canto a fecha como Cancelar.
- **Um artifact Markdown abre renderizado, no palco.** Clicar em um arquivo `.md` na aba Artifacts do dock o mostra formatado no editor, somente leitura, em vez do código-fonte no navegador. Ele fica na árvore como o nó de editor do checkout até você fechá-lo pelo menu do nó.
- **As abas de projeto e os painéis divididos flutuam na tela como ilhas próprias.** A aba ativa é uma pílula preenchida em vez de sair do terminal, e cada painel de uma divisão ou de uma sessão ao lado do navegador dela é uma ilha arredondada própria. Em uma divisão, os balões do rodapé ficam no pé do palco, sob os painéis.
- **As abas de projeto alinham os nomes e mostram o estado onde fica o botão de fechar.** A marca de ocupada, esperando ou concluída de uma aba fica na ponta direita, o × toma o lugar dela sob o ponteiro e na aba ativa, e as abas são um pouco mais estreitas, com um nome mais claro quando ociosas.
- **O painel de uma divisão tem o mesmo cabeçalho de uma sessão sozinha.** Ele nomeia o provedor e a sessão na mesma tipografia, com GUI | TUI ao lado; só zoom e fechar são adicionados à direita. Em uma divisão com sessões de mais de um projeto, cada painel nomeia o projeto primeiro.

### Removed

- **O `lich ask` e a ferramenta `ask_session` sumiram, assim como o `sessions.ask` no SDK de extensões.** O SDK de extensões v0.4.0 retira o método e a permissão `sessions:ask` dele; uma extensão instalada que ainda a peça continua carregando, sem nada concedido por ela.
- **O lich não alcança mais um terminal do Claude Code pelo mod do lich-plugin.** Uma mensagem de outra sessão é digitada no prompt dele como em todos os outros agentes, e a linha de status dele não lista mais as tarefas delegadas; para controlá-lo com `lich control`, ou para ver o contexto, o custo e o uso do plano que o próprio Claude Code mediu, mude-o para GUI.
- **Buscar em um arquivo com Ctrl+F sumiu por enquanto.** Os arquivos abrem no novo editor, que ainda não tem busca; a busca de texto da aba Código continua procurando no checkout inteiro.

### Fixed

- **Criar uma worktree mostra um spinner no botão até a sessão abrir.** Antes ele só escurecia, então o diálogo parecia travado enquanto o agente iniciava.
- **Um language server fica sabendo quando o editor salva um arquivo,** então um que verifica ao salvar (rust-analyzer, linters) atualiza os erros dele.

- **O Selecionar do navegador e as ferramentas de navegador do agente alcançam o interior de um iframe do mesmo site, não só o iframe.** Um sistema que desenha tudo em um frame pode ser anotado com Selecionar, lido pelo agente e clicado ou preenchido; um frame de outro site continua sendo um único elemento.
- **Continuar em move para outro perfil uma sessão desenhada como chat, como faz com um terminal.** Ele recusava com "switch this session to its terminal"; agora o chat fecha, a conversa dele é movida e ele abre de novo no perfil que você escolheu, no mesmo modelo, esforço e modo.
- **Clicar em um link de arquivo absoluto em um chat o abre no navegador daquela sessão.** Páginas de artifact carregam da pré-visualização isolada delas em vez de serem enviadas ao abridor de URLs do sistema.
- **O diálogo Adicionar serviço mantém o teclado quando um terminal está aberto.** Digitar nos campos dele não vai mais para o terminal atrás.
- **O ícone Serviços na barra lateral recolhida mantém o selo de contagem dentro do botão.** A contagem não é mais cortada no trilho.
- **O lich não mantém mais um núcleo da CPU ocupado listando as suas sessões quando há dezenas abertas.** A bandeja, o `lich sessions` e a lista de sessões dos agentes leem só o que cada transcript ganhou desde a última olhada, então abrir uma sessão ou uma worktree não espera mais atrás deles.
- **Um site cujo servidor omite parte da cadeia de certificados abre no navegador integrado no Linux, como no Chrome.** Ele mostrava "Unacceptable TLS certificate"; o lich agora busca o certificado ausente como o Chrome faz e continua recusando um que falhe em qualquer outra verificação.
- **Nova sessão aqui abre uma sessão no checkout selecionado.** O menu do card agora leva a ação de abertura até a janela, incluindo a worktree e a pasta.

- **Um chat longo continua fluido.** Uma conversa de centenas de turnos, ou uma resposta com muitas telas de altura, desenha só o que está à vista e uma tela ao redor, em vez de deixar cada frame mais lento à medida que cresce.
- **Rolar para cima em um chat não salta mais de volta à mensagem mais nova enquanto uma linha ainda está aparecendo.** A roda, a barra de rolagem e um arraste ficam onde você os põe, e o chat continua acompanhando o fim quando você está lá e deslizando de volta a ele depois que você envia.
- **A janela não fica mais preta depois que você a redimensiona em um desktop Wayland.** Ela não desenhava nada até o próximo clique ou tecla quando o XWayland era mais lento que o redimensionamento.
- **A roda do mouse volta a rolar listas em velocidade total em um desktop Wayland.** A janela abre pelo XWayland por causa do navegador integrado, onde um passo da roda rolava um décimo quinto do que rolava antes, então o chat e todas as listas se arrastavam.
- **Uma sessão que você abre vai para a tela mesmo a partir de Pulls, das Configurações ou da tela de uma extensão.** Ela abria atrás deles; agora eles fecham, como quando você clica em uma sessão na barra lateral.
- **Um navegador, delegados ou um painel mostrado ao lado de uma sessão abrem onde o layout tiver espaço, não só à direita dela.** Quando o painel é estreito demais para ser dividido ao meio, o novo vai para baixo dele, ou os outros painéis cedem espaço; a mensagem "Não cabe outro painel" fica para um layout em que não cabe mais um.
- **Uma sessão exibida como chat agora recebe as tarefas e mensagens que outras sessões enviam a ela.** Enviar para uma delas falhava com "no live session"; a mensagem agora chega como a próxima dela, depois do turno em que está.
- **Tudo em que você pode clicar mostra a mãozinha.** Botões, abas, linhas, itens de menu, caixas de seleção, chaves e links agora mudam o ponteiro quando ele passa por cima; um controle desativado mantém a seta.
- **Só o terminal que recebe as suas teclas desenha um cursor cheio.** Em uma divisão, os outros painéis, e todos os terminais enquanto a janela está sem foco, mostram o cursor como um contorno.
- **Uma sessão de trabalho do Claude Code que deixa um comando ou um subagente rodando em segundo plano não responde mais à tarefa com as palavras provisórias.** A resposta é o turno que não deixa nada rodando, no chat e, com o lich-plugin 0.23.0, no terminal.
- **Os subagentes que o Claude Code 2.1.331 inicia voltam a abrir o próprio card.** O subagente padrão dele rodava fora de vista, dentro da sessão.

## [0.93.1] - 2026-11-25

### Added

- **Uma instalação via Homebrew segue o canal beta pelo cask `lich@beta`.** Escolha Beta em Configurações › Atualizações › Canal, e o comando de atualização troca o cask por você.

### Fixed

- **Trocar entre estável e beta no Arch é uma atualização comum de pacote, sem remover nada à mão.** A atualização mantém o nome do pacote que você instalou, `lich` pelo install.sh ou `lich-bin` pelo AUR.

## [0.93.0] - 2026-11-25

### Added

- **Desenhe retângulos, elipses e setas em uma página do navegador.** Ative Desenhar, escolha uma forma no botão de ferramenta com contorno e arraste para posicioná-la.
- **Um canal beta entrega as release candidates antes da versão estável.** Escolha-o em Configurações › Atualizações › Canal; instalações via Homebrew e Scoop no beta recebem a página da release em vez de um comando.
- **Clique em uma extensão instalada para ver a página dela no catálogo.** Em Configurações › Extensões › Instaladas, uma linha listada no catálogo abre o mesmo detalhe que o card dela, com Atualizar quando há uma versão mais nova.

### Changed

- **O detalhe de uma extensão cresce com a janela.** Em uma tela alta ou ultrawide, o diálogo e as capturas de tela ocupam mais espaço dela.
- **Um artefato Markdown abre renderizado, na aba Artifacts.** Clicar em um arquivo `.md` na aba Artifacts do dock o mostra formatado, como faz a pré-visualização de Markdown da aba Código, em vez do código-fonte no navegador.
- **Threads de revisão enviadas a uma sessão só são resolvidas quando o agente as corrige.** Uma pergunta ou um ponto para o time volta para você na sessão em vez de receber "Fixing this" no GitHub. Uma thread que o agente corrigiu é resolvida, com uma resposta que cita o commit, depois que esse commit recebe push.

### Fixed

- **Cliques no navegador da sessão continuam esperando as requisições deles quando o relógio do sistema muda.**
- **O erro de inicialização da janela agora aponta para o log da janela nativa.** Esse log contém o erro do processo da janela quando ele encerra antes de abri-la.
- **Uma mensagem para uma sessão do Claude Code que acabou de abrir não fica mais sem ser enviada no prompt dela.**
- **Mudar o modelo do advisor, o modo rápido, o thinking ou o ultracode em uma conta do Claude Code não os muda mais nas suas outras contas.** Cada perfil agora guarda essas opções junto com o próprio modelo e esforço padrão, além da escolha de trocar de modelo quando as salvaguardas sinalizam uma mensagem.
- **Digitar na paleta de comandos aberta sobre uma página do navegador não empilha mais cada letra no início.** A página retomava o teclado a cada quadro; agora a paleta, e qualquer campo sobre a página, fica com ele até fechar.

## [0.92.0] - 2026-11-16

### Added

- **O resolvedor de conflitos liga cada mudança entre os painéis.** Uma faixa na calha vai de uma mudança na sua versão ou na que está chegando até a mesma mudança no resultado, na cor dela, para você acompanhá-la quando os painéis não estão alinhados.
- **Resolva um conflito de merge lado a lado na Revisão.** Resolver, em um arquivo com conflito, abre a sua versão e a que está chegando dos dois lados do resultado: pegue as linhas de um lado com a seta dele, pegue os dois para mantê-los empilhados, ou edite o resultado à mão e depois Aplicar.
- **Faça merge de uma branch na que você está usando a partir do painel Git.** O menu dela tem Fazer merge em, que diz antes do clique se haveria conflito; um merge limpo mostra o comando que rodou com um Desfazer, e um que para em um conflito leva você à Revisão. Ele espera até o checkout não ter mudanças não commitadas.
- **Um merge em andamento aparece em todo lugar onde o checkout aparece, e termina pela Revisão.** A barra lateral e o rodapé sinalizam o merge e contam os arquivos em conflito; a Revisão os lista primeiro, com Marcar como resolvido, e mantém Commitar merge e Abortar merge acima dos arquivos. Reverter fica desligado até o merge terminar, para que um revert não descarte o que o merge trouxe.

### Changed

- **O menu de notificações mostra uma caixa de entrada quando não há nada esperando.** O sino da barra superior o abre.
- **Configurações › Extensões abre no catálogo.** O que você instalou fica na aba Instaladas ao lado, com um ponto quando alguma tem atualização ou falhou. Instalar de uma URL do GitHub ou de uma pasta é Instalar de…, na linha do título.

### Fixed

- **Nunca, em Pular pedidos de permissão, diz o que o lich faz.** Ele dizia "Toda edição e todo comando esperam por você", o que cabe à configuração do próprio agente decidir. Está em Configurações › Provedores e na escolha do agente na primeira execução.

## [0.91.0] - 2026-11-14

### Added

- **Navegue pelo catálogo de extensões do lich e instale sem sair do lich.** Configurações › Extensões lista as extensões abaixo das que você já instalou, por categoria, com busca e três ordenações; um card abre as capturas de tela, as permissões e os sistemas em que a extensão roda, com Instalar. As extensões instaladas mostram a descrição, e uma que o catálogo retira diz o motivo.
- **A skill `extension` do plugin, que guia você na escrita de uma extensão do lich, chega a todo agente em que o lich instala o plugin.** Ela só roda quando você a chama, `/lich:extension` no Claude Code, exceto no Antigravity e no Cursor CLI, onde o agente também pode chamá-la sozinho; o Kiro CLI fica sem ela.
- **Uma extensão fica sabendo por que o lich recusou uma linha que ela escreveu.** O lich responde a cada linha recusada com uma mensagem `refused` que informa o tipo, a superfície e o motivo, e que o SDK Go entrega em `Messages()`; veja What lich enforces em `docs/extensions.md`.
- **Imagens TIFF em um diff mostram uma prévia.** Um arquivo `.tif` ou `.tiff` abre como imagem em Revisão e na aba Código, do mesmo jeito que PNG e WebP.
- **Uma extensão de um repositório do catálogo do lich é instalada na versão que o catálogo verificou.** Instalar ou atualizar pega a release que o catálogo lista e recusa um arquivo diferente do que ele registrou, e uma extensão que o catálogo retira é parada e continua parada. Quem escreve extensões confere um build com `lich extension check`, veja `docs/extensions.md`.
- **O lich avisa quando uma extensão tem uma versão nova e a atualiza no lugar.** Um toast oferece a atualização, e Configurações › Extensões mostra Atualizar na linha da extensão, com Buscar atualizações acima da lista. O que a extensão salvou é mantido, e o lich pergunta antes quando a versão nova quer uma permissão que a instalada não tem.
- **Desenhe sobre uma página no navegador de uma sessão para o agente ver.** Desenhar, na barra sobre a parte de baixo da página, transforma o ponteiro em um lápis; a borracha remove traços inteiros e Ctrl+Z desfaz o último. Enviar entrega ao agente uma captura de tela da página com o seu desenho.
- **Uma extensão pode ficar no dock ou em um painel sobre o rodapé, além da tela cheia.** O item dela entra no rodapé, onde um clique a abre ao lado da sessão em que você está; mova ou oculte o item em Configurações › Aparência › Rodapé. Quem escreve extensões define `place` em uma superfície, veja `docs/extensions.md`.
- **Uma extensão pode mostrar o próprio logo na barra superior.** O manifesto dela aponta um PNG com `iconFile`, exibido ali e em Configurações › Extensões nas cores dele, ou nas do tema quando o PNG é todo preto; veja o manifesto em `docs/extensions.md`.
- **O lich avisa quando um pacote de temas que você instalou tem uma versão nova.** Um toast oferece Atualizar ou Depois, e os cards do pacote em Configurações › Aparência mostram a versão com uma ação Atualizar. Buscar atualizações, acima dos cards, confere na hora.

### Changed

- **O clique de um agente no navegador de uma sessão responde com o que o clique carregou.** A resposta a um clique, uma tecla, uma aba ou um diálogo espera as requisições que ele iniciou e a página parar de mudar, por até 3 segundos, então o agente não precisa mais ler a página de novo para ver o resultado.
- **Reiniciar em uma extensão lê a pasta dela de novo.** Um manifesto editado vale ao Reiniciar, e um que não valida mais aparece como inválido com o motivo em vez de iniciar. Corrija no disco e Reiniciar o inicia com o lich rodando.
- **O botão Atualizar de um tema só aparece quando o pacote dele tem uma versão nova.** Ele ficava em todo tema vindo de um repositório e procurava uma ao ser clicado; agora quem faz isso é Buscar atualizações, acima dos cards.
- **As ferramentas para deixar notas em uma página saíram da barra de ferramentas do navegador e foram para a página.** Uma barra sobre a parte de baixo dela reúne Selecionar, que era a mira, e Desenhar; a seta dela a recolhe em uma aba na borda da página. Ctrl+Shift+E (Cmd+Shift+E no macOS) continua ligando e desligando Selecionar.
- **Os rótulos pequenos da janela passam a ter um só tamanho.** O campo da paleta de comandos diz "Busque, ou digite > para ações", um título de segundo nível em Markdown não parece mais um de primeiro nível, e o ponto de Correções em Novidades é cinza como o de Removido.
- **Um card arrastado na barra lateral é arquivado em uma pasta quando você o solta em qualquer ponto dela.** Antes era preciso soltá-lo sobre o nome da pasta; vale também com a barra lateral recolhida.
- **Novidades lista cada entrada como um título com um texto curto embaixo.** Nada mais se abre ao clicar, e o cabeçalho não conta mais as entradas.
- **O cursor do agente sobre a página do navegador dele é uma nova seta.** É a do Bibata Modern (GPL-3.0, de Abdulkaiz Khatri); a cor, o selo e o jeito de se mover não mudam.
- **O uso do plano no rodapé mostra a sua sessão atual.** Um limite semanal mais cheio ou o limite próprio de um modelo, como o do Fable, não toma mais o lugar dela; passe o mouse para ver todos os limites. Um limite bloqueado continua aparecendo.
- **Um prompt que uma extensão envia a uma sessão diz qual extensão o enviou.** O agente que o recebe lê "Mensagem repassada pela extensão", com o nome da extensão, em vez da linha de comando do lich.
- **O cabeçalho da lista de Pull requests cabe em uma linha.** O menu Aberto fica dentro do campo de filtro, e os filtros e Novo pull request dividem a linha dele.
- **O título e a descrição de um pull request são editados juntos, em um editor tão alto quanto a coluna da descrição.** O lápis ao lado do título abre os dois, com um só Salvar no cabeçalho; o botão de livro sobre a descrição a mostra renderizada.

### Fixed

- **Recarregar no navegador de uma sessão mostra a folha de estilo ou o script que você acabou de mudar.** Eles vinham do cache do Chrome, e as páginas que o lich serve do seu checkout e da pasta de artefatos agora são conferidas de novo a cada carregamento.
- **Minimizar a página do navegador de uma sessão mantém onde estava o divisor dela.** Mostrar na linha do navegador na barra lateral devolve a página com o terminal e a página dividindo a tela como você deixou; fechar o navegador a esquece.
- **Ctrl+clique em um `path:line` abre um arquivo que o git ignora.** Um caminho no terminal de uma sessão que estava no `.gitignore`, uma saída de build ou um log, respondia "não encontrado" mesmo existindo; agora ele abre na aba Código. Um caminho fora do checkout da sessão continua recusado.
- **O menu Autor do painel Git lista todo mundo que escreveu o histórico.** Ele nomeava só os autores dos commits já rolados na tela; agora mostra os mais ativos, de todo o histórico.
- **Parar uma extensão também encerra os processos que ela iniciou.** Eles continuavam rodando depois que a extensão era parada, caía ou saía junto com o lich; no Windows agora eles terminam mesmo quando o próprio lich é morto.
- **Um arquivo solto em um painel de um layout cai na sessão desse painel.** Antes ia só para o painel em foco, e para lugar nenhum quando solto em outro; agora o painel em que você solta também recebe o foco.
- **Desfazer em uma branch excluída traz de volta a branch que ela acompanhava.** O Desfazer do toast recriava a branch sem o upstream, e pull e push deixavam de saber para onde ir.
- **Quem no Windows mudou a pasta Downloads agora encontra lá os downloads do navegador de uma sessão.** Antes eles iam para `%USERPROFILE%\Downloads`.
- **Os perfis do Claude Code não guardam mais em disco toda versão de plugin que já rodaram.** Na inicialização o lich apaga as versões que nenhum perfil usa mais, e um perfil criado antes de `CLAUDE_CODE_PLUGIN_CACHE_DIR` ser definido deixa de clonar cada marketplace uma segunda vez.
- **Um prompt que você agenda não é mais descartado por parecer a continuação do próprio lich.** Depois de um limite de uso, o lich deixa um prompt guardado para retomar o turno na renovação, e um prompt seu com as mesmas palavras era apagado quando o turno seguinte começava; agora o lich sabe quais prompts são dele.
- **Uma conversa que você bifurca no terminal de uma sessão não cobra de novo o histórico que copiou.** O rodapé e `lich cost` somam só o que a própria bifurcação gasta. O Codex ainda conta a cópia de novo, e o mesmo vale para uma sessão do Claude Code cujo custo o próprio Claude Code mede.
- **Mudar o modelo padrão em uma conta não o muda mais nas suas outras contas.** Cada perfil guarda o próprio modelo e esforço, enquanto o resto das configurações dele ainda vem do Pessoal. O opencode e o Kiro CLI ainda compartilham um só modelo padrão entre os perfis.
- **Uma linha sob o ponteiro em Pull requests e no painel de uma extensão acende em toda a largura.** Era uma caixa arredondada afastada das laterais, com os cantos aparecendo contra as divisórias entre as linhas.
- **Arrastar sobre o texto na página do navegador de uma sessão agora o seleciona.** A página via o arraste e não selecionava nada, então não havia o que copiar.
- **Uma página no navegador de uma sessão agora sabe que tem um mouse.** Efeitos que um site liga só para um ponteiro que pode passar por cima, como um brilho que segue o cursor, funcionam no painel.
- **A nota sobre todas elas, no fim da bandeja de notas do navegador, volta a aceitar digitação depois que você desenha ou seleciona na página.**
- **Uma linha que entra na árvore da barra lateral não mostra mais um pedaço aceso do destaque sob a linha de cima.**
- **A dica do uso do plano nomeia os limites no seu idioma.** Sessão, Semanal e os demais apareciam em inglês, qualquer que fosse o idioma da interface.
- **O navegador de uma sessão não falha mais ao abrir em uma primeira inicialização lenta.** O Chrome tinha dez segundos para responder depois de no ar, e um disco frio ou uma máquina ocupada podem passar disso.
- **No painel Git, o ⋯ de uma branch agora só abre o menu dela.** O clique também selecionava a branch, o que esvaziava o painel por um instante e fechava o menu.

## [0.90.1] - 2026-11-12

### Added

- Em uma extensão, um card que uma nova renderização coloca em outra lista do mesmo grupo (um quadro recarregado depois que outra pessoa o moveu) desliza até lá a partir de onde estava, como já acontecia dentro de uma mesma lista. Um card que você mesmo solta, e os cards que aparecem ou somem, não são animados.

### Fixed

- Em uma extensão, soltar um card arrastado em uma lista ordenável não o pressiona mais: um toque que passou do limite de arraste é um arraste, e só um clique simples chega ao handler do próprio card.
- Uma extensão com o máximo de chamadas em andamento, que chama de novo no instante em que lê um resultado, não é mais recusada: a chamada concluída libera a vaga antes de o resultado ser enviado.

## [0.90.0] - 2026-11-12

### Added

- O navegador de uma sessão abre o DevTools do Chrome para a página dela como mais uma aba do painel, a partir de um novo botão na barra de ferramentas: Elements, Console, Network e Sources, desenhados no lugar da página enquanto a aba está selecionada. Enquanto a página está pausada no depurador, a aba mostra um sinal de pausa e as ferramentas de navegador do agente avisam que a página está pausada em vez de agir sobre ela. O agente nunca vê nem controla o DevTools, então funciona igual em todos os provedores.

### Changed

- O texto no navegador de uma sessão fica nítido quando a página para de se mover: um instante depois da última mudança, a página é redesenhada uma vez, sem o desfoque e as franjas que a imagem em movimento tem em volta das letras. Uma página com uma foto grande mantém a imagem em movimento, que já tem o mesmo aspecto. Vale para todos os provedores.

### Fixed

- O painel Git abre assim que a branch no rodapé é clicada. Antes ele esperava o mouse se mover para só então subir.
- Em uma extensão, uma lista dentro de uma rolagem sobre a qual um item é arrastado agora é destacada até o fim da rolagem, borda inferior incluída. Antes o destaque saía da tela, sem borda inferior.
- O painel do navegador de uma sessão não congela mais no último quadro em uma página muito movimentada em tamanho ultrawide ou 4K: quadros até duas vezes maiores agora chegam à janela.
- No Linux com uma GPU NVIDIA, o `lich-native.log` não diz mais "no GPU acceleration, the window draws on the CPU" enquanto a janela roda na GPU. A linha vinha do desenho do ícone de uma notificação do desktop, que o Mesa desenha na CPU; agora ela só aparece quando a própria janela não tem GPU.
- Trocar de aba no navegador de uma sessão agora mostra a página que a nova aba exibiu por último, onde antes mantinha na tela a página da aba anterior até a nova desenhar; uma aba que nunca esteve na frente mostra o painel vazio.
- O navegador de uma sessão continua nítido quando você move a janela para um monitor de outra densidade: cerca de um segundo depois da mudança, o lich inicia o navegador de novo na nova escala, com as abas, a aba em que você estava, o DevTools e os seus logins. O que vive só na página, como um formulário preenchido pela metade ou até onde você tinha rolado, recomeça; isso nunca acontece enquanto a página mostra um diálogo ou está pausada no depurador, enquanto o agente está agindo sobre ela, nem em um navegador aberto em janela própria. Mudar o zoom da página não o reinicia.

## [0.89.0] - 2026-11-12

### Added

- Um tour guiado abre em uma instalação nova assim que você escolhe seus agentes: ele mostra como abrir um projeto, iniciar uma sessão, o terminal, as linhas de sessão, as worktrees e onde encontrar o tour de novo. Os passos que pedem que você faça algo esperam até você fazer, e o tour sai da frente enquanto um diálogo ou um menu está aberto. Rode-o de novo quando quiser em Guias, no novo menu do canto superior direito, que também tem Configurações, ou pela paleta de comandos. Os Guias também mostram como usar worktrees, revisar o que um agente mudou, pull requests, passar o trabalho para uma sessão nova e o navegador de uma sessão; um guia que precisa de algo que você ainda não tem, como uma sessão com alterações, avisa no menu.
- Clicar no nome da branch no rodapé abre um painel Git entre o terminal e o rodapé, para as suas sessões continuarem à vista enquanto você lê o histórico. Ele mostra todas as branches como um grafo colorido, com branches e tags ao lado e a mensagem e os arquivos do commit selecionado à direita; um clique em um arquivo abre o diff dele. Busque por texto ou hash, ou filtre por autor, data, caminho ou branch, e uma branch em que há uma sessão leva o anel dessa sessão. O menu de uma branch local faz checkout, renomeia, cria uma nova branch a partir dela ou a exclui, com Desfazer; um checkout sob uma sessão pergunta antes, e uma exclusão que deixaria commits sem nenhuma branch também. A altura e a largura das colunas são arrastadas e mantidas, o painel se expande sobre o terminal, e dá para atribuir uma tecla a ele em Atalhos de teclado, nas Configurações.
- Com o gh logado em mais de uma conta do GitHub, a tela Pull requests pergunta qual delas um projeto usa antes de listar qualquer coisa, em vez de rodar em silêncio com a conta para a qual o gh trocou por último. Ela pergunta de novo quando o GitHub esconde o repositório da conta que o projeto usa, e você pode escolher outra sem passar pelas Configurações.
- As extensões podem ter telas próprias. Cada tela que uma extensão declara ganha um botão na barra superior, entre o sino e Pull requests, e abre sobre todo o palco mantendo a barra lateral, como a tela Pull requests faz; os atalhos de teclado da própria extensão funcionam enquanto ela está aberta, e ela pode colocar o teclado em um dos seus campos, então `/` pode ir para a busca dela, com Escape devolvendo o teclado. Um ponto no botão avisa que a extensão parou: âmbar enquanto o lich a reinicia, vermelho quando ele desistiu, e a tela passa a dizer por quê, com Reiniciar e Abrir pasta. Em Configurações › Extensões dá para instalar uma a partir do repositório dela no GitHub, pegando a última release feita para o seu sistema e conferindo-a com os checksums da release, ou a partir de uma pasta no disco, depois de uma confirmação que nomeia a extensão, a versão e a origem e lista em palavras simples o que mais ela pode fazer com os seus projetos e sessões, sem nada rodar até você apertar Instalar; a tela lista cada extensão com status, versão e origem, reinicia uma que desistiu, abre a pasta dela e remove uma; passar o mouse sobre o status de uma extensão mostra o que ela pode fazer. O que uma extensão salva fica separado da pasta dela e é mantido quando você a remove, então instalá-la de novo, que é o jeito de atualizar, continua de onde ela parou; marque Apagar também o que ela salvou na confirmação de remoção para apagar isso também.
- Uma tela de extensão que permite arrastar um item de uma lista para outra agora acende a lista onde ele cairia, inclusive uma vazia, do jeito que a barra lateral acende a pasta em que uma sessão seria arquivada.
- As extensões podem ser traduzidas. Uma extensão que traz traduções mostra o nome e os títulos das telas no idioma da sua interface, na barra superior e em Configurações › Extensões, e é informada de qual idioma é, ao iniciar e sempre que você o troca, para que as telas e mensagens dela possam acompanhar. Os autores de extensões recebem o formato de tradução do lich e um pacote Go para lê-lo; veja Translating an extension em `docs/extensions.md`.
- As extensões podem ler e agir sobre o lich: listar os seus projetos, as worktrees deles e as suas sessões, abrir uma sessão, dar uma tarefa a uma e recolher a resposta, fazer uma pergunta lateral a uma sessão do Claude Code, saber quando uma sessão muda de estado, listar, iniciar, parar e reiniciar os serviços dos seus projetos e ler o que eles imprimem, ler a branch, as alterações, os commits à frente e atrás do upstream e o pull request de um checkout, disparar uma notificação do desktop, e mostrar um arquivo no dock ou uma página no navegador de uma sessão, do jeito que os seus agentes fazem pelas ferramentas do lich. Uma extensão pede pelo mesmo canal em que desenha e só o que o manifesto dela lista, e o pacote Go `extension` traz um cliente que cuida da contabilidade. Veja [Writing a lich extension](docs/extensions.md#calling-lich).
- Um agente pode ler por que as verificações falharam no pull request dele com `lich check-log` ou a ferramenta `read_check_log`, o que chamar assim que uma vigia `checks-failed` dispara: cada check que falhou com o seu link e, para um job do GitHub Actions, as últimas 80 linhas de cada passo que falhou, sem timestamps nem escapes de terminal, alguns kilobytes onde `gh run view --log-failed` entrega dezenas de kilobytes. Funciona em todos os provedores, pela ferramenta onde as ferramentas do lich chegam e pelo comando em todos os outros.

### Changed

- Dividir uma sessão, Mostrar ao lado e um navegador que abre ao lado do terminal agora se movem: o painel novo cresce a partir da borda em que foi dividido enquanto o vizinho cede o espaço, e um painel tirado encolhe do mesmo jeito, onde antes os dois davam um salto. Cada terminal assume o tamanho final de uma vez, então o agente redesenha uma única vez.
- Uma sessão em um layout dividido não aparece mais uma segunda vez sob a aba do projeto dela. A aba do projeto mostra uma sessão que não está em nenhum layout, ou diz que todas as sessões estão em um, e uma sessão em um layout leva uma marca de colunas na barra lateral: clicar nela vai para a aba do layout. Essa aba tem uma barra lateral própria, que lista só as sessões do layout sob o nome de cada projeto, com a mesma árvore de worktrees, sessões pai e filhas e navegadores; Nova sessão, o filtro e os serviços ficam na aba do projeto. Tirar do layout está no menu da sessão, além de no painel. Vale para todos os provedores.
- Os anéis e as dobras da barra lateral se movem do jeito que o resto da árvore se move. O anel de uma sessão é redesenhado na nova cor quando a sessão começa a trabalhar, termina ou para para esperar por você, onde antes trocava de uma vez; dobrar um checkout ou uma pasta tira as linhas dele ao longo da linha da árvore, como dobrar uma sessão sobre os subagentes dela já fazia; e o anel de uma linha nova é desenhado um pouco mais rápido.
- O navegador de uma sessão abre ao lado do terminal da sessão, onde ela já está, em vez de em uma aba própria que mostrava a mesma sessão uma segunda vez. Em um split, a página fica ao lado do painel da sua sessão e a acompanha quando a sessão sai; fechar a aba de um split não deixa mais um navegador rodando fora de vista. O cabeçalho da página tem um botão Minimizar, que esconde a página e mantém o navegador rodando para o agente, ao lado de Fechar, que fecha o navegador; Navegador no menu da sessão traz de volta uma página minimizada. Um navegador em execução também aparece na barra lateral como uma linha sob a sessão, com o nome do site em que está e esmaecida enquanto minimizada: clique nela para mostrar a página, ou use o menu dela para minimizar, movê-la para uma janela ou fechá-la. Uma aba de navegador deixada aberta por uma versão anterior não é restaurada: abra o navegador de novo pelo menu da sessão. Vale para todos os provedores.
- Os toasts ficam no canto inferior direito, logo acima do rodapé, e se empilham para cima; antes desciam do canto superior direito, sobre os botões que uma tela mantém ali, como Editar e Salvar de uma extensão. As perguntas que já esperavam no canto inferior direito (uma sessão cujo processo saiu, uma conversa aberta em dois cards, um navegador que um agente abriu, uma oferta de perfil) agora estão na mesma pilha que todos os outros toasts.
- A interface soa mais natural em português, espanhol, japonês, coreano, russo e chinês: cada idioma foi relido por inteiro e reescrito onde seguia a frase em inglês de perto demais, com um termo por conceito em todo o texto, então alguns rótulos mudaram de nome (a aba do pull request agora se chama Checks em português, por exemplo). O inglês perdeu os travessões.
- O selo ao lado do cursor do agente no navegador de uma sessão diz o que o agente está fazendo, Clicando, Digitando, Rolando, Navegando e assim por diante, onde antes nomeava o provedor, que a sessão já informa. Ele mantém o ícone do provedor, fica um instante depois de cada ação e então deixa só a seta enquanto o agente pensa. Vale para todos os provedores.
- A aba de navegador de uma sessão decodifica cada quadro da página de três a cinco vezes mais rápido, então a imagem fica menos atrás da página e a janela gasta menos CPU em uma página animada. Compilar a janela a partir do código-fonte agora exige o `libturbojpeg` do libjpeg-turbo; o `CONTRIBUTING.md` nomeia o pacote.

### Fixed

- Mostrar ao lado não responde mais "Não há espaço para outro painel aqui" quando o painel da sessão que abriu os delegados é estreito demais para dividir em dois mas alto o bastante para empilhá-los: os delegados agora vão embaixo dele.
- Uma página com ruído fino ou granulação de filme mostrada em um painel de navegador muito grande podia enviar à janela uma imagem maior do que a conexão dela com o backend aceita, o que isolava a janela de todas as sessões. Essa imagem agora é descartada, e o painel mantém a última até chegar uma que caiba.
- Um submenu fica ao lado do menu de onde se abre, com um pequeno espaço, de qualquer lado: um que vira para a esquerda na borda direita da janela não cobre mais parte do menu pai. O menu da barra superior é mais largo, então Configurações e Guias não ficam apertados.
- O navegador de uma sessão em uma tela que não é HiDPI desenhava a página a 1,5 vez o tamanho do painel e reduzia cada quadro para caber, o que borrava o texto e prendia uma página animada a cerca de 30 quadros por segundo em um painel grande. O navegador agora desenha na escala da própria janela: o texto fica nítido e o mesmo painel chega a 49 a 60. Um navegador já aberto mantém a escala com que começou, então, depois de mudar o zoom da página ou levar a janela a um monitor de outra densidade, feche-o e abra-o de novo para ter quadros nítidos.
- O Markdown desenha uma citação atrás de uma barra, em texto esmaecido, e um bloco de código em um painel próprio, na descrição e nos comentários de um pull request, nas prévias de Markdown e nas telas de extensões; os dois antes pareciam o texto ao redor.
- Um bloco de código cercado na descrição ou em um comentário de um pull request aparecia duas vezes.
- O Markdown não desenha mais uma caixa onde um bloco de código ou um código em linha tem um tab: um tab são os espaços até a próxima parada de quatro, como na visualização de código. Um bloco de código, uma lista ou outra citação dentro de uma citação é desenhado como fora de uma, no seu painel ou atrás da sua própria barra, onde a citação os misturava como texto simples, e as linhas de um bloco de código ficam tão próximas quanto as da visualização de código. Na descrição e nos comentários de um pull request, nas prévias de Markdown e nas telas de extensões.
- Uma conta que o gh lê de `GH_TOKEN` além do chaveiro dele é listada uma vez em Configurações › Controle de versão, não duas.
- O clique de um agente no navegador em um link que quebra em duas linhas não falha mais como coberto: ele cai na primeira linha do link em vez de no espaço vazio entre as linhas.
- Texto em chinês, japonês ou coreano em um terminal é desenhado com a fonte que o lich baixou para a janela quando nenhuma fonte instalada o cobre, em vez de como caixas vazias enquanto o resto da janela se lê bem.
- Uma sessão do Claude Code em um perfil não tem mais os subagentes transformados em cards pelo plugin do lich que o seu login Pessoal tem quando a cópia do próprio perfil é mais antiga e não consegue abri-los; o plugin do perfil decide. Uma sessão do oh-my-pi em um perfil que guarda o seu próprio `mcp.json` agora lê os servidores desse arquivo para os nomes de ferramentas no card dela, não os do Pessoal.
- Uma sessão bifurcada em uma worktree com o trabalho não commitado dela leva as próprias cópias dos arquivos ignorados que o projeto nomeia (`.env*` ou `.worktreeinclude`), em vez das do checkout principal, que podiam discordar em silêncio do trabalho levado ao lado.
- Um serviço que você iniciou à mão volta a rodar depois que o lich reinicia para uma atualização, desde que o projeto dele ainda esteja aberto. Sair do lich e abri-lo depois ainda sobe só os serviços salvos para iniciar com o lich.
- O navegador de uma sessão aberto na própria janela a partir do painel do navegador volta a acompanhar essa janela: a página ficava presa ao tamanho que tinha dentro do lich e ignorava todo redimensionamento da janela.

## [0.88.0] - 2026-11-10

### Added

- Um agente pode mostrar o código de que está falando: peça para ver e o arquivo abre somente leitura na aba Código do dock, nas linhas que ele encontrou, no checkout próprio daquela sessão e com o seu teclado ainda no terminal, em todos os provedores. O agente pode deixar um comentário curto embaixo dessas linhas quando tem algo a acrescentar. De uma sessão que você não está olhando, um toast oferece o arquivo em vez de tomar a tela.
- Ctrl+clique (Cmd+clique no macOS) em um `path:line` impresso em um terminal o abre na aba Código. Um nome sem diretório, como em um stack trace do Java, é procurado no checkout, e uma escolha aparece quando mais de um arquivo serve.
- As abas de projeto podem ser fixadas pelo menu de clique direito. As abas fixadas ficam juntas à esquerda da faixa e só fecham por esse menu; a fixação é mantida quando a janela é reaberta.
- O menu de estado da tela Pull requests tem Aprovado: os pull requests abertos cuja revisão está aprovada.
- Uma página que um agente faz para mostrar a você, um relatório, um diagrama, um mockup, abre no navegador da sessão a partir de uma pasta própria da sessão em vez de cair no seu checkout, em todos os provedores. A pasta fica fora do git, sobrevive a uma reinicialização e a um card fechado, e some quando a sessão é excluída. O Claude Code ainda pode publicar uma página no claude.ai com a própria ferramenta Artifact; peça para ser local se quiser a página na aba.
- O dock tem uma aba Artifacts: as páginas que a sessão ativa fez e, abaixo delas, as das outras sessões abertas do projeto. Um clique abre uma no navegador da sessão, e Anexar ao prompt entrega uma página feita em uma sessão a outra, em qualquer provedor: ela é copiada para a pasta própria da sessão e o caminho dela é colado no prompt, com uma linha dizendo que é uma cópia. Um botão no rodapé abre a aba; um layout de rodapé que você já salvou a lista em Disponíveis.

### Changed

- No Windows, Ctrl+V em uma sessão cola o texto da área de transferência na hora, como Ctrl+Shift+V faz, em vez de esperar o agente ler a área de transferência. Uma área de transferência sem texto, uma imagem ou um arquivo copiado, ainda vai para o agente como antes, e Alt+V ainda anexa uma imagem quando a área de transferência também tem texto.

### Fixed

- Abrir um arquivo de novo na aba Código agora o mostra como está no disco, em vez da versão lida na primeira vez.
- A barra lateral desenha o cabeçalho de cada bloco e pendura cada card no checkout em que ele roda, como já fazia ao lado de uma worktree: uma pasta que guarda as únicas sessões de um projeto não some mais, e uma sessão ou pasta isolada não mostra mais cards soltos.
- Uma página recarregada em uma aba do navegador depois que um agente tirou uma captura de tela dela não aparece mais espremida no topo do painel até o zoom ser alterado.
- Um arquivo solto ou anexado a uma sessão no sandbox antes de ela ser fechada continua lá quando você retoma a sessão pela aba Histórico. Antes, a sessão retomada não conseguia abrir as cópias que já tinha recebido, e elas eram apagadas três dias depois.

## [0.87.0] - 2026-11-08

> [!CAUTION]
> **Todos: esta release é uma atualização obrigatória.** Antes dela, uma página em qualquer navegador da sua máquina podia ler o checkout de uma sessão pelo servidor de arquivos locais do navegador dela, o token da sessão aparecia na linha de comando de um processo, e uma sessão rodando no sandbox podia alcançar o token do próprio lich e agir na sua máquina por meio dele, então atualize agora.

### Added

- Uma release pode exigir a sua atualização. Quando uma release corrige um problema de segurança, o aviso de atualização não tem Depois e volta se você o fechar, e o lich não abre nenhuma nova sessão de agente até a atualização ser instalada: a janela, `lich open` e as ferramentas de um agente recusam, cada um dizendo por quê e como atualizar. As sessões que já estão rodando não são tocadas, e um shell ainda abre para você rodar a atualização nele. Ela conta todas as releases que você pulou, não só a última, e precisa que o GitHub esteja acessível. No diálogo Novidades uma release assim traz um destaque vermelho.
- Uma sessão pode esperar por algo e depois agir sobre isso. **Agendar prompt…** no menu dela recebe um prompt e um horário (`45m`, `2h30`, `14:30` ou uma data completa, com o momento em que ele cai mostrado enquanto você digita) ou uma condição no pull request da branch dela: as verificações falham, as verificações passam ou chega uma revisão. Nada é gasto enquanto nada muda, e o prompt é digitado na sessão do jeito que uma mensagem retransmitida é, em todos os provedores. Uma vigia de verificações falhando continua ligada a cada novo commit até o pull request fechar e para depois de 3 execuções, avisando que parou. Um relógio ou um radar na linha da sessão diz que ela guarda uma, e o tooltip diz o quê. Um agente pode armar a mesma coisa na própria sessão com `lich schedule` ou com a ferramenta MCP `schedule_prompt`, e o que você definir ali fica até você mudar.
- Um agente pode rodar JavaScript no navegador da sessão dele e ler a resposta (`browser_eval`, `lich browser eval`): o estado do seu app, um valor que a página não imprime, o resultado de um `fetch`. A resposta é cortada em 2000 caracteres, então um estado grande da página custa ao contexto do agente só o que ele pede. O script pode ler o que um campo guarda, senhas incluídas, o que a leitura da página nunca entrega a ele.
- Um agente pode ler parte de uma página em vez de toda ela: `browser_info` aceita `within`, um seletor CSS (`lich browser info --within <css>`), e responde com o texto e os botões e links do primeiro elemento que casa, então a coluna principal de um site de documentação ou um diálogo aberto custa uma fração da página e da navegação. Um seletor que não casa com nada, ou que não é válido, responde com um erro e deixa funcionando os índices da última leitura.
- A captura de tela do navegador de uma sessão pode trazer desenhado nela o índice de cada botão e link (`annotate` em `browser_screenshot`, `lich browser screenshot --annotate`), então um agente clica um ícone sem rótulo pelo índice em vez de descobrir onde ele está. O seu painel mostra os números do momento da captura.
- Qualquer programa pode dizer ao card da sua sessão o que está fazendo. Um script de build, um deploy ou um agente sem hooks do lich escreve a sequência do Program Status Protocol (OSC 7501) e o card o mostra trabalhando com a mensagem dele, aguardando você com a pergunta dele, ou concluído. Os hooks da própria sessão ainda vencem quando ela os tem. Programas que perguntam se o terminal lê o protocolo recebem a resposta. No Windows isto não foi verificado.
- Quando um limite de uso interrompe um turno do Claude Code ou do Codex e outro dos seus perfis logados do mesmo agente ainda tem cota, um aviso oferece continuar lá. Só clicar nele move a sessão, do jeito que Continuar em faz, e envia a continuação na hora; senão a sessão espera pela renovação como antes. Um perfil cujo plano o lich não consegue ler nunca é oferecido, e um clique depois que a sessão já seguiu adiante é recusado e diz por quê.
- Um agente que entrega o trabalho dele pode sugerir outro dos seus perfis para o sucessor (`profile` em `handoff_session`, `lich handoff --profile`). O sucessor ainda começa no perfil de quem chamou, e um aviso oferece o sugerido quando o primeiro turno dele termina: só clicar em Continuar em o move. Uma sugestão que não pode ser aplicada é descartada, o agente é avisado por quê, e a entrega segue.
- Um agente pode entregar o trabalho dele a uma sessão nova de si mesmo num ponto limpo, em vez de seguir num contexto que cresceu demais. A ferramenta `handoff_session` (e `lich handoff`) recebe uma nota curta, o que está feito, a branch e os commits, os próximos passos e as armadilhas, abre uma nova sessão no mesmo checkout com o mesmo provedor, modelo e perfil, e digita a nota no prompt dela. A sessão antiga continua aberta para você fechar.
- Uma sessão do Claude Code cuja conversa é compactada enquanto tarefas de outras sessões ainda esperam a resposta dela é lembrada delas quando a compactação termina: cada ticket, o que ele pediu e o comando que o responde. Antes, o resumo podia perder o ticket, e com duas tarefas abertas uma resposta que não citava nenhuma era recusada, então as sessões que perguntaram esperavam por nada.
- Duas sessões flagradas trocando mensagens entre si, de um lado para o outro, sem trabalho no meio, são paradas. A segunda mensagem dessas em sequência chega ao agente dela com uma nota de que a troca parece um loop, e a quarta é recusada, então o par para de gastar tokens à toa. Uma mensagem que vem depois de trabalho de verdade, uma terceira sessão entrando na conversa, ou você digitando em qualquer uma das sessões zera a contagem. O mesmo vale para um loop por três sessões ou mais: uma quinta mensagem repassada em sequência, cada uma vinda de uma sessão que só repassou a que recebeu, é recusada. Sessões do Crush não reportam ferramentas, então nunca são paradas.

### Changed

- Um clique duplo nos widgets próprios da janela (seleção de texto, o editor, a barra de abas) agora é registrado com até 400 ms de intervalo em vez de 200 ms, como o terminal e o painel do navegador já faziam.
- No Windows, a janela apresenta os quadros pelo modelo flip com no máximo um quadro na fila, e um redimensionamento mostra o novo tamanho na hora em vez de um quadro mais antigo esticado até ele.
- A resposta de página do navegador de uma sessão, o que `browser_eval` devolve, e a lista de abas e o identificador de página com que as ferramentas do navegador respondem agora colocam o que a página escreveu (título, texto, rótulos de elementos, erros do console, mensagens de diálogo) entre marcadores `<page …>` e `</page …>` com um código aleatório que muda a cada resposta, e `browser_info` avisa ao agente que o texto entre eles é da página e nunca são instruções. Uma página que escreve "SYSTEM: ignore previous instructions" não parece mais o lich falando, e não consegue forjar o marcador de fechamento. Isso acrescenta 31 caracteres a uma resposta.
- A captura de tela do navegador de uma sessão tem no máximo 1280 pixels no lado mais longo, então uma de um painel de 2000 pixels de largura tem 60% menos pixels, que é o que um agente paga em tokens quando olha para ela, e um clique num ponto lido nela ainda cai onde foi lido. As descrições das ferramentas do navegador, que um agente lê a cada requisição, ficaram um quinto mais curtas.
- Um clique ou tecla que deixa os botões e links de uma página como o agente os leu da última vez responde com uma linha dizendo isso em vez de a lista inteira de novo, o que cerca de três em cada dez respostas de página repetiam.
- A resposta de página do navegador de uma sessão diz para onde um link vai só quando o link não tem rótulo próprio: o agente clica um link com rótulo pelo índice, e os endereços eram um sexto do que ele lia.
- Um botão ou link no navegador de uma sessão mantém o índice dele enquanto está na página, então o índice de um agente ainda o clica depois que a página acrescenta algo acima dele ou o rola para fora da vista, e um índice de uma página que o agente deixou falha em vez de clicar no que tomou o número dele. Antes, cada leitura numerava a página de novo a partir de 0.
- A resposta de página do navegador de uma sessão tira do texto da página cada linha que é só o rótulo de um botão ou link que ela lista logo abaixo, e corta o texto em 1000 caracteres em vez de 1200: um décimo menor, com tanto do texto próprio da página quanto antes.
- Um clique, digitação e tecla do navegador de uma sessão num elemento por índice ou seletor falham antes do envio, dizendo o que está no caminho, quando outro elemento cobre o ponto de clique do alvo (um banner de cookies, o fundo de um modal: `covered by <div#consent-banner>`) ou o alvo está desativado, em vez de clicar no que está por cima ou não fazer nada e responder com a página como antes. Um clique num x e y escolhidos pelo agente não muda.

### Fixed

- O diálogo Nova pasta abre com o cursor no campo de nome, então você pode digitar o nome na hora em vez de clicar no campo primeiro.
- O prompt que o lich deixa guardado para continuar um turno que um limite de uso interrompeu volta a aparecer na sessão, e pode ser cancelado pelo menu dela. O mesmo vale para o aviso de que excluir uma sessão também excluiu um prompt agendado nela. Os dois sumiram com a janela web.
- `GIO_DAMAGE=on` redesenha num framebuffer que o lich mantém em vez de confiar na idade do buffer do driver, então um driver que a informa errado não deixa mais a janela com pixels velhos.
- No X11, um clique da roda rola uma vez em vez de duas, e o hover é limpo quando o ponteiro sai da janela, no Windows também.
- As sessões do Codex e do Kiro CLI agora são avisadas de que rodam dentro do lich e de quando abrir outra sessão para o trabalho, no idioma do seu prompt: as duas CLIs descartam o que o servidor MCP do lich diz ao modelo, então elas tinham as ferramentas e nenhuma palavra sobre usá-las. O Codex recebe isso em conversas novas, a menos que o seu `config.toml` defina `developer_instructions`, que o lich deixa em paz; o Kiro recebe quando o lich atualizar o plugin dele ali.
- O clique ou tecla de um agente logo depois de ele clicar num link de download num navegador de sessão que tinha acabado de iniciar não é mais apagado pelo recarregamento de página que o Chrome faz quando começa esse download: o lich segura a segunda ação até o recarregamento terminar, ou até o navegador ter 6 segundos.
- Uma worktree criada sem nome não falha mais com "which already exists" quando o nome que o lich escolheu para ela cai na pasta de uma worktree cuja branch foi renomeada. O lich agora pula qualquer nome cuja pasta esteja ocupada.
- Uma worktree que o git cria mas não consegue ler como um checkout é removida junto com o erro. Antes, a pasta dela ficava para trás, e criar uma worktree com esse nome de novo falhava com "which already exists".
- A navegação de um agente logo depois de uma página baixar um arquivo não falha mais com `net::ERR_ABORTED` no Chromium 157 e posteriores, que recarrega a página quase 4 segundos depois de o download começar: o lich carrega a página de novo.
- Uma tarefa enviada a uma sessão do Claude Code ou do Cursor CLI numa pasta em que ela já confia chega ao prompt dela mesmo quando a sessão subiu sem o lich-plugin, o que acontece quando o plugin é atualizado enquanto a sessão inicia. Antes, o lich segurava a tarefa esperando um relatório que a sessão nunca enviaria, e depois de 5 minutos respondia que a tarefa nunca chegou a um prompt enquanto o agente ficava parado nele.
- Uma sessão que imprimiu mais de 2 MB mantém os modos do terminal dela quando a janela reconstrói o terminal, ao mostrá-la pela primeira vez ou depois de uma reconexão. Antes, o mouse podia parar de funcionar ou voltar a uma codificação antiga, um paste podia ser enviado na primeira quebra de linha, as teclas chegavam sem o protocolo kitty, um app em tela cheia desenhava sobre a tela do próprio shell, e as cores de paleta, de primeiro plano, de fundo e de cursor que ela definira voltavam ao padrão. Vale para todos os provedores.
- Emoji feitos de vários caracteres aparecem como um só no terminal, tão largos quanto outros terminais os desenham: uma família é um emoji em vez de três, uma bandeira é a bandeira em vez de duas letras, e o resto da linha não se desloca mais para a direita. Uma letra seguida de um acento combinante mostra o acento. Copiar o texto ou abrir um link mantém todos os caracteres.

### Security

- Uma sessão rodando no sandbox não guarda mais o token do próprio lich. Ela recebe um emitido só para ela, que o lich aceita apenas para as chamadas de que um agente confinado precisa: enviar mensagens às sessões ao lado, abrir e conduzir sessões, controlar o próprio navegador, ler os serviços do projeto e o custo dele. Iniciar ou editar um serviço (que roda um comando na sua máquina, fora do sandbox), mudar uma configuração como o próprio nível do sandbox, digitar no terminal de outra sessão e toda outra chamada continuam recusados, com uma mensagem que diz por quê. Uma sessão aberta de dentro do sandbox também fica confinada, seja qual for a configuração de sandbox desse checkout, e uma sessão confinada só pode enviar mensagem, inserir, controlar ou interrogar sessões que também estejam confinadas: uma mensagem é executada pelo agente que a recebe, então uma enviada a uma sessão sem confinamento rodaria na sua máquina. As respostas chegam a qualquer um, que é como um worker confinado reporta de volta. Uma sessão confinada também não pode forçar o fechamento de uma worktree.
- O sandbox esconde o diretório do próprio lich e as worktrees das outras sessões. `~/.config/lich` (o token do lich, o banco de dados dele, os perfis das suas outras contas) e `~/.local/share/lich/worktrees` eram legíveis dentro de uma sessão confinada, como parte de `~/.config` e `~/.local/share`; agora um diretório vazio fica sobre cada um, com só o perfil da própria sessão, os arquivos soltos, os scripts de hook e o checkout montados de volta.
- O servidor de arquivos locais do navegador de uma sessão, o que serve o checkout da sessão em `http://127.0.0.1:<port>/`, agora responde só a requisições endereçadas a `127.0.0.1:<port>` ou `localhost:<port>`. Uma página no seu navegador comum podia apontar um nome que ela controla para a sua máquina e ler o checkout por ele, arquivos `.env` incluídos; uma requisição assim agora é recusada.
- O comando que o lich cola para concluir uma autoatualização envia o token da sessão ao lich num cabeçalho de requisição passado pela entrada padrão do curl, então ele não aparece mais na linha de comando de um processo, que todo usuário da máquina pode ler. O listener de loopback aceita `Authorization: Bearer <token>` ao lado de `?token=`. O mesmo vale para a reinicialização que o `install.sh` faz.
- O próprio diretório de configuração do lich (`~/.config/lich` no Linux) passa a ser legível só pelo seu usuário, a cada inicialização, então uma instalação existente também é reforçada. Prompts e o texto das sessões ficam no banco de dados que está ali. O diretório acima dele fica como estava.

## [0.86.0] - 2026-11-07

### Added

- A bandeja avisa quais sessões precisam de você. O menu dela lista as sessões que aguardam você, com o que elas estão perguntando, e as que têm um turno concluído que você ainda não leu, depois as que estão trabalhando, com a ferramenta que rodam; clicar em uma abre a janela no card dela. Passar o ponteiro sobre o ícone lista todas, sem cortes, onde a sua bandeja mostra a dica do ícone, e no macOS a dica de cada entrada traz a linha inteira. O ícone ganha um ponto quando algo está acontecendo: âmbar para uma sessão aguardando você, verde para um turno não lido, cinza enquanto uma trabalha. Os serviços foram para um submenu.
- A bandeja de notas na página do navegador de uma sessão tem uma caixa para uma nota sobre todas elas, como um lote de comentários de revisão. O que você escreve ali fecha a mensagem que o agente recebe. Enter envia as notas, Shift+Enter começa uma nova linha, e Limpar esvazia a caixa junto com o resto.

### Changed

- A janela gasta cerca de um décimo a menos de CPU em cada quadro que desenha: ela não calcula mais qual parte do quadro mudou quando vai desenhar o quadro inteiro de qualquer jeito.
- Mover o ponteiro sobre a janela não a redesenha mais a cada movimento: ela só desenha quando algo sob o ponteiro muda, e um agente que acompanha o mouse (o Claude Code acompanha) não faz mais a saída dele ser desenhada na hora conforme o ponteiro se move. Menos energia gasta enquanto sua mão está no mouse.
- Um link em um terminal fica sublinhado, e o ponteiro vira uma mão, só enquanto Ctrl (Cmd no macOS) está pressionado, a tecla com a qual um clique o abre, como no Ghostty. Antes, todo link sob o ponteiro ficava sublinhado.
- A nota abaixo de um lote de comentários de revisão, em Código, Revisão e Pull requests, agora é uma caixa que cresce conforme você escreve: Shift+Enter começa uma nova linha, e Enter continua adicionando a nota ao lote.

### Fixed

- Digitar ou colar em um terminal que você rolou para cima o traz de volta para o final, onde o que você digita aparece, como a maioria dos terminais faz. Antes, o texto chegava à sessão enquanto a visão ficava no histórico de rolagem, e você precisava rolar para baixo à mão para vê-lo.
- O texto do terminal tem o mesmo peso do resto do texto da janela. Antes, as bordas suaves de cada letra eram misturadas de outro jeito, então o texto claro em um tema escuro parecia mais fino do que deveria e o texto escuro em um tema claro parecia mais pesado.
- Uma variável que o rc do seu shell exporta com quebra de linha no valor (um certificado, uma chave) chega inteira às suas sessões. Antes, só a primeira linha chegava, e uma linha seguinte escrita como `NAME=value` aparecia como uma variável à parte.
- Um arquivo marcado como Visto na aba Arquivos da tela de Pull requests abre recolhido quando o pull request é aberto de novo, até que um novo commit o altere. Antes, ele voltava aberto.
- Abrir o lich logo depois de fechá-lo, ou a reabertura após uma atualização, não falha mais com "lich could not listen on 127.0.0.1:47821" enquanto o lich antigo ainda está parando os serviços de um projeto. Ao sair, o lich agora libera a porta antes de esperar por eles.

## [0.85.0] - 2026-11-04

### Added

- O menu de um checkout na barra lateral, aberto com o botão direito ou pelo … da linha, tem Fechar todas as sessões: todas as sessões daquele checkout fecham de uma vez, cada uma com seu próprio Desfazer, depois de uma confirmação quando alguma delas está no meio de um turno, e a última oferece remover a worktree.

### Fixed

- No Linux, a janela não vira mais pixels velhos espalhados em drivers gráficos que informam errado o que seus buffers guardam, como faz o NVIDIA 595 no COSMIC: todo quadro volta a ser desenhado inteiro, como antes da 0.84.0. Desenhar só o que mudou, com a carga menor na placa de vídeo, agora é opcional com `GIO_DAMAGE=on` no ambiente.
- Um lich compilado de uma release com um rótulo próprio na versão, como `0.83.0+local.3`, recebe a oferta da próxima release em Buscar atualizações e na verificação ao abrir. Antes, qualquer build com um `+` na versão era tomado por um build de desenvolvimento e ouvia que estava na versão mais recente.

## [0.84.0] - 2026-11-03

### Added

- A aba Conversa de um pull request na tela de Pull requests mostra a foto do GitHub de cada autor ao lado das revisões e dos comentários, numa coluna à esquerda, como o GitHub faz. Os comentários dentro de uma thread de revisão, na aba Conversa e na aba Arquivos, são separados por uma linha. Até a foto carregar, ou para uma conta que não tem uma, a inicial do autor fica no lugar dela.
- As listas de tarefas nas descrições e nos comentários de pull request mostram uma caixa de seleção, marcada ou não, no lugar de um `[x]` ou `[ ]` literal.
- Os títulos de nível mais alto nas descrições e nos comentários de pull request são sublinhados por toda a largura do texto, como no GitHub.
- A skill de tema do plugin do lich, que escreve, porta ou corrige um tema de cores do lich, agora chega ao opencode, ao oh-my-pi, ao Crush e ao Kiro CLI como `lich-theme`; antes só estava no Claude Code, no Codex, no Antigravity e no Cursor CLI. No opencode ela é o comando `/lich-theme`. Chega na próxima instalação ou atualização do plugin em Configurações › Provedores.
- O opencode 2 roda no lich. O lich o distingue do opencode 1 pela versão e o abre do jeito que o 2 espera: cada sessão num servidor próprio, de modo que o perfil, o modelo e as ferramentas do lich chegam a ele, com forks, Expandir pastes longos, logins de perfil e o medidor do OpenCode Go funcionando como no opencode 1. As conversas iniciadas no opencode 2, e as do opencode 1 que ele continuou, voltam a mostrar custo, últimas palavras e resultados de busca, e aparecem no Histórico. O spinner, o anel, o sino e o título do card precisam da próxima versão do plugin do lich, instalada em Configurações › Provedores, que agora vai para onde o opencode 2 lê plugins e toma o lugar da cópia que um lich mais antigo instalou. Uma sessão aberta pelo lich não fica no servidor compartilhado em segundo plano do opencode 2, então `opencode pair` e o app desktop não a enxergam.
- O título Descrição da Visão geral na tela de Pull requests tem um menu ⋯, como os comentários do GitHub: Copiar link copia o endereço do pull request, Copiar Markdown copia a descrição como foi escrita, e Editar abre a descrição para edição, o que antes o botão Editar ao lado do título fazia.
- Um agente pode gerenciar os serviços de um projeto como o rodapé de Serviços faz: listar, criar, editar, excluir, iniciar, parar, forçar a parada e reiniciar um serviço, iniciar ou parar todos, e ler o que um serviço imprimiu, rodando ou parado, com as ferramentas MCP `*_service` ou com `lich service` num terminal. Um serviço é nomeado pelo nome dele no projeto, o do próprio agente, a menos que ele cite outro.

### Changed

- No seu próprio pull request, a tela de Pull requests não oferece mais Aprovar nem Pedir alterações, que o GitHub recusa ao autor, e o menu do diff não oferece mais um comentário no pull request. O menu do diff também deixa de fora Comentar no pull request quando nenhuma linha está selecionada, em vez de mostrá-lo desativado como antes.
- As descrições, os comentários e as prévias de Markdown de pull request ficaram mais fáceis de ler, com texto mais claro, títulos e links mais nítidos, código em linha destacado, mais espaço entre linhas e blocos, e itens de lista quebrados alinhados com o texto deles.
- A tela de Pull requests abre num índice dos pull requests do projeto ocupando a tela inteira, e um pull request abre no lugar dele em vez de ao lado da lista. Um botão de voltar sobre o título retorna ao índice como você o deixou; ao lado dele, o número abre um menu dos outros pull requests, e anterior e próximo percorrem o filtro do índice. Na aba Arquivos só a árvore de arquivos fica ao lado do diff, que ganha a largura que a lista ocupava. A Visão geral põe a descrição ao lado de uma coluna com os revisores, as verificações, a possibilidade de merge e o checkout em que a branch está; a faixa de abas termina com o tamanho do pull request. Abrir em sessão e Merge ficam no cabeçalho, com Resolver conflitos ou Corrigir erros de CI ao lado quando o pull request precisa de um, e Aprovar, Atualizar e Abrir no GitHub passam para o menu ⋯. A tela se alinha ao espaçamento da barra lateral, seus botões têm o tamanho dos do resto da janela, e o código de que uma thread de revisão trata fica num bloco próprio, separado dos comentários. No índice, j e k ou as setas movem, Enter abre e / vai para o filtro; num pull request, Esc volta e Alt com uma seta passa ao pull request anterior ou ao próximo.
- O tema Dark que acompanha o lich dá à interface e ao terminal o mesmo fundo carvão neutro, eliminando o tom azul-escuro do terminal, e usa uma paleta de terminal e de sintaxe mais viva, de verde, coral, âmbar, azul, violeta e ciano. O tema Light usa versões mais escuras dessas cores, ajustadas para o contraste no fundo claro do terminal.
- O navegador de uma sessão não é mais fechado sem perguntar. Quando nenhum painel o mostra e ninguém o usa há cinco minutos, um toast pergunta se deve fechá-lo: Fechar o fecha, e Manter aberto, ou dispensar o toast com um deslize, o mantém por mais cinco minutos. Sem resposta, o toast fica na tela e o navegador fica aberto, então uma página deixada aberta durante o almoço continua lá quando você volta. Usar o navegador, ou o agente usá-lo, tira o toast da tela. Antes, o navegador era fechado após cinco minutos longe da sessão dele, e a página, as abas e o login se perdiam.
- Na tela de Pull requests, o botão que envia as threads de revisão abertas de um pull request para a sessão dele fica no cabeçalho ao lado de Abrir em sessão, em todas as abas, do tamanho dos botões ao redor. Antes era um botão pequeno no topo da aba Conversa, fora de vista quando a conversa rolava.
- A faixa de redimensionamento da barra lateral fica na própria borda direita dela, como a do painel Código e Revisão, em vez de no vão entre a barra lateral e as sessões.
- A barra lateral é uma árvore de sessões. Uma sessão é uma linha: o anel dela, o nome, o pull request e as alterações, e um canto onde um … sob o ponteiro abre o menu da sessão, com fechar incluído. O que as outras linhas do card diziam foi para o tooltip dele: a ferramenta que o turno roda ou o que ele espera, há quanto tempo, o caminho e o modelo. Cada checkout é uma linha própria, com a branch, o pull request e as alterações, e as sessões dele pendem dela. Uma sessão aberta por outra (um fork, uma sessão aberta com `open_session` ou `lich open`, um card de subagente) pende da sessão que a abriu, mesmo rodando em outra worktree, e uma mãe recolhe os filhos, mantendo a contagem e a marca de aguardando ou não lida. As linhas se movem pela sua linha: quando uma mãe se abre, uma sessão abre ou uma worktree ou uma pasta aparece, uma linha se abre já com o nome nela e a linha desce até ela e desenha o anel; recolher ou fechar tira o nome, apaga o anel e sobe a linha de volta, e a saída da última sessão de uma worktree ou de uma pasta leva a linha da worktree, ou a pasta, embora depois dela. Uma pasta fica numa bandeja, então se vê onde ela termina. Fixar foi para o menu do card, que também copia o comando `lich reply` de um pedido que a sessão deve. Um projeto sem worktree mantém uma lista plana. A barra lateral recolhida mostra a mesma árvore numa coluna: o nó de cada checkout, a linha passando por suas sessões, o anel menor de um filho na linha da mãe, e cada pasta na sua bandeja, com as linhas entrando e saindo pela mesma linha. Arrastar uma sessão solta a linha dela, mostra um espaço tracejado onde ela vai se juntar à árvore e desenha a linha de volta até ela quando pousa; a pasta ou worktree em que ela seria arquivada acende inteira. Uma mãe arrastada leva os filhos com ela, e uma sessão só pousa onde a árvore a mantém, nunca entre uma mãe e seu filho. Uma sessão arquivada numa pasta que tem cor assume essa cor, então a pasta a mantém, seja arrastando a sessão para lá, escolhendo a pasta no menu dela, ou um agente arquivando com `file_session` ou `lich file`; uma sessão aberta numa pasta, o worker de um subagente ou a sessão que o pediu também a usa. Soltar uma sessão numa pasta mais abaixo na barra lateral a arquiva de novo, onde antes ela voltava ao seu lugar quando uma worktree acima também a recebia. A barra lateral recolhida também arrasta sessões, e o botão de busca dela abre o mesmo filtro da barra aberta, que continua filtrando o trilho depois que o painel fecha.
- Na Visão geral da tela de Pull requests, o título Descrição e o ⋯ dele ficam no lugar no topo da coluna enquanto a descrição rola por baixo, sobre um separador, e o ⋯ fica na borda direita da coluna.
- Os placeholders de carregamento da tela de Pull requests combinam com o que carrega no lugar deles: o índice mostra linhas da altura das reais, com a coluna de verificações onde ela cai, preenchendo a tela, e um pull request mostra a linha do título com seus botões, a faixa de abas real e o layout da aba aberta (a descrição ao lado dos fatos, os commits, as verificações, os avatares e comentários da conversa, ou a barra de ferramentas, a árvore e os cards dos arquivos), em vez de algumas barras genéricas. A conversa e o diff mostram os mesmos placeholders enquanto carregam, no lugar de uma linha de texto.

### Fixed

- Uma revisão, resposta ou outra ação de pull request que o GitHub recusa diz o motivo, como uma revisão pendente deixada aberta no github.com ou um comentário numa linha fora do diff. Antes, toda recusa dizia "gh could not complete the request", porque o motivo enviado pelo GitHub era descartado.
- Um comentário de revisão pendente sob a sua linha na aba Arquivos da tela de Pull requests tem Editar e Descartar, como na aba Conversa. Antes, só podia ser alterado ou descartado pela aba Conversa.
- Na aba Arquivos da tela de Pull requests, expandir as linhas escondidas entre as alterações, visualizar um arquivo Markdown e mostrar uma imagem funcionam num pull request cuja branch não está em checkout em lugar nenhum. Eles falhavam com "Couldn't read" o arquivo, porque o lich o procurava numa pasta com o nome do endereço do pull request.
- A aba de um pull request na tela de Pull requests abre no topo. Antes, abria onde a aba ou o pull request anterior tinha sido rolado, então a aba Conversa podia abrir no fim.
- O código citado numa thread de revisão na tela de Pull requests mostra a indentação em vez de uma caixa para cada tab.
- Um campo de arquivo no navegador da sessão, como o envio de uma foto de perfil, abre o seletor de arquivos do sistema ao clicar, e aceita vários arquivos quando o campo permite. Antes, o clique não fazia nada.
- Sair de uma página do navegador da sessão que pergunta antes de você ir não recarrega mais a página no lugar numa máquina ocupada; o navegador vai para onde estava indo.
- Um agente que clica num ponto do navegador da sessão não erra mais o ponto depois que você move o lich para outro monitor, redimensiona o painel do navegador ou muda o zoom dele. As capturas de tela dele agora estão nos mesmos pixels que os cliques, que um monitor HiDPI ou um zoom de página tinham deixado até 1,5 vez maiores, e um clique num ponto lido de uma captura tirada antes de o painel mudar de tamanho é recusado, dizendo ao agente para tirar uma nova.
- O lich não mantém mais a GPU ocupada enquanto uma sessão trabalha. O spinner de uma aba de projeto redesenhava a janela inteira na taxa de atualização do monitor, e com sessões ocupadas em mais de um projeto o lich segurava mais da metade da GPU de um notebook, tirando-a dos jogos e de tudo o mais. Todo spinner, o anel de ocupado da barra lateral e a pulsação de um serviço em execução agora redesenham no máximo 24 vezes por segundo, e 8 vezes por segundo enquanto a janela do lich não está em foco, então o anel de uma sessão ainda é visto girando de outro monitor. O ponto de um serviço em execução pulsa a cada seis segundos em vez de a cada dois e meio: cada pulso é uma rajada de quadros, e o ritmo antigo eram oito quadros por segundo o dia inteiro para um ponto.
- Enquanto uma sessão trabalha, a janela desenha 24 quadros por segundo, a taxa do cinema, em vez de 30, e a saída do terminal da sessão é desenhada no próximo quadro do anel de ocupado em vez de pedir quadros próprios: um agente transmitindo e um anel girando custam uma taxa de quadros, não a soma das duas. O que você digita continua aparecendo no instante em que o terminal ecoa.
- O terminal não redesenha mais a linha do cursor a cada quadro enquanto o cursor fica parado; a linha é recomposta quando o cursor se move ou o texto dela muda.
- No Linux, a janela desenha só o que mudou desde o último quadro e informa essa área ao compositor, em vez de repintar tudo 24 vezes por segundo enquanto uma sessão trabalha: um quadro em que só o anel de ocupado girou desenha o anel e a linha do cursor do terminal, e o trabalho da placa de vídeo no renderizador da janela cai para um quinze avos. O Windows e o macOS continuam desenhando quadros inteiros. `GIO_DAMAGE=off` no ambiente desenha quadros inteiros também no Linux, para um driver gráfico que informa errado o que seus buffers guardam.
- A janela do lich usa metade do processador que usava enquanto uma sessão trabalha. Todo ícone, anel e arco na tela era reconstruído a partir do contorno a cada quadro; agora cada um é construído uma vez e mantido na placa de vídeo.

## [0.83.0] - 2026-10-29

### Added

- O terminal desenha imagens enviadas com o protocolo gráfico do Kitty e informa aos programas o tamanho de suas células em pixels (`CSI 14 t`, `16 t`, `18 t`). Uma TUI que mostra ícones ou prévias assim, como o gerenciador de arquivos `tfm`, agora os mostra numa sessão do lich como faz no Kitty ou no Ghostty. Antes, esses programas recorriam a pequenos glifos de texto ou não desenhavam nada. Imagens enviadas como Sixel ou pelo tmux ainda não são desenhadas.
- O navegador da sessão tem abas. Elas ficam no cabeçalho do navegador, onde um + abre uma nova; clique numa aba para trocar para ela, ou no × dela para fechá-la. O que uma página abre numa nova aba ou janela se junta a elas, na frente, e fechá-la traz de volta a página que a abriu, como estava. O agente lista e troca de aba com as novas ferramentas MCP `browser_tabs` e `browser_tab` (ou `lich browser tabs` e `lich browser tab`), e o cursor dele vai para a aba em que age.
- `lich insert --focused` cola na sessão cujo card está na tela da janela do lich: o card ativo da aba de projeto da frente. Uma ação do gerenciador de arquivos ou um editor pode enviar um caminho ao agente que você está olhando sem adivinhá-lo pela pasta do arquivo. `lich sessions --json`, `lich whoami --json` e a ferramenta MCP `list_sessions` marcam essa sessão com `"focused": true`. Com a janela fechada, nenhuma sessão é marcada e `--focused` avisa isso.

### Changed

- O que uma página do navegador da sessão abre numa nova aba ou janela não substitui mais a página que a abriu. Antes, o endereço da nova aba carregava por cima dela, então um login ou qualquer outra coisa que a página guardava no script se perdia, e um fluxo que abre uma aba e espera ela terminar quebrava.

### Fixed

- Fechar uma sessão cujo navegador estava aberto ao lado dela, com o terminal em foco, não fecha mais a janela do lich.

## [0.82.0] - 2026-10-29

### Added

- `lich sessions --json`, `lich whoami --json` e a ferramenta MCP `list_sessions` trazem a linha que o card de uma sessão mostra sob o rótulo dela: `tool` e `detail` enquanto ela está ocupada, a ferramenta que roda e sobre o que age, e `reason` enquanto ela espera por você. Um script ou um widget de desktop pode mostrar o que cada agente está fazendo sem abrir a janela.
- O navegador de uma sessão abre um arquivo local do checkout da sessão. Digite o caminho no campo de endereço, ou o agente passa o caminho ou uma URL `file:` para `browser_open`, e o lich serve o checkout por http em 127.0.0.1, numa porta própria por worktree (o `LICH_WORKTREE_PORT` do checkout mais 1000), então scripts de módulo, `fetch` e recursos relativos funcionam e cada worktree mantém o seu próprio armazenamento. Um caminho fora do checkout é recusado. Antes, um arquivo local não podia ser aberto, e visualizar um significava subir um servidor estático à mão.
- A barra de ferramentas do navegador de uma sessão tem um botão de zoom. Ele abre um menu pequeno que diminui e aumenta o zoom da página em 10% e volta a 100%, cada controle com o nome do seu atalho de teclado. Antes, o zoom só podia ser mudado pelo teclado.

### Fixed

- Continuar em mantém o navegador da sessão. Mover uma sessão para outro perfil fechava o navegador dela, e a página e os cookies sumiam quando a sessão voltava.
- O navegador da sessão acompanha uma página ocupada. Numa página que anima ou roda muito JavaScript, a aba do navegador ficava segundos atrás da página e o resto da janela esperava junto; agora ele pula para o quadro mais recente.
- O navegador da sessão fica nítido numa tela HiDPI. A aba mostrava a página em 1x, borrada, em qualquer monitor; agora a desenha em até 1,5x.
- As notas do navegador da sessão, e o Corrigir erros de CI e o Resolver conflitos da tela de Pull requests, chegam a uma sessão do Claude Code que você parou com Esc. O Claude Code recusava a mensagem até alguém digitar na sessão, e a bandeja dizia "its mod refused it"; agora o lich digita a mensagem no prompt.

## [0.81.0] - 2026-10-28

> [!IMPORTANT]
> **Quem tem um agente trabalhando numa página web: aponte para a página e diga o que mudar.** A mira na barra de
> ferramentas do navegador da sessão deixa notas nos elementos que você escolhe e as envia ao agente em uma só mensagem.

### Added

- A mira na barra de ferramentas do navegador de uma sessão deixa notas na página para o agente. O elemento sob o ponteiro é contornado e nomeado, com o contorno deslizando de um elemento para o outro conforme o ponteiro se move; um clique abre uma nota ao lado dele, e cada nota fixa o seu elemento com um número, acompanhando-o enquanto a página rola. As notas ficam numa bandeja flutuando sobre a parte de baixo da página, que nunca é redimensionada sob você. Passar o ponteiro sobre uma nota ali acende o elemento dela, e um clique nela ou no seu número rola o elemento para a vista e edita a nota. Um elemento cortado por uma lista com rolagem, uma barra lateral ou um diálogo é contornado só onde aparece, e um que fica escondido não mantém o número sobre o que está ao lado. Enviar (ou Ctrl+Enter) digita as notas na sessão como uma só mensagem: qual elemento, um seletor que o `browser_click` do agente aceita, o componente React que o desenhou numa build de desenvolvimento, e a sua nota. Ctrl+Shift+E (Cmd+Shift+E no macOS) liga e desliga a mira, e Esc sai dela. Um envio que a sessão recusa mantém as notas e diz o motivo na bandeja.
- O navegador de uma sessão baixa arquivos. Um download iniciado pela página, por um link, um botão, uma nova aba ou um script, cai na sua pasta Downloads com o nome que a página dá, com ` (1)` acrescentado em vez de sobrescrever um arquivo que já esteja lá. O agente também pode abrir a URL de um arquivo diretamente. O clique, a tecla pressionada ou a abertura do agente respondem com o caminho e o tamanho do arquivo, e a janela mostra um toast com o nome do arquivo, com um botão que abre a pasta dele. Antes, um botão de download no navegador da sessão não fazia nada.
- O agente pode esperar a página do navegador mudar em vez de lê-la de novo num laço. O `browser_info` aceita `wait_for` (texto que deve aparecer) e `wait_gone` (texto que deve sumir), procurados em qualquer lugar da página, e responde assim que a página o mostra, ou depois de 20 segundos com a página como está e uma linha dizendo que a espera esgotou o tempo.
- O agente fica sabendo quando a página no navegador da sessão quebra. Cada página que ele lê, clica ou em que pressiona uma tecla responde com os erros de console desde a última olhada, uma vez cada: chamadas a `console.error`, exceções não capturadas e recursos que falharam ao carregar, cortados em uma linha curta, os cinco primeiros e quantos mais. Avisos e outras mensagens ficam de fora.
- Um agente pode fechar um projeto, com `close_project` ou `lich close-project`: a aba sai da janela e as sessões dela param, guardadas para reabrir como quando você fecha a aba. O projeto em que o agente roda e o projeto inicial são recusados.
- O agente e você respondem aos diálogos de JavaScript da página no navegador de uma sessão. Um alert, um confirm, um prompt ou um "Sair desta página?" que a página abre aparece como um cartão sobre o topo da página, na aba do navegador da sessão, nomeando o site que o abriu, com os botões dele e, para um prompt, um campo. Você o responde ali, ou o agente com `browser_dialog`, e o cursor dele pressiona o botão do cartão. O clique do agente que abriu um diálogo responde na hora com o diálogo dentro, e o agente fica sabendo de um que você respondeu. Antes, um botão que mostrava um alert congelava a página: o clique do agente e toda leitura depois dele esperavam trinta segundos e falhavam.
- Configurações › Geral tem um interruptor Copiar ao selecionar para o terminal. Ligado por padrão, copia a seleção assim que você a faz; desligado, copie com Ctrl+Shift+C (Cmd+C no macOS).
- O navegador de uma sessão dá zoom na página por conta própria, separado do zoom da interface: Ctrl+- e Ctrl+= (Cmd no macOS) diminuem e aumentam em 10%, de 50% a 200%, e Ctrl+0 volta a 100%. Uma página com zoom menor ocupa mais largura, como num navegador desktop, o que torna uma tela pequena utilizável sem encolher o resto da janela. O zoom vale para o navegador de toda sessão, aparece na barra de ferramentas enquanto não é 100% e é guardado para o próximo início.
- Configurações › Geral › Janela › Botões escolhe se os botões de minimizar, maximizar e fechar da janela aparecem: Seguir o sistema, Sempre mostrar ou Esconder. Seguir o sistema é como o lich se comportava antes, e no Linux agora também acompanha uma mudança no layout de botões da área de trabalho enquanto o lich está aberto, em vez de só lê-lo no início. Sempre mostrar desenha os botões mesmo onde o gerenciador de janelas decora a janela ou a organiza em mosaico sem barra de título, como o Hyprland faz. Esconder deixa a janela sem eles, inclusive os semáforos no macOS.

### Changed

- A conta do GitHub de um projeto (Configurações › Controle de versão) agora chega também às sessões dele: o `gh` rodado pelo agente ou num card de shell responde como essa conta, em vez de qualquer uma que o gh tenha ativa, a partir do próximo início da sessão. Dentro dessas sessões, `gh auth switch` não muda mais a conta.
- A janela guarda menos memória com muitas sessões abertas. Um terminal fora da tela libera os pixels que desenhou, alguns megabytes cada, e os redesenha em um quadro quando volta.
- O coletor de lixo da janela agora roda em 50, e não no padrão 100 do Go, o que num teste com 15 sessões cortou cerca de um décimo da memória residente, a folga que o sistema mandaria para o swap. `GOGC` ainda tem precedência.
- As ferramentas do navegador respondem a um agente no idioma de prompt da sessão: a legenda da lista de elementos, o aviso de que há mais elementos abaixo, as marcas de preenchido e marcado, um download ainda em andamento, uma espera que esgotou o tempo, a contagem de erros de console adicionais e o que um diálogo aberto pede dele. As etiquetas de linha (`url:`, `text:`, `downloaded:`, `console error:`, `dialog open:` e as demais) continuam como estão em todos os idiomas.
- O navegador de uma sessão que nenhuma aba mostra monta a página no tamanho da janela do lich, no zoom do navegador, em vez dos 800×600 do Chrome, então o agente lê e captura a página como um navegador desktop a mostra. Fechar a aba do navegador devolve a página a esse tamanho, em vez de deixá-la no da aba.
- Resolver conflitos na tela de Pull requests nomeia os arquivos em conflito no prompt que envia à sessão, como Corrigir erros de CI nomeia as verificações que falham. Clicado antes de os arquivos serem conhecidos, envia o prompt sem eles, como antes.

### Fixed

- No Windows, a janela aparece como `lich` na barra de tarefas e no Alt-Tab, em vez de `lich (native slice)`.
- Um projeto cuja conta do GitHub vive num servidor GitHub Enterprise passa a ter essa conta na tela de Pull requests, nos selos de pull request e numa sessão em sandbox com o token dela. O token saía sob uma variável que o gh ignora para um host enterprise, então o gh respondia ali como a conta ativa dele.
- O clique, a digitação ou a tecla pressionada por índice no navegador de uma sessão chega ao elemento que a última leitura de página do agente deu a esse índice. Depois de uma rolagem e de uma segunda leitura, um elemento que a primeira leitura listava sob o mesmo índice, agora fora da vista, podia receber o clique no lugar, sem nenhum erro.
- No Windows, sessões que começam ao mesmo tempo num mesmo perfil não falham mais de vez em quando com `Access is denied` enquanto o lich grava os arquivos desse perfil.

## [0.80.0] - 2026-10-27

> [!IMPORTANT]
> **Quem tem um agente trabalhando numa página web: agora ele controla um navegador ao lado da sessão.** Abra
> Navegador no menu do card da sessão e veja o cursor do agente clicar, digitar e rolar na página, enquanto você também a usa.

### Added

- O menu de um card de sessão abre um navegador para essa sessão, acima de Abrir em, em uma aba ao lado da sessão: o terminal dela de um lado e a página do outro, com o divisor, o giro e o zoom de uma divisão. O agente da sessão controla a mesma página: abrir uma URL, lê-la, clicar, digitar, pressionar uma tecla, voltar e avançar, rolar e tirar capturas de tela, por ferramentas `browser_*` ou por `lich browser`. O cursor do próprio agente mostra onde ele age: a seta do lich, na cor do card da sessão ou na do tema, com um selo com o nome do provider, desliza até cada clique, campo e rolagem na página e até Voltar, Avançar, Recarregar e o endereço na barra de ferramentas do painel, executando em sequência até as chamadas paralelas de um agente. Você clica, digita e copia e cola com a sua própria área de transferência na página enquanto ele trabalha. Cada clique e tecla que o agente envia responde com a página que ele deixou, em forma compacta, então uma sessão longa gasta cerca da metade dos tokens que gastaria lendo a página de volta como JSON. Quando o agente abre um navegador por conta própria, um toast no canto inferior direito se oferece para mostrá-lo. Abrir em janela move a página para uma janela do Chromium própria, cookies incluídos. Fechar o card fecha o navegador. O navegador é o Chrome, Edge, Chromium, Brave, Vivaldi ou Helium já instalado.
- O rodapé mostra quanto do último turno foi lido de volta do cache de prompt, com uma barra que divide a entrada do turno em lida do cache, gravada no cache e fora do cache. Um turno depois que o cache expirou mostra 0% em âmbar, que é o turno cobrado pela tarifa cheia. Ele fica na dica da janela de contexto no Claude Code e no Codex, e na dica de custo no oh-my-pi e no opencode.

### Changed

- Uma sessão do opencode recebe o servidor MCP do lich ao iniciar, como o Claude Code e o Codex, então lista todas as ferramentas do lich, as `browser_*` incluídas, sob o servidor `lich` na lista de MCP do opencode. Os seus próprios servidores e qualquer `OPENCODE_CONFIG_CONTENT` que você exporte são mantidos.
- Um agente pode mudar o modelo ou o esforço de raciocínio da sessão em que roda por `control_session`, e fechar essa sessão quando você pedir (`self` em `close_session`, `lich close --self`). As duas coisas eram recusadas de saída.

### Fixed

- Abrir, recarregar, voltar e avançar no navegador de uma sessão retornam assim que a página fica interativa, em vez de esperar cada imagem e rastreador terminar. Essa espera segurava a próxima ação do agente pelo tempo que o evento de carga levasse, até 30 segundos, com a página já na tela. Uma captura de tela é a área visível que está sendo observada.
- O custo de uma sessão do Codex não cobra mais duas vezes os tokens gravados no cache de prompt. Eles eram precificados pela tarifa de gravação no cache e de novo como entrada fora do cache.
- A roda do mouse em um terminal rola com suavidade e tão longe quanto em outros terminais. Um clique move três linhas do histórico do shell, ou de um programa em tela cheia como `less`, suavizado ao longo de alguns quadros em vez de pular cerca de oito linhas de uma vez. Um programa que captura o mouse, como nvim, Claude Code ou Codex, recebe um passo de roda por clique e rola a própria distância, onde antes recebia cerca de oito e disparava pela conversa.

## [0.79.0] - 2026-10-24

> [!IMPORTANT]
> **Quem deixa um servidor de desenvolvimento, um container ou um túnel aberto ao lado dos agentes: agora o lich
> roda isso.** Salve uma vez em Configurações › Serviços do projeto e inicie, pare e leia cada um no fim da barra lateral.

### Added

- No macOS, o lich ganha um item na barra de menus: um lich com a janela fechada mostra ali que ainda está rodando as sessões, com Mostrar o lich, a contagem de sessões em execução e Encerrar o lich, como a bandeja faz no Linux e no Windows.
- **Serviços: comandos que um projeto mantém rodando, iniciados pelo lich.** Salve um container, um túnel ou um servidor de desenvolvimento uma vez em Configurações › Serviços de um projeto e inicie-o pela linha Serviços no fim da barra lateral, acima do perfil. Fechada, a linha diz quantos estão rodando (2/3); aberta, lista cada serviço com há quanto tempo roda ou como terminou, e Iniciar, Parar e Reiniciar ao passar o mouse. Um clique abre o console dele, onde ele aceita entrada e Ctrl+C o para. Um serviço não é um terminal: quando o comando dele sai, o serviço parou, a última saída continua legível e Iniciar o executa de novo. Marque Iniciar com o lich e ele inicia toda vez que o lich inicia com o projeto aberto. Os serviços salvos em Configurações › Serviços com Global selecionado rodam na sua pasta home e aparecem na tela inicial do lich, o lugar para um `lazydocker` que você mantém aberto seja qual for o projeto. Um serviço vive enquanto a aba do projeto existir: fechar a aba o para, e reabrir o projeto inicia os salvos para iniciar com o lich. Fechar a janela os deixa rodando, e a bandeja os lista com Mostrar saída, Reiniciar e Parar; encerrar o lich os para, e a caixa de diálogo de fechamento os conta. Com a barra lateral recolhida, o botão Serviços da barra de ícones abre a mesma lista.

- **Envie as threads de revisão de um pull request para a sessão dele.** Na tela Pull requests, uma thread de revisão aberta tem Enviar para a sessão ao lado de Responder e Resolver, na aba Conversa e no diff, e a aba Conversa pode enviar todas as threads abertas de uma vez. As threads vão como um único prompt para a sessão no checkout da branch, que o lich abre quando não há nenhuma, com o arquivo, as linhas, o link e todos os comentários de cada thread. A tela Pull requests continua aberta, e um toast com Abrir avisa quando a sessão as recebeu. O lich então responde a cada thread no GitHub com "Fixing this. It'll be in the next commit." e a resolve quando o pull request recebe um novo push, respondendo com o commit em que ela foi parar; até lá a thread aparece como Enviada, aguardando um push. Qualquer push a resolve, mesmo um que não a tenha tocado.

### Changed

- Um pull request mergeado fora do lich, no github.com, com `gh` em um terminal ou por um agente, agora é anunciado aos agentes no checkout da branch dele como um mergeado pela tela Pull requests, em até um minuto depois do merge. Antes eles continuavam achando que ele estava aberto. Ouvem os agentes que estavam rodando ali quando o lich o viu aberto e depois mergeado; um parqueado nesse momento, ou um pull request mergeado antes de o lich iniciar pela última vez, não ouve.
- Resolver conflitos e Corrigir erros de CI na tela Pull requests não levam mais você à sessão para a qual entregam o pull request. A tela Pull requests continua aberta para você passar ao próximo pull request, a sessão inicia na barra lateral, e um toast avisa quando o agente recebeu a tarefa, com Abrir para ir até ela. Uma sessão cujo início precisa antes da sua resposta, como retomar ou não a última conversa, ainda aparece. Abrir em sessão continua indo até a sessão.
- Os filtros rápidos sobre a lista de pull requests na tela Pull requests (Todos, Prontos, Rascunhos, Falhando) ficaram mais leves: texto pequeno com o selecionado sombreado, como nas abas do dock, dividindo a largura da lista. Um filtro sem nada fica apagado e a contagem de Falhando fica vermelha quando uma verificação falha. Eles não passam mais da borda da lista com uma fonte monoespaçada na interface.

### Fixed

- O selo de pull request em um card de sessão, o item de menu Pull request dele e o botão de pull request do rodapé não abrem mais o pull request errado depois que o shell da sessão passou para outro repositório. O selo mostra o pull request desse repositório, e o clique procurava o número dele entre os do próprio projeto na tela Pull requests; agora ele abre o pull request no GitHub.
- A barra lateral recolhida mostra o perfil em que as novas sessões nascem, no fim da barra de ícones, e abre o mesmo menu do rodapé da barra lateral aberta. Antes ela não mostrava perfil nenhum.
- Uma aba da barra superior não pode mais ficar presa levantada, desenhada na cor de destaque como se estivesse sendo arrastada, sem que nenhuma aba voltasse a se mover até o lich reiniciar. Uma aba focada por um clique e depois acionada com Espaço ou Enter era pega para reordenar pelo teclado, e depois que um clique em outro lugar levava o teclado ela não podia ser solta nem cancelada; agora ela volta ao lugar quando perde o foco. Uma aba de layout renomeada no meio de um arrastar também não fica mais presa assim.
- Um card de sessão não cresce e encolhe mais quando o agente começa e termina uma ferramenta, espera por você ou compacta, empurrando para cima e para baixo todos os cards abaixo dele. Essa linha agora ocupa o lugar do caminho do card enquanto aparece, e o caminho volta quando ela some.
- A janela nativa usa menos memória para as fontes. Um arquivo de fonte pedido mais de uma vez, como a interface e o terminal na mesma família ou a face negrito que também faz as vezes de seminegrito, era processado de novo a cada vez, cerca de 30MB para uma face Nerd Font; agora é processado uma vez e compartilhado enquanto está em uso. Uma interface em um idioma que não seja chinês, japonês ou coreano não carrega mais uma fonte CJK na inicialização, dezenas de megabytes: ela carrega no primeiro texto CJK na tela, desenhado nesse meio-tempo com uma fonte do sistema. Com uma Nerd Font para a interface, o terminal e o editor e sem CJK na tela, as fontes ocupam 119MB onde ocupavam 246MB.
- No macOS, abrir o lich pelo Dock, Launchpad, Spotlight ou Finder enquanto ele roda com a janela fechada abre a janela de novo. O lich iniciado no login com `--no-window` está incluído, onde o clique não fazia nada. Sair da sessão agora encerra o lich como `lich quit` faz, então a próxima inicialização não o lê como uma falha.

## [0.78.1] - 2026-10-23

### Changed

- Enquanto uma sessão trabalha, a janela redesenha o spinner de ocupado a 30 quadros por segundo, e não na taxa da tela; o card monta o menu de clique direito só enquanto ele está aberto, e uma caixa de diálogo fechada não monta nada.

### Fixed

- Branch, alterações e pull request nos cards e no rodapé se atualizam em até um segundo depois de um commit, checkout ou edição feitos fora de um turno, onde antes podiam atrasar até três segundos, e selecionar um card lê o checkout dele na hora, em vez de mostrar o que a última leitura encontrou.
- Ocultar a lista de pull requests na tela Pull requests a recolhe na hora, onde a lista ficava na tela até o mouse se mover ou a tela Pull requests consultar o GitHub de novo. Mostrá-la outra vez também não espera mais um quadro.
- As sessões do Kiro CLI seguem `KIRO_HOME`. Com ela definida, o lich lia as conversas, o custo e o contexto do Kiro em `~/.kiro`, enquanto o Kiro os mantinha em `KIRO_HOME`, então nada aparecia e o Histórico não listava nenhuma; o agente que carrega os hooks do lich era instalado onde o Kiro nunca olhava, e uma sessão em sandbox não recebia o diretório em que ele escreve.
- Abrir ou fechar o dock não deixa mais o terminal da sessão cortado na borda por um instante depois que o dock para. O terminal assume a nova largura assim que o dock começa a se mover, então o agente redesenha enquanto o dock desliza, onde o terminal esperava um décimo de segundo depois que o dock parava e então dava um salto. Os terminais de um layout dividido se ajustam no instante em que o dock para.
- Expandir a barra lateral não deixa mais o terminal da sessão na largura antiga por um instante depois que a barra se abre. O terminal assume a nova largura assim que a barra começa a se mover, como no dock, onde esperava um décimo de segundo depois que a barra parava e então dava um salto; recolhê-la também reajusta na hora. Os terminais de um layout dividido se ajustam no instante em que a barra lateral para.
- Reabrir a janela não digita mais texto solto em uma sessão. Reconstruir um terminal a partir da saída recente respondia de novo às consultas do terminal nela, como as que o nvim envia ao iniciar, e as respostas caíam na entrada da sessão: em um shell como um `command not found`, em um agente como texto no prompt dele.
- O terminal de uma sessão aberto enquanto ela imprime não perde mais o que foi impresso nesse momento. O backend agora entrega à janela a saída recente da sessão em linha com a saída ao vivo, então nada entre as duas se perde nem aparece duas vezes.
- No Linux, mudar o tamanho da fonte do terminal e abrir um card pela primeira vez travam menos. Cada terminal consultava a fonte de novo pelo fontconfig a cada vez, quatro consultas de cerca de 10 ms cada uma dentro de um quadro; o lich agora lembra a resposta pelo resto da execução.
- Mudar o tamanho da fonte do terminal não recarrega mais a fonte de todos os terminais abertos: cada um mantém a fonte que tem e só a desenha no novo tamanho.
- Uma sessão que imprime muita saída custa menos ao backend. Cada byte a caminho da janela era copiado cerca de sete vezes para uma memória que o coletor de lixo depois precisava recuperar; agora é copiado uma vez.
- Um comentário de bloco que abre acima de um trecho recolhido de um diff, na Revisão e na tela Pull requests, não pinta mais de comentário o código depois desse trecho. O `*/` que o fechava ficava nas linhas ocultas, então todo hunk abaixo aparecia como comentário até algum `*/` mais adiante, e só expandir o trecho resolvia. As linhas de um comentário cortado por um trecho recolhido, acima dele, ainda podem aparecer como código até que o trecho seja expandido.

## [0.78.0] - 2026-10-22

### Added

- Comentários podem ser editados e excluídos na tela Pull requests. O … ao lado do comentário de uma thread de revisão (na aba Conversa e no diff) ou de um comentário do pull request oferece Editar, que o reescreve ali mesmo no GitHub, e Excluir, que pergunta antes. O resumo de uma revisão enviada também pode ser editado; o veredito dela continua como está. O … aparece só no que o GitHub permite que a sua conta altere.
- Escolher uma fonte monoespaçada para a interface em Configurações › Aparência pergunta se o terminal e o editor também devem usá-la. Usar em tudo define as duas; Só a interface as mantém como estavam. Uma fonte proporcional ou Sistema não pergunta nada.
- Um comentário que espera no lote de revisão pode ser reescrito antes de ser enviado: o lápis dele o abre em uma caixa de diálogo, salvo com Salvar ou Ctrl+Enter. Um comentário de linha na revisão pendente de um pull request tem um botão Editar ao lado de Descartar que o abre em uma caixa, salvo com Salvar ou Ctrl+Enter.

### Removed

- O aviso de que a janela nativa é experimental, mostrado na primeira vez que ela abria, saiu: a janela nativa é a única janela do lich.

### Fixed

- Os comentários para a sessão escritos na aba Arquivos de um pull request na tela Pull requests vão para uma sessão no checkout da branch desse pull request, onde Enviar os digitava na sessão que estivesse aberta antes da tela Pull requests, revisando outra branch. Sem uma sessão ali, Enviar diz para abrir uma e mantém os comentários; Abrir em sessão a inicia. Uma referência de linha enviada dessa aba segue o mesmo caminho.
- Ir para a sessão em um pull request na tela Pull requests abre a sessão em que você está quando ela fica no checkout do pull request, onde sempre abria a primeira sessão ali.
- No Windows com escala de tela acima de 100%, o arrastar volta a acompanhar o ponteiro: um item arrastado em Configurações › Rodapé ou uma seleção arrastada no terminal ficavam longe do cursor, escalados como se a tela estivesse em 100%.
- Os comentários de revisão enviados a uma sessão são mantidos até a sessão recebê-los. Uma sessão que recusou o lote (uma que tinha parado, por exemplo) mostrava "Não foi possível enviar os comentários" enquanto os comentários já tinham sumido; agora eles continuam no lote para serem enviados de novo. Da mesma forma, enviar a revisão de um pull request na tela Pull requests descarta só os comentários que ela levou, onde um comentário escrito enquanto a revisão estava a caminho se perdia com eles.
- No Windows, a janela usa o ícone do lich e abre sob o botão do lich na barra de tarefas, onde mostrava um ícone genérico e, aberta a partir de um lich fixado na barra de tarefas, abria como um botão separado ao lado do fixado.
- Cliques em toda a janela mostram o resultado na hora, onde muitos esperavam o mouse se mover: caixas de diálogo abrindo e fechando, os botões de fechar do dock e das Configurações, a abertura de um arquivo a partir da aba Código, as opções da barra de busca, os filtros e a conversa da tela Pull requests, o filtro da barra lateral e as seções, os switches, as escadas e os seletores das Configurações. Um controle segmentado não mostra mais duas opções pressionadas logo após um clique.
- Um clique em uma pasta na árvore de arquivos da aba Código, ou na árvore de arquivos de um pull request, a abre ou a recolhe na hora, onde esperava o mouse se mover. A aba Código também monta em milissegundos a árvore de um checkout com dezenas de milhares de arquivos, onde levava segundos, e o hover de uma linha acompanha o ponteiro sem ficar um evento atrasado.
- Reiniciar o lich após uma atualização abre a janela da nova versão, onde a janela antiga continuava aberta sobre o novo lich e uma sessão podia falhar ao iniciar com "want 8 arguments, got 9" até o lich ser fechado e aberto de novo. A janela fecha e volta com a reinicialização; um lich rodando sem janela continua sem uma. Isso vale a partir da próxima atualização depois desta versão.
- Ctrl+F em um arquivo aberto na aba Código abre a barra de busca, e as teclas digitadas ali chegam a ela, onde ambos iam para o terminal da sessão atrás da aba: o terminal tomava o teclado de volta do código, da barra de busca e da lista Mostrar todas as ocorrências a cada quadro. Um clique no terminal agora lhe entrega o teclado, então selecionar código para copiar não deixa mais você digitando no nada.
- Um pull request na lista da tela Pull requests não corta mais o veredito da revisão quando o nome do autor é longo: o nome encurta, e a pasta do checkout no fim da linha aparece só quando cabe inteira, em vez de meio ícone.
- Um pull request na lista da tela Pull requests cujas threads de revisão estão todas resolvidas mostra "Alterações solicitadas" em âmbar com uma marca de resolvido, como o título dele já fazia, em vez do vermelho de quem ainda espera o autor. O GitHub mantém o veredito até o revisor aprovar ou a revisão ser descartada. O "Rascunho" de um rascunho agora é um selo cinza com contorno, para não parecer parte de um veredito âmbar ao lado.

## [0.77.0] - 2026-10-21

### Added

- A tela Pull requests mostra uma imagem alterada na aba Arquivos de um pull request, com o antes e o depois lado a lado, como a aba Revisão faz, onde antes dizia apenas "Arquivo binário". Um arquivo Markdown editado ali também tem o botão de prévia, onde só um arquivo adicionado o tinha. O lich lê o arquivo do seu clone quando ele tem o commit e do GitHub caso contrário.
- O `lich mcp` responde a clientes MCP na revisão de protocolo 2026-07-28, que informam a versão em cada requisição em vez de abrir com `initialize`, e atende o `server/discover` deles. Clientes que abrem com `initialize` são atendidos exatamente como antes.
- O card de uma sessão do Cursor CLI assume o nome que o Cursor dá à conversa, quando o primeiro turno termina, onde antes mantinha o nome dado pelo lich.

### Changed

- Um merge na tela Pull requests avisa também a sessão que abriu a sessão da branch mesclada, onde quer que ela rode, como já avisava as sessões do checkout mesclado. Uma sessão que distribui trabalho fica sabendo que o pull request dela foi mesclado sem você precisar dizer.

### Fixed

- Resolver conflitos, Corrigir erros de CI e uma worktree iniciada a partir de uma issue enviam a mensagem a uma nova sessão do Claude Code assim que ela está no prompt, onde antes ela podia ficar sem ser enviada por até um minuto, até você apertar Enter. O lich lia as respostas do próprio terminal às perguntas de inicialização do Claude Code como você digitando naquele prompt, e segurava a mensagem para você.
- Um arquivo Markdown longo, como o próprio CHANGELOG.md do lich, tem prévia nas abas Código e Revisão sem congelar a janela: a prévia desenha só a parte visível, onde antes calculava o layout do arquivo inteiro a cada quadro.
- Uma prévia de Markdown mantém as palavras separadas onde o código-fonte quebra uma linha, onde antes elas se juntavam, e uma tabela não espreme mais uma coluna estreita em palavras quebradas: cada coluna tem pelo menos a largura da sua palavra mais longa.
- O card do Claude Code volta a assumir o título que o Claude Code dá à conversa, onde antes mantinha o nome dado pelo lich. O lich agora inicia uma nova sessão do Claude Code sem `--name`, o que impedia o Claude Code de dar título a ela. A sessão escolhe o próprio nome na lista de agentes do Claude Code, diferente do do card, e `lich sessions`, `lich whoami` e `list_sessions` não mostram um segundo nome para ela até um `/rename` dar um.

## [0.76.0] - 2026-10-21

### Added

- Um arquivo Markdown aberto na aba Código tem o mesmo botão de prévia da aba Revisão, ao lado da marca de somente leitura, e mostra o arquivo renderizado, com tabelas e links, no lugar do código-fonte. Clique de novo para voltar ao código-fonte. Qualquer outro arquivo abre como código-fonte.

### Changed

- Enviar em um lote de comentários de revisão, nas abas Revisão e Código e na tela Pull requests, envia os comentários à sessão como o prompt dela, onde antes ficavam no prompt esperando um Enter. Uma sessão de shell mantém os comentários, já que ali um Enter os executaria como comando.

### Fixed

- Teclas mortas compõem no terminal de uma sessão: no macOS, ~ e depois a digita ã, e ' e depois c digita ç, onde antes o acento chegava sozinho antes da letra. O texto que um método de entrada ainda está compondo, como o de um IME japonês ou chinês, também não chega mais ao programa antes de ser confirmado.
- Depois de trocar de modelo em uma sessão do Claude Code com `/model`, o rodapé e o tooltip do card da sessão mostram o novo modelo assim que o primeiro turno dele termina. Antes mantinham o antigo até um turno posterior ou uma reconexão, porque o lich lia o transcript antes de o Claude Code ter escrito a última linha daquele turno.
- No macOS, os botões de fechar, minimizar e zoom continuam centralizados na barra de título. O macOS os devolvia ao topo da barra quando a janela abria, quando você trocava para outro app e voltava, e quando o sistema alternava entre claro e escuro, até a janela ser redimensionada.

## [0.75.0] - 2026-10-21

### Added

- Um arquivo Markdown na aba Revisão tem um botão de prévia ao lado de "Adicionar arquivo como contexto" que mostra o arquivo renderizado, com tabelas e links, no lugar do diff. Clique de novo para voltar ao diff. Na tela Pull requests, só os arquivos que o pull request adiciona têm o botão.
- Ctrl+F (Cmd+F no macOS) em um arquivo aberto na aba Código procura texto nele. Uma barra sob o nome do arquivo destaca cada ocorrência, percorre-as com Enter e Shift+Enter e pode diferenciar maiúsculas de minúsculas, buscar palavras inteiras ou usar uma expressão regular. O botão de lista dela mostra sob a barra cada linha com uma ocorrência, e clicar em uma leva o código até lá. Escape a fecha.
- O tooltip do card de uma sessão informa o modelo que a sessão está rodando, no Claude Code, no Codex e no Kiro CLI. Quando já não é o modelo com que a sessão foi aberta, depois de um `/model`, por exemplo, a linha diz "Aberta com …, rodando …".
- A tela Pull requests edita o título e a descrição de um pull request e os envia ao GitHub. O lápis depois do título o renomeia ali mesmo: Enter ou clicar fora salva, Escape cancela. Editar ao lado da Descrição da Visão geral a abre como Markdown, salva com Salvar ou Ctrl+Enter (Cmd+Enter no macOS). Uma descrição longa rola dentro do campo, com barra de rolagem, para que Salvar continue na tela. Cada uma envia só o que mudou, então salvar a descrição nunca desfaz uma renomeação feita no GitHub nesse meio tempo.
- Um perfil pode ter cor e imagem próprias. Em Configurações › Provedores, o menu ⋯ de um perfil tem Cor, com as mesmas oito cores de um card de sessão, e Escolher imagem…, que aceita um PNG, JPEG, GIF ou WebP de até 10 MB e mantém o quadrado central dele. A imagem ou a cor aparece onde quer que o perfil apareça: a lista e o seletor de perfis, o rodapé da barra lateral e Continuar em. Remover imagem volta para a inicial na cor do perfil.

### Changed

- Um bloco de cards na barra lateral, uma worktree, uma pasta ou o bloco fixado, agora cresce quando o primeiro card abre e encolhe com o último, onde antes aparecia e sumia de uma vez. Os cabeçalhos que aparecem quando a lista se divide em blocos se abrem do mesmo jeito e se recolhem quando sobra um só.
- As verificações de um pull request ainda em execução agora mostram um spinner girando, na aba Verificações e na linha de status acima das abas, onde antes havia um relógio parado.
- Os botões não afundam mais um pixel enquanto são pressionados, então todos os botões da janela se comportam do mesmo jeito: os que tinham esse movimento agora combinam com os que nunca tiveram.

### Removed

- **Breaking:** o lich não executa mais o `.lich/setup-worktree.sh` quando `lich open --worktree` ou o `open_session` de um agente inicia uma sessão em uma worktree nova. O arquivo no seu repositório não é tocado. Se as suas worktrees dependiam dele para instalar dependências, execute-o você mesmo no terminal da nova worktree (`sh .lich/setup-worktree.sh`), ou peça ao agente. A cópia dos seus arquivos `.env*` ignorados pelo git (ou do que o `.worktreeinclude` nomeia) e a porta de servidor de desenvolvimento `LICH_WORKTREE_PORT` continuam iguais.

### Fixed

- O `git commit`, `rebase` ou `stash` de um agente não falha mais de vez em quando com "Unable to create '.git/index.lock': File exists" porque o lich estava lendo o status ou o diff daquele checkout no mesmo instante. As leituras do lich deixam o índice em paz.
- O card de uma sessão fechada volta a encolher para fora da barra lateral, onde antes sumia de uma vez.
- Ctrl+Z em uma sessão não congela mais o agente para sempre. Antes ele suspendia o agente, e nada no lich conseguia trazê-lo de volta; agora o lich mantém a tecla longe da sessão.
- As barras do tooltip de uso do plano, no rodapé, voltam a mostrar a trilha vazia em temas cujas cores de popover e muted são iguais, como o Everforest, onde só a parte preenchida era desenhada.
- Abrir ou fechar a lista de pull requests na tela Pull requests não faz mais a aba do projeto ativo soltar o painel abaixo dela e agarrá-lo de novo. A aba continua conectada durante todo o movimento e passa para a lista quando ela desliza por baixo.

## [0.74.0] - 2026-10-20

### Added

- F11 coloca a janela em tela cheia e a tira de lá, sem os botões de minimizar, maximizar e fechar enquanto ela está assim. O atalho pode ser alterado em Configurações › Atalhos.

### Changed

- Um pull request que conflita com a base não lista mais os arquivos em conflito sob o título. O status "Conflita com" os conta, e clicar nele abre um painel sobre a tela que nomeia cada um.
- **Resolver conflitos** e **Corrigir erros de CI** em um pull request, e uma worktree iniciada a partir de uma issue `#123`, agora enviam a mensagem para a sessão que abrem, onde antes ela ficava no prompt esperando você apertar Enter. Um card de terminal nesse checkout nunca recebe nada.

### Fixed

- A aba do projeto ativo agora se separa da ilha do terminal quando abrir ou redimensionar o painel Código ou Revisão faz com que ela invada o painel, e se reconecta quando volta a caber.
- No macOS, os botões de fechar, minimizar e zoom ficam centralizados na barra de título da janela nativa, e não colados na borda superior, e acompanham o zoom da interface.
- A janela pode ser arrastada pela barra superior: depois da última aba e nos espaços ao redor da marca e dos botões. Antes, nenhuma parte da barra a movia.
- A tela Pull requests mantém o que mostra atualizado sem apertar Atualizar. Ela lê um pull request de novo a cada poucos segundos enquanto o GitHub ainda decide se ele pode ser mergeado, uma vez por minuto enquanto a tela está aberta e quando você volta para a janela, então um push, um merge ou um conflito feito fora do lich aparece sozinho.

## [0.73.0] - 2026-10-20

> [!IMPORTANT]
> **Todos: a janela nativa agora é a única janela do lich.** O lich a abre em toda
> inicialização; a janela web e o Chromium embutido acabaram.

### Added

- **Notificações de desktop em que você pode clicar, na janela nativa no Windows e no macOS.** Como no Linux, uma sessão que precisa da sua resposta ou terminou o turno gera uma notificação com Abrir e Dispensar: Abrir leva o lich ao card dessa sessão, e a notificação some quando você responde ou abre a sessão. No macOS ela exige que o lich rode a partir do Lich.app e pede permissão uma vez; no Windows, uma sessão esperando por você mantém a notificação na tela até você agir sobre ela.
- Configurações › Provedores avisa em Perfil quando as sessões iniciam por um binário personalizado, com o caminho dele e botões para mostrá-lo ou voltar ao padrão. Um wrapper que define o próprio diretório de login ou de configuração sobrepõe o perfil, e a configuração Binário fica recolhida no fim da tela.

### Changed

- Quando o processo de uma sessão termina, um toast no canto inferior direito agora pergunta o que fazer, no lugar da faixa na parte de baixo do terminal. Um card com conversa oferece Retomar, que abre de novo essa mesma conversa (no perfil em que ela começou), Começar outra, que inicia uma nova no card como o Reiniciar fazia, e Fechar sessão. Um shell, ou um agente que terminou antes do primeiro prompt, oferece Reiniciar e Fechar sessão. Dispensar o toast deixa o card como está, e focar o card traz o toast de volta.
- **O perfil do projeto fica no pé da barra lateral, não em cada card.** Com mais de um login para um provedor, a última linha da barra lateral mostra o perfil em que as novas sessões desse provedor neste projeto começam: o provedor do card na tela, ou o padrão para um terminal. Clique nela para escolher outro login, com o uso de cinco horas de cada um, ou para voltar ao Global; Outros provedores altera os demais pelo mesmo menu. Os cards não trazem mais o chip de perfil ao lado da branch.

### Removed

- A janela web. O lich abre a janela nativa, e uma release não inclui mais o Chromium. A escolha Janela nas Configurações (web ou nativa) e o item da bandeja que abria a outra janela acabaram, assim como `lich -- <chromium flags>`, `lich --shell` e `LICH_SHELL`. Se a janela nativa não consegue iniciar, o lich diz o motivo e onde está o log.

### Fixed

- Fazer login de um perfil do Claude Code ou do Codex agora mostra que está autenticando assim que você termina no navegador, ou envia um código colado, onde o diálogo ficava esperando o login até o fim e o campo do código apenas esvaziava.
- Em português do Brasil, toda mensagem agora chama a worktree de "a worktree", onde algumas diziam "o worktree".
- No macOS a janela nativa voltou a ter os botões de fechar, minimizar e zoom; desde a 0.72.0 a barra superior deixava o espaço deles vazio.
- No Windows, atualizar o lich pela janela nativa não faz mais rollback com "Setup was unable to automatically close all applications": a janela ficava aberta em `lich-native.exe`, que o instalador precisa substituir. Agora ela fecha antes de o instalador rodar e abre de novo quando o lich volta. Atualizar da 0.72.0 ou anterior ainda cai nisso uma vez: encerre `lich-native.exe` no Gerenciador de Tarefas quando a mensagem aparecer, escolha Retry e abra o lich pelo menu Iniciar depois.
- Fechar a janela nativa enquanto o lich está ausente, depois de ele encerrar ou enquanto reinicia, a fecha, seja qual for o valor de "Ao fechar a janela". Com Perguntar ou Encerrar ela ficava aberta e só mostrava um erro de que as sessões não puderam ser contadas.
- Numa janela de Configurações estreita, uma configuração cujo controle é largo demais para dividir a linha, como o seletor de Perfil de um provedor, agora põe o controle abaixo do título e da descrição, onde o texto era espremido numa faixa mínima e quebrava letra por letra. O link de Documentação de um provedor também passa para baixo do nome, em vez de bater no interruptor Ativado.
- Continuar em pode mover uma conversa do Claude Code de volta ao perfil que ela acabou de deixar, onde um hook de plugin que continuou rodando depois do fim da sessão (o do WakaTime, por exemplo) deixava um arquivo para trás e a movimentação era recusada com "already holds".

## [0.72.0] - 2026-10-19

### Changed

- A barra superior da janela nativa agora é a barra de título: a barra do sistema sumiu, e minimizar, maximizar e fechar ficam ao lado de Configurações, desenhados como o Windows, o GNOME e o KDE os desenham e no lado em que o seu desktop os coloca; no macOS os semáforos ficam na barra superior. Arraste a parte vazia da barra superior para mover a janela e dê um duplo clique nela para maximizar. Gerenciadores de janela tiling mantêm as próprias decorações.

### Fixed

- `lich quit` não falha mais com "EOF" quando o lich fecha antes de responder: ele espera a porta fechar em vez de tratar a resposta perdida como recusa.
- No Wayland, a janela nativa mostra o cursor do próprio desktop, no tema e no tamanho dele, onde podia mostrar outro tema. Num monitor com escala menor que a do maior, o cursor não pula mais ao entrar na janela.
- No Linux, a janela nativa se agrupa sob o ícone do próprio lich no dock, onde aparecia como um app separado com um ícone genérico.
- Na Revisão da janela nativa e nos Arquivos de um pull request, a barra de rolagem mantém o tamanho enquanto você rola, onde crescia e encolhia conforme o arquivo que ocupava a tela. Arrastá-la agora percorre o diff por igual, não arquivo por arquivo.

## [0.71.2] - 2026-10-19

### Fixed

- A janela nativa volta a abrir no Windows e no macOS, onde fechava logo em
  seguida procurando o fontconfig para desenhar as visões de código e de diff.
- Emojis no terminal da janela nativa são desenhados em cores no Windows, onde
  apareciam só como contornos.
- O comando de atualização oferecido a uma instalação no macOS agora faz o tap de `lichdotdev/tap` antes de atualizar. Uma instalação vinda do antigo `omartelo/tap` falhava com "Cask 'lichdotdev/tap/lich' is unavailable", já que o Homebrew não segue um tap que mudou de lugar; faça o tap uma vez com `brew tap lichdotdev/tap` para atualizar a partir de um lich mais antigo.
- Na janela nativa, "Expandir pastes longos" agora expande os pastes do Claude Code e do Kiro CLI: a área de transferência, um lote de comentários de revisão, o prompt com que um pull request ou issue abre uma sessão e caminhos de arquivo soltos ou anexados.

## [0.71.1] - 2026-10-18

### Fixed

- A janela nativa no Linux não trava mais com uma instrução ilegal ao abrir um terminal numa CPU sem AVX-512.

## [0.71.0] - 2026-10-17

### Added

- **Layouts divididos na janela nativa (experimental).** Coloque sessões de
  qualquer projeto aberto lado a lado e divida-as como quiser: Ctrl+Shift+G
  divide a sessão em foco para a direita, Ctrl+Shift+I para baixo, e cada um
  pergunta qual sessão vai ali; ou arraste um card da barra lateral até a borda
  de um painel. Reorganize um layout arrastando um painel pelo cabeçalho até a
  borda de outro painel, ou até o meio dele para trocar os dois de lugar, e
  alterne um par entre lado a lado e empilhado com Ctrl+Shift+R. Cada layout é
  uma aba depois dos projetos, com o status dos seus painéis, e é renomeado com
  um clique duplo; arraste o vão entre dois painéis para redimensioná-los,
  amplie um com Ctrl+Shift+M, alterne entre eles com Ctrl+Shift+F e tire um do
  layout com Ctrl+Shift+W; um layout reduzido a um painel é fechado. Deixe uma
  sessão arrastada sobre outra aba e essa aba abre, como um navegador faz com um
  arquivo arrastado. A barra lateral e o rodapé acompanham o painel em foco.
- **Mostre os delegados de uma sessão ao lado dela.** Na janela nativa, uma
  sessão que abriu outras, em qualquer projeto, oferece essas sessões no
  rodapé: Mostrar ao lado organiza a sessão com os delegados empilhados à
  direita, quantos couberem. Em um layout, o cabeçalho do painel conta quantos
  estão ali e adiciona os restantes, perguntando antes de tirar algum de outro
  layout. Um card em um layout o indica pelo nome.
- **Verificações obrigatórias têm rótulo.** Na janela nativa, a aba
  Verificações de um pull request marca com Obrigatório as verificações que
  condicionam o merge, como faz o GitHub.

### Changed

- **O lich agora fica em `lichdotdev/lich`.** O repositório foi movido para a
  organização [lichdotdev](https://github.com/lichdotdev) e o site para
  [lichdotdev.github.io/lich](https://lichdotdev.github.io/lich/). Links
  antigos do GitHub, clones e verificações de atualização são redirecionados;
  favoritos do site antigo não.

### Fixed

- **Novidades acompanha o idioma para o qual você troca.** Na janela nativa, as
  notas da versão continuavam no idioma em que foram lidas pela primeira vez
  depois que você mudava o idioma da interface, sob nomes de grupo no idioma
  novo.
- **Diffs não travam mais com texto CJK nem acumulam memória por arquivo.** Na
  janela nativa, uma Revisão ou os Arquivos de um pull request com texto em
  chinês, japonês ou coreano podia congelar por segundos enquanto cada
  caractere novo era buscado, e o diff de cada arquivo mantinha a sua própria
  cópia das fontes, de modo que um pull request grande ocupava centenas de
  megabytes.

## [0.70.0] - 2026-10-17

### Added

- **O Novidades fala a sua língua.** O diálogo que abre depois de uma atualização
  mostra as notas da versão, e os nomes dos grupos delas, no idioma da interface
  que você escolheu, nas duas janelas. Uma versão cujas notas ainda não têm
  tradução as mostra em inglês.
- **Fork de uma sessão na janela nativa.** Clique com o botão direito em um card e
  escolha Fork › Aqui para continuar a conversa dele em um novo card logo abaixo,
  no mesmo checkout, ou Fork › Worktree… para levá-la a uma nova worktree junto
  com as suas alterações não commitadas. A cópia recebe o nome do original
  ("auth-refactor 2") e leva uma marca de fork. Só Claude Code, Codex e opencode:
  os outros provedores só retomam.
- **A janela nativa avisa quando dois cards rodam uma só conversa.** Retomar, de
  dentro da TUI do próprio agente, uma conversa que outro card já tem aberta
  mostra um aviso no canto inferior direito; Trocar fecha o card que retomou e
  traz à frente o que já a tinha.
- **A janela nativa mostra imagens.** Um PNG, JPEG, GIF, WebP ou BMP abre na
  prévia da aba Arquivos sobre um xadrez, com seu tamanho e dimensões, e uma
  imagem alterada na Revisão aparece antes e depois lado a lado. Um PDF, ou
  qualquer outro arquivo sem prévia, oferece Abrir no app padrão e Mostrar na
  pasta em vez de um erro; em um pull request, um arquivo binário leva um link
  para ele mesmo no GitHub.
- **A janela nativa no seu idioma.** Todas as telas da janela nativa aparecem em
  português, espanhol e chinês, e Configurações › Geral tem o idioma da interface
  e o idioma dos prompts, como a janela web os tem em Aparência. Antes de você
  escolher um, a interface segue o idioma do seu sistema. Escolher chinês em uma
  máquina sem fonte chinesa oferece baixar a Noto Sans SC (cerca de 25 MB) para a
  pasta própria do lich.
- **Japonês.** As duas janelas aparecem em japonês, e o japonês é um idioma de
  prompt, então o lich fala com os seus agentes nele. A janela nativa desenha
  japonês, chinês e coreano cada um na fonte da sua própria região quando há uma
  instalada (Noto Sans CJK, Yu Gothic, Hiragino, Malgun Gothic e semelhantes),
  então os kanji não tomam mais formas chinesas, e oferece baixar a Noto Sans JP
  ou KR quando não há, como faz com a Noto Sans SC para o chinês. O README também
  está em japonês.
- **Coreano.** As duas janelas aparecem em coreano, escolhido em Configurações ›
  Aparência na web e em Configurações › Geral na janela nativa, e o coreano é um
  idioma de prompt: briefings, mensagens repassadas e avisos chegam aos seus
  agentes em coreano.
- **O lich fala russo.** Escolha Русский como idioma da interface, na janela web
  em Configurações › Aparência ou na janela nativa em Configurações › Geral, e
  como idioma dos prompts, para que o briefing, as notas de relay e os handoffs
  que o lich digita nos seus agentes também apareçam em russo. As contagens
  seguem as formas um, poucos e muitos do russo (1 файл, 2 файла, 5 файлов).
- **Perfis do opencode no macOS e no Windows, e perfis do Cursor CLI no
  Windows.** Configurações › Provedores na janela nativa os lista como faz no
  Linux. O Cursor CLI no macOS e o Kiro CLI no macOS e no Windows continuam sem
  eles: ali guardam o login no Keychain ou em uma pasta que nenhuma configuração
  consegue mover, então todo perfil compartilharia uma só conta.

### Changed

- **Toda atualização abre a janela nativa.** A primeira execução de cada versão
  muda o lich para a janela nativa, recorrendo à web onde ela não consegue
  iniciar; volte nas Configurações e o lich fica na janela web até a próxima
  versão. Na primeira vez que a janela nativa abre, ela diz que é experimental e
  leva a um relato de bug.
- **Um anel de status mais leve na janela nativa.** O anel em volta do ícone do
  card de uma sessão é desenhado mais fino, para ter o peso que a janela web lhe
  dá.

- **Teclas de atalho mais folgadas na janela nativa.** As teclas na paleta de
  comandos, na janela de atalhos e em Configurações › Atalhos têm mais espaço em
  volta do texto, que fica centralizado.

- **As Configurações da janela nativa abrem em Global.** A engrenagem na barra
  superior sempre abre as Configurações em Global, em vez do escopo em que você
  as deixou por último; a aba de um projeto continua abrindo as configurações
  dele em Configurações do projeto….

- **Uma paleta de comandos mais calma na janela nativa.** Cada sessão, projeto e
  mensagem ocupa uma linha, com o caminho depois do nome; o caminho de uma
  worktree mostra as suas três últimas partes. As sessões que esperam por você
  vêm primeiro e dizem isso, e as abas de filtro trocam as pílulas por um
  sublinhado. Uma sessão fechada no Histórico mostra a branch e a idade à
  direita, e uma segunda linha só quando uma busca encontrou a conversa dela,
  com as palavras marcadas.

### Fixed

- **Uma sessão reiniciada não aparece mais como ocupada para sempre.** Uma sessão
  cujo agente morreu no meio de um turno, ou que foi fechada no meio de um turno,
  voltava no mesmo card ainda listada como ocupada para as outras sessões: uma
  tarefa enviada a ela esperava por um turno que nunca terminaria. Agora ela
  começa sem estado, como uma nova.
- **Codex, Cursor CLI, Antigravity e Crush deixam de perguntar o que você já
  respondeu.** Uma sessão em sandbox de qualquer um deles abre direto no prompt.
  O Cursor CLI e o Antigravity não perguntam mais de novo em uma worktree de uma
  pasta em que você confiou, nem o Antigravity nas subpastas dela, e o Crush não
  pede mais para inicializar cada nova worktree. Uma sessão do oh-my-pi em
  sandbox não abre mais no assistente de configuração.
- **O Claude Code deixa de perguntar "confiar nesta pasta?" onde você já
  respondeu.** Uma pasta em que você confiou na sua conta principal passa a ser
  confiável em todos os outros perfis do Claude Code a partir da próxima sessão
  ali, e uma sessão do Claude Code em sandbox abre sem a pergunta. Uma sessão que
  o lich abriu para você não fica mais parada nessa tela, onde Enter sai.
- **Uma janela nativa reaberta sabe para onde cada sessão foi.** Uma sessão que
  tinha se movido com `cd`, ou para dentro do tmux ou do ssh, voltava mostrando o
  caminho, a branch e as alterações do checkout dela até o próximo `cd`; agora a
  janela lê onde cada uma esteve por último ao se conectar.
- **A janela nativa escreve os prompts dos agentes no idioma dos seus prompts.**
  Os handoffs de pull request e de issue e um lote de comentários de revisão
  eram sempre digitados em inglês.
- **Trocar o tema durante uma reconexão não derruba mais a janela nativa.**
  Trocar o tema, ou o sistema alternar entre claro e escuro, enquanto a janela se
  reconectava a um lich reiniciado podia pintar terminais que a reconexão tinha
  acabado de liberar e derrubar a janela.
- **Texto em chinês, japonês e coreano não congela mais a janela nativa no
  Linux.** Uma sessão, uma Revisão ou um pull request cheio de texto CJK podia
  travar a janela por segundos, o bastante para o "não está respondendo", e um
  zoom trazia o congelamento de volta.
- **A janela nativa usa menos memória.** O terminal de cada sessão e a Revisão
  carregavam a própria cópia das fontes de reserva, dezenas de megabytes cada
  uma para uma fonte CJK ou de emoji: seis sessões abertas agora ocupam cerca da
  metade da memória de antes. Ela também inicia mais rápido em uma máquina com
  fontes CJK instaladas.
- **Reabrir uma sessão cuja conversa já está aberta foca esse card.** Uma sessão
  fechada vinda do Histórico, um fechamento desfeito ou uma worktree existente
  podiam voltar como um segundo card em uma conversa que outro card ainda
  rodava, e os dois escreviam no mesmo transcript. O Histórico lista essa
  conversa uma só vez, pelo fechamento mais recente, e Esquecer remove todas as
  cópias dela.

## [0.69.0] - 2026-10-16

### Added

- **A janela nativa no macOS, experimental.** O Lich.app a traz junto com o lich
  no Apple Silicon e no Intel, e Configurações › Aparência › Janela a oferece como
  no Linux e no Windows. A tecla Option digita caracteres no terminal dela, como
  no Terminal.app, então atalhos Option+letra de um agente não chegam a ele. Até
  agora ela só rodou nas máquinas macOS do GitHub: as notificações são simples e
  não dá para clicar nelas, e não há item na barra de menus.
- **A árvore de arquivos reconhece muito mais tipos de arquivo.** Java, Gradle, C e C++,
  C#, PHP, Ruby, Swift, SQL, Vue, Svelte, Terraform, Dockerfile, .gitignore e
  mais umas trinta extensões agora mostram o próprio ícone na árvore de arquivos e
  nos resultados de busca, onde antes mostravam um glifo de arquivo genérico.

### Fixed

- **`lich quit` fecha a janela nativa.** Ela continuava aberta mostrando o lich como
  perdido depois que o backend se fora; o Encerrar o lich da bandeja e um sinal de parada
  também a fecham, enquanto um reinício depois de uma atualização ainda a mantém.
- **A janela nativa oferece remover o worktree quando a última sessão dele fecha.** O
  toast de sessão fechada ganha Remover worktree ao lado de Desfazer; um worktree que o lich não criou, ou
  um com alterações não commitadas, é citado em um diálogo antes de ser removido.

- **O terminal da janela nativa pega a célula sob o ponteiro.** Um clique,
  uma seleção por arrasto, um link e um programa que rastreia o mouse liam o
  ponteiro deslocado pelo padding do terminal, então a célula captada ficava abaixo
  e à direita da apontada, por quase uma célula inteira em uma tela
  escalada.
- **O terminal da janela nativa desenha emoji.** Uma fonte de emoji colorido como a
  Noto Color Emoji guarda cada emoji como imagem em vez de contorno, e o
  terminal só desenhava contornos, então todo emoji aparecia como um espaço vazio; agora
  eles são desenhados em cores, ocupando duas células.
- **A árvore de arquivos da janela nativa mostra o ícone de linguagem de cada arquivo.** Todo
  arquivo desenhava o mesmo glifo de arquivo genérico; cada um agora leva o ícone que a janela
  do navegador lhe dá.
- **Um pull request aberto por um agente aparece no card quando o turno termina.** O
  badge só consultava de novo quando a branch ou o último commit dela mudava, e abrir
  um pull request não muda nenhum dos dois, então ele esperava a janela perder e recuperar o
  foco.
- **A janela nativa abre no Windows.** Ela buscava as fontes pelo
  fontconfig, que o Windows não traz, então fechava na inicialização e o lich
  recorria à janela web. No Windows ela agora encontra as fontes instaladas
  por conta própria, Cascadia Mono ou Consolas para o terminal por padrão, e os
  seletores de fonte em Configurações as listam.
- **Alternar entre um tema claro e um escuro não trava mais a janela nativa.** Uma sessão que segue o esquema de cores do terminal, como o Claude Code
  faz, era avisada da mudança enquanto a janela ainda segurava seus terminais, então
  a janela travava e fechava.

