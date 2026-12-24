package protocol

import (
	"encoding/json"
	"testing"
)

// Cada movimento de mouse ou tecla do controller chega ao host como um EventoInput em JSON.
func BenchmarkDecodeEventoInput(b *testing.B) {
	cases := []struct {
		name string
		msg  []byte
	}{
		{"mover", []byte(`{"tipo":"mover","x":0.4821,"y":0.7313}`)},
		{"key_down", []byte(`{"tipo":"key_down","tecla":"c","ctrl":true}`)},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				var ev EventoInput
				if err := json.Unmarshal(tc.msg, &ev); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func chunk64KiB() []byte {
	dados := make([]byte, 64*1024)
	for i := range dados {
		dados[i] = byte(i * 31)
	}
	return dados
}

// O host envia arquivos em chunks de 64 KiB codificados em base64 dentro do JSON.
func BenchmarkEncodeArquivoDownloadResponse64KiB(b *testing.B) {
	resp := ArquivoDownloadResponse{
		ArquivoID: "relatorio.pdf",
		Offset:    128 * 1024,
		Tamanho:   64 * 1024,
		Dados:     chunk64KiB(),
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := json.Marshal(resp); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDecodeArquivoUploadChunk64KiB(b *testing.B) {
	msg, err := json.Marshal(ArquivoUploadChunk{
		ArquivoID: "relatorio.pdf",
		Offset:    128 * 1024,
		Tamanho:   64 * 1024,
		Dados:     chunk64KiB(),
	})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		var chunk ArquivoUploadChunk
		if err := json.Unmarshal(msg, &chunk); err != nil {
			b.Fatal(err)
		}
	}
}
