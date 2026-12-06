package main

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/DevMiguelOliveira/bip-connect/pkg/capture"
	"github.com/DevMiguelOliveira/bip-connect/pkg/filetransfer"
	"github.com/DevMiguelOliveira/bip-connect/pkg/hostidentity"
	"github.com/DevMiguelOliveira/bip-connect/pkg/input"
	"github.com/DevMiguelOliveira/bip-connect/pkg/protocol"
	"github.com/DevMiguelOliveira/bip-connect/pkg/update"
	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
)

const (
	appVersion          = "1.0.0"
	appChannel          = "stable"
	heartbeatInterval   = 25 * time.Second
	readTimeout         = 60 * time.Second
	writeTimeout        = 5 * time.Second
	minBackoff          = 1 * time.Second
	maxBackoff          = 30 * time.Second
	updateCheckInterval = 6 * time.Hour
)

var (
	defaultSignalingURL = getEnv("BIP_SIGNALING_URL", "wss://bip-connect-signal.bipconnect.workers.dev/ws")
	defaultManifestURL  = getEnv("BIP_HOST_MANIFEST_URL", "https://bip-connect.onrender.com/manifest/host.json")
)

// getEnv lê uma variável de ambiente e retorna o valor padrão caso não esteja definida.
func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

type iceServerDTO struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

type iceServersResponse struct {
	ICEServers []iceServerDTO `json:"iceServers"`
}

type hostAgent struct {
	id           string
	hostname     string
	signalingURL string
	authToken    string
	httpClient   *http.Client

	pcMu     sync.Mutex
	activePC *webrtc.PeerConnection

	fileTransfer      *filetransfer.GerenteTransferencia
	selectedDisplayID uint32
	selectedDisplayMu sync.Mutex
	capturerMu        sync.Mutex
	capturer          *capture.ScreenCapturer
}

func newHostAgent(id, hostname, signalingURL, authToken string, fileTransfer *filetransfer.GerenteTransferencia) *hostAgent {
	return &hostAgent{
		id:             id,
		hostname:       hostname,
		signalingURL:   signalingURL,
		authToken:      authToken,
		httpClient:     &http.Client{Timeout: 5 * time.Second},
		fileTransfer:   fileTransfer,
		selectedDisplayID: 0,
		capturer:       capture.NewScreenCapturer(0),
	}
}

// Capturer retorna o captador de tela do host (usado para troca de monitor).
func (a *hostAgent) Capturer() *capture.ScreenCapturer {
	a.capturerMu.Lock()
	defer a.capturerMu.Unlock()
	return a.capturer
}

func defaultICEServers() []webrtc.ICEServer {
	return []webrtc.ICEServer{
		{
			URLs: []string{
				"stun:stun.cloudflare.com:3478",
				"stun:stun.l.google.com:19302",
			},
		},
	}
}

func deriveICEServersURL(signalingWSURL, hostID string) string {
	httpURL := strings.Replace(signalingWSURL, "wss://", "https://", 1)
	httpURL = strings.Replace(httpURL, "ws://", "http://", 1)
	httpURL = strings.TrimSuffix(httpURL, "/ws")
	u, err := url.Parse(httpURL + "/ice-servers")
	if err != nil {
		return httpURL + "/ice-servers"
	}
	q := u.Query()
	q.Set("host_id", hostID)
	u.RawQuery = q.Encode()
	return u.String()
}

