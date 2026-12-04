#!/data/data/com.termux/files/usr/bin/bash
# =============================================================================
# Bip Connect - Deploy no Redmi Note 11 (Termux)
# Execute no Termux: bash deploy-redmi.sh
# =============================================================================

set -e

echo "========================================"
echo "  Bip Connect - Deploy Termux"
echo "  Redmi Note 11"
echo "========================================"
echo ""

# Cores para output
VERDE='\033[0;32m'
AMARELO='\033[1;33m'
VERMELHO='\033[0;31m'
NC='\033[0m' # No Color

log_info()  { echo -e "${VERDE}[INFO]${NC}  $1"; }
log_warn()  { echo -e "${AMARELO}[AVISO]${NC} $1"; }
log_erro()  { echo -e "${VERMELHO}[ERRO]${NC} $1"; }

BASE_DIR="$HOME/bip-connect"
SIGNAL_DIR="$BASE_DIR/cloud/signal-worker"
UPDATES_DIR="$BASE_DIR/bip-updates"
LOGS_DIR="$BASE_DIR/logs"

# Verificar se está no Termux
if [ -z "$TERMUX_VERSION" ]; then
    log_erro "Este script deve ser executado dentro do Termux."
    exit 1
fi

# 1. Atualizar pacotes do Termux
log_info "Atualizando pacotes do Termux..."
pkg update -y && pkg upgrade -y

# 2. Instalar dependências
log_info "Instalando Node.js..."
if ! command -v node &> /dev/null; then
    pkg install -y nodejs-lts
fi

log_info "Instalando Git..."
pkg install -y git

log_info "Instalando curl..."
pkg install -y curl

# 3. Criar estrutura de diretórios
log_info "Criando estrutura de diretórios..."
mkdir -p "$BASE_DIR"
mkdir -p "$LOGS_DIR"
mkdir -p "$UPDATES_DIR/manifests"
mkdir -p "$UPDATES_DIR/downloads"

# 4. Clonar o repositório (se ainda não clonado)
if [ ! -d "$SIGNAL_DIR" ]; then
    log_info "Clonando repositório Bip Connect..."
    echo ""
    log_warn "Você precisa fornecer a URL do seu repositório privado."
    log_warn "Exemplo: git clone https://github.com/SEU_USUARIO/bip-connect.git $BASE_DIR"
    echo ""
    read -p "URL do repositório Git (ou deixe em branco para pular): " REPO_URL
    if [ -n "$REPO_URL" ]; then
        git clone "$REPO_URL" "$BASE_DIR"
    else
        log_warn "Repositório não clonado. Copie os arquivos manualmente para $BASE_DIR"
    fi
fi

# 5. Instalar dependências do Signal Worker
if [ -d "$SIGNAL_DIR" ]; then
    log_info "Instalando dependências do Signal Worker..."
    cd "$SIGNAL_DIR"
    npm install
fi

# 6. Configurar servidor de atualizações
if [ ! -d "$UPDATES_DIR/server.js" ]; then
    log_warn "Criando servidor de atualizações básico..."
    cat > "$UPDATES_DIR/server.js" << 'EOF'
const http = require('http');
const fs = require('fs');
const path = require('path');

const PORT = 3000;
const MANIFESTS_DIR = path.join(__dirname, 'manifests');
const DOWNLOADS_DIR = path.join(__dirname, 'downloads');

const server = http.createServer((req, res) => {
    const url = new URL(req.url, `http://localhost:${PORT}`);

    if (url.pathname.startsWith('/manifest/') && req.method === 'GET') {
        const manifestFile = path.join(MANIFESTS_DIR, path.basename(url.pathname));
        if (fs.existsSync(manifestFile)) {
            res.writeHead(200, { 'Content-Type': 'application/json' });
            res.end(fs.readFileSync(manifestFile));
        } else {
            res.writeHead(404);
            res.end('Manifesto não encontrado');
        }
    } else if (url.pathname.startsWith('/downloads/') && req.method === 'GET') {
        const filePath = path.join(DOWNLOADS_DIR, path.basename(url.pathname));
        if (fs.existsSync(filePath)) {
            res.writeHead(200, {
                'Content-Type': 'application/octet-stream',
                'Content-Disposition': `attachment; filename="${path.basename(filePath)}"`
            });
            res.end(fs.readFileSync(filePath));
        } else {
            res.writeHead(404);
            res.end('Arquivo não encontrado');
        }
    } else {
        res.writeHead(200, { 'Content-Type': 'text/plain' });
        res.end('Bip Connect Update Server - OK');
    }
});

