package main

import (
	"context"
	"database/sql"
	"log"

	pb "db-service/proto"
)

type DatabaseServiceHandler struct {
	pb.UnimplementedDatabaseServiceServer
	DB *sql.DB
}

// AddKnownFace: Добавляет лицо в БД
func (h *DatabaseServiceHandler) AddKnownFace(ctx context.Context, req *pb.AddKnownFaceRequest) (*pb.AddKnownFaceResponse, error) {
	log.Printf("Запрос на добавление лица: %s", req.Name)

	query := `INSERT INTO known_faces (name, encoding) VALUES ($1, $2) ON CONFLICT (name) DO UPDATE SET encoding = EXCLUDED.encoding`
	_, err := h.DB.Exec(query, req.Name, req.Encoding)
	if err != nil {
		log.Printf("Ошибка добавления лица: %v", err)
		return &pb.AddKnownFaceResponse{Success: false, Message: err.Error()}, nil
	}

	return &pb.AddKnownFaceResponse{Success: true, Message: "Face added successfully"}, nil
}

// GetKnownFaces: Возвращает поток всех известных лиц (для загрузки в Python при старте)
func (h *DatabaseServiceHandler) GetKnownFaces(req *pb.GetKnownFacesRequest, stream pb.DatabaseService_GetKnownFacesServer) error {
	rows, err := h.DB.Query("SELECT name, encoding FROM known_faces")
	if err != nil {
		log.Printf("Ошибка запроса известных лиц: %v", err)
		return err
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var name string
		var encoding []byte
		if err := rows.Scan(&name, &encoding); err != nil {
			log.Printf("Ошибка сканирования строки: %v", err)
			continue
		}

		face := &pb.KnownFace{
			Name:     name,
			Encoding: encoding,
		}

		if err := stream.Send(face); err != nil {
			return err
		}
		count++
	}

	log.Printf("Отправлено %d известных лиц через gRPC Stream", count)
	return nil
}

// GetEvents: Возвращает поток последних событий (для веб-интерфейса)
func (h *DatabaseServiceHandler) GetEvents(req *pb.GetEventsRequest, stream pb.DatabaseService_GetEventsServer) error {
	// Ограничиваем количество возвращаемых записей, чтобы не перегружать поток
	limit := req.Limit
	if limit <= 0 {
		limit = 50
	}

	query := `SELECT person_name, confidence, timestamp, image_path FROM events ORDER BY timestamp DESC LIMIT $1`
	rows, err := h.DB.Query(query, limit)
	if err != nil {
		log.Printf("Ошибка запроса событий: %v", err)
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var personName sql.NullString
		var confidence sql.NullFloat64
		var timestamp string // Или time.Time, но для простоты строка
		var imagePath sql.NullString

		if err := rows.Scan(&personName, &confidence, &timestamp, &imagePath); err != nil {
			log.Printf("Ошибка сканирования события: %v", err)
			continue
		}

		event := &pb.Event{
			PersonName: personName.String,
			Confidence: float32(confidence.Float64),
			Timestamp:  timestamp,
			ImagePath:  imagePath.String,
		}

		if err := stream.Send(event); err != nil {
			return err
		}
	}

	return nil
}
