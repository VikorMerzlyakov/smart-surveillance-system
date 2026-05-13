package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"time"

	"github.com/segmentio/kafka-go"
)

// Структура сообщения, которое приходит от Python-сервиса
type FaceEvent struct {
	PersonName string  `json:"person_name"`
	Confidence float64 `json:"confidence"`
	Timestamp  float64 `json:"timestamp"`
}

func StartKafkaConsumer(broker string, topic string, db *sql.DB) {
	// Настройка читателя Kafka
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:   []string{broker},
		Topic:     topic,
		Partition: 0,
		MinBytes:  10e3, // 10KB
		MaxBytes:  10e6, // 10MB
	})

	log.Printf("Kafka Consumer запущен. Ожидание сообщений из топика '%s'...", topic)

	for {
		msg, err := reader.ReadMessage(context.Background())
		if err != nil {
			log.Printf("Ошибка чтения сообщения из Kafka: %v", err)
			time.Sleep(5 * time.Second) // Пауза перед повторной попыткой
			continue
		}

		log.Printf("Получено сообщение из Kafka: %s", string(msg.Value))

		// Парсинг JSON
		var event FaceEvent
		if err := json.Unmarshal(msg.Value, &event); err != nil {
			log.Printf("Ошибка парсинга JSON: %v", err)
			continue
		}

		// Сохранение в БД
		saveEventToDB(db, event)
	}
}

func saveEventToDB(db *sql.DB, event FaceEvent) {
	// Преобразуем Unix timestamp (float) в time.Time
	tm := time.Unix(int64(event.Timestamp), 0)

	query := `INSERT INTO events (person_name, confidence, timestamp) VALUES ($1, $2, $3)`
	_, err := db.Exec(query, event.PersonName, event.Confidence, tm)
	if err != nil {
		log.Printf("Ошибка сохранения события в БД: %v", err)
	} else {
		log.Printf("Событие сохранено: %s (%.2f)", event.PersonName, event.Confidence)
	}
}
