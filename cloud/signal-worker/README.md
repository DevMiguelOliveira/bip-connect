# Signal Worker

The Worker fails closed unless the controller secret is configured. Do not reuse the controller secret for a host.

```powershell
npx wrangler secret put SIGNAL_CONTROLLER_AUTH_TOKEN
npx wrangler secret put SIGNAL_HOST_AUTH_TOKEN
```

Set `BIP_AUTH_TOKEN` on the controller to the controller secret. Keep it in the deployment platform's secret store, not in `wrangler.toml`, source control, or command-line arguments.

## Enroll a host

1. In Bip Connect Admin, select **Adicionar host**, enter a unique host ID, and generate an enrollment code. The code is shown once and expires after 10 minutes.
2. On the Windows host, paste the code into the clipboard, then run this in PowerShell:

	```powershell
	$env:BIP_ENROLLMENT_CODE = (Get-Clipboard -Raw).Trim()
	go run ./cmd/host
	```

3. The host generates its own random credential, registers it over HTTPS, and saves its identity encrypted with Windows DPAPI under the current user's local application data. Future runs under that same Windows account reuse the identity without another code or password.

The enrollment code is one-use. Generate a new code if it expires or the initial registration fails. Keep the host running under the same Windows account that performed enrollment so DPAPI can decrypt its identity.

## Revoke a host

In Bip Connect Admin, use the registered-hosts table and confirm **Revogar**. The Worker invalidates that host credential and closes its active signaling connection. Enroll the host again with a new one-use code to restore access.

## Legacy hosts

`SIGNAL_HOST_AUTH_TOKEN` remains a temporary compatibility path for hosts that have not been enrolled. New hosts use individual credentials. Remove the legacy secret and compatibility path only after all existing hosts have been enrolled and verified.

New controller builds request a single-use WebSocket ticket over an authenticated HTTPS POST. The ticket expires after 60 seconds, is bound to the selected host, and is consumed on the first successful handshake. Only this temporary ticket appears in the WebSocket URL.

Older controller builds may still authenticate WebSockets with the controller secret in the query string for migration compatibility. Remove that compatibility path after all controllers are updated, and avoid logging full request URLs in the meantime.

Run the Worker authentication tests with `npm test` from this directory. Validate a release build without publishing with `npx wrangler deploy --dry-run`.