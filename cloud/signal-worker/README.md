# Worker de sinalização

O Worker nega acesso por padrão se o secret do controller não estiver configurado. Não reutilize o secret do controller para autenticar hosts.

```powershell
npm ci
npm exec -- wrangler secret put SIGNAL_CONTROLLER_AUTH_TOKEN
npm exec -- wrangler secret put SIGNAL_HOST_AUTH_TOKEN
```

Configure `BIP_AUTH_TOKEN` no ambiente do painel controlador com o mesmo valor de `SIGNAL_CONTROLLER_AUTH_TOKEN`. Guarde os secrets no ambiente seguro da plataforma. Nunca os inclua em `wrangler.toml`, no Git ou em argumentos de linha de comando.

## Cadastrar um host

1. No Bip Connect Admin, selecione **Adicionar host**, informe um ID exclusivo e gere um código de instalação. O código é exibido uma única vez e expira após 10 minutos.
2. No computador Windows que será cadastrado, copie o código e execute no PowerShell:

   ```powershell
   $env:BIP_ENROLLMENT_CODE = (Get-Clipboard -Raw).Trim()
   go run ./cmd/host
   ```

3. O host gera uma credencial aleatória própria, registra-a por HTTPS e salva a identidade protegida pelo Windows DPAPI nos dados locais do usuário atual. As próximas execuções, na mesma conta Windows, reutilizam essa identidade sem solicitar outro código ou senha.

O código de instalação pode ser usado uma única vez. Gere outro se expirar ou se o primeiro cadastro falhar. Execute o host sob a mesma conta Windows usada no cadastro para que o DPAPI consiga descriptografar a identidade.

## Revogar um host

No Bip Connect Admin, localize o host cadastrado e confirme **Revogar**. O Worker invalida a credencial e encerra a conexão de sinalização ativa. Para restaurar o acesso, cadastre o host novamente com um novo código de uso único.

## Compatibilidade temporária

`SIGNAL_HOST_AUTH_TOKEN` permanece como compatibilidade temporária para hosts antigos que ainda não foram cadastrados. Novos hosts usam credenciais individuais. Remova o secret e o caminho de compatibilidade somente após migrar e verificar todos os hosts existentes.

As versões atuais do controller solicitam um ticket WebSocket de uso único por uma chamada HTTPS autenticada. O ticket expira após 60 segundos, é vinculado ao host selecionado e é consumido no primeiro handshake bem-sucedido. Somente esse ticket temporário aparece na URL WebSocket.

Versões antigas do controller ainda podem autenticar WebSockets com o secret do controller na query string, para compatibilidade durante a migração. Remova esse caminho após atualizar todos os controllers e, até lá, evite registrar URLs completas das requisições em logs.

## Testes e validação

Execute neste diretório:

```powershell
npm ci
npm audit --audit-level=high
npm test
npm exec -- wrangler deploy --dry-run
```