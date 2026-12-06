# Instrucoes do Projeto - Bip Connect

## Uso do MCP system-harness

As ferramentas `get` e `do` do `system-harness` recebem `params` tipado como `string`, cujo conteudo textual deve ser um objeto JSON valido comecando diretamente com `{` e terminando com `}`.

NUNCA envie `params` como objeto JSON nativo (causa erro de conversao para System.String).

NUNCA adicione aspas extras nem barras invertidas literais no valor da string (duplo escape causa erro "requires an element of type Object, but the target element has type String").

Exemplos do valor exato da string `params`:
- `window.list`: `{}`
- `screen.capture`: `{}`
- `window.focus`: `{"titleOrHandle":"Bip Connect Admin"}`

## Protocolo de Visao (obrigatorio)

Nunca trabalhe "no escuro" nem declare que uma alteracao de UI/desktop funcionou sem evidencia visual e de runtime.

Sempre execute esta sequencia antes de diagnosticar bugs visuais e **depois** de cada build/alteracao para validar a renderizacao real:

1. `get("window.list")` ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â listar janelas abertas
2. `get("window.focus", '{"titleOrHandle":"Bip Connect Admin"}')` ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â focar a janela
3. `get("screen.capture", '{}')` ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â capturar tela

Use a leitura visual para checar: layout, alinhamento, cores (tema claro/escuro via data-theme), estados de botoes, contadores (Hosts online, Hosts cadastrados, Sessoes registradas), estados de badge (Online, Revogado, Neutro), modais/dialogs e feedbacks de erro.

## Contrato unico Go <-> TypeScript (Wails v3)

Os bindings sao artefatos gerados a partir dos servicos Go (`wails3 generate bindings`). Nunca:
- Mantenha duas arvores de bindings divergentes
- Edite bindings manualmente quando a mudanca pertence ao servico Go
- Declare Window.backend em dois arquivos com assinaturas diferentes (conflito de tipo)

Estrutura real dos bindings (verificada em disco):
- controller-app/frontend/src/bindings/github.com/DevMiguelOliveira/bip-connect/controller-app/
  - adminservice.ts (declaracao unica de Window.backend.AdminService com 12 metodos)
  - authservice.ts (apenas AuthService; nao redeclara AdminService)
  - services.ts (objeto AdminService wrapper)
  - index.ts (barrel de exportacao)
  - models.ts (tipos TypeScript gerados dos structs Go)

tsconfig.json inclui "src" e "bindings". Componentes importam de "./bindings/..." (App.tsx) ou "../bindings/..." (componentes em src/components/).

## Padroes de engenharia desktop (obrigatorio)

