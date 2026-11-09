package main

import "log"

func main() {
	r := newRouter()

	if err := r.Run(":8080"); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
