# =============================================================================
# Bip Connect - Code Signing (Authenticode) dos instaladores e executáveis
# Execute no Windows com PowerShell: .\installer\windows\sign-installers.ps1
#
# Requer signtool.exe (Windows SDK / Visual Studio Build Tools) no PATH.
# =============================================================================
$ErrorActionPreference = "Stop"

# Caminhos (ajuste conforme necessário)
$pfxPath   = $env:CODE_SIGN_PFX_PATH   # ex.: C:\certs\bip-connect.pfx
$pfxPass   = $env:CODE_SIGN_PFX_PASS   # senha do PFX (NUNCA commitar no Git)
$timestamp = $env:CODE_SIGN_TIMESTAMP  # ex.: http://timestamp.digicert.com

$raiz = Resolve-Path "$PSScriptRoot\..\.."
$dist = Join-Path $raiz "dist"

$arquivos = @(
    Join-Path $dist "bip-host.exe",
    Join-Path $dist "bip-controller.exe",
    Join-Path $dist "bip-connect-admin.exe",
    Join-Path $raiz "installer\windows\bip-host-installer.exe",
    Join-Path $raiz "installer\windows\bip-controller-installer.exe"
)

function Test-ComandoSigntool {
    if (-not (Get-Command signtool -ErrorAction SilentlyContinue)) {
        Write-Host "ERRO: signtool.exe não encontrado no PATH. Instale o Windows SDK / Visual Studio Build Tools." -ForegroundColor Red
        exit 1
    }
    if (-not $pfxPath -or -not $pfxPass) {
        Write-Host "ERRO: Defina CODE_SIGN_PFX_PATH e CODE_SIGN_PFX_PASS (variáveis de ambiente)." -ForegroundColor Red
        exit 1
    }
}

function Assinar-Arquivo {
    param([string]$Caminho)
    if (-not (Test-Path $Caminho)) {
        Write-Host "  PULANDO (não encontrado): $Caminho" -ForegroundColor Yellow
        return
    }
    Write-Host "Assinando: $Caminho" -ForegroundColor Cyan
    $args = @("sign", "/f", $pfxPath, "/p", $pfxPass, "/fd", "SHA256", "/tr", $timestamp, "/td", "SHA256", "/v", $Caminho)
    & signtool @args 2>&1 | Out-String
    if ($LASTEXITCODE -ne 0) {
        Write-Host "  FALHA na assinatura de: $Caminho" -ForegroundColor Red
        exit 1
    }
    Write-Host "  OK: assinado" -ForegroundColor Green
}

function Verificar-Assinatura {
    param([string]$Caminho)
    if (-not (Test-Path $Caminho)) { return }
    Write-Host "Verificando assinatura: $Caminho" -ForegroundColor Cyan
    & signtool verify /pa /v $Caminho 2>&1 | Out-String
    if ($LASTEXITCODE -ne 0) {
        Write-Host "  FALHA na verificação de: $Caminho" -ForegroundColor Red
        exit 1
    }
    Write-Host "  OK: assinatura válida" -ForegroundColor Green
}

# =============================================================================
Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  Bip Connect - Code Signing (Authenticode)" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

Test-ComandoSigntool

foreach ($arquivo in $arquivos) {
    Assinar-Arquivo $arquivo
}

Write-Host ""
Write-Host "Verificando assinaturas..." -ForegroundColor Cyan
foreach ($arquivo in $arquivos) {
    Verificar-Assinatura $arquivo
}

Write-Host ""
Write-Host "Todos os arquivos foram assinados e verificados com sucesso." -ForegroundColor Green
