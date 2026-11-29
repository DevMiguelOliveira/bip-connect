package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"sync"

	"github.com/gorilla/websocket"
)

// MensagemSinal é o "bilhetinho" que o Cupido repassa de um PC para o outro
// (pode ser uma oferta SDP, uma resposta SDP ou um endereço ICE).
type MensagemSinal struct {
	De    string          `json:"de"`
	Para  string          `json:"para"`
	Tipo  string          `json:"tipo"`  // "offer", "answer" ou "ice"
	Dados json.RawMessage `json:"dados"` // Conteúdo técnico do WebRTC
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// Nossa "prancheta" de computadores online + o cadeado (RWMutex) para proteger ela
var (
	trava   sync.RWMutex
	clientes = make(map[string]*websocket.Conn)
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	// Rota de teste rápido para saber se o servidor está vivo
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("BIP CONNECT Signal OK!"))
	})

	// Rota onde as lojas e os técnicos se conectam (ex: /ws?id=loja-01)
	http.HandleFunc("/ws", atenderCliente)

	porta := ":8081"
	slog.Info("Servidor de Sinalização (Cupido) acordou!",
		"porta", porta,
		"teste", "http://localhost"+porta+"/health",
	)

	if err := http.ListenAndServe(porta, nil); err != nil {
		slog.Error("erro ao iniciar servidor de sinalização", "erro", err)
		os.Exit(1)
	}
}

func atenderCliente(w http.ResponseWriter, r *http.Request) {
	// 1. Pega o crachá (?id=...) que veio no endereço
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "faltou informar o ?id= na URL", http.StatusBadRequest)
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Error("falha ao abrir WebSocket", "erro", err)
		return
	}

	// 2. Anota o cliente na prancheta com segurança
	trava.Lock()
	clientes[id] = conn
	trava.Unlock()

	slog.Info("computador entrou na recepção", "id", id)

	// Quando ele desconectar, apaga o nome da prancheta automaticamente
	defer func() {
		trava.Lock()
		delete(clientes, id)
		trava.Unlock()
		conn.Close()
		slog.Info("computador saiu da recepção", "id", id)
	}()

	// 3. Fica escutando os bilhetinhos e repassando para o destinatário
	for {
		_, msgBytes, err := conn.ReadMessage()
		if err != nil {
			return
		}

		var msg MensagemSinal
		if err := json.Unmarshal(msgBytes, &msg); err != nil {
			slog.Warn("bilhete inválido recebido", "de", id)
			continue
		}
		msg.De = id // Garante que o remetente é realmente quem está conectado

		// Procura o destinatário na prancheta
		trava.RLock()
		destino, existe := clientes[msg.Para]
		trava.RUnlock()

		if !existe {
			slog.Warn("destinatário não encontrado", "de", id, "para", msg.Para)
			continue
		}

		// Repassa o bilhete intacto para o destino
		repassarBytes, _ := json.Marshal(msg)
		if err := destino.WriteMessage(websocket.TextMessage, repassarBytes); err != nil {
			slog.Warn("falha ao entregar bilhete", "para", msg.Para, "erro", err)
		}
	}
}