func registerHost(ctx context.Context, signalingWSURL, code, hostname, expectedHostID string) (hostidentity.Identity, error) {
	var identity hostidentity.Identity
	tokenBytes := make([]byte, 32)
	if _, err := cryptorand.Read(tokenBytes); err != nil {
		return identity, fmt.Errorf("gerar credencial exclusiva do host: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(tokenBytes)

	u, err := url.Parse(strings.Replace(signalingWSURL, "wss://", "https://", 1))
	if err != nil {
		return identity, fmt.Errorf("URL de sinalização inválida: %w", err)
	}
	u.Scheme = strings.Replace(u.Scheme, "ws", "http", 1)
	u.Path = strings.TrimSuffix(u.Path, "/ws") + "/enroll"
	u.RawQuery = ""

	body, err := json.Marshal(map[string]string{
		"code":     code,
		"hostname": hostname,
		"token":    token,
	})
	if err != nil {
		return identity, fmt.Errorf("preparar inscrição do host: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), strings.NewReader(string(body)))
	if err != nil {
		return identity, fmt.Errorf("criar requisição de inscrição: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return identity, fmt.Errorf("enviar inscrição do host: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return identity, fmt.Errorf("servidor recusou a inscrição do host (HTTP %d)", resp.StatusCode)
	}

	var result struct {
		HostID string `json:"hostId"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return identity, fmt.Errorf("ler resposta da inscrição: %w", err)
	}
	if result.HostID == "" {
		return identity, fmt.Errorf("servidor não retornou o ID do host")
	}
	if expectedHostID != "" && expectedHostID != result.HostID {
		return identity, fmt.Errorf("o ID registrado não corresponde ao ID informado")
	}
	identity = hostidentity.Identity{HostID: result.HostID, Token: token}
	if err := hostidentity.Save(identity); err != nil {
		return hostidentity.Identity{}, fmt.Errorf("salvar identidade protegida do host: %w", err)
	}
	return identity, nil
}

type hostRegistrar func(context.Context, string, string, string, string) (hostidentity.Identity, error)

func reenrollHost(
	ctx context.Context,
	signalingURL, enrollmentCode, hostname, requestedHostID string,
	existingIdentity hostidentity.Identity,
	identityErr error,
	registrar hostRegistrar,
) (hostidentity.Identity, error) {
	enrollmentCode = strings.TrimSpace(enrollmentCode)
	if enrollmentCode == "" {
		return hostidentity.Identity{}, fmt.Errorf("BIP_ENROLLMENT_CODE é obrigatório para reinscrever o host")
	}
	if identityErr != nil && !errors.Is(identityErr, os.ErrNotExist) {
		return hostidentity.Identity{}, fmt.Errorf("não foi possível carregar a identidade protegida do host: %w", identityErr)
	}

	expectedHostID := requestedHostID
	if identityErr == nil {
		if requestedHostID != "" && requestedHostID != existingIdentity.HostID {
			return hostidentity.Identity{}, fmt.Errorf("o ID informado não corresponde à identidade registrada")
		}
		expectedHostID = existingIdentity.HostID
	}

	return registrar(ctx, signalingURL, enrollmentCode, hostname, expectedHostID)
}

func (a *hostAgent) buildSignalingEndpoint() (string, error) {
	u, err := url.Parse(a.signalingURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("id", a.id)
	q.Set("role", "host")
	q.Set("hostname", a.hostname)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// Obtém servidores STUN e credenciais TURN efêmeras autenticadas; recorre a STUN público em caso de falha.
func (a *hostAgent) fetchICEServers(ctx context.Context) []webrtc.ICEServer {
	endpoint := deriveICEServersURL(a.signalingURL, a.id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		slog.Warn("falha ao montar requisição ICE", "erro", err)
		return defaultICEServers()
	}
	if a.authToken != "" {
		req.Header.Set("Authorization", "Bearer "+a.authToken)
	}

	resp, err := a.httpClient.Do(req)
	if err != nil {
		slog.Warn("falha ao consultar endpoint ICE; usando fallback STUN", "erro", err)
		return defaultICEServers()
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Warn("endpoint ICE retornou status inesperado; usando fallback STUN", "status", resp.StatusCode)
		return defaultICEServers()
	}

	var payload iceServersResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil || len(payload.ICEServers) == 0 {
		slog.Warn("falha ao decodificar resposta ICE; usando fallback STUN", "erro", err)
		return defaultICEServers()
	}

	servers := make([]webrtc.ICEServer, 0, len(payload.ICEServers))
	for _, s := range payload.ICEServers {
		srv := webrtc.ICEServer{
			URLs:       s.URLs,
			Username:   s.Username,
			Credential: s.Credential,
		}
		if s.Credential != "" {
			srv.CredentialType = webrtc.ICECredentialTypePassword
		}
		servers = append(servers, srv)
	}

	slog.Info("servidores ICE/TURN efêmeros carregados", "quantidade", len(servers))
	return servers
}

func (a *hostAgent) closeActivePC() {
	a.pcMu.Lock()
	pc := a.activePC
	a.activePC = nil
	a.pcMu.Unlock()

	if pc != nil {
		_ = pc.Close()
	}
}

func (a *hostAgent) setActivePC(pc *webrtc.PeerConnection) {
	a.pcMu.Lock()
	old := a.activePC
	a.activePC = pc
	a.pcMu.Unlock()

	if old != nil {
		_ = old.Close()
	}
}

func (a *hostAgent) getActivePC() *webrtc.PeerConnection {
	a.pcMu.Lock()
	defer a.pcMu.Unlock()
	return a.activePC
}

// Mantém a conexão com o servidor de sinalização com exponential backoff e jitter.
func (a *hostAgent) run(ctx context.Context) {
	defer a.closeActivePC()
	backoff := minBackoff

	for {
		if ctx.Err() != nil {
			return
		}

		connectedAt := time.Now()
		err := a.connectAndServe(ctx)
		if ctx.Err() != nil {
			slog.Info("encerramento limpo do agente concluído", "id", a.id)
			return
		}

		// Reseta o backoff caso a sessão anterior tenha se mantido estável.
		if time.Since(connectedAt) > 15*time.Second {
			backoff = minBackoff
		}

		jitter := time.Duration(rand.Int63n(int64(backoff/4) + 1))
		wait := backoff + jitter
		slog.Warn("conexão com sinalização interrompida; agendando reconexão",
			"erro", err,
			"proximo_retry", wait.Round(time.Millisecond).String(),
		)

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}

		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

func (a *hostAgent) connectAndServe(ctx context.Context) error {
	endpoint, err := a.buildSignalingEndpoint()
	if err != nil {
		return err
	}

	headers := http.Header{}
	if a.authToken != "" {
		headers.Set("Authorization", "Bearer "+a.authToken)
	}

	dialer := websocket.Dialer{
		HandshakeTimeout: 10 * time.Second,
	}

	ws, resp, err := dialer.DialContext(ctx, endpoint, headers)
	if err != nil {
		if resp != nil {
			return errors.New(err.Error() + " (HTTP " + resp.Status + ")")
		}
		return err
	}

	sessCtx, sessCancel := context.WithCancel(ctx)
	defer sessCancel()

	// Encerra o socket imediatamente quando o contexto da sessão ou do processo for cancelado.
	go func() {
		<-sessCtx.Done()
		_ = ws.Close()
	}()

	slog.Info("agente conectado ao servidor de sinalização",
		"id", a.id,
		"hostname", a.hostname,
		"url", a.signalingURL,
	)

	var writeMu sync.Mutex
	writeText := func(payload []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = ws.SetWriteDeadline(time.Now().Add(writeTimeout))
		return ws.WriteMessage(websocket.TextMessage, payload)
	}

	sendSignal := func(to, msgType string, data any) {
		raw, err := json.Marshal(data)
		if err != nil {
			slog.Warn("falha ao serializar payload de sinalização", "tipo", msgType, "erro", err)
			return
		}
		envelope, err := json.Marshal(protocol.MensagemSinal{
			De:    a.id,
			Para:  to,
			Tipo:  msgType,
			Dados: raw,
		})
		if err != nil {
			return
		}
		if err := writeText(envelope); err != nil {
			slog.Warn("falha ao enviar mensagem de sinalização", "tipo", msgType, "erro", err)
		}
	}

	// Envia keepalive "ping" respondido automaticamente pelo edge da Cloudflare sem acordar o Durable Object.
	go func() {
		ticker := time.NewTicker(heartbeatInterval)
		defer ticker.Stop()

		for {
			select {
			case <-sessCtx.Done():
				return
			case <-ticker.C:
				if err := writeText([]byte("ping")); err != nil {
					sessCancel()
					return
				}
			}
		}
	}()

	for {
		_ = ws.SetReadDeadline(time.Now().Add(readTimeout))
		msgType, msgBytes, err := ws.ReadMessage()
		if err != nil {
			return err
		}

		if msgType == websocket.TextMessage && string(msgBytes) == "pong" {
			continue
		}

		var msg protocol.MensagemSinal
		if err := json.Unmarshal(msgBytes, &msg); err != nil {
			slog.Warn("mensagem de sinalização malformada", "erro", err)
			continue
		}

		switch msg.Tipo {
		case "offer":
			a.handleOffer(ctx, msg, sendSignal)
		case "ice":
			a.handleRemoteICE(msg)
		case "error":
			slog.Warn("erro reportado pelo servidor de sinalização", "dados", string(msg.Dados))
		}
	}
}

func (a *hostAgent) handleOffer(ctx context.Context, msg protocol.MensagemSinal, sendSignal func(to, msgType string, data any)) {
	slog.Info("oferta SDP recebida", "origem", msg.De)

	config := webrtc.Configuration{
		ICEServers: a.fetchICEServers(ctx),
	}

	pc, err := webrtc.NewPeerConnection(config)
	if err != nil {
		slog.Error("falha ao inicializar PeerConnection", "erro", err)
		return
	}
	a.setActivePC(pc)
	peerID := msg.De

	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		sendSignal(peerID, "ice", c.ToJSON())
	})

	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		slog.Info("estado da conexão WebRTC alterado", "estado", state.String(), "peer", peerID)
		if state == webrtc.PeerConnectionStateConnected {
			if sctp := pc.SCTP(); sctp != nil && sctp.Transport() != nil && sctp.Transport().ICETransport() != nil {
				if pair, err := sctp.Transport().ICETransport().GetSelectedCandidatePair(); err == nil && pair != nil {
					slog.Info("par ICE selecionado",
						"local_tipo", pair.Local.Typ.String(),
						"local_addr", pair.Local.Address,
						"remoto_tipo", pair.Remote.Typ.String(),
						"remoto_addr", pair.Remote.Address,
					)
				}
			}
		}
		if state == webrtc.PeerConnectionStateFailed || state == webrtc.PeerConnectionStateClosed {
			a.pcMu.Lock()
			if a.activePC == pc {
				a.activePC = nil
			}
			a.pcMu.Unlock()
		}
	})

	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		slog.Info("DataChannel recebido", "label", dc.Label())

		switch dc.Label() {
		case "tela":
			a.attachScreenChannel(ctx, dc)
		case "input":
			a.attachInputChannel(dc)
		case "arquivos":
			a.attachFileChannel(dc)
		case "chat":
			a.attachChatChannel(dc)
		}
	})

	var offer webrtc.SessionDescription
	if err := json.Unmarshal(msg.Dados, &offer); err != nil {
		slog.Warn("oferta SDP inválida", "erro", err)
		return
	}
	if err := pc.SetRemoteDescription(offer); err != nil {
		slog.Error("falha ao aplicar RemoteDescription", "erro", err)
		return
	}

	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		slog.Error("falha ao criar resposta SDP", "erro", err)
		return
	}
	if err := pc.SetLocalDescription(answer); err != nil {
		slog.Error("falha ao definir LocalDescription", "erro", err)
		return
	}

	sendSignal(peerID, "answer", answer)
}

func (a *hostAgent) handleRemoteICE(msg protocol.MensagemSinal) {
	pc := a.getActivePC()
	if pc == nil {
		return
	}
	var candidate webrtc.ICECandidateInit
	if err := json.Unmarshal(msg.Dados, &candidate); err != nil {
		return
	}
	if err := pc.AddICECandidate(candidate); err != nil {
		slog.Warn("falha ao adicionar candidato ICE remoto", "erro", err)
	}
}

func (a *hostAgent) attachScreenChannel(ctx context.Context, dc *webrtc.DataChannel) {
	stopCh := make(chan struct{})
	var closeOnce sync.Once
	stop := func() { closeOnce.Do(func() { close(stopCh) }) }

	dc.OnClose(stop)
	dc.OnOpen(func() {
		go func() {
			// Fixa a goroutine na mesma thread de SO para estabilidade do contexto COM/DXGI.
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()

			a.capturerMu.Lock()
			capturer := a.capturer
			a.capturerMu.Unlock()

			if capturer == nil {
				slog.Error("captador de tela nao inicializado")
				return
			}

			slog.Info("streaming de tela iniciado sobre WebRTC", "backend", capturer.Backend())

			const minFrameInterval = 33 * time.Millisecond // Teto de ~30 FPS
			const acquireTimeoutMs = 50

			for {
				select {
				case <-ctx.Done():
					return
				case <-stopCh:
					return
				default:
				}

				// Aplica backpressure descartando capturas enquanto a fila SCTP estiver acima de 1 MiB.
				if dc.BufferedAmount() > 1024*1024 {
					time.Sleep(25 * time.Millisecond)
					continue
				}

				frameStart := time.Now()
				frame, changed, err := capturer.CaptureJPEG(55, acquireTimeoutMs)
				if err != nil {
					slog.Warn("erro ao capturar quadro", "erro", err)
					time.Sleep(100 * time.Millisecond)
					continue
				}
				if !changed {
					continue
				}

				if err := dc.Send(frame); err != nil {
					return
				}

				if elapsed := time.Since(frameStart); elapsed < minFrameInterval {
					time.Sleep(minFrameInterval - elapsed)
				}
			}
		}()
	})
}

func (a *hostAgent) attachInputChannel(dc *webrtc.DataChannel) {
	dc.OnMessage(func(m webrtc.DataChannelMessage) {
		var ev protocol.EventoInput
		if err := json.Unmarshal(m.Data, &ev); err != nil {
			return
		}

		switch ev.Tipo {
		case "mover":
			input.MoverMouse(ev.X, ev.Y)
		case "mouse_down":
			input.MoverMouse(ev.X, ev.Y)
			input.PressionarMouse(ev.Botao)
		case "mouse_up":
			input.MoverMouse(ev.X, ev.Y)
			input.SoltarMouse(ev.Botao)
		case "mouse_wheel":
			input.RolarMouse(ev.Delta)
		case "key_down":
			input.EventoTecla(ev.Tecla, true, ev.Ctrl, ev.Alt, ev.Meta)
		case "key_up":
			input.EventoTecla(ev.Tecla, false, ev.Ctrl, ev.Alt, ev.Meta)
		case "clicar_esquerdo":
			input.MoverMouse(ev.X, ev.Y)
			input.ClicarEsquerdo()
		case "clicar_direito":
			input.MoverMouse(ev.X, ev.Y)
			input.ClicarDireito()
		case "tecla":
			input.DigitarTecla(ev.Tecla)
		}
	})
}


func (a *hostAgent) attachFileChannel(dc *webrtc.DataChannel) {
	dc.OnMessage(func(m webrtc.DataChannelMessage) {
		resposta, err := a.fileTransfer.ProcessarMensagemHost(m.Data)
		if err != nil {
			slog.Warn("falha ao processar mensagem de arquivo", "erro", err)
			return
		}
		if resposta == nil {
			return
		}
		if err := dc.Send(resposta); err != nil {
			slog.Warn("falha ao enviar resposta de arquivo", "erro", err)
		}
	})
}

func (a *hostAgent) attachChatChannel(dc *webrtc.DataChannel) {
	dc.OnMessage(func(m webrtc.DataChannelMessage) {
		slog.Info("mensagem recebida no DataChannel de chat", "tamanho", len(m.Data))
		// Echo de volta para o controller
		if err := dc.Send(m.Data); err != nil {
			slog.Warn("falha ao enviar resposta de chat", "erro", err)
		}
	})
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	defaultHostname, err := os.Hostname()
	if err != nil || defaultHostname == "" {
		defaultHostname = "windows-host"
	}

	// Carrega nome e senha salvos pelo instalador (config.ini ao lado do .exe)
	cfgHostname, cfgSenha := loadLocalConfig()
	if cfgHostname != "" {
		defaultHostname = cfgHostname
	}

	hostIDFlag := flag.String("id", "", "ID esperado do host; em novos cadastros, deve corresponder ao código de inscrição")
	signalingURL := flag.String("signal", defaultSignalingURL, "URL WebSocket do servidor de sinalização")
	reEnrollFlag := flag.Bool("re-enroll", false, "reinscrever o host usando BIP_ENROLLMENT_CODE")
	provisionFlag := flag.Bool("provision", false, "provisionar o host na primeira instalação (lê BIP_PROVISION_NAME/PASSWORD/CODE do ambiente)")
	flag.Parse()

	if *provisionFlag {
		name := strings.TrimSpace(os.Getenv("BIP_PROVISION_NAME"))
		senha := os.Getenv("BIP_PROVISION_PASSWORD")
		codigo := strings.TrimSpace(os.Getenv("BIP_PROVISION_CODE"))

		if name == "" {
			slog.Error("variável BIP_PROVISION_NAME é obrigatória para provisionamento")
			os.Exit(1)
		}
		if senha == "" {
			slog.Error("variável BIP_PROVISION_PASSWORD é obrigatória para provisionamento")
			os.Exit(1)
		}
		if codigo == "" {
			slog.Error("variável BIP_PROVISION_CODE é obrigatória para provisionamento")
			os.Exit(1)
		}

		ctx := context.Background()
		identity, err := registerHost(ctx, *signalingURL, codigo, name, *hostIDFlag)
		if err != nil {
			slog.Error("falha ao registrar o host durante o provisionamento", "erro", err)
			os.Exit(1)
		}

		senhaHash, err := hostidentity.HashSenha(senha)
		if err != nil {
			slog.Error("falha ao gerar hash da senha", "erro", err)
			os.Exit(1)
		}
		identity.SenhaHash = senhaHash

		if err := hostidentity.Save(identity); err != nil {
			slog.Error("falha ao salvar identidade protegida do host", "erro", err)
			os.Exit(1)
		}

		slog.Info("host provisionado com sucesso", "id", identity.HostID, "hostname", name)
		os.Exit(0)
	}

	var hostID string
	var authToken string
	identity, identityErr := hostidentity.Load()
	if *reEnrollFlag {
		identity, err = reenrollHost(
			context.Background(),
			*signalingURL,
			os.Getenv("BIP_ENROLLMENT_CODE"),
			defaultHostname,
			*hostIDFlag,
			identity,
			identityErr,
			registerHost,
		)
		if err != nil {
			slog.Error("falha ao reinscrever este host", "erro", err)
			os.Exit(1)
		}
		hostID = identity.HostID
		authToken = identity.Token
	} else if identityErr == nil {
		hostID = identity.HostID
		authToken = identity.Token
		if *hostIDFlag != "" && *hostIDFlag != hostID {
			slog.Error("o ID informado não corresponde à identidade registrada", "id_registrado", hostID)
			os.Exit(1)
		}
	} else if !errors.Is(identityErr, os.ErrNotExist) {
		slog.Error("não foi possível carregar a identidade protegida do host", "erro", identityErr)
		os.Exit(1)
	} else if enrollmentCode := strings.TrimSpace(os.Getenv("BIP_ENROLLMENT_CODE")); enrollmentCode != "" {
		identity, err = registerHost(context.Background(), *signalingURL, enrollmentCode, defaultHostname, *hostIDFlag)
		if err != nil {
			slog.Error("falha ao registrar este host", "erro", err)
			os.Exit(1)
		}
		hostID = identity.HostID
		authToken = identity.Token
	} else {
		authToken = strings.TrimSpace(os.Getenv("BIP_AUTH_TOKEN"))
		if authToken == "" && cfgSenha != "" {
			authToken = cfgSenha
		}
		if authToken == "" {
			slog.Error("identidade do host ausente; configure BIP_ENROLLMENT_CODE para o primeiro cadastro")
			os.Exit(1)
		}
		hostID = *hostIDFlag
		if hostID == "" {
			hostID = "loja-01"
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	downloadDir := filepath.Join(os.TempDir(), "bip-connect-downloads-"+hostID)
	uploadDir := filepath.Join(os.TempDir(), "bip-connect-uploads-"+hostID)
	_ = os.MkdirAll(downloadDir, 0o700)
	_ = os.MkdirAll(uploadDir, 0o700)

	gerenteFT := filetransfer.NovoGerente(downloadDir, uploadDir, slog.Default())

	agent := newHostAgent(hostID, defaultHostname, *signalingURL, authToken, gerenteFT)
	gerenteFT.SetCapturer(agent.Capturer())

	// Inicializa o cliente de auto-update e dispara verificação inicial e periódica.
	updateClient := update.NovoClient("bip-host", appVersion, appChannel, defaultManifestURL)
	go func() {
		// Verificação inicial após um pequeno atraso para não competir com a conexão inicial.
		time.Sleep(30 * time.Second)
		if err := verificarEAplicarUpdate(updateClient); err != nil {
			slog.Warn("falha na verificação inicial de atualização", "erro", err)
		}

		ticker := time.NewTicker(updateCheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := verificarEAplicarUpdate(updateClient); err != nil {
					slog.Warn("falha na verificação periódica de atualização", "erro", err)
				}
			}
		}
	}()

	agent.run(ctx)
}

// verificarEAplicarUpdate verifica, baixa, aplica e reinicia o host se houver atualização.
func verificarEAplicarUpdate(u *update.Client) error {
	info, err := u.VerificarEAplicar()
	if err != nil {
		return err
	}
	if info == nil {
		slog.Info("host já está na versão mais recente", "versao", appVersion)
		return nil
	}

	slog.Info("atualização aplicada com sucesso", "versao", info.Version)
	if err := u.IniciarReiniciado(); err != nil {
		slog.Error("falha ao reiniciar o host após atualização", "erro", err)
		return err
	}
	return nil
}

// loadLocalConfig lê o arquivo config.ini ao lado do executável e retorna nome e senha.
func loadLocalConfig() (hostname, senha string) {
	exePath, err := os.Executable()
	if err != nil {
		return "", ""
	}
	dir := filepath.Dir(exePath)
	configPath := filepath.Join(dir, "config.ini")

	data, err := os.ReadFile(configPath)
	if err != nil {
		return "", ""
	}

	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Nome=") {
			hostname = strings.TrimPrefix(line, "Nome=")
		}
		if strings.HasPrefix(line, "Senha=") {
			senha = strings.TrimPrefix(line, "Senha=")
		}
	}
	return hostname, senha
}
