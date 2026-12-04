#!/data/data/com.termux/files/usr/bin/bash
# Parar todos os serviços do Bip Connect

echo "Parando serviços do Bip Connect..."

# Matar processos node server.cjs e node server.js
pkill -f "node server.cjs" 2>/dev/null || true
pkill -f "node server.js" 2>/dev/null || echo "  Nenhum servidor Node.js rodando"

# Matar coturn se estiver rodando
pkill -f "coturn" 2>/dev/null || echo "  Nenhum TURN server rodando"

# Liberar wake lock
termux-wake-unlock 2>/dev/null || true

echo "Todos os serviços foram parados."
