package main

import (
	"encoding/json"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/DevMiguelOliveira/bip-connect/pkg/capture"
	"github.com/DevMiguelOliveira/bip-connect/pkg/input"
	"github.com/DevMiguelOliveira/bip-connect/pkg/protocol"
	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
)

const defaultSignalingURL = "wss://bip-connect-signal.bipconnect.workers.dev/ws"

type iceServerDTO struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

type iceServersResponse struct {
	ICEServers []iceServerDTO `json:"iceServers"`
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

// Converte a URL WebSocket de sinalização para o endpoint HTTP de geração de credenciais ICE.
func deriveICEServersURL(signalingWSURL string) string {
	httpURL := strings.Replace(signalingWSURL, "wss://", "https://", 1)
	httpURL = strings.Replace(httpURL, "ws://", "http://", 1)
	httpURL = strings.TrimSuffix(httpURL, "/ws")
	return httpURL + "/ice-servers"
}

// Busca servidores STUN e credenciais TURN efêmeras no backend; recorre a STUN público em caso de falha.
func fetchICEServers(signalingWSURL, authToken string) []webrtc.ICEServer {
	endpoint := deriveICEServersURL(signalingWSURL)
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		slog.Warn("falha ao montar requisição de servidores ICE", "erro", err)
		return defaultICEServers()
	}
	if authToken != "" {
		req.Header.Set("Authorization", "Bearer "+authToken)
	}

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		slog.Warn("falha ao consultar endpoint de servidores ICE; usando fallback STUN", "erro", err)
		return defaultICEServers()
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Warn("endpoint de servidores ICE retornou status inesperado; usando fallback STUN", "status", resp.StatusCode)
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

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	hostID := flag.String("id", "loja-01", "Identificador único do endpoint no servidor de sinalização")
	signalingURL := flag.String("signal", defaultSignalingURL, "URL WebSocket do servidor de sinalização")
	flag.Parse()

	// Token lido exclusivamente de variável de ambiente para evitar segredos em código ou histórico de comandos.
	authToken := os.Getenv("BIP_AUTH_TOKEN")

	endpoint := *signalingURL + "?id=" + *hostID
	ws, _, err := websocket.DefaultDialer.Dial(endpoint, nil)
	if err != nil {
		slog.Error("falha ao conectar ao servidor de sinalização", "url", endpoint, "erro", err)
		os.Exit(1)
	}
	defer ws.Close()

	slog.Info("agente conectado ao servidor de sinalização", "id", *hostID, "url", *signalingURL)

	// Serializa escritas concorrentes no WebSocket (gorilla/websocket não é thread-safe para escrita).
	var writeMu sync.Mutex
	sendSignal := func(to, msgType string, data any) {
		raw, err := json.Marshal(data)
		if err != nil {
			slog.Warn("falha ao serializar payload de sinalização", "tipo", msgType, "erro", err)
			return
		}
		msg := protocol.MensagemSinal{
			De:    *hostID,
			Para:  to,
			Tipo:  msgType,
			Dados: raw,
		}
		writeMu.Lock()
		defer writeMu.Unlock()
		if err := ws.WriteJSON(msg); err != nil {
			slog.Warn("falha ao enviar mensagem de sinalização", "tipo", msgType, "erro", err)
		}
	}

	var pc *webrtc.PeerConnection

	for {
		_, msgBytes, err := ws.ReadMessage()
		if err != nil {
			slog.Warn("conexão com o servidor de sinalização encerrada", "erro", err)
			return
		}

		var msg protocol.MensagemSinal
		if err := json.Unmarshal(msgBytes, &msg); err != nil {
			slog.Warn("mensagem de sinalização malformada", "erro", err)
			continue
		}

		switch msg.Tipo {
		case "offer":
			slog.Info("oferta SDP recebida", "origem", msg.De)

			if pc != nil {
				_ = pc.Close()
			}

			config := webrtc.Configuration{
				ICEServers: fetchICEServers(*signalingURL, authToken),
			}

			newPC, err := webrtc.NewPeerConnection(config)
			if err != nil {
				slog.Error("falha ao inicializar PeerConnection", "erro", err)
				continue
			}
			pc = newPC
			peerID := msg.De

			pc.OnICECandidate(func(c *webrtc.ICECandidate) {
				if c == nil {
					return
				}
				sendSignal(peerID, "ice", c.ToJSON())
			})

			pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
				slog.Info("estado da conexão WebRTC alterado", "estado", state.String())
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
			})

			pc.OnDataChannel(func(dc *webrtc.DataChannel) {
				slog.Info("DataChannel recebido", "label", dc.Label())

				if dc.Label() == "tela" {
					stopCh := make(chan struct{})
					var closeOnce sync.Once
					dc.OnClose(func() {
						closeOnce.Do(func() { close(stopCh) })
					})

					dc.OnOpen(func() {
						slog.Info("streaming de tela iniciado sobre WebRTC")
						go func() {
							ticker := time.NewTicker(125 * time.Millisecond)
							defer ticker.Stop()

							for {
								select {
								case <-stopCh:
									return
								case <-ticker.C:
									frame, err := capture.CapturarTelaJPEG(45)
									if err != nil {
										continue
									}
									// Reduz a qualidade caso o frame exceda o limite seguro de mensagem SCTP em navegadores (~256 KiB).
									if len(frame) > 200*1024 {
										frame, err = capture.CapturarTelaJPEG(25)
										if err != nil {
											continue
										}
									}
									if err := dc.Send(frame); err != nil {
										return
									}
								}
							}
						}()
					})
				}

				if dc.Label() == "input" {
					dc.OnMessage(func(m webrtc.DataChannelMessage) {
						var ev protocol.EventoInput
						if err := json.Unmarshal(m.Data, &ev); err != nil {
							return
						}
						switch ev.Tipo {
						case "mover":
							input.MoverMouse(ev.X, ev.Y)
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
			})

			var offer webrtc.SessionDescription
			if err := json.Unmarshal(msg.Dados, &offer); err != nil {
				slog.Warn("oferta SDP inválida", "erro", err)
				continue
			}
			if err := pc.SetRemoteDescription(offer); err != nil {
				slog.Error("falha ao aplicar RemoteDescription", "erro", err)
				continue
			}

			answer, err := pc.CreateAnswer(nil)
			if err != nil {
				slog.Error("falha ao criar resposta SDP", "erro", err)
				continue
			}
			if err := pc.SetLocalDescription(answer); err != nil {
				slog.Error("falha ao definir LocalDescription", "erro", err)
				continue
			}

			sendSignal(peerID, "answer", answer)

		case "ice":
			if pc == nil {
				continue
			}
			var candidate webrtc.ICECandidateInit
			if err := json.Unmarshal(msg.Dados, &candidate); err != nil {
				continue
			}
			if err := pc.AddICECandidate(candidate); err != nil {
				slog.Warn("falha ao adicionar candidato ICE remoto", "erro", err)
			}
		}
	}
}