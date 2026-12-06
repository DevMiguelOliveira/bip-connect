# Deploy de Produção — Bip Connect

Guia operacional único para colocar o Bip Connect em produção. Substitui e consolida os guias dispersos (PRODUCAO_WINDOWS.md, CHECKLIST_PRODUCAO.md, README.md, MIGRACAO_ORACLE.md).

## Escopo

| Ambiente | Uso |
| --- | --- |
| Desenvolvimento / homologação | Máquina do desenvolvedor, Signal Worker local (Termux), variáveis apontando para `localhost` |
| Produção temporária | Redmi Note 11 com Termux (servidor Termux já configurado) |
| Produção definitiva | Oracle Cloud Free Tier (instância Ubuntu), Signal Worker em Cloudflare Workers, servidor de update em `https://bip-connect.onrender.com/` |

---

## 1. Pré-requisitos (máquina de build — Windows)

Instale antes de começar:

- [ ] **Go 1.27.4+** — https://go.dev/dl/
- [ ] **Node.js 22 LTS** — https://nodejs.org/
- [ ] **Wails CLI** — `go install github.com/wailsapp/wails/v3/cmd/wails@latest`
- [ ] **NSIS 3.09+** — https://nsis.sourceforge.io/Download (instaladores .exe)
- [ ] **Git for Windows** — https://git-scm.com/
- [ ] **Visual Studio Build Tools** (opcional: code signing com signtool.exe)
- [ ] **Conta Cloudflare** com Wrangler configurado (`wrangler login`)
- [ ] **Conta GitHub** (repositório privado) para CI/CD e releases

---

## 2. Validação de build e testes

Execute na raiz do repositório (PowerShell):

```powershell
cd D:\Projetos\Bip-connect
.\VALIDAR_BUILD.ps1
```

O script executa: testes Go (raiz + controller-app), `go vet`, build dos executáveis, `npm ci`/`audit`/`build`/testes do frontend, testes do signal-worker e `wrangler deploy --dry-run`. Se qualquer passo falhar, corrija antes de prosseguir.

Resultado esperado: todas as validações passam, sem erros.

---

## 3. Deploy do Signal Worker (sinalização WebRTC)

O Signal Worker roda na Cloudflare (Durable Objects + SQLite). Produzido a partir de `cloud/signal-worker/src/`.

```powershell
cd D:\Projetos\Bip-connect/cloud/signal-worker
npm ci
npm audit --audit-level=high
npm test
npm exec -- wrangler secret put SIGNAL_CONTROLLER_AUTH_TOKEN
npm exec -- wrangler secret put SIGNAL_HOST_AUTH_TOKEN
npm exec -- wrangler secret put TURN_KEY_ID        # opcional
npm exec -- wrangler secret put TURN_KEY_API_TOKEN  # opcional
npm exec -- wrangler deploy
```

Secrets obrigatórios (nunca commitar):

| Secret | Descrição |
| --- | --- |
| `SIGNAL_CONTROLLER_AUTH_TOKEN` | Token do painel admin para /enrollments, /ws-tickets, /hosts |
| `SIGNAL_HOST_AUTH_TOKEN` | Token de compatibilidade para hosts antigos |
| `TURN_KEY_ID` / `TURN_KEY_API_TOKEN` | Credenciais TURN Cloudflare (opcional; sem TURN, apenas STUN) |

Variáveis de ambiente dos clientes (host e admin):

- `BIP_SIGNALING_URL` — WebSocket do signal-worker (ex.: `wss://bip-connect-signal.bipconnect.workers.dev/ws`)
- `BIP_SIGNAL_HTTP_URL` — HTTP base do worker (ex.: `https://bip-connect-signal.bipconnect.workers.dev`)
- `BIP_AUTH_TOKEN` — mesmo valor de `SIGNAL_CONTROLLER_AUTH_TOKEN` (usado pelo painel)

---

## 4. Servidor de atualizações (auto-update) — NOVO

O cliente de update (`pkg/update`) consulta:
- `GET /manifest/host.json` — manifesto do Bip Connect Host
- `GET /manifest/admin.json` — manifesto do painel admin
- `GET /downloads/<arquivo>.exe` — download do binário (verificado por SHA-256)

Servidor pronto: `cloud/update-server/server.js` (Node.js). Pode rodar em qualquer VPS com Node (systemd, PM2, Docker) ou em Termux.

### 4.1 Publicar em `https://bip-connect.onrender.com/`

