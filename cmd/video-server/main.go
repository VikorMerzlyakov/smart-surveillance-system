package main

import (
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

const (
	framePath     = "recording/latest.jpg"
	captureScript = "scripts/detect_person_face_recognition.py"
)

var (
	lastCaptureAttempt time.Time
	captureInProgress  bool
	mutex              sync.Mutex
)

func shouldCapture() bool {
	mutex.Lock()
	defer mutex.Unlock()

	info, err := os.Stat(framePath)
	if os.IsNotExist(err) {
		return true
	}

	// Проверяем, не пытаемся ли мы запустить захват слишком часто
	if time.Since(lastCaptureAttempt) < 2*time.Second {
		return false
	}

	// Проверяем, не запущен ли уже процесс захвата
	if captureInProgress {
		return false
	}

	// Проверяем, старый ли файл
	return time.Since(info.ModTime()) > 2*time.Second
}

func captureFrameAsync() {
	mutex.Lock()
	if captureInProgress {
		mutex.Unlock()
		return
	}
	captureInProgress = true
	lastCaptureAttempt = time.Now()
	mutex.Unlock()

	go func() {
		defer func() {
			mutex.Lock()
			captureInProgress = false
			mutex.Unlock()
		}()

		log.Println("Захватываем новый кадр (асинхронно)...")

		cmd := exec.Command(`C:\Python311\python.exe`, captureScript, framePath)

		cmd.Env = append(os.Environ(),
			"TORCH_HOME=C:\\ml-cache\\torch",
			"ULTRALYTICS_CACHE_DIR=C:\\ml-cache\\ultralytics",
			"TEMP=C:\\ml-cache\\tmp",
			"TMP=C:\\ml-cache\\tmp",
		)

		// НЕ захватываем stderr/stdout здесь, чтобы они выводились в консоль Go-сервера
		// Это поможет увидеть, появляется ли окно разрешения.
		cmd.Stderr = os.Stderr
		cmd.Stdout = os.Stdout

		err := cmd.Run()
		if err != nil {
			log.Printf("Python-скрипт завершился с ошибкой: %v", err)
		} else {
			log.Println("Python-скрипт завершился успешно.")
		}
	}()
}

// GET /latest.jpg
func frameHandler(w http.ResponseWriter, r *http.Request) {
	if shouldCapture() {
		captureFrameAsync()
		// НЕ ЖДЕМ завершения скрипта, сразу отдаём файл
	}

	// Проверяем, существует ли файл, и отдаём его
	http.ServeFile(w, r, framePath)
}

func main() {
	// Создаём папку recording, если её нет.
	os.MkdirAll(filepath.Dir(framePath), 0755)

	log.Println("Запуск сервера...")
	log.Println("Текущая директория:", os.Getenv("PWD"))
	log.Println("Текущая директория (Windows):", os.Getenv("CD"))

	http.HandleFunc("/latest.jpg", frameHandler)
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		html := `
			<html>
			<head><title>Surveillance</title></head>
			<body>
				<h1>Live View</h1>
				<img id="videoFeed" src="/latest.jpg" alt="Latest captured frame" onerror="this.src='/missing.jpg';"/>
				<script>
					function updateImage() {
						const img = document.getElementById('videoFeed');
						img.src = '/latest.jpg?' + new Date().getTime();
					}
					setInterval(updateImage, 2000);
				</script>
			</body>
			</html>`
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(html))
	})

	http.HandleFunc("/missing.jpg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4, 0x89, 0x00, 0x00, 0x00, 0x0B, 0x49, 0x44, 0x41, 0x54, 0x08, 0xD7, 0x63, 0xF8, 0xFF, 0xFF, 0x3F, 0x00, 0x05, 0xFE, 0x02, 0xFE, 0xDC, 0xCC, 0x59, 0xE8, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE, 0x42, 0x60, 0x82})
	})

	log.Println("Сервер запущен на http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
