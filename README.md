# Bip Connect

[![CodSpeed](https://img.shields.io/endpoint?url=https://codspeed.io/badge.json)](https://app.codspeed.io/DevMiguelOliveira/bip-connect?utm_source=badge)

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
npm ci
npm audit --audit-level=high
npm test
npm exec -- wrangler secret put SIGNAL_CONTROLLER_AUTH_TOKEN
npm exec -- wrangler secret put SIGNAL_HOST_AUTH_TOKEN
npm exec -- wrangler deploy
npm exec -- wrangler deploy --dry-run
```

Os secrets TURN também podem ser configurados quando disponíveis:

```powershell
npm exec -- wrangler secret put TURN_KEY_ID
npm exec -- wrangler secret put TURN_KEY_API_TOKEN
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

Para reinscrever um host já cadastrado (por exemplo, após revogação), gere no painel um novo código para o mesmo ID e execute no computador do host:

```powershell
$env:BIP_ENROLLMENT_CODE = "CODIGO_DE_USO_UNICO"
go run ./cmd/host -re-enroll
```

A flag `-re-enroll` substitui a identidade DPAPI salva somente após o Worker aceitar o código de uso único, que expira em 10 minutos. Sem essa flag, uma identidade existente continua sendo usada normalmente; a reinscrição preserva o ID atual.

## Rede e firewall

**Não desative o Firewall do Windows nem libere todas as portas.** O host e o painel iniciam a sinalização por conexões de saída HTTPS/WSS para `bip-connect-signal.bipconnect.workers.dev`, pela porta TCP 443.

| Fluxo | Direção e protocolo | Observação |
| --- | --- | --- |
| Host/painel -> Worker | Saída, TCP 443 | API HTTPS e sinalização WSS. |
| Host/painel -> STUN | Saída, UDP 3478 e UDP 19302 | Servidores de fallback configurados no Worker. |
| Host/painel <-> par WebRTC | UDP negociado pelo ICE | As portas são dinâmicas; o projeto não fixa uma faixa local. Não abra uma faixa ampla de entrada. |
| Host/painel -> TURN Cloudflare | Saída: UDP 3478/443, TCP 3478/80 e TLS/TCP 5349/443 | Permita somente os transportes e as portas presentes nas URLs retornadas por `/ice-servers`. |

Sem `TURN_KEY_ID` e `TURN_KEY_API_TOKEN`, o Worker retorna somente STUN, o que não garante conexão em redes restritivas. Configure e teste TURN nesses ambientes. Se uma regra local for necessária para WebRTC, limite-a ao executável e ao perfil de rede apropriado; não crie encaminhamento de portas nem regras para todas as portas.

Ao ativar **Forçar TURN**, o painel informa quando o Worker não retorna uma URL TURN. A documentação do [Cloudflare Realtime TURN](https://developers.cloudflare.com/realtime/turn/) lista os transportes e as portas acima. O serviço STUN é gratuito; TURN tem franquia mensal de 1.000 GB e custa US$ 0,05 por GB de saída após a franquia, conforme a [página de preços](https://developers.cloudflare.com/realtime/sfu/platform/pricing/). A franquia é compartilhada com outros serviços Realtime e não é ilimitada; confira o consumo e os preços atuais na conta Cloudflare antes de disponibilizar o serviço.

O Worker gera credenciais TURN temporárias com validade de 24 horas, conforme a [recomendação da Cloudflare](https://developers.cloudflare.com/realtime/turn/generate-credentials/) de definir o TTL acima da duração máxima esperada para uma sessão. Quando a rota negociada usa TURN, o painel agenda uma reconexão automática após 18 horas para obter novas credenciais; haverá uma breve interrupção da sessão. Se o painel estiver suspenso ou desconectado, a renovação pode atrasar; use **Reconectar** se a sessão cair.

`cmd/controller` e `cmd/signal` são serviços legados/de teste. Eles escutam somente em `127.0.0.1` por padrão (`8082` e `8081`, respectivamente) e não implementam autenticação de rede própria. Não os exponha à LAN ou à Internet. O controller legado permite alterar o endereço com `-addr`; mantenha esse listener em loopback.

## Revogação

Na tabela de hosts cadastrados do painel administrativo, use **Revogar**. O Worker fecha as conexões ativas e bloqueia novos acessos desse host até que seja efetuado um novo cadastro.

## Testes

```powershell
go test -count=1 ./...

cd controller-app
go test -count=1 ./...

cd ../cloud/signal-worker
npm ci
npm audit --audit-level=high
npm test
npm exec -- wrangler deploy --dry-run
```

## Benchmarks

Os benchmarks Go medem os caminhos quentes do host: a codificação JPEG de cada quadro de tela (`pkg/capture`), a decodificação dos eventos de mouse e teclado (`pkg/protocol`) e o processamento dos chunks de transferência de arquivos (`pkg/filetransfer`). Eles rodam em Linux, sem tela nem DXGI:

```powershell
go test -run=^$ -bench=. ./pkg/...
```

O workflow `.github/workflows/codspeed.yml` executa esses benchmarks com o [CodSpeed](https://app.codspeed.io/DevMiguelOliveira/bip-connect) em cada push na `main` e em cada pull request, e comenta no pull request as variações de desempenho.

Para as verificações de contribuição e commits, consulte [CONTRIBUTING.md](./CONTRIBUTING.md). Para reportar problemas de segurança de forma privada, consulte [SECURITY.md](./SECURITY.md).

## Integração contínua

O workflow `.github/workflows/ci.yml` valida Go, a interface Wails e o Worker em pushes e pull requests.
O workflow `.github/workflows/codspeed.yml` mede o desempenho dos pacotes Go com o CodSpeed.
O Dependabot verifica semanalmente os módulos Go, os pacotes npm e as actions do GitHub.

## Releases

As releases podem ser compiladas e publicadas sem certificado pago ou secrets de assinatura. Os executáveis são **não assinados por Authenticode**: o GitHub publica checksums SHA-256 e [atestados de proveniência Sigstore](https://docs.github.com/actions/concepts/security/artifact-attestations) para vincular os artefatos ao repositório e ao workflow que os compilou. Essa funcionalidade é gratuita para repositórios públicos e não depende do Student Pack.

Proveniência Sigstore e checksums ajudam a verificar origem e integridade, mas **não são uma assinatura Authenticode** e não identificam um publisher confiável para o Windows. O SmartScreen pode avisar que o aplicativo é desconhecido; políticas corporativas e o Smart App Control podem impedir a execução de binários sem assinatura. Não instrua usuários a desativar essas proteções.

Para verificar uma atestação de um executável baixado, instale o GitHub CLI e execute:

```powershell
gh attestation verify .\bip-host.exe -R DevMiguelOliveira/bip-connect
```

Também compare o hash SHA-256 do arquivo com a entrada correspondente em `SHA256SUMS.txt`:

```powershell
Get-FileHash .\bip-host.exe -Algorithm SHA256
```

O workflow `.github/workflows/release.yml` executa testes e builds, gera checksums e atesta os artefatos; o job de publicação valida os checksums antes de criar a release. A compilação usa permissões somente de leitura; somente o job de publicação recebe permissão de escrita.

### Opções futuras para evitar avisos do Windows

- **Microsoft Store:** a [inscrição de desenvolvedor](https://learn.microsoft.com/en-us/windows/apps/publish/partner-center/open-a-developer-account) está atualmente disponível sem taxa; pacotes MSIX/AppX submetidos e aprovados são assinados pela Microsoft. Isso exige empacotar e [submeter o aplicativo](https://learn.microsoft.com/en-us/windows/apps/distribute-through-store/how-to-distribute-your-win32-app-through-microsoft-store), atender às políticas da Loja e passar pela certificação. Avaliaremos se o painel e o agente podem ser distribuídos desse modo.
- **SignPath Foundation:** pode oferecer Authenticode sem custo para projetos elegíveis de código aberto, sujeito a [requisitos de elegibilidade](https://signpath.org/terms.html), licença OSI, manutenção, revisão e aprovação manual de cada release. O certificado identifica a SignPath Foundation como publisher. O projeto é distribuído sob a licença MIT. Consulte o arquivo `LICENSE` para os termos completos.

O workflow `.github/workflows/release.yml` é acionado ao enviar uma tag SemVer no formato `v*`, por exemplo:

```powershell
git tag -a v0.1.0 -m "Versão 0.1.0"
git push origin v0.1.0
```

A release inclui os executáveis do host, do controller legado e do painel administrativo, além de arquivos ZIP e checksums SHA-256.

## Segurança

- Segredos ficam fora do repositório e do código-fonte.
- Tickets WebSocket são temporários e vinculados ao controller e ao host.
- Credenciais individuais dos hosts são armazenadas como hash no Worker.
- Hosts revogados não podem voltar a se conectar.
- Credenciais TURN devem ser geradas pelo Worker e expiram automaticamente.
