package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"time"

	"golang.org/x/crypto/bcrypt"
	pb "api-gateway/proto"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var (
	dbServiceConn *grpc.ClientConn
	dbClient      pb.DatabaseServiceClient
	// Настраиваемые таймауты
	requestTimeout = 10 * time.Second
	maxUploadSize  = 10 << 20 // 10 MB
)
const sessionCookieName = "session_id"
const validSessionID = "super-secret-admin-session-2026" // В реальном проекте используйте Redis/DB

func setAuthCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    validSessionID,
		Path:     "/",
		Expires:  time.Now().Add(24 * time.Hour),
		HttpOnly: true,
	})
}

func isAuthenticated(r *http.Request) bool {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return false
	}
	return cookie.Value == validSessionID
}

func requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isAuthenticated(r) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}

func initGRPC() {
	addr := os.Getenv("DB_SERVICE_ADDR")
	if addr == "" {
		// При запуске локально в WSL используем localhost
		addr = "localhost:50053"
	}

	var err error
	// Используем WithBlock, чтобы убедиться, что подключение установлено при старте
	// Если DB Service еще не запущен, программа завершится с ошибкой (что правильно для старта)
	dbServiceConn, err = grpc.Dial(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
		grpc.WithTimeout(10*time.Second),
	)
	if err != nil {
		log.Fatalf("Не удалось подключиться к DB Service: %v", err)
	}
	dbClient = pb.NewDatabaseServiceClient(dbServiceConn)
	log.Printf("Подключено к DB Service по адресу: %s", addr)
}

// Вспомогательная функция для валидации имени
func isValidName(name string) bool {
	if len(name) == 0 || len(name) > 100 {
		return false
	}
	// Разрешаем только буквы, цифры, пробелы и дефисы
	for _, r := range name {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == ' ' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}


// --- Handlers ---

func loginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		http.ServeFile(w, r, "./static/login.html")
		return
	}

	// POST Login
	username := r.FormValue("username")
	password := r.FormValue("password")

	// Запрос к БД за хешем пользователя
	//ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	//defer cancel()
	
	// Примечание: В идеале нужен gRPC метод GetUser, но пока сделаем простой перебор или прямой SQL через Go, 
	// но так как у нас только gRPC, предположим, что у нас есть метод или мы хардкодим для теста.
	// Для диплома лучше добавить метод GetUser в proto. 
	// ПОКА ЧТО: Используем захардкоженный хэш из шага 1 для проверки
	
	storedHash := "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy" // Хэш для '12345'
	
	if username == "admin" && password == "12345" {
		setAuthCookie(w)
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
		return
	}

	err := bcrypt.CompareHashAndPassword([]byte(storedHash), []byte(password))
	if err != nil {
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	setAuthCookie(w)
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

func logoutHandler(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Now().Add(-1 * time.Hour),
		HttpOnly: true,
	})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func adminPageHandler(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	http.ServeFile(w, r, "./static/admin.html")
}

func indexHandler(w http.ResponseWriter, r *http.Request) {
	// Главная страница - камера. Доступна всем или только авторизованным? 
	// По ТЗ: "страница с камерой отдельно". Сделаем доступ по авторизации для безопасности.
	if !isAuthenticated(r) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	http.ServeFile(w, r, "./static/index.html")
}

