# =============================================================================
# Bip Connect - Script de Validação de Build e Testes
# Execute no Windows com PowerShell: .\VALIDAR_BUILD.ps1
# =============================================================================

$ErrorActionPreference = "Stop"

Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  Bip Connect - Validação de Build" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

# Verificar se Go está instalado
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    Write-Host "ERRO: Go não encontrado no PATH. Instale Go 1.26+ e tente novamente." -ForegroundColor Red
    exit 1
}

Write-Host "Go versão:" -ForegroundColor Yellow
go version
Write-Host ""

# Verificar se Node.js está instalado
if (-not (Get-Command node -ErrorAction SilentlyContinue)) {
    Write-Host "AVISO: Node.js não encontrado. Testes do frontend não serão executados." -ForegroundColor Yellow
} else {
    Write-Host "Node.js versão:" -ForegroundColor Yellow
    node --version
    Write-Host ""
}

$raiz = Get-Location
$erros = @()

# =============================================================================
# 1. Testes Go - Raiz (cmd/host, cmd/controller, pkg/)
# =============================================================================
Write-Host ">>> 1. Executando testes Go (raiz)..." -ForegroundColor Cyan
$saida = go test -count=1 ./... 2>&1
if ($LASTEXITCODE -ne 0) {
    Write-Host "FALHA nos testes Go (raiz):" -ForegroundColor Red
    $saida | Write-Host -ForegroundColor Red
    $erros += "Testes Go raiz falharam"
} else {
    Write-Host "Testes Go (raiz): OK" -ForegroundColor Green
}
Write-Host ""

# =============================================================================
# 2. Vet Go - Raiz
# =============================================================================
Write-Host ">>> 2. Executando go vet (raiz)..." -ForegroundColor Cyan
$saida = go vet ./... 2>&1
if ($LASTEXITCODE -ne 0) {
    Write-Host "FALHA no go vet (raiz):" -ForegroundColor Red
    $saida | Write-Host -ForegroundColor Red
    $erros += "go vet raiz falhou"
} else {
    Write-Host "go vet (raiz): OK" -ForegroundColor Green
}
Write-Host ""

# =============================================================================
# 3. Build do Host (Windows)
# =============================================================================
Write-Host ">>> 3. Build do bip-host.exe..." -ForegroundColor Cyan
New-Item -ItemType Directory -Force -Path dist | Out-Null
$saida = go build -trimpath -o dist\bip-host.exe ./cmd/host 2>&1
if ($LASTEXITCODE -ne 0) {
    Write-Host "FALHA no build do host:" -ForegroundColor Red
    $saida | Write-Host -ForegroundColor Red
    $erros += "Build do host falhou"
} else {
    Write-Host "Build do host: OK (dist\bip-host.exe)" -ForegroundColor Green
}
Write-Host ""

# =============================================================================
# 4. Build do Controller Legado
# =============================================================================
Write-Host ">>> 4. Build do bip-controller.exe..." -ForegroundColor Cyan
$saida = go build -trimpath -o dist\bip-controller.exe ./cmd/controller 2>&1
if ($LASTEXITCODE -ne 0) {
    Write-Host "FALHA no build do controller:" -ForegroundColor Red
    $saida | Write-Host -ForegroundColor Red
    $erros += "Build do controller falhou"
} else {
    Write-Host "Build do controller: OK (dist\bip-controller.exe)" -ForegroundColor Green
}
Write-Host ""

# =============================================================================
# 5. Testes do controller-app
# =============================================================================
Write-Host ">>> 5. Executando testes Go do controller-app..." -ForegroundColor Cyan
Push-Location "$raiz\controller-app"
$saida = go test -count=1 ./... 2>&1
if ($LASTEXITCODE -ne 0) {
    Write-Host "FALHA nos testes Go (controller-app):" -ForegroundColor Red
    $saida | Write-Host -ForegroundColor Red
    $erros += "Testes Go controller-app falharam"
} else {
    Write-Host "Testes Go (controller-app): OK" -ForegroundColor Green
}
Write-Host ""

Write-Host ">>> 6. Executando go vet (controller-app)..." -ForegroundColor Cyan
$saida = go vet ./... 2>&1
if ($LASTEXITCODE -ne 0) {
    Write-Host "FALHA no go vet (controller-app):" -ForegroundColor Red
    $saida | Write-Host -ForegroundColor Red
    $erros += "go vet controller-app falhou"
} else {
    Write-Host "go vet (controller-app): OK" -ForegroundColor Green
}
Pop-Location
Write-Host ""

