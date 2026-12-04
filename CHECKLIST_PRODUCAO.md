# Bip Connect - Checklist de Prontidão para Produção

Data: 2026-12-03
Versão: 1.0.0

---

## Status Geral

O projeto Bip Connect está em **estágio avançado de desenvolvimento**. A arquitetura core está implementada e funcional. Os itens abaixo indicam o que está pronto, o que foi corrigido nesta sessão e o que ainda depende do usuário para produção real.

---

## ✅ Itens Implementados e Corrigidos

### Código Go (Host e Painel)
- [x] Função duplicada `attachChatChannel` removida de `cmd/host/main.go`
- [x] URLs hardcoded migradas para variáveis de ambiente (`BIP_SIGNALING_URL`, `BIP_HOST_MANIFEST_URL`) com fallback
- [x] Função `getEnv()` adicionada para leitura de variáveis de ambiente
- [x] Indentação corrigida no switch de DataChannels (cases "arquivos" e "chat")
- [x] Espaços extras removidos antes da função `main()`
- [x] Auto-update integrado (host e painel administrativo)
- [x] Cliente de update com verificação SHA-256 de integridade
- [x] Renovação periódica a cada 6 horas
- [x] Tela de login com autenticação e gerenciamento de usuários
- [x] Permissões granulares por usuário (visual, controle, arquivos)
- [x] Transferência de arquivos via DataChannel "arquivos"
- [x] Chat de texto na sessão remota via DataChannel "chat"
- [x] Gravação de sessão (MediaRecorder WebM VP8)
- [x] TURN fallback múltiplo com health check
- [x] Captura DXGI com fallback GDI
- [x] Identidade protegida com DPAPI

### Instaladores Windows (NSIS)
- [x] `installer/windows/bip-host-installer.nsis` — host
- [x] `installer/windows/bip-controller-installer.nsis` — painel admin
- [x] Atalho no Menu Iniciar, registro no Windows, regra de firewall, desinstalador

### Servidor Temporário (Termux / Redmi Note 11)
- [x] `installer/termux/start-services.sh`
- [x] `installer/termux/stop-services.sh`
- [x] `installer/termux/status-services.sh`
- [x] `installer/termux/README_TERMUX.md`
- [x] `installer/termux/deploy-redmi.sh` (novo — script automatizado de deploy)
- [x] `cloud/signal-worker/server.js` — signal worker local Node.js

### Migração para Oracle Cloud
- [x] `installer/oracle/MIGRACAO_ORACLE.md` — guia completo de migração
- [x] `.env.example` com variáveis de ambiente configuráveis

### Licença e Documentação
- [x] `LICENSE` — MIT License
- [x] `README.md` atualizado com instruções de uso
- [x] `SECURITY.md` — política de segurança
- [x] `RELATORIO_ANALISE_RUSTDESK.md` — análise de implementações úteis

---

## ⏳ Pendentes (Execução pelo Usuário no Windows)

Estes itens **não podem ser executados por mim** pois exigem Go, Node.js, Wails e NSIS instalados localmente.

### 1. Validar Build e Testes
Execute o script de validação:
```powershell
cd D:\Projetos\Bip-connect
.\VALIDAR_BUILD.ps1
```

Este script executa:
- `go test -count=1 ./...` (raiz e controller-app)
- `go vet ./...`
- Build do `bip-host.exe` e `bip-controller.exe`
- `npm ci`, `npm audit`, `npm run build` (frontend)
- Testes Vitest do frontend
- Testes do Signal Worker
- `wrangler deploy --dry-run`
- Build do Wails (`wails3 build`)

### 2. Compilar Instaladores NSIS
No Windows com NSIS instalado:
```powershell
makensis installer/windows/bip-host-installer.nsis
makensis installer/windows/bip-controller-installer.nsis
```

### 3. Configurar Repositório Privado GitHub
- Criar repositório privado no GitHub
- Fazer push do código local
- Configurar secrets do GitHub Actions (se usar CI/CD)

### 4. Deploy no Redmi Note 11 (Temporário)
1. Copiar `installer/termux/deploy-redmi.sh` para o celular
2. Executar no Termux: `bash deploy-redmi.sh`
3. Configurar as variáveis de ambiente em `.env`
4. Iniciar serviços: `bash start-services.sh`

### 5. Migração para Oracle Cloud (Após aprovação da empresa)
Seguir o guia `installer/oracle/MIGRACAO_ORACLE.md`:
- Criar conta Oracle Cloud Free Tier
- Provisionar instância Ubuntu
- Configurar Security List (portas 80, 443, 8080, 3000, 3478)
- Instalar Node.js, Go, Nginx, certbot
- Deploy do Signal Worker e servidor de atualizações
- Configurar SSL com Let's Encrypt
- Atualizar variáveis de ambiente dos clientes

---

## 🔒 Considerações de Segurança para Produção

1. **Code Signing**: Os executáveis não são assinados por Authenticode. O SmartScreen do Windows pode exibir avisos. Considere:
   - Microsoft Store (MSIX/AppX) — assinatura pela Microsoft
   - SignPath Foundation — Authenticode gratuito para projetos open source elegíveis

2. **Variáveis de ambiente**: Nunca commite arquivos `.env` com tokens reais. Use `.env.example` como modelo.

3. **TURN**: Configure `TURN_KEY_ID` e `TURN_KEY_API_TOKEN` para redes restritivas. Sem TURN, apenas STUN público será usado.

4. **Firewall**: O instalador NSIS já adiciona regras de saída para os executáveis. Não libere portas de entrada desnecessárias.

5. **Usuário admin inicial**: não há senha embarcada. Defina `BIP_ADMIN_LOGIN` e `BIP_ADMIN_SENHA` via variáveis de ambiente antes da primeira execução; caso contrário, o sistema inicia sem usuários e o admin deve ser criado manualmente.

---

## 📋 Próximos Passos Recomendados

1. Executar `.\VALIDAR_BUILD.ps1` no Windows para validar tudo
2. Compilar instaladores NSIS e testar em uma máquina limpa
3. Fazer deploy no Redmi Note 11 para validação funcional
4. Apresentar para a empresa e solicitar aprovação para Oracle Cloud
5. Migrar para Oracle Cloud seguindo o guia
6. Distribuir instaladores para os técnicos da empresa

---

**Arquivos novos/alterados nesta sessão:**
- `cmd/host/main.go` — corrigido (função duplicada, variáveis de ambiente, indentação)
- `VALIDAR_BUILD.ps1` — novo (script de validação)
- `installer/termux/deploy-redmi.sh` — novo (script de deploy no Termux)
- `installer/oracle/MIGRACAO_ORACLE.md` — novo (guia de migração)
