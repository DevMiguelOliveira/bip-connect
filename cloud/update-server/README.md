# Servidor de auto-update do Bip Connect

Expõe os manifestos de atualização e os binários para download, consumidos pelo cliente `pkg/update` do host e do painel admin.

## Como funciona

O cliente Go (`pkg/update/update.go`) consulta:
- `GET /manifest/host.json` — manifesto do Bip Connect Host
- `GET /manifest/admin.json` — manifesto do painel admin
- `GET /downloads/<arquivo>.exe` — download do binário (verificado por SHA-256 no manifesto)

Os arquivos de manifesto já existem em `installer/manifests/` (host.json e admin.json) e apontam para `https://bip-connect.onrender.com/downloads/...`. O servidor deve ser publicado nesse domínio (ou a URL ajustada via variável de ambiente `BIP_HOST_MANIFEST_URL` / `adminManifestURL`).

## Executar localmente

```powershell
cd cloud/update-server
node server.js
```

Ou com variáveis de ambiente:

```powershell
$env:PORT="8787"
$env:UPDATE_MANIFEST_DIR="C:\caminho\para\installer\manifests"
$env:UPDATE_DOWNLOAD_DIR="C:\caminho\para\downloads"
node server.js
```

## Segurança

- Apenas os manifestos `host.json` e `admin.json` são servidos (lista explícita).
- Nomes de arquivo são sanitizados para impedir travessia de diretório (`../`).
- Downloads são servidos como `application/octet-stream` com `Content-Length` e `Accept-Ranges`.
- Não há autenticação: os manifestos são públicos (apenas metadados de versão). Os binários devem ser hospedados com controle de acesso adequado se necessário.

## Deploy

Pode rodar em qualquer VPS com Node.js (systemd, PM2, Docker) ou em Termux. Depois de deployar, apontar `https://bip-connect.onrender.com/` para o servidor e garantir que os binários `.exe` estejam na pasta de downloads com os hashes SHA-256 corretos nos manifestos.

Relacionado: [[fase-2-pendente-producao]]
