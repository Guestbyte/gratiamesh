package main

import "gratia/internal/server"

func main() {
	srv := server.New()
	srv.Run()
}
