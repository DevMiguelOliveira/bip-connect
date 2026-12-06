# Bip Connect - Servidor Linux via Termux (Redmi Note 11)

Este guia mostra como transformar seu Redmi Note 11 em um servidor Linux usando Termux para hospedar:
- Signal Worker (WebRTC signaling)
- Servidor de atualizações (auto-update do host e admin)
- TURN Server (opcional, para conexões WebRTC via relay)

## Pré-requisitos

- Redmi Note 11 com Android 11+
- Termux instalado (via F-Droid, NÃO via Google Play Store)
- Termux:API (opcional, para notificações)
- Carregador conectado (o servidor fica ligado 24/7)
- Wi-Fi estável (preferencialmente em modo "não desligar Wi-Fi durante o sono")

---

## Passo 1: Instalar o Termux

Baixe o Termux em:
- **F-Droid**: https://f-droid.org/packages/com.termux/
- **GitHub**: https://github.com/termux/termux/releases

**NÃO instale via Google Play Store** (a versão da Play Store é antiga e não recebe atualizações).

---

## Passo 2: Configuração básica do Termux

Abra o Termux e execute:

```bash
# Atualizar pacotes
pkg update && pkg upgrade -y

# Instalar ferramentas essenciais
pkg install -y nodejs-lts git curl wget openssh proot coturn

# Permitir que o Termux use Wi-Fi em segundo plano
termux-wake-lock

# Permitir armazenamento (se precisar salvar arquivos no dispositivo)
termux-setup-storage
```

---

## Passo 3: Clonar o repositório do Bip Connect

```bash
# Criar diretório para o projeto
mkdir -p ~/bip-connect
cd ~/bip-connect

# Clonar o repositório (substitua pelo seu usuário do GitHub)
git clone https://github.com/SEU_USUARIO/bip-connect.git .
```

Se você não clonou ainda, pode copiar os arquivos do projeto via USB ou criar manualmente.

---

## Passo 4: Configurar o Signal Worker

Vamos configurar o Cloudflare Workers para rodar localmente no Termux usando `wrangler` ou um servidor Node.js simples.

### Opção A: Usar wrangler (recomendado para desenvolvimento)

```bash
cd ~/bip-connect/cloud/signal-worker

# Instalar dependências
npm install

# Instalar wrangler globalmente
npm install -g wrangler

# Fazer login no Cloudflare (via navegador no celular)
wrangler login

# Fazer deploy
wrangler deploy
```

### Opção B: Servidor Node.js local (mais simples para Termux)

Crie um arquivo `server.js` na pasta `cloud/signal-worker/`:

```javascript
// Servidor de sinalização simples para Termux
const http = require('http');
const WebSocket = require('ws');

const PORT = 8080;
const clients = new Map();

const server = http.createServer((req, res) => {
  res.writeHead(200, { 'Content-Type': 'application/json' });
  res.end(JSON.stringify({ status: 'Bip Connect Signal Worker', version: '1.0.0' }));
});

const wss = new WebSocket.Server({ server });

wss.on('connection', (ws) => {
  const clientId = Math.random().toString(36).substring(7);
  clients.set(clientId, ws);
  
  console.log(`Cliente conectado: ${clientId}`);
  
  ws.on('message', (message) => {
    try {
      const data = JSON.parse(message);
      console.log(`Mensagem de ${clientId}: ${data.tipo}`);
      
      // Repassar para o cliente destino
      if (data.para && clients.has(data.para)) {
        clients.get(data.para).send(JSON.stringify({
          de: clientId,
          ...data
        }));
      }
    } catch (e) {
      console.error('Erro ao processar mensagem:', e);
    }
  });
  
  ws.on('close', () => {
    clients.delete(clientId);
    console.log(`Cliente desconectado: ${clientId}`);
  });
});

server.listen(PORT, '0.0.0.0', () => {
  console.log(`Signal Worker rodando na porta ${PORT}`);
});
```

Iniciar o servidor:

```bash
cd ~/bip-connect/cloud/signal-worker
npm install ws
node server.js
```

---

## Passo 5: Configurar Servidor de Atualizações

O auto-update do Bip Connect consulta um manifesto JSON em `https://bip-connect.onrender.com/manifest/host.json` e `admin.json`.

Crie um servidor HTTP simples para servir esses arquivos:

```bash
mkdir -p ~/bip-updates/manifests
mkdir -p ~/bip-updates/downloads
```

Copie os manifestos que criamos:

```bash
cp ~/bip-connect/installer/manifests/host.json ~/bip-updates/manifests/
cp ~/bip-connect/installer/manifests/admin.json ~/bip-updates/manifests/
```

Edite os manifestos para apontar para o IP do seu celular:

```json
{
  "app_name": "bip-host",
  "version": "1.0.0",
  "channel": "stable",
  "platform": "windows",
  "arch": "amd64",
  "latest": {
    "version": "1.0.1",
    "url": "http://SEU_IP:3000/downloads/bip-host-1.0.1.exe",
    "sha256": "SUA_SHA256_AQUI",
    "size": 15728640,
    "published_at": "2026-12-03T10:00:00Z",
    "mandatory": false,
    "changelog": "Versão inicial para servidor Termux"
  },
  "updated_at": "2026-12-03T10:00:00Z"
}
```

Crie o servidor de atualizações (`~/bip-updates/server.js`):

