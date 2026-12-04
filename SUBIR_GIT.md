# Bip Connect - Como subir o projeto para o Git (execute no Windows)

Abra o PowerShell na pasta do projeto:

```powershell
cd D:\Projetos\Bip-connect
```

## 1. Verificar o estado atual

```powershell
git status
git branch --show-current
git remote -v
```

Você deve estar na branch `feat/frontend-ui-ux` com o remote `origin` apontando para `https://github.com/DevMiguelOliveira/bip-connect.git`.

## 2. Adicionar todos os arquivos

```powershell
git add -A
```

## 3. Verificar o que será commitado

```powershell
git diff --cached --stat
```

Confirme que não há arquivos sensíveis (`.env`, `*.exe`, `node_modules/`) no stage. O `.gitignore` já deve excluí-los.

## 4. Fazer o commit

```powershell
git commit -m "chore: preparar projeto para produção

- Corrigir função duplicada attachChatChannel em cmd/host/main.go
- Migrar URLs hardcoded para variáveis de ambiente (BIP_SIGNALING_URL, BIP_HOST_MANIFEST_URL)
- Adicionar função getEnv() para leitura de variáveis de ambiente
- Corrigir indentação no switch de DataChannels
- Adicionar script de validação de build (VALIDAR_BUILD.ps1)
- Adicionar script de deploy para Termux (installer/termux/deploy-redmi.sh)
- Adicionar guia de migração para Oracle Cloud (installer/oracle/MIGRACAO_ORACLE.md)
- Adicionar checklist de prontidão para produção (CHECKLIST_PRODUCAO.md)
- Atualizar .env.example com variáveis configuráveis"
```

## 5. Enviar para o repositório remoto

```powershell
git push -u origin feat/frontend-ui-ux
```

Ou, se quiser subir para a branch `main`:

```powershell
git push -u origin main
```

## 6. Criar tag de release (opcional, recomendado)

```powershell
git tag -a v1.0.0 -m "Versão 1.0.0 - Pronto para produção"
git push origin v1.0.0
```

---

## Arquivos novos incluídos nesta subida

| Arquivo | Descrição |
|---------|-----------|
| `LICENSE` | MIT License |
| `README.md` | Documentação atualizada |
| `SECURITY.md` | Política de segurança |
| `cmd/host/main.go` | Corrigido (função duplicada, URLs via env, indentação) |
| `VALIDAR_BUILD.ps1` | Script de validação de build e testes |
| `SUBIR_GIT.ps1` | Este script de subida (opcional) |
| `installer/termux/deploy-redmi.sh` | Deploy no Termux/Redmi Note 11 |
| `installer/oracle/MIGRACAO_ORACLE.md` | Guia de migração para Oracle Cloud |
| `CHECKLIST_PRODUCAO.md` | Checklist de prontidão para produção |
| `cloud/signal-worker/server.js` | Signal worker local (Node.js) |
| `controller-app/authservice.go` | Serviço de autenticação |
| `controller-app/frontend/bindings/authservice.ts` | Bindings TypeScript do AuthService |
| `controller-app/frontend/src/components/Login.tsx` | Tela de login |
| `controller-app/frontend/src/components/Usuarios.tsx` | Gerenciamento de usuários |
| `pkg/update/` | Pacote de auto-update |
| `pkg/filetransfer/` | Transferência de arquivos |

---

Se encontrar erro de "index.lock", exclua manualmente o arquivo `D:\Projetos\Bip-connect\.git\index.lock` e tente novamente.
