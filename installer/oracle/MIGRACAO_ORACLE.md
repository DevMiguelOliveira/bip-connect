# Bip Connect - Migração do Termux para Oracle Cloud

Este guia explica como migrar o servidor do Redmi Note 11 (Termux) para o Oracle Cloud quando a empresa aprovar a infraestrutura.

---

## Visão geral

| Componente | Termux (temporário) | Oracle Cloud (produção) |
|------------|---------------------|-------------------------|
| Signal Worker | `ws://192.168.x.x:8080/ws` | `wss://signal.bipconnect.com/ws` |
| Atualizações | `http://192.168.x.x:3000/` | `https://bip-connect.onrender.com/` |
| TURN Server | opcional / coturn local | serviço dedicado ou credenciais Cloudflare |
| Domínio | IP local | `bipconnect.com` (comprado) |
| SSL | nenhum (desenvolvimento) | Let's Encrypt / Oracle Certificate Manager |

---

## Passo 1: Preparar o código para produção

Antes de migrar, certifique-se de que o projeto use variáveis de ambiente em vez de URLs hardcoded:

### No `cmd/host/main.go`

Substitua as constantes fixas por leitura de variáveis de ambiente:

```go
import "os"

func getEnv(key, fallback string) string {
    if v := os.Getenv(key); v != "" {
        return v
    }
    return fallback
}

const (
    heartbeatInterval   = 25 * time.Second
    readTimeout         = 60 * time.Second
    writeTimeout        = 5 * time.Second
    minBackoff          = 1 * time.Second
    maxBackoff          = 30 * time.Second
    updateCheckInterval = 6 * time.Hour
)

var (
    defaultSignalingURL = getEnv("BIP_SIGNALING_URL", "ws://localhost:8080/ws")
    defaultManifestURL  = getEnv("BIP_HOST_MANIFEST_URL", "http://localhost:3000/manifest/host.json")
    appVersion          = "1.0.0"
    appChannel          = "stable"
)
```

### No `controller-app/main.go`

```go
var (
    adminAppVersion   = "1.0.0"
    adminAppChannel   = "stable"
    adminManifestURL  = getEnv("BIP_ADMIN_MANIFEST_URL", "http://localhost:3000/manifest/admin.json")
)
```

### No `pkg/update/update.go`

O cliente de update já aceita a URL do manifesto via construtor. Basta passar a variável de ambiente ao inicializar.

---

## Passo 2: Provisionar instância no Oracle Cloud

### 1. Criar conta Oracle Cloud Free Tier
- Acesse https://www.oracle.com/cloud/free/
- O Oracle Always Free inclui:
  - 2 instâncias VM (1/8 OCPU, 1 GB RAM cada)
  - Armazenamento em bloco 200 GB
  - 10 TB de transferência mensal
  - 1 IP público

### 2. Criar instância Linux
- Escolha: Canonical Ubuntu 22.04 ou Oracle Linux 9
- Formato: VM.Standard.E2.1.Micro (1 OCPU, 1 GB RAM) — gratuito
- Adicione sua chave SSH para acesso seguro

### 3. Configurar rede (Security List)
No Oracle Cloud Console > Networking > Virtual Cloud Network > Security List, adicione regras de entrada:

| Porta | Protocolo | Origem | Destino | Uso |
|-------|-----------|--------|---------|-----|
| 22 | TCP | 0.0.0.0/0 | Instância | SSH |
| 80 | TCP | 0.0.0.0/0 | Instância | HTTP (redirect para HTTPS) |
| 443 | TCP | 0.0.0.0/0 | Instância | HTTPS (produção) |
| 8080 | TCP | 0.0.0.0/0 | Instância | Signal Worker (se não usar proxy reverso) |
| 3000 | TCP | 0.0.0.0/0 | Instância | Atualizações (se não usar proxy reverso) |
| 3478 | UDP | 0.0.0.0/0 | Instância | TURN Server (se usar coturn) |
| 5349 | TCP | 0.0.0.0/0 | Instância | TURN TLS (se usar coturn) |

---

## Passo 3: Instalar e configurar no Oracle

Conecte via SSH e execute:

```bash
# Atualizar sistema
sudo apt update && sudo apt upgrade -y

# Instalar Node.js 20 LTS
curl -fsSL https://deb.nodesource.com/setup_20.x | sudo -E bash -
sudo apt install -y nodejs

# Instalar Go 1.26
wget https://go.dev/dl/go1.26.0.linux-amd64.tar.gz
sudo tar -C /usr/local -xzf go1.26.0.linux-amd64.tar.gz
echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.bashrc
source ~/.bashrc

# Instalar coturn (opcional)
sudo apt install -y coturn

# Instalar Nginx (proxy reverso + SSL)
sudo apt install -y nginx certbot python3-certbot-nginx

# Criar diretórios
sudo mkdir -p /opt/bip-connect/signal-worker
sudo mkdir -p /opt/bip-connect/updates/manifests
sudo mkdir -p /opt/bip-connect/updates/downloads
sudo mkdir -p /opt/bip-connect/logs
```

---

## Passo 4: Deploy do Signal Worker no Oracle