```javascript
const http = require('http');
const fs = require('fs');
const path = require('path');

const PORT = 3000;
const BASE_DIR = __dirname;

const server = http.createServer((req, res) => {
  let filePath = path.join(BASE_DIR, req.url === '/' ? '/manifests/host.json' : req.url);
  
  fs.access(filePath, fs.constants.R_OK, (err) => {
    if (err) {
      res.writeHead(404, { 'Content-Type': 'text/plain' });
      res.end('Arquivo não encontrado');
      return;
    }
    
    const ext = path.extname(filePath);
    let contentType = 'application/octet-stream';
    
    switch (ext) {
      case '.json': contentType = 'application/json'; break;
      case '.exe': contentType = 'application/vnd.microsoft.portable-executable'; break;
      case '.html': contentType = 'text/html'; break;
    }
    
    res.writeHead(200, { 'Content-Type': contentType });
    fs.createReadStream(filePath).pipe(res);
  });
});

server.listen(PORT, '0.0.0.0', () => {
  console.log(`Servidor de atualizações rodando na porta ${PORT}`);
});
```

Iniciar:

```bash
cd ~/bip-updates
node server.js
```

---

## Passo 6: Configurar TURN Server (opcional)

Para conexões WebRTC quando não há acesso direto (NAT simétrico):

```bash
# O coturn já foi instalado no passo 2

# Criar diretório de configuração
mkdir -p ~/bip-turn

# Criar arquivo de configuração coturn
cat > ~/bip-turn/turnserver.conf << 'EOF'
listening-port=3478
tls-listening-port=5349
listening-ip=0.0.0.0
relay-ip=0.0.0.0
external-ip=SEU_IP_DO_CELULAR
verbose
fingerprint
lt-cred-mech
user=turnuser:turnsenha123
realm=bipconnect.com
cert=/data/data/com.termux/files/home/bip-turn/cert.pem
pkey=/data/data/com.termux/files/home/bip-turn/key.pem
no-stdout-log
EOF

# Gerar certificados auto-assinados (para desenvolvimento)
openssl req -x509 -newkey rsa:2048 -keyout ~/bip-turn/key.pem -out ~/bip-turn/cert.pem -days 365 -nodes -subj "/CN=bipconnect.com"

# Iniciar o TURN server
coturn -c ~/bip-turn/turnserver.conf
```

---

## Passo 7: Script de inicialização automática

Crie um script para iniciar todos os serviços quando o Termux abrir:

```bash
cat > ~/bip-connect/installer/termux/start-services.sh << 'EOF'
#!/data/data/com.termux/files/usr/bin/bash

echo "=== Iniciando servidores Bip Connect ==="

# Manter o dispositivo acordado
termux-wake-lock

# Iniciar Signal Worker
cd ~/bip-connect/cloud/signal-worker
node server.js > ~/bip-connect/logs/signal-worker.log 2>&1 &
echo "Signal Worker iniciado (PID: $!)"

# Iniciar servidor de atualizações
cd ~/bip-updates
node server.js > ~/bip-connect/logs/updates-server.log 2>&1 &
echo "Servidor de atualizações iniciado (PID: $!)"

# Iniciar TURN server (opcional)
# coturn -c ~/bip-turn/turnserver.conf > ~/bip-connect/logs/turn.log 2>&1 &
# echo "TURN server iniciado (PID: $!)"

echo "=== Todos os serviços iniciados ==="
echo "Signal Worker: http://SEU_IP:8080"
echo "Atualizações: http://SEU_IP:3000"
EOF

chmod +x ~/bip-connect/installer/termux/start-services.sh
```

Criar diretório de logs:

```bash
mkdir -p ~/bip-connect/logs
```

---

## Passo 8: Obter o IP do seu Redmi Note 11

```bash
# Verificar IP no Wi-Fi
ifconfig wlan0

# Ou usar
termux-wifi-connectioninfo
```

Anote o IP (ex: `192.168.1.105`). Você precisará configurar:
- No host: `--signal ws://SEU_IP:8080/ws`
- No admin: mesma URL de sinalização
- Nos manifestos de atualização: `http://SEU_IP:3000/...`

---

## Passo 9: Configurar o host para usar seu servidor

No arquivo `cmd/host/main.go`, altere a URL padrão:

```go
defaultSignalingURL = "ws://SEU_IP:8080/ws"
defaultManifestURL  = "http://SEU_IP:3000/manifest/host.json"
```

Recompile o host:

```bash
cd ~/bip-connect/cmd/host
GOOS=windows GOARCH=amd64 go build -o bip-host.exe .
```

---

## Passo 10: Manter o servidor ligado

Para evitar que o Android suspenda o Termux:

1. **Configurações do Android > Bateria > Bip Connect/Termux > Sem restrições**
2. **Configurações > Wi-Fi > Avançado > Manter Wi-Fi ligado durante o sono: Sempre**
3. No Termux, execute: `termux-wake-lock`

---

## Solução de problemas

| Problema | Solução |
|----------|---------|
| Portas bloqueadas | Verifique se o firewall do roteador permite portas 8080, 3000, 3478 |
| App fecha sozinho | Use `termux-wake-lock` e desative otimização de bateria |
| Conexão WebRTC falha | Configure o TURN server ou use apenas em rede local |
| Termux não inicia | Reinstale via F-Droid, não use Play Store |

---

## URLs resumidas após configuração

- **Signal Worker**: `ws://SEU_IP:8080/ws`
- **ICE Servers**: `http://SEU_IP:8080/ice-servers`
- **Atualizações Host**: `http://SEU_IP:3000/manifest/host.json`
- **Atualizações Admin**: `http://SEU_IP:3000/manifest/admin.json`
- **TURN Server**: `turn://SEU_IP:3478` (se configurado)

---

## Segurança importante

Este é um servidor de desenvolvimento/homologação. Para produção real:
- Use HTTPS (certificados válidos, não auto-assinados)
- Autentique as requisições do manifesto de atualizações
- Limite o acesso às portas apenas de IPs confiáveis
- Não exponha o TURN server sem autenticação adequada
