package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/mdp/qrterminal/v3"
	whatsmeow "github.com/polymorfa/hypermeow" // fork do whatsmeow exigido pelo meowcaller (pacote "whatsmeow")
	"github.com/polymorfa/hypermeow/store"
	"github.com/polymorfa/hypermeow/store/sqlstore"
	waLog "github.com/polymorfa/hypermeow/util/log"
	"github.com/purpshell/meowcaller"
	_ "modernc.org/sqlite" // driver SQLite em Go puro (sem CGO)
)

const pastaGravacoes = "gravacoes"

func main() {
	ctx := context.Background()
	logWA := waLog.Stdout("WhatsApp", "DEBUG", true)

	// 1. Banco local que guarda a sessão (assim só precisa escanear o QR uma vez)
	db, err := sql.Open("sqlite", "file:sessao.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		panic(err)
	}
	defer db.Close()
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

	// Pasta onde ficam as gravações das chamadas
	if err := os.MkdirAll(pastaGravacoes, 0o755); err != nil {
		panic(err)
	}

	// 3. Cliente de chamadas (meowcaller) — registrar antes de conectar
	client := meowcaller.NewClient(wa)

	// Chamadas em andamento, para poder desligá-las no Ctrl+C
	var mu sync.Mutex
	ativas := map[string]*meowcaller.Call{}

	client.OnIncomingCall(func(call *meowcaller.Call) {
		fmt.Println("📞 Chamada recebida de", call.Peer())

		// Sua voz (microfone do PC) vai para a chamada, a de quem ligou sai nos
		// alto-falantes, e as duas são gravadas num WAV estéreo por chamada.
		// O meowcaller fecha tudo sozinho quando a chamada termina.
		arquivo := filepath.Join(pastaGravacoes, fmt.Sprintf("%s_%s.wav", time.Now().Format("20060102-150405"), call.ID()))
		if conv, err := novaConversa(arquivo); err != nil {
			fmt.Println("Erro ao criar gravação:", err)
			arquivo = ""
		} else {
			// Antes do Answer, para não perder o começo
			call.Receive(conv)
			call.Play(conv)
		}

		mu.Lock()
		ativas[call.ID()] = call
		mu.Unlock()

		// Registra antes de atender, para não perder um encerramento imediato
		call.OnEnd(func(reason string) {
			mu.Lock()
			delete(ativas, call.ID())
			mu.Unlock()
			fmt.Println("📴 Chamada encerrada:", reason)
			if arquivo != "" {
				fmt.Println("💾 Áudio salvo em", arquivo)
			}
		})

		if err := call.Answer(); err != nil {
			fmt.Println("Erro ao atender:", err)
			call.Hangup() // encerra a chamada: libera o microfone e finaliza o WAV
			return
		}
		fmt.Println("✅ Chamada atendida!")
	})

	// 4. Conectar (mostra QR code na primeira vez)
	if wa.Store.ID == nil {
		qrChan, err := wa.GetQRChannel(ctx)
		if err != nil {
			panic(err)
		}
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

	// Desliga as chamadas em andamento: assim os WAVs são finalizados corretamente
	mu.Lock()
	pendentes := make([]*meowcaller.Call, 0, len(ativas))
	for _, c := range ativas {
		pendentes = append(pendentes, c)
	}
	mu.Unlock()
	for _, c := range pendentes {
		if err := c.Hangup(); err != nil {
			fmt.Println("Erro ao desligar chamada:", err)
		}
	}

	wa.Disconnect()
}
