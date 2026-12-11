package main

import (
	"fmt"
	"sync"
	"time"
)

func processMessage(messageId int, wg *sync.WaitGroup) {
	fmt.Println("Processing message:", messageId)
	time.Sleep(1 * time.Second)
	fmt.Println("Message processed:", messageId)

	defer wg.Done()
}

func main() {
	var wg sync.WaitGroup

	for i := 1; i <= 3; i++ {
		wg.Add(1)
		go processMessage(i, &wg)
	}

	wg.Wait()
	fmt.Println("All messages received!")
}
