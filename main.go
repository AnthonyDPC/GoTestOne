package main

import "fmt"

type WhatsAppMessage struct {
	Sender  string
	Content string
	Audio   bool
}

func ProcessMessage(message *WhatsAppMessage) {
	fmt.Println(message.Sender)
	if message.Audio {
		fmt.Println("Sending audio to transcription...")
	} else {
		fmt.Println("Regular text message")
	}
}

func main() {
	Message := WhatsAppMessage{
		Sender:  "Anthony",
		Content: "Hello!",
		Audio:   false,
	}

	ProcessMessage(&Message)
}
