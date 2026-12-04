#!/data/data/com.termux/files/usr/bin/bash
# Bip Connect - Script de inicialização dos serviços no Termux
# Execute: ./start-services.sh

set -e

echo ""
echo "========================================"
echo "  Bip Connect - Servidor Termux"
echo "  Redmi Note 11"
echo "========================================"
echo ""

# Manter o dispositivo acordado
termux-wake-lock

# Criar diretório de logs
mkdir -p ~/bip-connect/logs

# Verificar se o Node.js está instalado
if ! command -v node &> /dev/null; then
    echo "Node.js não encontrado. Instalando..."
    pkg install -y nodejs-lts
fi

# 1. Iniciar Signal Worker
echo "[1/3] Iniciando Signal Worker..."
if [ -f ~/bip-connect/cloud/signal-worker/server.cjs ]; then
    cd ~/bip-connect/cloud/signal-worker
    nohup node server.cjs > ~/bip-connect/logs/signal-worker.log 2>&1 &
    SIGNAL_PID=$!
    echo "    Signal Worker iniciado (PID: $SIGNAL_PID)"
elif [ -f ~/bip-connect/cloud/signal-worker/server.js ]; then
    cd ~/bip-connect/cloud/signal-worker
    nohup node server.js > ~/bip-connect/logs/signal-worker.log 2>&1 &
    SIGNAL_PID=$!
    echo "    Signal Worker iniciado (PID: $SIGNAL_PID)"
else
    echo "    ERRO: server.js não encontrado em ~/bip-connect/cloud/signal-worker/"
fi

sleep 2

# 2. Iniciar servidor de atualizações
echo "[2/3] Iniciando servidor de atualizações..."
if [ -d ~/bip-updates ]; then
    cd ~/bip-updates
    nohup node server.js > ~/bip-connect/logs/updates-server.log 2>&1 &
    UPDATES_PID=$!
    echo "    Servidor de atualizações iniciado (PID: $UPDATES_PID)"
else
    echo "    AVISO: diretório ~/bip-updates não encontrado. Criando..."
    mkdir -p ~/bip-updates/manifests ~/bip-updates/downloads
    echo "    Copie os manifestos para ~/bip-updates/manifests/ e inicie manualmente"
fi

sleep 2

# 3. Iniciar TURN server (opcional - descomente se quiser usar)
echo "[3/3] TURN server..."
echo "    TURN server pulado (descomente no script para ativar)"
# if command -v coturn &> /dev/null; then
#     nohup coturn -c ~/bip-turn/turnserver.conf > ~/bip-connect/logs/turn.log 2>&1 &
#     TURN_PID=$!
#     echo "    TURN server iniciado (PID: $TURN_PID)"
# fi

echo ""
echo "========================================"
echo "  Servidores iniciados com sucesso!"
echo "========================================"
echo ""
echo "  Signal Worker:  http://$(hostname -i | awk '{print $1}'):8080"
echo "  Atualizações:   http://$(hostname -i | awk '{print $1}'):3000"
echo "  Logs:           ~/bip-connect/logs/"
echo ""
echo "  Para parar os serviços:"
echo "    kill \$(pgrep -f 'node server.js')"
echo ""
echo "  Para ver os logs em tempo real:"
echo "    tail -f ~/bip-connect/logs/signal-worker.log"
echo ""