```bash
# Copiar arquivos para o servidor
scp -r cloud/signal-worker/* ubuntu@SEU_IP_ORACLE:/opt/bip-connect/signal-worker/

# No servidor Oracle
cd /opt/bip-connect/signal-worker
npm install

# Criar serviço systemd para iniciar automaticamente
sudo tee /etc/systemd/system/bip-signal.service << 'EOF'
[Unit]
Description=Bip Connect Signal Worker
After=network.target

[Service]
Type=simple
User=ubuntu
WorkingDirectory=/opt/bip-connect/signal-worker
ExecStart=/usr/bin/node server.js
Restart=always
RestartSec=5
Environment=PORT=8080
Environment=BIP_AUTH_TOKEN=SEU_TOKEN_AQUI

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl daemon-reload
sudo systemctl enable bip-signal
sudo systemctl start bip-signal
```

---

## Passo 5: Deploy do servidor de atualizações

```bash
# Copiar manifestos
cp installer/manifests/host.json /opt/bip-connect/updates/manifests/
cp installer/manifests/admin.json /opt/bip-connect/updates/manifests/

# Editar os manifestos para apontar para o domínio de atualizações
# url: https://bip-connect.onrender.com/downloads/bip-host-1.0.1.exe

# Criar serviço systemd
sudo tee /etc/systemd/system/bip-updates.service << 'EOF'
[Unit]
Description=Bip Connect Update Server
After=network.target

[Service]
Type=simple
User=ubuntu
WorkingDirectory=/opt/bip-connect/updates
ExecStart=/usr/bin/node server.js
Restart=always
RestartSec=5
Environment=PORT=3000

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl daemon-reload
sudo systemctl enable bip-updates
sudo systemctl start bip-updates
```

---

## Passo 6: Configurar Nginx + SSL (HTTPS)

```bash
# Obter certificado SSL gratuito via Let's Encrypt
sudo certbot --nginx -d signal.bipconnect.com -d bip-connect.onrender.com

# Configurar proxy reverso para o Signal Worker
sudo tee /etc/nginx/sites-available/bip-signal << 'EOF'
server {
    listen 80;
    server_name signal.bipconnect.com;
    return 301 https://$server_name$request_uri;
}

server {
    listen 443 ssl;
    server_name signal.bipconnect.com;

    ssl_certificate /etc/letsencrypt/live/signal.bipconnect.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/signal.bipconnect.com/privkey.pem;

    location / {
        proxy_pass http://localhost:8080;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
    }
}
EOF

sudo ln -s /etc/nginx/sites-available/bip-signal /etc/nginx/sites-enabled/
sudo nginx -t
sudo systemctl reload nginx
```

---

## Passo 7: Configurar variáveis de ambiente no cliente

No Windows (máquinas dos técnicos), defina as variáveis antes de executar o host:

```powershell
# No PowerShell
$env:BIP_SIGNALING_URL="wss://signal.bipconnect.com/ws"
$env:BIP_HOST_MANIFEST_URL="https://bip-connect.onrender.com/manifest/host.json"
.\bip-host.exe
```

Ou crie um arquivo `.env` na mesma pasta do executável e modifique o código Go para lê-lo automaticamente.

---

## Passo 8: Compilar e distribuir instaladores

No Windows com NSIS instalado:

```bash
# Compilar o host para Windows
cd cmd/host
GOOS=windows GOARCH=amd64 go build -o bip-host.exe .

# Compilar o admin para Windows
cd controller-app
wails build -platform windows/amd64

# Criar instaladores com NSIS
makensis installer/windows/bip-host-installer.nsis
makensis installer/windows/bip-controller-installer.nsis
```

Distribua os `.exe` gerados para os técnicos da empresa.

---

## Checklist de migração

- [ ] Código ajustado para usar variáveis de ambiente (sem URLs hardcoded)
- [ ] Conta Oracle Cloud criada e instância provisionada
- [ ] Security List configurada (portas 80, 443, 8080, 3000, 3478)
- [ ] Node.js, Go, Nginx instalados no Oracle
- [ ] Signal Worker rodando como serviço systemd
- [ ] Servidor de atualizações rodando como serviço systemd
- [ ] Certificado SSL Let's Encrypt instalado
- [ ] Nginx proxy reverso configurado para HTTPS
- [ ] Manifestos de atualização atualizados com URLs do Oracle
- [ ] Instaladores Windows (NSIS) gerados e testados
- [ ] Técnicos conseguem conectar usando o domínio Oracle

---

## Diferenças entre Termux e Oracle

| Item | Termux | Oracle Cloud |
|------|--------|--------------|
| IP | Local (192.168.x.x) | Público fixo |
| SSL | Não (desenvolvimento) | Sim (Let's Encrypt) |
| Domínio | Não | `bipconnect.com` |
| Estabilidade | Dependente do celular | 24/7 em datacenter |
| Segurança | Básica | Firewall + SSL + SSH |
| Custo | Grátis | Grátis (Always Free) |

Quando a empresa aprovar, você apenas muda as URLs de `ws://192.168.x.x` para `wss://signal.bipconnect.com` e recompila. O restante do código permanece igual.
