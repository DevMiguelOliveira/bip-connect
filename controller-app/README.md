# Painel Bip Connect Admin

Aplicativo desktop para administração de hosts, auditoria de sessões e suporte remoto. O painel usa Wails 3, Go, React e TypeScript.

## Requisitos

- Windows 10 ou superior.
- Go 1.26 ou superior.
- Node.js 22 ou superior.
- Wails CLI 3.0.0.
- `BIP_AUTH_TOKEN` configurado no ambiente do usuário com o secret de controller do Worker.

## Desenvolvimento

Na raiz do repositório, instale as dependências do frontend e inicie o Wails:

```powershell
cd controller-app/frontend
npm ci
npm audit --audit-level=high
cd ..
wails3 dev
```

## Testes e build

```powershell
cd controller-app
go test -count=1 ./...
go vet ./...

cd frontend
npm ci
npm audit --audit-level=high
npm test
npm run build
cd ..

wails3 build -nocolour
```

O executável do painel é criado em `controller-app/bin/controller-app.exe`.

Para a configuração completa do ambiente, o cadastro de hosts e os comandos de release, consulte o [guia principal](../README.md).