# =============================================================================
# 7. Frontend - Dependências, Audit e Build
# =============================================================================
if (Get-Command node -ErrorAction SilentlyContinue) {
    Write-Host ">>> 7. Instalando dependências do frontend..." -ForegroundColor Cyan
    Push-Location "$raiz\controller-app\frontend"
    $saida = npm ci 2>&1
    if ($LASTEXITCODE -ne 0) {
        Write-Host "FALHA no npm ci:" -ForegroundColor Red
        $saida | Write-Host -ForegroundColor Red
        $erros += "npm ci falhou"
    } else {
        Write-Host "npm ci: OK" -ForegroundColor Green
    }

    Write-Host ">>> 8. Auditoria de dependências (npm audit)..." -ForegroundColor Cyan
    $saida = npm audit --audit-level=high 2>&1
    if ($LASTEXITCODE -ne 0) {
        Write-Host "AVISO: npm audit encontrou problemas (verificar manualmente):" -ForegroundColor Yellow
        $saida | Select-Object -First 20 | Write-Host -ForegroundColor Yellow
    } else {
        Write-Host "npm audit: OK" -ForegroundColor Green
    }

    Write-Host ">>> 9. Build do frontend..." -ForegroundColor Cyan
    $saida = npm run build 2>&1
    if ($LASTEXITCODE -ne 0) {
        Write-Host "FALHA no build do frontend:" -ForegroundColor Red
        $saida | Write-Host -ForegroundColor Red
        $erros += "Build do frontend falhou"
    } else {
        Write-Host "Build do frontend: OK" -ForegroundColor Green
    }

    Write-Host ">>> 10. Testes Vitest do frontend..." -ForegroundColor Cyan
    $saida = npx vitest run 2>&1
    if ($LASTEXITCODE -ne 0) {
        Write-Host "FALHA nos testes Vitest:" -ForegroundColor Red
        $saida | Write-Host -ForegroundColor Red
        $erros += "Testes Vitest falharam"
    } else {
        Write-Host "Testes Vitest: OK" -ForegroundColor Green
    }
    Pop-Location
    Write-Host ""
}

# =============================================================================
# 11. Signal Worker - Dependências, Testes, Wrangler
# =============================================================================
if (Get-Command node -ErrorAction SilentlyContinue) {
    Write-Host ">>> 11. Instalando dependências do Signal Worker..." -ForegroundColor Cyan
    Push-Location "$raiz\cloud\signal-worker"
    $saida = npm ci 2>&1
    if ($LASTEXITCODE -ne 0) {
        Write-Host "FALHA no npm ci (signal-worker):" -ForegroundColor Red
        $saida | Write-Host -ForegroundColor Red
        $erros += "npm ci signal-worker falhou"
    } else {
        Write-Host "npm ci (signal-worker): OK" -ForegroundColor Green
    }

    Write-Host ">>> 12. Auditoria de dependências (signal-worker)..." -ForegroundColor Cyan
    $saida = npm audit --audit-level=high 2>&1
    if ($LASTEXITCODE -ne 0) {
        Write-Host "AVISO: npm audit encontrou problemas (verificar manualmente):" -ForegroundColor Yellow
        $saida | Select-Object -First 20 | Write-Host -ForegroundColor Yellow
    } else {
        Write-Host "npm audit (signal-worker): OK" -ForegroundColor Green
    }

    Write-Host ">>> 13. Testes do Signal Worker..." -ForegroundColor Cyan
    $saida = npm test 2>&1
    if ($LASTEXITCODE -ne 0) {
        Write-Host "FALHA nos testes do Signal Worker:" -ForegroundColor Red
        $saida | Write-Host -ForegroundColor Red
        $erros += "Testes do Signal Worker falharam"
    } else {
        Write-Host "Testes do Signal Worker: OK" -ForegroundColor Green
    }

    Write-Host ">>> 14. Wrangler dry-run (validar bundle)..." -ForegroundColor Cyan
    $saida = npx wrangler deploy --dry-run 2>&1
    if ($LASTEXITCODE -ne 0) {
        Write-Host "FALHA no wrangler dry-run:" -ForegroundColor Red
        $saida | Write-Host -ForegroundColor Red
        $erros += "wrangler dry-run falhou"
    } else {
        Write-Host "wrangler dry-run: OK" -ForegroundColor Green
    }
    Pop-Location
    Write-Host ""
}

# =============================================================================
# 12. Build do Wails (controller-app)
# =============================================================================
if (Get-Command node -ErrorAction SilentlyContinue) {
    Write-Host ">>> 15. Instalando Wails CLI..." -ForegroundColor Cyan
    $saida = go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0 2>&1
    if ($LASTEXITCODE -ne 0) {
        Write-Host "FALHA ao instalar Wails CLI:" -ForegroundColor Red
        $saida | Write-Host -ForegroundColor Red
        $erros += "Instalação do Wails CLI falhou"
    } else {
        Write-Host "Wails CLI instalado: OK" -ForegroundColor Green
    }

    Write-Host ">>> 16. Build do Wails (controller-app)..." -ForegroundColor Cyan
    Push-Location "$raiz\controller-app"
    $saida = wails3 build -nocolour 2>&1
    if ($LASTEXITCODE -ne 0) {
        Write-Host "FALHA no build do Wails:" -ForegroundColor Red
        $saida | Write-Host -ForegroundColor Red
        $erros += "Build do Wails falhou"
    } else {
        Write-Host "Build do Wails: OK (controller-app/bin/controller-app.exe)" -ForegroundColor Green
    }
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
    Write-Host "✓ TODAS AS VALIDAÇÕES PASSARAM!" -ForegroundColor Green
    Write-Host ""
    Write-Host "O projeto está pronto para distribuição."
} else {
    Write-Host "✗ $($erros.Count) ERRO(S) ENCONTRADO(S):" -ForegroundColor Red
    $erros | ForEach-Object { Write-Host "  - $_" -ForegroundColor Red }
    Write-Host ""
    Write-Host "Corrija os erros acima antes de distribuir." -ForegroundColor Red
    exit 1
}