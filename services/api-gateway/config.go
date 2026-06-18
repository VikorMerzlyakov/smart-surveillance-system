package main

import "time"

const (
	SessionCookieName = "session_id"
	ValidSessionID    = "super-secret-admin-session-2026"
	RequestTimeout    = 10 * time.Second
	MaxUploadSize     = 10 << 20 // 10 MB
	DefaultGrpcAddr   = "localhost:50053"
	DefaultCameraAddr = "http://localhost:5000"
	ServerPort        = ":8080"
)