1. Aponte o DNS para o servidor onde `server.js` roda (porta 80/443, de preferência atrás de Nginx com SSL via Let's Encrypt).
2. Coloque os binários `.exe` compilados na pasta de downloads (`UPDATE_DOWNLOAD_DIR`).
3. Atualize `installer/manifests/host.json` e `admin.json` com:
   - `latest.version` (ex.: `1.0.1`)
   - `latest.url` (ex.: `https://bip-connect.onrender.com/downloads/bip-host-1.0.1.exe`)
   - `latest.sha256` (hash real do binário)
   - `latest.size` (tamanho em bytes)
   - `latest.changelog` e `latest.mandatory`
4. Teste: `curl https://bip-connect.onrender.com/manifest/host.json` deve retornar o manifesto JSON válido.

### 4.2 Variáveis de ambiente dos clientes

- Host: `BIP_HOST_MANIFEST_URL=https://bip-connect.onrender.com/manifest/host.json`
- Admin: `BIP_ADMIN_MANIFEST_URL=https://bip-connect.onrender.com/manifest/admin.json`

O cliente já verifica integridade SHA-256 antes de aplicar a atualização e reinicia automaticamente após aplicar.

---

## 5. Code signing (Authenticode) — OBRIGATÓRIO para produção

Executáveis não assinados são bloqueados pelo Windows SmartScreen / Smart App Control.

### Opções

| Opção | Custo | Adequação |
| --- | --- | --- |
| **SignPath Foundation** | Grátis | Projetos open source elegíveis (licença MIT ✅). Requer repositório público e revisão manual por release. |
| **Microsoft Store (MSIX/AppX)** | Grátis (taxa de desenvolvedor pode não se aplicar) | Mais complexo; distribuído via Loja. |
| **Certificado próprio** | Pago | Teste interno apenas. SmartScreen ainda pode alertar se o publisher não for conhecido. |

### Como assinar (quando o certificado estiver disponível)

Script pronto: `installer/windows/sign-installers.ps1`

```powershell
$env:CODE_SIGN_PFX_PATH="C:\certs\bip-connect.pfx"
$env:CODE_SIGN_PFX_PASS="SENHA_DO_PFX"
.\installer\windows\sign-installers.ps1
```

O script assina e verifica: `bip-host.exe`, `bip-controller.exe`, `bip-connect-admin.exe` e os dois instaladores NSIS.

### Integração CI

O workflow `.github/workflows/release.yml` já inclui a etapa opcional "Code sign Windows executables", que roda automaticamente quando os secrets `CODE_SIGN_PFX_PATH` e `CODE_SIGN_PFX_PASS` estão configurados no GitHub.

> **Importante:** nunca commite o arquivo `.pfx` nem a senha no repositório. Use GitHub Secrets ou variáveis de ambiente locais.

---

## 6. Compilar instaladores NSIS

No Windows com NSIS instalado:

```powershell
cd D:\Projetos\Bip-connect\installer\windows
makensis bip-host-installer.nsis
makensis bip-controller-installer.nsis
```

Gera:
- `BipConnect-Host-Setup.exe` — instalador do agente host (para técnicos)
- `BipConnect-Admin-Setup.exe` — instalador do painel administrativo

Assine ambos após a compilação (seção 5), se o certificado estiver disponível.

---

## 7. Primeiro acesso e cadastro de hosts

1. Instale `bip-controller-installer.exe` na máquina do administrador.
2. Defina o administrador inicial via variáveis de ambiente antes da primeira execução:
   - `BIP_ADMIN_LOGIN` (ex.: `admin`)
   - `BIP_ADMIN_SENHA` (senha forte)
3. No painel, crie usuários para os técnicos na tela "Usuários" (permissões: visual / controle / arquivos).
4. No painel, cadastre um host: informe um ID único e gere um código de instalação (uso único, expira em 10 minutos).
5. No computador do host:
   ```powershell
   $env:BIP_ENROLLMENT_CODE = "CODIGO_DE_USO_UNICO"
   $env:BIP_SIGNALING_URL="wss://SEU_WORKER/ws"
   go run ./cmd/host
   ```
   O host gera sua própria credencial, protege com DPAPI e reutiliza a identidade nas execuções seguintes.

---

## 8. Revogação de hosts

Na tabela de hosts do painel administrativo, use **Revogar**. O Worker fecha as conexões ativas e bloqueia novos acessos até um novo cadastro.

---

## 9. Validação funcional em máquina limpa

1. Crie uma VM Windows sem ferramentas de desenvolvimento (sem Go, Node, Wails, NSIS).
2. Instale `bip-host-installer.exe` (assinado, se disponível).
3. Execute o host com `BIP_ENROLLMENT_CODE` e verifique que aparece online no painel.
4. Inicie uma sessão remota e teste: tela, chat, transferência de arquivo e troca de monitor (multi-monitor).
5. Repita com o instalador do admin.

---

## 10. Distribuição

- Envie os instaladores assinados para os técnicos da empresa.
- Cada técnico instala o host e configura com seu `BIP_ENROLLMENT_CODE`.
- O painel admin lista os hosts online e permite iniciar sessões de suporte.

---

## Referências cruzadas

| Arquivo | Conteúdo |
| --- | --- |
| `VALIDAR_BUILD.ps1` | Script de validação de build e testes |
| `installer/windows/bip-host-installer.nsis` | Instalador NSIS do host |
| `installer/windows/bip-controller-installer.nsis` | Instalador NSIS do admin |
| `installer/windows/sign-installers.ps1` | Script de code signing Authenticode |
| `cloud/update-server/server.js` | Servidor de manifestos e downloads de atualização |
| `cloud/update-server/README.md` | Detalhes do servidor de atualizações |
| `installer/oracle/MIGRACAO_ORACLE.md` | Guia de migração para Oracle Cloud |
| `installer/termux/deploy-redmi.sh` | Deploy temporário no Termux (Redmi Note 11) |
| `cloud/signal-worker/README.md` | Configuração do Signal Worker |
| `SECURITY.md` | Política de segurança e reporte de vulnerabilidades |
| `CONTRIBUTING.md` | Como contribuir e validar antes de PR |

---

## Checklist de prontidão para produção

- [ ] `.VALIDAR_BUILD.ps1` passa sem erros
- [ ] Signal Worker deployado na Cloudflare com secrets configurados
- [ ] Servidor de atualizações publicado em `https://bip-connect.onrender.com/` com manifestos e binários
- [ ] Instaladores NSIS compilados e testados em máquina limpa
- [ ] Code signing configurado (ou plano definido: SignPath / Store / certificado próprio)
- [ ] Variáveis de ambiente documentadas para clientes (host e admin)
- [ ] Primeiro acesso e cadastro de host validados
- [ ] Revogação de host testada

Relacionado: [[fase-2-pendente-producao]]
