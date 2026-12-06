# =============================================================================
# Bip Connect - Script de Validação de Build e Testes
# Execute no Windows com PowerShell: .\VALIDAR_BUILD.ps1
# =============================================================================

# Nao parar na primeira falha - coletar todos os erros
$ErrorActionPreference = "Continue"

Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  Bip Connect - Validação de Build" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

$raiz = Get-Location
$erros = @()
$sucessos = @()

function Test-Comando {
    param(
        [string]$Descricao,
        [scriptblock]$Comando
    )
    Write-Host ">>> $Descricao..." -ForegroundColor Cyan
    try {
        & $Comando 2>&1 | Out-Null
        if ($LASTEXITCODE -eq 0) {
            Write-Host "  OK: $Descricao" -ForegroundColor Green
            $sucessos += $Descricao
            return $true
        } else {
            Write-Host "  FALHA: $Descricao (exit code $LASTEXITCODE)" -ForegroundColor Red
            $erros += $Descricao
            return $false
        }
    } catch {
        Write-Host "  ERRO: $Descricao - $_" -ForegroundColor Red
        $erros += "$Descricao (excecao: $_)"
        return $false
    }
}

function Test-ComandoComSaida {
    param(
        [string]$Descricao,
        [scriptblock]$Comando
    )
    Write-Host ">>> $Descricao..." -ForegroundColor Cyan
    try {
        $saida = & $Comando 2>&1
        if ($LASTEXITCODE -eq 0) {
            Write-Host "  OK: $Descricao" -ForegroundColor Green
            $sucessos += $Descricao
            return $true
        } else {
            Write-Host "  FALHA: $Descricao (exit code $LASTEXITCODE)" -ForegroundColor Red
            $saida | ForEach-Object { Write-Host "    $_" -ForegroundColor Red }
            $erros += "$Descricao (exit $LASTEXITCODE)"
            return $false
        }
    } catch {
        Write-Host "  ERRO: $Descricao - $_" -ForegroundColor Red
        $erros += "$Descricao (excecao: $_)"
        return $false
    }
}

# =============================================================================
# 1. Verificar se Go está instalado
# =============================================================================
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    Write-Host "ERRO: Go não encontrado no PATH. Instale Go 1.26+ e tente novamente." -ForegroundColor Red
    exit 1
}

Write-Host "Go versão:" -ForegroundColor Yellow
go version
Write-Host ""

# Verificar se Node.js está instalado
$temNode = $false
if (-not (Get-Command node -ErrorAction SilentlyContinue)) {
    Write-Host "AVISO: Node.js não encontrado. Testes do frontend não serão executados." -ForegroundColor Yellow
} else {
    $temNode = $true
    Write-Host "Node.js versão:" -ForegroundColor Yellow
    node --version
    Write-Host ""
}

# =============================================================================
# 2. Testes Go - Raiz (cmd/host, cmd/controller, pkg/)
# =============================================================================
Test-ComandoComSaida "Testes Go (raiz)" { go test -count=1 ./... }

# =============================================================================
# 3. Vet Go - Raiz
# =============================================================================
Test-ComandoComSaida "go vet (raiz)" { go vet ./... }

# =============================================================================
# 4. Build do Host (Windows)
# =============================================================================
New-Item -ItemType Directory -Force -Path dist | Out-Null
Test-ComandoComSaida "Build do bip-host.exe" { go build -trimpath -ldflags="-s -w -H=windowsgui" -o dist\bip-host.exe ./cmd/host }

# =============================================================================
# 5. Build do Controller Legado
# =============================================================================
Test-ComandoComSaida "Build do bip-controller.exe" { go build -trimpath -o dist\bip-controller.exe ./cmd/controller }

# =============================================================================
# 6. Testes do controller-app
# =============================================================================
Push-Location "$raiz\controller-app"
Test-ComandoComSaida "Testes Go (controller-app)" { go test -count=1 ./... }
Test-ComandoComSaida "go vet (controller-app)" { go vet ./... }
Pop-Location
Write-Host ""

# =============================================================================
# 7. Frontend - Dependências, Audit e Build
# =============================================================================
if ($temNode) {
    Push-Location "$raiz\controller-app\frontend"
    Test-ComandoComSaida "npm ci (frontend)" { npm ci }
    Test-ComandoComSaida "npm audit (frontend)" { npm audit --audit-level=high }
    Test-ComandoComSaida "Build do frontend" { npm run build }
    Test-ComandoComSaida "Testes Vitest (frontend)" { npm test }
    Pop-Location
    Write-Host ""
}

# =============================================================================
# 8. Signal Worker - Dependências, Testes, Wrangler
# =============================================================================
if ($temNode) {
    Push-Location "$raiz\cloud\signal-worker"
    Test-ComandoComSaida "npm ci (signal-worker)" { npm ci }
    Test-ComandoComSaida "npm audit (signal-worker)" { npm audit --audit-level=high }
    Test-ComandoComSaida "Testes do Signal Worker" { npm test }
    Test-ComandoComSaida "wrangler dry-run" { npx wrangler deploy --dry-run }
    Pop-Location
    Write-Host ""
}

# =============================================================================
# 9. Build do Wails (controller-app)
# =============================================================================
if ($temNode) {
    Test-ComandoComSaida "Instalar Wails CLI" { go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0 }
    Push-Location "$raiz\controller-app"
    Test-ComandoComSaida "Build do Wails (controller-app)" { wails3 build -nocolour -ldflags "-H=windowsgui" }
    Pop-Location
    Write-Host ""
}

# =============================================================================
# Resultado Final
# =============================================================================
Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  RESULTADO DA VALIDAÇÃO" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan

if ($erros.Count -eq 0) {
    Write-Host "TODAS AS VALIDACOES PASSARAM!" -ForegroundColor Green
    Write-Host ""
    Write-Host "O projeto está pronto para distribuição."
} else {
    Write-Host ("QUANTIDADE DE ERROS ENCONTRADOS: " + $erros.Count) -ForegroundColor Red
    Write-Host ""
    Write-Host "ERROS:" -ForegroundColor Red
    $erros | ForEach-Object { Write-Host "  - $_" -ForegroundColor Red }
    Write-Host ""
    Write-Host "SUCESSOS:" -ForegroundColor Green
    $sucessos | ForEach-Object { Write-Host "  - $_" -ForegroundColor Green }
    Write-Host ""
    Write-Host "Corrija os erros acima antes de distribuir." -ForegroundColor Red
    exit 1
}