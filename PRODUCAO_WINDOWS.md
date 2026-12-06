# Bip Connect - Checklist de Produção no Windows

Este guia explica passo a passo como validar o build, compilar os instaladores NSIS, aplicar code signing e preparar para deploy no Oracle Cloud.

## Pré-requisitos no Windows

Instale antes de começar:

- [ ] **Go 1.27.4+** — https://go.dev/dl/
- [ ] **Node.js 20+ LTS** — https://nodejs.org/
- [ ] **Wails CLI** — `go install github.com/wailsapp/wails/v3/cmd/wails@latest`
- [ ] **NSIS 3.09+** — https://nsis.sourceforge.io/Download (para compilar .exe do instalador)
- [ ] **Git for Windows** — https://git-scm.com/
- [ ] **Visual Studio Build Tools** (opcional, para code signing)

---

## 1. Validar Build e Testes

Execute no PowerShell, na pasta raiz do projeto:

```powershell
cd D:\Projetos\Bip-connect
.\VALIDAR_BUILD.ps1
```

O script executa:
- `go test -count=1 ./...` (raiz e controller-app)
- `go vet ./...`
- Build do `bip-host.exe` e `bip-controller.exe`
- `npm ci`, `npm audit`, `npm run build` (frontend)
- Testes Vitest do frontend
- `wrangler deploy --dry-run` (signal worker)
- Build do Wails (`wails3 build`)

Se algum passo falhar, corrija o erro antes de prosseguir.

---

## 2. Compilar Instaladores NSIS

No Windows com NSIS instalado, execute:

```powershell
cd D:\Projetos\Bip-connect\installer\windows
makensis bip-host-installer.nsis
makensis bip-controller-installer.nsis
```

Isso gera:
- `bip-host-installer.exe` — instalador do agente host para técnicos
- `bip-controller-installer.exe` — instalador do painel administrativo

Teste cada instalador em uma máquina limpa (VM ou computador sem ferramentas de desenvolvimento).

---

## 3. Code Signing (obrigatório para produção)

Os executáveis não assinados serão bloqueados pelo Windows SmartScreen e Windows Defender. Opções gratuitas:

### SignPath Foundation (recomendado para open source)
- https://signpath.org/
- Authenticode gratuito para projetos open source elegíveis
- Requer repositório público no GitHub e CI/CD configurado

### Microsoft Store (MSIX/AppX)
- Assinatura pela Microsoft ao publicar na Store
- Mais complexo, mas distribuído via Store

### Certificado próprio (apenas teste interno)
- Criar certificado auto-assinado com PowerShell:
```powershell
$cert = New-SelfSignedCertificate -Type CodeSigningCert -Subject "Bip Connect" -KeyExportPolicy Exportable -KeySpec Signature -KeyLength 2048 -HashAlgorithm SHA256
Export-PfxCertificate -Cert $cert -FilePath bip-connect.pfx -Password (ConvertTo-SecureString -String "SUA_SENHA" -Force -AsPlainText)
```
- Assinar com `signtool.exe` (do Windows SDK)

Exemplo de assinatura:
```powershell
signtool sign /f bip-connect.pfx /p SUA_SENHA /t http://timestamp.digicert.com /v bip-host.exe
signtool sign /f bip-connect.pfx /p SUA_SENHA /t http://timestamp.digicert.com /v bip-controller.exe
signtool sign /f bip-connect.pfx /p SUA_SENHA /t http://timestamp.digicert.com /v "bip-host-installer.exe"
signtool sign /f bip-connect.pfx /p SUA_SENHA /t http://timestamp.digicert.com /v "bip-controller-installer.exe"
```

---

## 4. Configurar Repositório Git Privado

Criar repositório privado no GitHub:

```powershell
cd D:\Projetos\Bip-connect
git remote add origin https://github.com/SEU_USUARIO/bip-connect.git
git branch -M main
git add -A
git commit -m "chore: preparar projeto para produção"
git push -u origin main
git tag -a v1.0.0 -m "Versão 1.0.0 - Pronto para produção"
git push origin v1.0.0
```

