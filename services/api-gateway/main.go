package main

import (
	"log"
	"net/http"
)

func main() {
	// 1. Инициализация gRPC
	InitGRPC()
	defer DBServiceConn.Close()

	// 2. Настройка роутинга
	fs := http.FileServer(http.Dir("./static"))

	// Публичные роуты
	http.HandleFunc("/login", LoginHandler)
	http.Handle("/static/", http.StripPrefix("/static/", fs))

	// Защищенные роуты
	http.HandleFunc("/logout", LogoutHandler)
	http.HandleFunc("/admin", requireAuth(AdminPageHandler))
	http.HandleFunc("/", requireAuth(IndexHandler))

	// API
	http.HandleFunc("/api/events", requireAuth(GetEventsHandler))
	http.HandleFunc("/api/faces", requireAuth(GetFacesHandler))
	http.HandleFunc("/api/add-face", requireAuth(AddFaceHandler))
	http.HandleFunc("/api/delete-face", requireAuth(DeleteFaceHandler))

	log.Printf("API Gateway запущен на порту %s", ServerPort)
	log.Fatal(http.ListenAndServe(ServerPort, nil))
}
