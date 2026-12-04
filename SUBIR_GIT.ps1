#!/usr/bin/env pwsh
# =============================================================================
# Bip Connect - Commit e Push para Repositório Git Privado
# Execute no Windows com PowerShell: .\SUBIR_GIT.ps1
# =============================================================================

$ErrorActionPreference = "Stop"

Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  Bip Connect - Subir para o Git" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

$raiz = Get-Location

# =============================================================================
# 1. Verificar se está em um repositório Git
# =============================================================================
if (-not (Test-Path "$raiz\.git")) {
    Write-Host "ERRO: Este diretório não é um repositório Git." -ForegroundColor Red
    Write-Host "Execute primeiro: git init" -ForegroundColor Yellow
    exit 1
}

Write-Host ">>> 1. Verificando status do Git..." -ForegroundColor Cyan
git status --short
Write-Host ""

# =============================================================================
# 2. Verificar remote configurado
# =============================================================================
Write-Host ">>> 2. Verificando remote configurado..." -ForegroundColor Cyan
$remoto = git remote -v 2>&1
if (-not $remoto -or $remoto.Trim() -eq "") {
    Write-Host "Nenhum remote configurado." -ForegroundColor Yellow
    $url = Read-Host "Digite a URL do repositório remoto (ex: git@github.com:usuario/bip-connect.git)"
    if ($url) {
        git remote add origin $url
        Write-Host "Remote 'origin' adicionado." -ForegroundColor Green
    } else {
        Write-Host "ERRO: É necessário configurar um remote para fazer push." -ForegroundColor Red
        exit 1
    }
} else {
    Write-Host "Remotes encontrados:" -ForegroundColor Green
    $remoto | Write-Host -ForegroundColor Green
}
Write-Host ""

# =============================================================================
# 3. Verificar se há arquivos sensíveis que não devem ser commitados
# =============================================================================
Write-Host ">>> 3. Verificando arquivos que não devem ser commitados..." -ForegroundColor Cyan

$arquivosProibidos = @(
    ".env",
    ".env.local",
    "*.exe",
    "*.dll",
    "node_modules/",
    "dist/",
    "build/",
    ".wrangler/"
)

$encontrados = @()
foreach ($p in $arquivosProibidos) {
    $result = git ls-files $p --error-unmatch 2>$null
    if ($result) {
        $encontrados += $result
    }
}

if ($encontrados.Count -gt 0) {
    Write-Host "AVISO: Os seguintes arquivos sensíveis estão rastreados pelo Git:" -ForegroundColor Yellow
    $encontrados | ForEach-Object { Write-Host "  - $_" -ForegroundColor Yellow }
    Write-Host ""
    $resposta = Read-Host "Deseja remover esses arquivos do rastreamento do Git (manter no disco)? (s/n)"
    if ($resposta -eq "s" -or $resposta -eq "S") {
        foreach ($f in $encontrados) {
            git rm --cached $f 2>$null | Out-Null
        }
        Write-Host "Arquivos removidos do rastreamento (mantidos no disco)." -ForegroundColor Green
    }
}
Write-Host ""

# =============================================================================
# 4. Adicionar todos os arquivos
# =============================================================================
Write-Host ">>> 4. Adicionando arquivos ao stage..." -ForegroundColor Cyan
git add .
Write-Host "Arquivos adicionados ao stage." -ForegroundColor Green
Write-Host ""

# =============================================================================
# 5. Mostrar o que será commitado
# =============================================================================
Write-Host ">>> 5. Resumo do que será commitado:" -ForegroundColor Cyan
git diff --cached --stat
Write-Host ""

# =============================================================================
# 6. Commit
# =============================================================================
Write-Host ">>> 6. Commit..." -ForegroundColor Cyan
$mensagem = @"
chore: preparar projeto para produção

- Corrigir função duplicada attachChatChannel em cmd/host/main.go
- Migrar URLs hardcoded para variáveis de ambiente (BIP_SIGNALING_URL, BIP_HOST_MANIFEST_URL)
- Adicionar função getEnv() para leitura de variáveis de ambiente
- Corrigir indentação no switch de DataChannels
- Adicionar script de validação de build (VALIDAR_BUILD.ps1)
- Adicionar script de deploy para Termux (installer/termux/deploy-redmi.sh)
- Adicionar guia de migração para Oracle Cloud (installer/oracle/MIGRACAO_ORACLE.md)
- Adicionar checklist de prontidão para produção (CHECKLIST_PRODUCAO.md)
- Atualizar .env.example com variáveis configuráveis
"@

git commit -m $mensagem
if ($LASTEXITCODE -ne 0) {
    Write-Host "ERRO no commit." -ForegroundColor Red
    exit 1
}
Write-Host "Commit realizado com sucesso." -ForegroundColor Green
Write-Host ""

# =============================================================================
# 7. Push
# =============================================================================
Write-Host ">>> 7. Enviando para o repositório remoto..." -ForegroundColor Cyan
$branch = Read-Host "Qual branch deseja enviar? (padrão: main)"
if (-not $branch) { $branch = "main" }

git push -u origin $branch
if ($LASTEXITCODE -ne 0) {
    Write-Host "ERRO no push. Verifique suas credenciais e tente novamente." -ForegroundColor Red
    exit 1
}
Write-Host "Push realizado com sucesso para a branch '$branch'." -ForegroundColor Green
Write-Host ""

# =============================================================================
# Resultado
# =============================================================================
Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  PROJETO SUBIDO COM SUCESSO!" -ForegroundColor Green
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""
Write-Host "Próximos passos sugeridos:" -ForegroundColor Yellow
Write-Host "  1. Configurar secrets do GitHub Actions (se usar CI/CD)"
Write-Host "  2. Criar tag de release: git tag -a v1.0.0 -m 'Versão 1.0.0'"
Write-Host "  3. Enviar tag: git push origin v1.0.0"
Write-Host "  4. Validar build local: .\VALIDAR_BUILD.ps1"
Write-Host ""
