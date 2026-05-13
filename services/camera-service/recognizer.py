import os
import cv2
import face_recognition
import numpy as np
import grpc
import logging

# Импорт Proto
import sys
sys.path.append(os.path.dirname(os.path.abspath(__file__)))
try:
    from proto import db_pb2
    from proto import db_pb2_grpc
except ImportError:
    pass # Обработаем в main, если нужно

logger = logging.getLogger(__name__)

class FaceRecognizer:
    def __init__(self, db_addr='localhost:50053'):
        self.db_addr = db_addr
        self.known_encodings = []
        self.known_names = []
        self.load_known_faces()

    def load_known_faces(self):
        """Загружает лица из DB Service через gRPC."""
        logger.info(f"Загрузка известных лиц из {self.db_addr}...")
        try:
            with grpc.insecure_channel(self.db_addr) as channel:
                stub = db_pb2_grpc.DatabaseServiceStub(channel)
                responses = stub.GetKnownFaces(db_pb2.GetKnownFacesRequest())
                
                self.known_encodings = []
                self.known_names = []

                for face in responses:
                    encoding = np.frombuffer(face.encoding, dtype=np.float64)
                    self.known_encodings.append(encoding)
                    self.known_names.append(face.name)
                
                logger.info(f"Успешно загружено {len(self.known_names)} лиц.")
        except Exception as e:
            logger.error(f"Ошибка загрузки лиц: {e}")

    def recognize(self, frame):
        if not self.known_encodings:
            return [] 
            
        rgb_frame = cv2.cvtColor(frame, cv2.COLOR_BGR2RGB)
        # Используем hog для скорости и стабильности
        locations = face_recognition.face_locations(rgb_frame, model="hog")
        
        if not locations:
            return []

        encodings = face_recognition.face_encodings(rgb_frame, locations)

        results = []
        for (top, right, bottom, left), face_encoding in zip(locations, encodings):
            matches = face_recognition.compare_faces(self.known_encodings, face_encoding, tolerance=0.6)
            name = "Unknown"
            confidence = 0.0

            if True in matches:
                first_match_idx = matches.index(True)
                name = self.known_names[first_match_idx]
                distance = face_recognition.face_distance([self.known_encodings[first_match_idx]], face_encoding)
                confidence = float(1 - distance[0])

            results.append({
                "name": name,
                "confidence": confidence,
                "box": (left, top, right, bottom)
            })
        
        del rgb_frame
        return results
    
    def process_uploaded_image(self, file_content):
        """Обрабатывает загруженное фото и возвращает encoding."""
        nparr = np.frombuffer(file_content, np.uint8)
        image = cv2.imdecode(nparr, cv2.IMREAD_COLOR)
        if image is None:
            return None
        
        rgb_image = cv2.cvtColor(image, cv2.COLOR_BGR2RGB)
        encodings = face_recognition.face_encodings(rgb_image)
        
        if len(encodings) == 0:
            return None
            
        return encodings[0].tobytes()