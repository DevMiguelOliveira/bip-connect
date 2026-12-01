# Bip Connect

Bip Connect é uma solução de suporte remoto para Windows baseada em WebRTC, Workers da Cloudflare e um painel administrativo Wails.

## Componentes

- `cmd/host`: agente Windows instalado nas lojas ou computadores remotos.
- `cmd/controller`: controller web legado para testes e compatibilidade.
- `controller-app`: painel administrativo desktop desenvolvido com Wails 3, React e TypeScript.
- `cloud/signal-worker`: sinalização WebRTC, tickets temporários, cadastro de hosts e auditoria.
- `pkg/capture`: captura de tela por DXGI com fallback GDI.
- `pkg/input`: entrada remota de teclado e mouse no Windows.
- `pkg/hostidentity`: identidade DPAPI protegida por usuário.
- `pkg/protocol`: mensagens e eventos do canal WebRTC.

## Requisitos

- Windows 10 ou superior.
- Go 1.27 ou superior.
- Node.js 22 ou superior.
- Conta da Cloudflare com Wrangler configurado.
- Credencial TURN opcional para redes que bloqueiam conexões P2P.

## Configuração do Worker

```powershell
cd cloud/signal-worker
npm test
npx wrangler secret put SIGNAL_CONTROLLER_AUTH_TOKEN
npx wrangler secret put SIGNAL_HOST_AUTH_TOKEN
npx wrangler deploy
npx wrangler deploy --dry-run
```

Os secrets TURN também podem ser configurados quando disponíveis:

```powershell
npx wrangler secret put TURN_KEY_ID
npx wrangler secret put TURN_KEY_API_TOKEN
```

Nunca adicione secrets ao `wrangler.toml`, ao código-fonte ou ao histórico Git.

## Configuração do controller

Defina o secret do controller no ambiente do usuário:

```powershell
[Environment]::SetEnvironmentVariable("BIP_AUTH_TOKEN", "TOKEN_DO_CONTROLLER", "User")
```

Abra o painel:

```powershell
cd controller-app
wails3 dev
```

Para gerar o executável:

```powershell
wails3 build -nocolour
```

O executável será criado em `controller-app/bin/controller-app.exe`.

## Cadastro de hosts

1. Abra o painel administrativo.
2. Informe um ID único e gere um código de instalação.
3. Execute o host no computador de destino com o código fornecido:

```powershell
$env:BIP_ENROLLMENT_CODE = "CODIGO_DE_USO_UNICO"
go run ./cmd/host
```

O host gera sua própria credencial, protege-a com DPAPI e reutiliza a identidade sem exigir novo cadastro no mesmo usuário Windows.

## Revogação

Na tabela de hosts cadastrados do painel administrativo, use **Revogar**. O Worker fecha as conexões ativas e bloqueia novos acessos desse host até que seja efetuado um novo cadastro.

## Testes

```powershell
go test -count=1 ./...

cd controller-app
go test -count=1 ./...

cd ../cloud/signal-worker
npm test
npx wrangler deploy --dry-run
```

## Integração contínua

O workflow `.github/workflows/ci.yml` valida Go, a interface Wails e o Worker em pushes e pull requests.

## Releases

O workflow `.github/workflows/release.yml` cria uma release no GitHub ao publicar uma tag no formato `v*`, por exemplo:

```powershell
git tag -a v1.0.0 -m "Versão 1.0.0"
git push origin v1.0.0
```

A release inclui os executáveis do host, do controller legado e do painel administrativo, além de arquivos ZIP e checksums SHA-256.

## Segurança

- Secretes ficam fora do repositório e do código-fonte.
- Tickets WebSocket são temporários e vinculados ao controller e ao host.
- Credenciais individuais dos hosts são armazenadas como hash no Worker.
- Hosts revogados não podem voltar a se conectar.
- Credenciais TURN devem ser geradas pelo Worker e expiram automaticamente.