server.listen(PORT, () => {
    console.log(`Servidor de atualizações rodando na porta ${PORT}`);
});
EOF
fi

# 7. Criar variáveis de ambiente
log_info "Configurando variáveis de ambiente..."
cat > "$BASE_DIR/.env" << EOF
BIP_SIGNALING_URL=ws://0.0.0.0:8080/ws
BIP_SIGNAL_HTTP_URL=http://0.0.0.0:8080
BIP_AUTH_TOKEN=
BIP_HOST_MANIFEST_URL=http://0.0.0.0:3000/manifest/host.json
BIP_ADMIN_MANIFEST_URL=http://0.0.0.0:3000/manifest/admin.json
TURN_KEY_ID=
TURN_KEY_API_TOKEN=
USUARIOS_DIR=data/usuarios
DOWNLOAD_DIR=data/downloads
UPLOAD_DIR=data/uploads
EOF

# 8. Criar serviços systemd-like (usando nohup)
log_info "Criando scripts de controle..."

cat > "$BASE_DIR/start-services.sh" << 'STARTEOF'
#!/data/data/com.termux/files/usr/bin/bash
set -e

BASE_DIR="$HOME/bip-connect"
LOGS_DIR="$BASE_DIR/logs"
mkdir -p "$LOGS_DIR"

# Manter dispositivo acordado
termux-wake-lock 2>/dev/null || true

# 1. Signal Worker
echo "[1/3] Iniciando Signal Worker..."
if [ -f "$BASE_DIR/cloud/signal-worker/server.js" ]; then
    cd "$BASE_DIR/cloud/signal-worker"
    nohup node server.js > "$LOGS_DIR/signal-worker.log" 2>&1 &
    echo "Signal Worker iniciado (PID: $!)"
else
    echo "ERRO: server.js não encontrado"
fi

sleep 2

# 2. Servidor de atualizações
echo "[2/3] Iniciando servidor de atualizações..."
if [ -d "$BASE_DIR/bip-updates" ]; then
    cd "$BASE_DIR/bip-updates"
    nohup node server.js > "$LOGS_DIR/updates-server.log" 2>&1 &
    echo "Servidor de atualizações iniciado (PID: $!)"
else
    echo "AVISO: diretório bip-updates não encontrado"
fi

sleep 2

echo ""
echo "Servidores iniciados!"
echo "Signal Worker:  http://$(hostname -I | awk '{print $1}'):8080"
echo "Atualizações:   http://$(hostname -I | awk '{print $1}'):3000"
echo "Logs:           $LOGS_DIR/"
STARTEOF

cat > "$BASE_DIR/stop-services.sh" << 'STOPEOF'
#!/data/data/com.termux/files/usr/bin/bash
echo "Parando serviços do Bip Connect..."
pkill -f "node server.js" 2>/dev/null || echo "Nenhum servidor Node.js rodando"
termux-wake-unlock 2>/dev/null || true
echo "Todos os serviços parados."
STOPEOF

chmod +x "$BASE_DIR/start-services.sh"
chmod +x "$BASE_DIR/stop-services.sh"

# 9. Instruções finais
echo ""
echo "========================================"
echo "  Deploy concluído!"
echo "========================================"
echo ""
log_info "Próximos passos:"
echo "  1. Copie os arquivos do repositório para $BASE_DIR (se ainda não fez)"
echo "  2. Execute: bash $BASE_DIR/start-services.sh"
echo "  3. Verifique: bash $BASE_DIR/stop-services.sh (para parar)"
echo "  4. Anote o IP do Redmi: hostname -I | awk '{print \$1}'"
echo ""
log_warn "IMPORTANTE: Este servidor é temporário. Quando a empresa aprovar,"
log_warn "migre para o Oracle Cloud seguindo o guia MIGRACAO_ORACLE.md"
echo ""