Configurar GitHub Secrets (se usar CI/CD):
- `BIP_SIGNALING_URL`
- `BIP_AUTH_TOKEN`
- `TURN_KEY_ID`
- `TURN_KEY_API_TOKEN`

---

## 5. Deploy no Redmi Note 11 (Temporário)

O servidor Termux já está configurado e respondendo. Verifique:

```bash
bash ~/bip-connect/status-services.sh
```

Ambos devem responder 200 OK:
- Signal Worker: http://IP_REDMI:8080/
- Atualizações: http://IP_REDMI:3000/

---

## 6. Configurar Variáveis de Ambiente dos Clientes

No host (técnico), configurar antes de executar:

```powershell
$env:BIP_SIGNALING_URL="ws://IP_REDMI:8080/ws"
$env:BIP_HOST_MANIFEST_URL="http://IP_REDMI:3000/manifest/host.json"
$env:BIP_ENROLLMENT_CODE="SEU_CODIGO_DE_INSCRICAO"
```

No painel administrativo:

```powershell
$env:BIP_SIGNAL_HTTP_URL="http://IP_REDMI:8080"
$env:BIP_ADMIN_MANIFEST_URL="http://IP_REDMI:3000/manifest/admin.json"
$env:BIP_AUTH_TOKEN="SEU_TOKEN_DO_CONTROLLER"
```

---

## 7. Primeiro Acesso ao Painel Administrador

1. Instalar `bip-controller-installer.exe`
2. Executar o Bip Connect Admin
3. Definir o administrador inicial via variáveis de ambiente antes da primeira execução:
   - `BIP_ADMIN_LOGIN` (ex.: `admin`)
   - `BIP_ADMIN_SENHA` (senha forte, escolhida pelo responsável)
4. Caso nenhuma variável seja definida, o sistema inicia sem usuários; crie o primeiro admin na tela "Usuários".
5. Criar usuários para os técnicos na tela "Usuários"

---

## 8. Migração para Oracle Cloud (Após aprovação da empresa)

Seguir o guia `installer/oracle/MIGRACAO_ORACLE.md`:

1. Criar conta Oracle Cloud Free Tier
2. Provisionar instância Ubuntu
3. Configurar Security List (portas 80, 443, 8080, 3000, 3478)
4. Instalar Node.js, Go, Nginx, certbot
5. Deploy do Signal Worker e servidor de atualizações
6. Configurar SSL com Let's Encrypt
7. Atualizar variáveis de ambiente dos clientes para apontar para o Oracle Cloud

---

## 9. Distribuir para Técnicos

1. Enviar `bip-host-installer.exe` assinado para cada técnico
2. Técnico instala e configura com `BIP_ENROLLMENT_CODE`
3. Técnico executa o host com `--signal ws://ORACLE_IP:8080/ws`
4. Painel admin lista os hosts online e permite iniciar sessões

---

## Arquivos de Referência

| Arquivo | Descrição |
|---------|-----------|
| `VALIDAR_BUILD.ps1` | Script de validação de build e testes |
| `installer/windows/bip-host-installer.nsis` | Instalador NSIS do host |
| `installer/windows/bip-controller-installer.nsis` | Instalador NSIS do admin |
| `installer/oracle/MIGRACAO_ORACLE.md` | Guia de migração Oracle Cloud |
| `installer/termux/deploy-redmi.sh` | Deploy temporário no Termux |
| `.env.example` | Modelo de variáveis de ambiente |
| `CHECKLIST_PRODUCAO.md` | Checklist de prontidão |

---

## Próximos Passos Imediatos

1. Executar `.\VALIDAR_BUILD.ps1` no Windows
2. Compilar instaladores NSIS
3. Configurar code signing (SignPath ou certificado próprio)
4. Fazer deploy no Redmi Note 11 para validação funcional
5. Apresentar para a empresa e solicitar aprovação para Oracle Cloud