1. Diagnostico pela causa raiz (zero gambiarra): reproduza o erro com logs + captura visual antes de codar. Nunca silencie erros (_ = err, catch {} vazio) nem mascare falhas alterando testes.
2. Concorrencia segura: toda goroutine respeite context.Context e encerramento limpo. Libere recursos nativos Win32/DXGI/GDI/WebRTC. Valide com go test -race -count=1 ./... ao alterar estado compartilhado.
3. Arquitetura limpa: separe apresentacao (React/TS), ponte IPC (bindings Wails), servicos de aplicacao (adminservice.go, authservice.go) e dominio/infra (pkg/*).
4. Estado e persistencia: sincronize localStorage com backend Go (AuthService). Trate expiracao/revogacao de token e reconexao WebSocket/TURN com backoff e feedback na interface.
5. Seguranca: credenciais de host sob DPAPI. Tokens fora do repositorio (.env nunca commitado). Validacao SHA-256 em updates. Instalacao limpa via NSIS (sem depender de Go/Node na maquina final).

## Definicao de Pronto (DoD) para qualquer tarefa

Antes de considerar uma tarefa concluida:
- [ ] Codigo compilando sem warnings: go vet ./..., tsc --noEmit, npm run build
- [ ] Testes automatizados passando: go test -count=1 ./..., npm test
- [ ] Verificacao visual real via system-harness (window.focus + screen.capture) confirmando o resultado na tela do Bip Connect Admin quando houver impacto de UI/fluxo
- [ ] Nenhum arquivo que nao deve ser commitado foi adicionado ao staging (.env, data/, *.exe, dist/, build/, VALIDAR_BUILD_OUT.txt)

## Memoria do projeto

Os arquivos de memoria ficam em C:\Users\luism\.claude\projects\D--Projetos-Bip-connect\memory/:
- MEMORY.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â indice de todas as memorias
- fase-1-concluida-bip-connect.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â o que foi implementado e validado na Fase 1
- fase-2-pendente-producao.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â itens restantes para producao (em andamento)
- estado-working-tree-bip-connect.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â estado real do working tree (atualizado em 2026-12-05)
- comandos-validacao-ci-bip-connect.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â comandos e resultados de validacao CI
- correcoes-logout-configuracoes.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â correcoes de logout, token, configuracoes e bindings
- engenharia-desktop-e-mcps.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â protocolo obrigatorio de ferramentas, MCPs e engenharia desktop

## Repositorio

- Caminho raiz: D:\Projetos\Bip-connect
- Branch atual: feat/frontend-ui-ux
- Branch principal: main
- Usuario git: Miguel Oliveira

## Autonomia Operacional, Web e Acesso Multi-Pastas
- **Fora da pasta do projeto:** O MCP `filesystem` fica restrito ao workspace atual (`D:\Projetos\Bip-connect`). Sempre que precisar ler, mover ou validar arquivos em outras pastas (`D:\Projetos`, `C:\Users\luism\Claude`, `C:\Users\luism\Downloads`, `C:\Program Files`), use o MCP `desktop-commander`.
- **Acesso a Web e Documentacao:** Antes de improvisar configuracoes de Wails v3, NSIS, Cloudflare Workers, Pion WebRTC ou SignPath, consulte a documentacao oficial usando `WebSearch` / `WebFetch`, `playwright-flow` (Edge) ou `curl.exe` via `desktop-commander`.
- **Instalacao Autonoma de Ferramentas de Producao:** Se faltar qualquer pre-requisito de build/release (`wails3`, `makensis`/NSIS, `gh`, `wrangler`, dependencias Go/npm), verifique via `desktop-commander` e instale autonomamente apenas de fontes oficiais (`winget`, `go install`, `npm`, GitHub oficial), atualizando o PATH da sessao quando necessario.
- **Limites de Seguranca Obrigatorios:**
  - NUNCA commite ou exponha `.env`, tokens, chaves privadas, `.pfx` ou `data/usuarios.json`.
  - NUNCA execute comandos destrutivos (`git push --force`, `git reset --hard`, exclusoes recursivas fora de `D:\Projetos\Bip-connect` ou `%TEMP%`).
  - Peca confirmacao antes de fazer `git push` para remoto, `wrangler deploy` em producao ou publicar releases publicas.

## Protocolo Anti-Loop e Intervencao Humana em Login (OBRIGATORIO)
- **REGRA DE LOGIN E CREDENCIAIS:** NUNCA tente adivinhar senhas, digitar credenciais padrao sem autorizacao, insistir em cliques em campos de login ou apagar/limpar `data/usuarios` / `usuarios.json` para burlar autenticacao. Sempre que encontrar uma tela de login (no Bip Connect Admin, navegador, Cloudflare, Render, GitHub ou qualquer outro servico) ou receber erro de autenticacao, **PARE IMEDIATAMENTE**, informe qual tela/servico pede acesso e **SOLICITE ao usuario (Miguel) que faca o login manualmente ou forneca usuario e senha**, aguardando a confirmacao dele antes de prosseguir.
- **REGRA ANTI-LOOP (MAXIMO 2 TENTATIVAS):** Nunca repita a mesma acao de UI (`mouse`, `keyboard`, `window.focus`), reinicio de processo ou comando que falhou mais de **2 vezes**. Na segunda falha consecutiva, **PARE**, descreva o erro exato e aguarde instrucao humana.
- **BLOQUEIO DO PROXY:** Se o `system-harness` retornar `[BLOQUEIO ANTI-LOOP ATIVADO]`, encerre a execucao imediatamente no turno atual e responda ao usuario explicando onde travou. Nunca tente contornar o bloqueio.
- **TESTES GO NO WINDOWS SEM GCC:** Este ambiente nao possui `gcc` para CGO; rode `go test -count=1 ./...` diretamente sem entrar em tentativa de ativar `-race`.

## Navegador Brave (MCP `brave`)
- Sempre que precisar navegar, testar interfaces web, ler paginas dinamicas ou acessar paineis no navegador, utilize o servidor MCP `brave` (que executa o Brave real com perfil persistente em `C:\Users\luism\Claude\brave-profile`).
- **Login no Brave:** Se uma pagina exigir login, captcha ou 2FA, **PARE IMEDIATAMENTE**, mantenha a janela do Brave aberta e peca ao Miguel para inserir login e senha manualmente. Como o perfil e persistente, a sessao ficara salva nas proximas execucoes.