package main

import (
	"database/sql"
	"log"

	_ "github.com/lib/pq"
)

type Database struct {
	DB *sql.DB
}

func NewDatabase(dbUrl string) *Database {
	db, err := sql.Open("postgres", dbUrl)
	if err != nil {
		log.Fatalf("Ошибка подключения к БД: %v", err)
	}

	if err = db.Ping(); err != nil {
		log.Fatalf("Ошибка пинга БД: %v", err)
	}

	log.Println("Подключение к PostgreSQL успешно.")
	
	d := &Database{DB: db}
	d.createTables()
	return d
}

func (d *Database) createTables() {
	createUsersTable := `
	CREATE TABLE IF NOT EXISTS users (
		id SERIAL PRIMARY KEY,
		username VARCHAR(50) UNIQUE NOT NULL,
		password_hash VARCHAR(255) NOT NULL,
		role VARCHAR(20) DEFAULT 'user'
	);`

	createKnownFacesTable := `
	CREATE TABLE IF NOT EXISTS known_faces (
		name VARCHAR(100) PRIMARY KEY,
		encoding BYTEA NOT NULL
	);`

	createEventsTable := `
	CREATE TABLE IF NOT EXISTS events (
		id SERIAL PRIMARY KEY,
		person_name VARCHAR(100),
		confidence FLOAT,
		timestamp TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		image_path TEXT
	);`

	tables := []string{createUsersTable, createKnownFacesTable, createEventsTable}
	for _, table := range tables {
		_, err := d.DB.Exec(table)
		if err != nil {
			log.Printf("Ошибка создания таблицы: %v", err)
		}
	}
	log.Println("Таблицы проверены/созданы.")
}

func (d *Database) Close() {
	if d.DB != nil {
		d.DB.Close()
	}
}