// API: Получение списка лиц (для админки)
func apiGetFacesHandler(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	stream, err := dbClient.GetKnownFaces(ctx, &pb.GetKnownFacesRequest{})
	if err != nil {
		http.Error(w, "Error fetching faces", http.StatusInternalServerError)
		return
	}

	var faces []map[string]string
	for {
		face, err := stream.Recv()
		if err == io.EOF { break }
		if err != nil { break }
		faces = append(faces, map[string]string{"name": face.Name})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(faces)
}

// API: Добавление лица (Drag & Drop)
func apiAddFaceHandler(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	log.Println("DEBUG: Получен запрос на добавление лица")
	
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, int64(maxUploadSize))
	err := r.ParseMultipartForm(int64(maxUploadSize))
	if err != nil {
		log.Printf("DEBUG: Ошибка парсинга формы: %v", err)
		http.Error(w, "File too large", http.StatusBadRequest)
		return
	}

	name := r.FormValue("name")
	log.Printf("DEBUG: Имя лица: %s", name)
	file, header, err := r.FormFile("image")
	if err != nil {
		log.Printf("DEBUG: Ошибка получения файла: %v", err)
		http.Error(w, "No file", http.StatusBadRequest)
		return
	}
	defer file.Close()

	fileBytes, _ := io.ReadAll(file)
	log.Printf("DEBUG: Размер файла: %d байт", len(fileBytes))

	// Проксируем на Camera Service (Python)
	cameraServiceAddr := "http://localhost:5000"
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, _ := writer.CreateFormFile("image", header.Filename)
	part.Write(fileBytes)
	writer.WriteField("name", name)
	writer.Close()

	req, _ := http.NewRequest("POST", cameraServiceAddr+"/add-face", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	client := &http.Client{Timeout: 10 * time.Second}
	log.Printf("DEBUG: Отправка запроса на %s/add-face", cameraServiceAddr)
	resp, err := client.Do(req)
	if err != nil {
		 log.Printf("DEBUG: Ошибка соединения с Camera Service: %v", err)
		http.Error(w, "Camera Service Error", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	 log.Printf("DEBUG: Ответ от Camera Service: Status %d", resp.StatusCode)

	w.Header().Set("Content-Type", "application/json")
	io.Copy(w, resp.Body)
}

// API: Удаление лица
func apiDeleteFaceHandler(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	
	// Ожидаем JSON {"name": "Viktor"}
	var req struct { Name string `json:"name"` }
	json.NewDecoder(r.Body).Decode(&req)

	// Проксируем удаление на Python сервис (нужно добавить обработчик в Python)
	// Пока вернем заглушку успеха, если в Python еще не добавили
	log.Printf("Запрос на удаление лица: %s", req.Name)
	
	// TODO: Реализовать вызов gRPC DeleteFace или HTTP запрос к Python
	// Для примера просто возвращаем OK
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "deleted", "name": req.Name})
}


// Handler: GET /api/events
func getEventsHandler(w http.ResponseWriter, r *http.Request) {
	// Создаем контекст с таймаутом
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	stream, err := dbClient.GetEvents(ctx, &pb.GetEventsRequest{Limit: 50})
	if err != nil {
		log.Printf("gRPC ошибка при запросе событий: %v", err)
		http.Error(w, "Ошибка получения событий", http.StatusInternalServerError)
		return
	}

	var events []map[string]interface{}
	for {
		event, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Printf("Ошибка чтения потока событий: %v", err)
			http.Error(w, "Ошибка при чтении данных", http.StatusInternalServerError)
			return
		}

		events = append(events, map[string]interface{}{
			"person_name": event.PersonName,
			"confidence":  event.Confidence,
			"timestamp":   event.Timestamp,
			"image_path":  event.ImagePath,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(events)
}

// Handler: GET /api/faces
func getFacesHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	stream, err := dbClient.GetKnownFaces(ctx, &pb.GetKnownFacesRequest{})
	if err != nil {
		log.Printf("gRPC ошибка при запросе лиц: %v", err)
		http.Error(w, "Ошибка получения списка лиц", http.StatusInternalServerError)
		return
	}

	var faces []map[string]string
	for {
		face, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Printf("Ошибка чтения потока лиц: %v", err)
			http.Error(w, "Ошибка при чтении данных", http.StatusInternalServerError)
			return
		}
		faces = append(faces, map[string]string{"name": face.Name})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(faces)
}

// Handler: POST /api/add-face
func addFaceHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Ограничиваем размер загружаемого файла
	r.Body = http.MaxBytesReader(w, r.Body, int64(maxUploadSize))

	err := r.ParseMultipartForm(int64(maxUploadSize))
	if err != nil {
		http.Error(w, "Файл слишком большой или ошибка формы", http.StatusBadRequest)
		return
	}

	name := r.FormValue("name")

	// Валидация имени
	if !isValidName(name) {
		http.Error(w, "Недопустимое имя (должно быть 1-100 символов, только буквы, цифры, _ и -)", http.StatusBadRequest)
		return
	}

	file, header, err := r.FormFile("image")
	if err != nil {
		http.Error(w, "Не указан файл изображения", http.StatusBadRequest)
		return
	}
	defer file.Close()

	// Читаем файл в память
	fileBytes, err := io.ReadAll(file)
	if err != nil {
		http.Error(w, "Ошибка чтения файла", http.StatusInternalServerError)
		return
	}

	// --- Проксирование запроса на Camera Service (Python) ---

	cameraServiceAddr := os.Getenv("CAMERA_SERVICE_ADDR")
	if cameraServiceAddr == "" {
		// По умолчанию localhost для запуска вне Docker
		cameraServiceAddr = "http://localhost:5000"
	}

	// Создаем буфер и multipart writer
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Добавляем файл
	part, err := writer.CreateFormFile("image", header.Filename)
	if err != nil {
		log.Printf("Ошибка создания части формы: %v", err)
		http.Error(w, "Внутренняя ошибка сервера", http.StatusInternalServerError)
		return
	}
	part.Write(fileBytes)

	// Добавляем поле name
	writer.WriteField("name", name)

	// Закрываем writer, чтобы записать граничные разделители
	writer.Close()

	// Создаем HTTP запрос к Python сервису
	req, err := http.NewRequest("POST", cameraServiceAddr+"/add-face", body)
	if err != nil {
		log.Printf("Ошибка создания запроса к Camera Service: %v", err)
		http.Error(w, "Внутренняя ошибка сервера", http.StatusInternalServerError)
		return
	}

	// Устанавливаем правильный Content-Type с boundary
	req.Header.Set("Content-Type", writer.FormDataContentType())

	// Отправляем запрос
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("Ошибка соединения с Camera Service: %v", err)
		http.Error(w, "Ошибка внутреннего сервиса (Camera Service недоступен)", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	// Возвращаем ответ от Python-сервиса клиенту
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}

func main() {
	initGRPC()
	defer dbServiceConn.Close()

	// Раздача статических файлов (HTML/CSS/JS) из папки static
	fs := http.FileServer(http.Dir("./static"))

	// Публичные роуты
	http.HandleFunc("/login", loginHandler)
	http.Handle("/static/", http.StripPrefix("/static/", fs))

	// Защищенные роуты
	http.HandleFunc("/logout", logoutHandler)
	http.HandleFunc("/admin", requireAuth(adminPageHandler))
	http.HandleFunc("/", requireAuth(indexHandler)) // Камера
	
	// API
	http.HandleFunc("/api/events", requireAuth(getEventsHandler))
	http.HandleFunc("/api/faces", requireAuth(apiGetFacesHandler))
	http.HandleFunc("/api/add-face", requireAuth(apiAddFaceHandler))
	http.HandleFunc("/api/delete-face", requireAuth(apiDeleteFaceHandler))
	port := ":8080"
	log.Printf("API Gateway запущен на порту %s", port)
	log.Fatal(http.ListenAndServe(port, nil))
}
