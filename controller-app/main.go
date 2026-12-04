package main

import (
	"embed"
	"log"
	"time"

	"github.com/DevMiguelOliveira/bip-connect/pkg/update"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

const (
	adminAppVersion   = "1.0.0"
	adminAppChannel   = "stable"
	adminManifestURL  = "https://updates.bipconnect.com/manifest/admin.json"
	updateCheckInterval = 6 * time.Hour
)

func main() {
	authService, err := NovoAuthService("data/usuarios")
	if err != nil {
		log.Fatalf("falha ao inicializar serviço de autenticação: %v", err)
	}

	app := application.New(application.Options{
		Name:        "Bip Connect Admin",
		Description: "Painel de suporte remoto corporativo — Bip Connect",
		Services: []application.Service{
			application.NewService(NewAdminService()),
			application.NewService(authService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Bip Connect Admin",
		Width:            1280,
		Height:           800,
		BackgroundColour: application.NewRGB(15, 23, 42),
		URL:              "/",
	})

	// Inicializa o cliente de auto-update para o painel administrativo.
	adminUpdateClient := update.NovoClient("bip-admin", adminAppVersion, adminAppChannel, adminManifestURL)
	go func() {
		time.Sleep(30 * time.Second)
		if err := verificarEAplicarUpdateAdmin(adminUpdateClient); err != nil {
			log.Printf("falha na verificação inicial de atualização do admin: %v", err)
		}

		ticker := time.NewTicker(updateCheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := verificarEAplicarUpdateAdmin(adminUpdateClient); err != nil {
					log.Printf("falha na verificação periódica de atualização do admin: %v", err)
				}
			}
		}
	}()

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// verificarEAplicarUpdateAdmin verifica, baixa, aplica e reinicia o admin se houver atualização.
func verificarEAplicarUpdateAdmin(u *update.Client) error {
	info, err := u.VerificarEAplicar()
	if err != nil {
		return err
	}
	if info == nil {
		log.Printf("admin já está na versão mais recente: %s", adminAppVersion)
		return nil
	}

	log.Printf("atualização do admin aplicada com sucesso: %s", info.Version)
	if err := u.IniciarReiniciado(); err != nil {
		log.Printf("falha ao reiniciar o admin após atualização: %v", err)
		return err
	}
	return nil
}