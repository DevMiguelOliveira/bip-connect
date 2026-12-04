# Relatório de Análise — RustDesk para Bip Connect

## Visão Geral

O RustDesk é uma solução de desktop remoto open source escrita em Rust, com arquitetura modular e funcionalidades completas. Este relatório identifica implementações gratuitas e funcionais do RustDesk que podem ser adaptadas para o Bip Connect, respeitando a stack atual (Go + WebRTC + Cloudflare Workers + Wails/React).

---

## 1. Transferência de Arquivos via Clipboard (cliprdr)

### O que o RustDesk faz

Implementa o protocolo **MS-RDPECLIP** (Remote Desktop Protocol: Clipboard Virtual Channel Extension), permitindo copiar e colar arquivos e texto entre máquinas locais e remotas via rede.

**Fluxo:**
1. Ambas as pontas notificam prontidão (Monitor Ready)
2. A ponta local escuta eventos de cópia do clipboard do sistema
3. Ao detectar cópia, notifica a remota e envia a lista de arquivos
4. A remota solicita conteúdos por offset/tamanho (leitura por chunks)
5. A remota cola os arquivos no clipboard do sistema via FUSE (Linux/macOS) ou stream file API (Windows)

### Por que é útil para o Bip Connect

O Bip Connect atualmente não tem transferência de arquivos — um dos itens críticos do roadmap (Fase 3). O protocolo cliprdr é um padrão aberto da Microsoft, documentado e gratuito.

### Como adaptar no Bip Connect

- **Frontend (React/TypeScript):** Adicionar um painel de transferência de arquivos na sessão remota com drag-and-drop e lista de arquivos
- **DataChannel WebRTC:** Criar um canal dedicado "arquivos" separado dos canais "tela" e "input"
- **Backend Go (host):** Implementar leitura do clipboard do Windows via Win32 API (`OpenClipboard`, `GetClipboardData`, `EnumClipboardFormats`) e envio de chunks via DataChannel
- **Backend Go (controller):** Receber chunks e gravar no disco local do técnico

**Prioridade:** Alta (já está no roadmap como item importante)

---

## 2. Captura de Tela Multi-Plataforma (scrap)

### O que o RustDesk faz

Usa a biblioteca **scrap** (derivada de quadrupleslap/scrap) para captura de tela em Windows, macOS e Linux. A API é simples:

```rust
let capturer = Capturer::new(display)?;
let frame = capturer.frame()?; // retorna bytes BGRA
```

Suporta múltiplos displays (`Display::all()`) e retorna frames com largura, altura e stride.

### Por que é útil para o Bip Connect

O Bip Connect já tem captura DXGI + GDI para Windows, mas apenas o monitor primário (outputIndex 0). A abordagem do scrap permite:

- Listar todos os displays disponíveis (multi-monitor)
- Capturar frames em formato BGRA (pronto para codificação)
- Abrir caminho para suporte futuro a Linux e macOS

### Como adaptar no Bip Connect

- **Go (pkg/capture):** Usar bibliotecas Go equivalentes como `github.com/kbinani/screenshot` ou `github.com/go-vgo/robotgo` para listar e capturar múltiplos monitores
- **Frontend:** Seletor de monitores (já implementado como melhoria visual) precisa ser conectado ao backend para capturar o display selecionado
- **Host (cmd/host):** Expor lista de displays via WebRTC/Worker para o controller escolher

**Prioridade:** Média (já está no roadmap como item médio)

---

## 3. Controle de Input Multi-Plataforma (enigo)

### O que o RustDesk faz

Usa a biblioteca **enigo** para simulação de input cross-platform:

```rust
enigo.mouse_move_to(500, 200);
enigo.mouse_click(MouseButton::Left);
enigo.key_sequence_parse("{+CTRL}a{-CTRL}{+SHIFT}Hello World{-SHIFT}");
```

Suporta Windows, macOS e Linux (X11) para mouse e teclado.

### Por que é útil para o Bip Connect

O Bip Connect já tem `pkg/input` com Win32 `SendInput` para Windows. A abordagem do enigo mostra como abstrair input de forma cross-platform, o que é relevante para o desejo futuro de suporte a Linux/macOS.

### Como adaptar no Bip Connect

- **Go (pkg/input):** Manter `SendInput` para Windows, mas criar uma interface abstrata que permita implementações futuras para outras plataformas
- **Protocolo:** O envelope `EventoInput` já existe (`pkg/protocol`) e pode ser estendido para mais tipos de evento

**Prioridade:** Baixa (atualmente apenas Windows é alvo)

---

## 4. Arquitetura de Rendezvous e TURN Hole Punching

### O que o RustDesk faz

O `rendezvous_mediator.rs` gerencia comunicação com o servidor de rendezvous, aguardando conexão direta (TCP hole punching) ou via relay. Usa WebRTCStream para transporte e gerencia relays reportados pelos peers com TTL.

### Por que é útil para o Bip Connect

O Bip Connect já usa Cloudflare Workers com Durable Objects como sinalização e TURN via Cloudflare Realtime TURN. A arquitetura do RustDesk mostra como gerenciar múltiplos relays com TTL e fallback automático — útil para melhorar a resiliência quando TURN falha.

### Como adaptar no Bip Connect

