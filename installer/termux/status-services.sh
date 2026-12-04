#!/data/data/com.termux/files/usr/bin/bash
# Verificar status dos serviços do Bip Connect

echo "=== Status dos Serviços Bip Connect ==="
echo ""

IP=$(hostname -I | awk '{print $1}')
echo "IP do dispositivo: ${IP:-não disponível}"
echo ""

echo "--- Processos rodando ---"
if pgrep -f "node server.js" > /dev/null; then
    echo "✓ Signal Worker / Atualizações: RODANDO"
    pgrep -af "node server.js"
else
    echo "✗ Signal Worker / Atualizações: NÃO ESTÁ RODANDO"
fi

if pgrep -f "coturn" > /dev/null; then
    echo "✓ TURN Server: RODANDO"
else
    echo "○ TURN Server: não configurado"
fi

echo ""
echo "--- Portas em uso ---"
if command -v netstat &> /dev/null; then
    netstat -tlnp 2>/dev/null | grep -E ':8080|:3000|:3478' || echo "  Nenhuma porta do Bip Connect em uso"
elif command -v ss &> /dev/null; then
    ss -tlnp 2>/dev/null | grep -E ':8080|:3000|:3478' || echo "  Nenhuma porta do Bip Connect em uso"
else
    echo "  (netstat/ss não disponível)"
fi

echo ""
echo "--- Testar endpoints ---"
if command -v curl &> /dev/null; then
    echo -n "Signal Worker: "
    curl -s -o /dev/null -w "%{http_code}" http://localhost:8080/ 2>/dev/null && echo " (OK)" || echo " (não responde)"

    echo -n "Atualizações: "
    curl -s -o /dev/null -w "%{http_code}" http://localhost:3000/ 2>/dev/null && echo " (OK)" || echo " (não responde)"
else
    echo "  (curl não disponível)"
fi

echo ""
echo "=== Fim do status ==="
