# Como contribuir

Obrigado por contribuir com o Bip Connect. Estas orientações mantêm as alterações revisáveis, seguras e fáceis de publicar.

## Fluxo de trabalho

1. Abra uma issue ou descreva o problema antes de iniciar uma mudança ampla.
2. Crie uma branch a partir de `main`, por exemplo `feat/cadastro-de-host` ou `fix/reconexao`.
3. Faça alterações pequenas, com um objetivo por pull request.
4. Execute os testes e verificações relacionados à sua alteração.
5. Abra um pull request para `main` com contexto, impacto e evidências de validação.

Não faça push direto para `main` em mudanças de produto. Use pull requests para permitir revisão e execução da CI.

## Commits

Escreva títulos em português, curtos e no imperativo, usando um tipo que indique a intenção:

- `feat(host): protege a identidade local`
- `fix(sinal): rejeita tickets expirados`
- `test(admin): cobre a revogação de hosts`
- `docs: explica o cadastro de máquinas`
- `ci: valida os módulos Go`

Mantenha cada commit focado em uma mudança coerente. Não misture formatação em massa com alterações funcionais.

## Validação

Execute os comandos aplicáveis antes de abrir o pull request:

```powershell
go test -count=1 ./...
go vet ./...

cd controller-app
go test -count=1 ./...
go vet ./...
cd ..

cd cloud/signal-worker
npm ci
npm audit --audit-level=high
npm test
npm exec -- wrangler deploy --dry-run
```

Se alterar a interface do painel, valide também:

```powershell
cd controller-app/frontend
npm ci
npm audit --audit-level=high
npm run build
```

## Segurança e compatibilidade

- Nunca inclua tokens, senhas, certificados, arquivos `.env` ou dados reais de usuários no repositório.
- Não desative autenticação ou validação para fazer um teste passar.
- Preserve compatibilidade dos protocolos ou documente explicitamente a migração.
- Mudanças em cadastro, credenciais, revogação e acesso remoto precisam incluir testes focados.
- Use dados de teste descartáveis; revogue as credenciais de teste após a validação.