- **Signal Worker:** Adicionar lógica de fallback entre múltiplos servidores TURN/STUN com health check
- **Frontend:** Exibir qualidade da rota (P2P vs TURN) e latência (já implementado nas métricas de sessão)

**Prioridade:** Média

---

## 5. Gerenciamento de Permissões de Controle

### O que o RustDesk faz

O `ConnectionMeta` inclui `ControlPermissions` e `ControlledContext`, permitindo definir permissões granulares de controle (ex: apenas visual, mouse apenas, teclado apenas, transferência de arquivos).

### Por que é útil para o Bip Connect

O Bip Connect atualmente tem autenticação binária (autorizado ou não). Adicionar permissões granulares permitiria, por exemplo, um técnico de nível 1 ter apenas visualização, enquanto um de nível 2 tem controle total.

### Como adaptar no Bip Connect

- **Backend Go (authservice.go):** Adicionar campo `permissoes` ao `UsuarioDTO` (ex: `["visual", "controle", "arquivos"]`)
- **Frontend:** Na tela de usuário, selecionar quais permissões cada técnico tem
- **Host:** Verificar permissões antes de executar input ou aceitar transferência de arquivos

**Prioridade:** Média (útil para ambiente corporativo com múltiplos técnicos)

---

## 6. Interface de Gerenciador de Conexões

### O que o RustDesk faz

Tela principal ("Connection Manager") com lista de dispositivos, ID do dispositivo, senha, e campos para conexão rápida. Interface limpa e focada em conectar rapidamente.

### Por que é útil para o Bip Connect

O Bip Connect já tem um painel administrativo funcional, mas poderia se beneficiar de uma visualização mais direta de "conectar por ID", similar ao RustDesk, para suporte rápido sem precisar cadastrar previamente.

### Como adaptar no Bip Connect

- **Frontend (App.tsx):** Adicionar um modo "conexão rápida" onde o técnico digita o ID do host e se conecta diretamente, sem passar pelo cadastro de enrollment

**Prioridade:** Baixa (desejável pós-lançamento)

---

## 7. Captura de Áudio e Vídeo Codec

### O que o RustDesk faz

A lib `scrap` captura vídeo e o servidor gerencia codecs para compressão de áudio/vídeo em tempo real.

### Por que é útil para o Bip Connect

O Bip Connect já transmite frames JPEG via DataChannel "tela". Adicionar codificação de vídeo (H.264/VP8) reduziria largura de banda e melhoraria fluidez.

### Como adaptar no Bip Connect

- **Go (pkg/capture):** Substituir JPEG por codificação de vídeo (ex: `github.com/pion/ivr` ou integração com libvpx via CGO)
- **Frontend:** Usar `<video>` tag em vez de `<img>` para frames

**Prioridade:** Baixa (otimização pós-lançamento)

---

## Matriz de Aplicabilidade no Bip Connect

| Funcionalidade RustDesk | Status Bip Connect | Prioridade | Esforço |
|---|---|---|---|
| Transferência de arquivos (cliprdr) | ❌ Não implementado | Alta | Médio |
| Multi-monitor (scrap) | ❌ Hardcoded output 0 | Média | Médio |
| Input cross-platform (enigo) | ✅ Windows (SendInput) | Baixa | Baixo |
| Rendezvous/TURN fallback | ✅ Cloudflare TURN | Média | Médio |
| Permissões granulares | ❌ Binário (admin/usuário) | Média | Médio |
| Conexão rápida por ID | ❌ Só enrollment | Baixa | Baixo |
| Codec de vídeo (H.264/VP8) | ❌ JPEG frames | Baixa | Alto |

---

## Recomendações para o Bip Connect

### Imediato (Fase 2 — Estabilidade)
1. **Transferência de arquivos** via DataChannel dedicado — implementar protocolo de chunks inspirado em cliprdr
2. **Multi-monitor** — conectar o seletor já implementado ao backend para capturar displays além do 0

### Médio prazo (Fase 3 — Recursos avançados)
3. **Permissões por usuário** — estender authservice.go com níveis de acesso
4. **Fallback TURN múltiplo** — health check e rota automática

### Longo prazo (Pós-lançamento)
5. **Suporte Linux/macOS** — abstrair captura e input usando padrões do scrap/enigo
6. **Codec de vídeo** — reduzir uso de largura de banda

---

## Licenças e Custos

Todas as bibliotecas mencionadas são **open source e gratuitas**:

| Biblioteca | Licença | Custo |
|---|---|---|
| cliprdr (RustDesk) | AGPLv3 (via RustDesk) | Gratuito, verificar compatibilidade com MIT |
| scrap | MIT | Gratuito |
| enigo | MIT | Gratuito |
| kbinani/screenshot (Go) | MIT | Gratuito |
| go-vgo/robotgo (Go) | MIT | Gratuito |

> **Nota:** O protocolo MS-RDPECLIP é documentado pela Microsoft e livre para implementação. A implementação Rust do cliprdr está sob AGPLv3 — se houver preocupação com copyleft, recomendo reimplementar do zero baseada na especificação pública, mantendo o Bip Connect sob MIT.

---

*Relatório gerado com base na análise do repositório github.com/rustdesk/rustdesk em 2026-12-03.*