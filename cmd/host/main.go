package main

import (
	"encoding/json"
	"flag"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/DevMiguelOliveira/bip-connect/pkg/capture"
	"github.com/DevMiguelOliveira/bip-connect/pkg/input"
	"github.com/DevMiguelOliveira/bip-connect/pkg/protocol"
	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	// Permite mudar o nome da loja ou o endereço do Cupido pelo terminal no futuro
	idLoja := flag.String("id", "loja-01", "Nome/ID desta loja na recepção")
	urlCupido := flag.String("signal", "ws://localhost:8081/ws", "Endereço do servidor de sinalização")
	flag.Parse()

	// 1. Entra na recepção do Cupido mostrando o crachá da loja
	endereco := *urlCupido + "?id=" + *idLoja
	ws, _, err := websocket.DefaultDialer.Dial(endereco, nil)
	if err != nil {
		slog.Error("não consegui falar com o Cupido (ele está ligado?)", "endereco", endereco, "erro", err)
		os.Exit(1)
	}
	defer ws.Close()

	slog.Info("loja conectada no Cupido, aguardando técnico...", "id", *idLoja)

	// Cadeado para evitar que dois ajudantes escrevam no WebSocket no mesmo milissegundo
	var travaEnvio sync.Mutex
	enviarSinal := func(para, tipo string, dados any) {
		raw, err := json.Marshal(dados)
		if err != nil {
			return
		}
		msg := protocol.MensagemSinal{
			De:    *idLoja,
			Para:  para,
			Tipo:  tipo,
			Dados: raw,
		}
		travaEnvio.Lock()
		defer travaEnvio.Unlock()
		if err := ws.WriteJSON(msg); err != nil {
			slog.Warn("falha ao enviar bilhete ao Cupido", "tipo", tipo, "erro", err)
		}
	}

	var pc *webrtc.PeerConnection

	// 2. Fica escutando bilhetes que chegam do Cupido
	for {
		_, msgBytes, err := ws.ReadMessage()
		if err != nil {
			slog.Warn("conexão com o Cupido foi encerrada", "erro", err)
			return
		}

		var msg protocol.MensagemSinal
		if err := json.Unmarshal(msgBytes, &msg); err != nil {
			continue
		}

		switch msg.Tipo {
		case "offer":
			// Um técnico bateu na porta querendo conectar!
			slog.Info("recebi pedido de conexão WebRTC", "tecnico", msg.De)

			if pc != nil {
				pc.Close()
			}

			// Cria o motor WebRTC usando servidores STUN gratuitos (os "espelhos")
			config := webrtc.Configuration{
				ICEServers: []webrtc.ICEServer{
					{URLs: []string{
						"stun:stun.cloudflare.com:3478",
						"stun:stun.l.google.com:19302",
					}},
				},
			}

			novoPC, err := webrtc.NewPeerConnection(config)
			if err != nil {
				slog.Error("erro ao criar PeerConnection", "erro", err)
				continue
			}
			pc = novoPC
			tecnicoID := msg.De

			// Toda vez que descobrirmos um caminho de rede (candidato ICE), mandamos pro técnico
			pc.OnICECandidate(func(c *webrtc.ICECandidate) {
				if c == nil {
					return
				}
				enviarSinal(tecnicoID, "ice", c.ToJSON())
			})

			// Mostra no log quando o túnel fechar e QUAL caminho venceu (LAN, P2P ou Relay)
			pc.OnConnectionStateChange(func(estado webrtc.PeerConnectionState) {
				slog.Info("estado do túnel WebRTC mudou", "estado", estado.String())
				if estado == webrtc.PeerConnectionStateConnected {
					if sctp := pc.SCTP(); sctp != nil && sctp.Transport() != nil && sctp.Transport().ICETransport() != nil {
						if par, err := sctp.Transport().ICETransport().GetSelectedCandidatePair(); err == nil && par != nil {
							slog.Info("rota vencedora escolhida!",
								"local", par.Local.Typ.String(),
								"remoto", par.Remote.Typ.String(),
							)
						}
					}
				}
			})

			// Escuta os dois canais separados ("tela" e "input") que o técnico vai abrir
			pc.OnDataChannel(func(dc *webrtc.DataChannel) {
				slog.Info("canal de dados recebido", "canal", dc.Label())

				if dc.Label() == "tela" {
					parar := make(chan struct{})
					var fecharUmaVez sync.Once
					dc.OnClose(func() {
						fecharUmaVez.Do(func() { close(parar) })
					})

					dc.OnOpen(func() {
						slog.Info("transmitindo tela pelo túnel criptografado WebRTC!")
						go func() {
							relogio := time.NewTicker(125 * time.Millisecond)
							defer relogio.Stop()

							for {
								select {
								case <-parar:
									return
								case <-relogio.C:
									foto, err := capture.CapturarTelaJPEG(45)
									if err != nil {
										continue
									}
									// Segurança contra o limite de 256 KB por mensagem no navegador
									if len(foto) > 200*1024 {
										foto, err = capture.CapturarTelaJPEG(25)
										if err != nil {
											continue
										}
									}
									if err := dc.Send(foto); err != nil {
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

			// Lê a oferta do técnico e devolve a nossa resposta ("answer")
			var oferta webrtc.SessionDescription
			if err := json.Unmarshal(msg.Dados, &oferta); err != nil {
				slog.Warn("oferta SDP inválida", "erro", err)
				continue
			}
			if err := pc.SetRemoteDescription(oferta); err != nil {
				slog.Error("falha ao aplicar oferta", "erro", err)
				continue
			}

			resposta, err := pc.CreateAnswer(nil)
			if err != nil {
				slog.Error("falha ao criar resposta", "erro", err)
				continue
			}
			if err := pc.SetLocalDescription(resposta); err != nil {
				slog.Error("falha ao definir resposta local", "erro", err)
				continue
			}

			enviarSinal(tecnicoID, "answer", resposta)

		case "ice":
			// Recebe um endereço de rede do técnico e entrega pro motor WebRTC testar
			if pc == nil {
				continue
			}
			var candidato webrtc.ICECandidateInit
			if err := json.Unmarshal(msg.Dados, &candidato); err != nil {
				continue
			}
			_ = pc.AddICECandidate(candidato)
		}
	}
}