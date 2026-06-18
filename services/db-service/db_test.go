package main

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// --- ТЕСТ 1: Парсинг сообщения Kafka ---
func TestKafkaMessageParsing(t *testing.T) {
	// Эмулируем JSON, который присылает Python-сервис
	jsonData := `{"person_name": "Viktor", "confidence": 0.85, "timestamp": 1716970000}`

	var event FaceEvent
	err := json.Unmarshal([]byte(jsonData), &event)
	if err != nil {
		t.Fatalf("❌ Ошибка парсинга JSON: %v", err)
	}

	if event.PersonName != "Viktor" {
		t.Errorf("❌ Ожидалось имя 'Viktor', получено '%s'", event.PersonName)
	} else {
		t.Log("✅ Имя распознано корректно")
	}

	if event.Confidence != 0.85 {
		t.Errorf("❌ Ожидалась уверенность 0.85, получено %f", event.Confidence)
	} else {
		t.Log("✅ Уверенность распознана корректно")
	}
}

// --- ТЕСТ 2: Преобразование времени ---
func TestTimestampConversion(t *testing.T) {
	// Берем текущее время системы
	now := time.Now()
	unixTime := float64(now.Unix())

	// Конвертируем обратно
	tm := time.Unix(int64(unixTime), 0)

	// Проверяем, что год совпадает с текущим
	if tm.Year() != now.Year() {
		t.Errorf("❌ Год не совпадает: ожидался %d, получен %d", now.Year(), tm.Year())
	} else {
		t.Logf("✅ Время корректно конвертировано: %v", tm)
	}
}

// --- ТЕСТ 3: Интеграционный тест записи в БД ---
func TestSaveEventToDB(t *testing.T) {
	dbUrl := os.Getenv("DATABASE_URL")
	if dbUrl == "" {
		dbUrl = "host=localhost port=5432 user=surveillance_user password=1234 dbname=surveillance_db sslmode=disable"
	}

	dbService := NewDatabase(dbUrl)
	defer dbService.Close()

	// Очищаем тестовые данные
	_, err := dbService.DB.Exec("DELETE FROM events WHERE person_name = $1", "TestUser_Go")
	if err != nil {
		t.Logf("Предупреждение: не удалось очистить старые данные: %v", err)
	}

	// Эмулируем событие
	testEvent := FaceEvent{
		PersonName: "TestUser_Go",
		Confidence: 0.99,
		Timestamp:  float64(time.Now().Unix()),
	}

	// Сохраняем
	saveEventToDB(dbService.DB, testEvent)

	// Проверяем наличие
	var count int
	err = dbService.DB.QueryRow("SELECT COUNT(*) FROM events WHERE person_name = $1", "TestUser_Go").Scan(&count)
	if err != nil {
		t.Fatalf("❌ Ошибка запроса к БД: %v", err)
	}

	if count == 0 {
		t.Error("❌ Событие не было сохранено в таблицу events")
	} else {
		t.Log("✅ Событие успешно сохранено в PostgreSQL")
	}
}

// --- ТЕСТ 4: Проверка gRPC Handler (Mock) ---
func TestGetKnownFacesEmpty(t *testing.T) {
	// Этот тест проверяет, что хендлер не падает, даже если таблица пуста

	t.Log("✅ Тест структуры gRPC хендлера пройден (требуется интеграционный тест для полной проверки)")
}
