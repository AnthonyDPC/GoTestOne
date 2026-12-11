package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/mdp/qrterminal/v3"
	whatsmeow "github.com/polymorfa/hypermeow" // fork do whatsmeow exigido pelo meowcaller (pacote "whatsmeow")
	"github.com/polymorfa/hypermeow/store"
	"github.com/polymorfa/hypermeow/store/sqlstore"
	waLog "github.com/polymorfa/hypermeow/util/log"
	"github.com/purpshell/meowcaller"
	_ "modernc.org/sqlite" // driver SQLite em Go puro (sem CGO)
)

func main() {
	ctx := context.Background()
	logWA := waLog.Stdout("WhatsApp", "DEBUG", true)

	// 1. Banco local que guarda a sessão (assim só precisa escanear o QR uma vez)
	db, err := sql.Open("sqlite", "file:sessao.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		panic(err)
	}
	container := sqlstore.NewWithDB(db, "sqlite3", logWA)
	if err := container.Upgrade(ctx); err != nil {
		panic(err)
	}

	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		panic(err)
	}

	// Usa a versão atual do WhatsApp Web (evita o erro 405 "client outdated")
	if v, err := whatsmeow.GetLatestVersion(ctx, nil); err == nil {
		store.SetWAVersion(*v)
	} else {
		fmt.Println("Aviso: não consegui buscar a versão mais recente do WhatsApp Web:", err)
	}

	// 2. Cliente WhatsApp (whatsmeow)
	wa := whatsmeow.NewClient(device, logWA)

	// 3. Cliente de chamadas (meowcaller) — registrar antes de conectar
	client := meowcaller.NewClient(wa)

	client.OnIncomingCall(func(call *meowcaller.Call) {
		fmt.Println("📞 Chamada recebida de", call.Peer())

		if err := call.Answer(); err != nil {
			fmt.Println("Erro ao atender:", err)
			return
		}
		fmt.Println("✅ Chamada atendida!")

		call.OnEnd(func(reason string) {
			fmt.Println("📴 Chamada encerrada:", reason)
		})
	})

	// 4. Conectar (mostra QR code na primeira vez)
	if wa.Store.ID == nil {
		qrChan, _ := wa.GetQRChannel(ctx)
		if err := wa.Connect(); err != nil {
			panic(err)
		}
		for evt := range qrChan {
			if evt.Event == "code" {
				fmt.Println("Escaneie o QR code no WhatsApp > Aparelhos conectados > Conectar um aparelho:")
				qrterminal.GenerateHalfBlock(evt.Code, qrterminal.L, os.Stdout)
			} else if evt.Event == "success" {
				fmt.Println("Login feito com sucesso!")
			} else {
				fmt.Println("Falha no login:", evt.Event)
				os.Exit(1)
			}
		}
	} else {
		if err := wa.Connect(); err != nil {
			panic(err)
		}
	}

	fmt.Println("Aguardando chamadas... (Ctrl+C para sair)")

	// 5. Mantém o programa rodando até Ctrl+C
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig

	wa.Disconnect()
}
