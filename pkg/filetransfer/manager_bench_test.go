package filetransfer

import (
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// Caminho do host ao atender cada chunk de download pedido pelo controller:
// decodifica o pedido, le 64 KiB do disco e responde em JSON.
func BenchmarkProcessarMensagemHostDownloadChunk(b *testing.B) {
	dir := b.TempDir()
	dados := make([]byte, 1024*1024)
	for i := range dados {
		dados[i] = byte(i * 31)
	}
	if err := os.WriteFile(filepath.Join(dir, "relatorio.pdf"), dados, 0o600); err != nil {
		b.Fatal(err)
	}
	g := NovoGerente("", dir, discardLogger())
	msg := []byte(`{"tipo":"arquivo_download_request","arquivo_id":"relatorio.pdf","offset":262144,"tamanho":65536}`)

	b.ReportAllocs()
	for b.Loop() {
		resp, err := g.ProcessarMensagemHost(msg)
		if err != nil {
			b.Fatal(err)
		}
		if len(resp) == 0 {
			b.Fatal("resposta vazia")
		}
	}
}

// Caminho do host ao receber cada chunk de upload do controller:
// decodifica o JSON com 64 KiB em base64 e grava no arquivo de destino.
func BenchmarkProcessarMensagemHostUploadChunk(b *testing.B) {
	dir := b.TempDir()
	g := NovoGerente("", dir, discardLogger())
	if _, err := g.ProcessarMensagemHost([]byte(`{"tipo":"arquivo_upload_offer","arquivo_id":"up-1","nome":"planilha.xlsx","tamanho":1048576}`)); err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		g.ProcessarMensagemHost([]byte(`{"tipo":"arquivo_upload_concluido","arquivo_id":"up-1","sucesso":true}`))
	})

	dados := make([]byte, 64*1024)
	for i := range dados {
		dados[i] = byte(i * 31)
	}
	msg, err := json.Marshal(struct {
		Tipo      string `json:"tipo"`
		ArquivoID string `json:"arquivo_id"`
		Offset    int64  `json:"offset"`
		Tamanho   int64  `json:"tamanho"`
		Dados     []byte `json:"dados"`
	}{"arquivo_upload_chunk", "up-1", 0, int64(len(dados)), dados})
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	for b.Loop() {
		if _, err := g.ProcessarMensagemHost(msg); err != nil {
			b.Fatal(err)
		}
	}
}
