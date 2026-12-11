package main

import (
	"encoding/json"
	"fmt"
)

type User struct {
	Name  string `json:"name"`
	Age   int    `json:"age"`
	Email string `json:"email,omitempty"`
}

func main() {
	user := User{
		Name: "Alice",
		Age:  30,
		// Email is left empty, so "omitempty" skips it
	}

	// Convert struct to JSON bytes
	jsonBytes, err := json.Marshal(user)
	if err != nil {
		fmt.Println("Error:", err)
		return
	}

	fmt.Println(string(jsonBytes))
	// Output: {"name":"Alice","age":30}
}
