package main

import (
	"context"
	"database/sql"

	//"encoding/base64"
	"log"
	"net"

	pb "smart-surveillance/proto/db"

	"github.com/lib/pq" // Импортируем драйвер

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

// grpc-сервер
type DatabaseService struct {
	pb.UnimplementedDatabaseServiceServer
	db *sql.DB // подключение к БД
}

// метод grpc который возвращает известные энкодинги лиц из БД
func (s *DatabaseService) GetKnownEncodings(ctx context.Context, req *pb.GetKnownEncodingsRequest) (*pb.GetKnownEncodingsResponse, error) {
	rows, err := s.db.Query("SELECT name, encoding FROM known_faces")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var encodings []*pb.EncodingData // слайс для энкодинга

	for rows.Next() {
		var name string
		var encodingBytes []byte

		err := rows.Scan(&name, &encodingBytes)
		if err != nil {
			log.Printf("Ошибка сканирования строки: %v", err)
			continue
		}

		// создаю EncodingData из proto и добавляю его в срез
		encodings = append(encodings, &pb.EncodingData{
			Name:     name,
			Encoding: encodingBytes,
		})
	}

	return &pb.GetKnownEncodingsResponse{Encodings: encodings}, nil
}

// метод для сохранения события распознавания лица в БД
func (s *DatabaseService) SaveEvent(ctx context.Context, req *pb.SaveEventRequest) (*pb.SaveEventResponse, error) {
	_, err := s.db.Exec("INSERT INTO events (person_name, image_path) VALUES ($1, $2)", req.PersonName, req.ImagePath)
	if err != nil {
		return &pb.SaveEventResponse{Success: false, Message: err.Error()}, nil
	}
	return &pb.SaveEventResponse{Success: true, Message: "Event saved"}, nil
}

// метод для добавления нового лица в БД
func (s *DatabaseService) AddKnownFace(ctx context.Context, req *pb.AddKnownFaceRequest) (*pb.AddKnownFaceResponse, error) {
	encodingBytes := req.Encoding

	result, err := s.db.Exec("INSERT INTO known_faces (name, encoding) VALUES ($1, $2)", req.Name, encodingBytes)
	if err != nil {
		if pqErr, ok := err.(*pq.Error); ok && pqErr.Code == "23505" {
			return &pb.AddKnownFaceResponse{Success: false, Message: "Person already exists"}, nil
		}
		return &pb.AddKnownFaceResponse{Success: false, Message: err.Error()}, nil
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return &pb.AddKnownFaceResponse{Success: false, Message: "No rows affected"}, nil
	}

	return &pb.AddKnownFaceResponse{Success: true, Message: "Face added"}, nil
}

func main() {
	listener, err := net.Listen("tcp", ":50053")
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	conn, err := sql.Open("postgres", "user=surveillance_user dbname=smart_surveillance sslmode=disable")
	if err != nil {
		log.Fatalf("Failed to connect to DB: %v", err)
	}
	defer conn.Close()

	// проверяем подключение
	if err := conn.Ping(); err != nil {
		log.Fatalf("Failed to ping DB: %v", err)
	}

	s := grpc.NewServer()
	dbService := &DatabaseService{db: conn}
	pb.RegisterDatabaseServiceServer(s, dbService)
	reflection.Register(s)

	log.Println("Database Service listening on port 50053")
	if err := s.Serve(listener); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}
