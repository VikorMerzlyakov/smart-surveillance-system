package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"time"

	pb "api-gateway/proto"
)

// --- Auth Handlers ---

func LoginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		http.ServeFile(w, r, "./static/login.html")
		return
	}

	username := r.FormValue("username")
	password := r.FormValue("password")

	// ПРОСТАЯ ПРОВЕРКА (для локальной разработки)
	if username == "admin" && password == "12345" {
		setAuthCookie(w)
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
		return
	}

	// Если пароль неверный
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized) // Код 401
	json.NewEncoder(w).Encode(map[string]string{"error": "Неверный логин или пароль"})
}

func LogoutHandler(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Now().Add(-1 * time.Hour),
		HttpOnly: true,
	})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// --- Page Handlers ---

func AdminPageHandler(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	http.ServeFile(w, r, "./static/admin.html")
}

func IndexHandler(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	http.ServeFile(w, r, "./static/index.html")
}

// --- API Handlers ---

func GetEventsHandler(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), RequestTimeout)
	defer cancel()

	stream, err := DBClient.GetEvents(ctx, &pb.GetEventsRequest{Limit: 50})
	if err != nil {
		http.Error(w, "Error fetching events", http.StatusInternalServerError)
		return
	}

	var events []map[string]interface{}
	for {
		event, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}

		var tsValue float64

		// 1. Пытаемся распарсить время из БД
		// Пробуем разные форматы, которые могут прийти из PostgreSQL
		layouts := []string{
			time.RFC3339,
			"2006-01-02 15:04:05",
			"2006-01-02T15:04:05Z",
		}

		parsedTime := time.Now() // По умолчанию сейчас
		parsed := false

		for _, layout := range layouts {
			if t, err := time.Parse(layout, event.Timestamp); err == nil {
				parsedTime = t
				parsed = true
				break
			}
		}

		// 2. Если не удалось распарсить, используем текущее время
		if !parsed {
			parsedTime = time.Now()
		}

		correctedTime := parsedTime.Add(-3 * time.Hour)

		// Преобразуем в Unix Timestamp (секунды)
		tsValue = float64(correctedTime.Unix())

		events = append(events, map[string]interface{}{
			"person_name": event.PersonName,
			"confidence":  event.Confidence,
			"timestamp":   tsValue,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(events)
}

func GetFacesHandler(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), RequestTimeout)
	defer cancel()

	stream, err := DBClient.GetKnownFaces(ctx, &pb.GetKnownFacesRequest{})
	if err != nil {
		http.Error(w, "Error fetching faces", http.StatusInternalServerError)
		return
	}

	var faces []map[string]string
	for {
		face, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		faces = append(faces, map[string]string{"name": face.Name})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(faces)
}

func AddFaceHandler(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, int64(MaxUploadSize))
	err := r.ParseMultipartForm(int64(MaxUploadSize))
	if err != nil {
		http.Error(w, "File too large", http.StatusBadRequest)
		return
	}

	name := r.FormValue("name")
	file, header, err := r.FormFile("image")
	if err != nil {
		http.Error(w, "No file", http.StatusBadRequest)
		return
	}
	defer file.Close()

	fileBytes, _ := io.ReadAll(file)

	// Проксируем на Camera Service
	cameraServiceAddr := DefaultCameraAddr
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, _ := writer.CreateFormFile("image", header.Filename)
	part.Write(fileBytes)
	writer.WriteField("name", name)
	writer.Close()

	req, _ := http.NewRequest("POST", cameraServiceAddr+"/add-face", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		http.Error(w, "Camera Service Error", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	w.Header().Set("Content-Type", "application/json")
	io.Copy(w, resp.Body)
}

func DeleteFaceHandler(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var req struct {
		Name string `json:"name"`
	}
	json.NewDecoder(r.Body).Decode(&req)

	log.Printf("Запрос на удаление лица: %s", req.Name)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "deleted", "name": req.Name})
}
