import grpc
from concurrent import futures
import face_recognition
import cv2
import numpy as np
import logging

# Импорты для gRPC-сервисов
import face_recognition_pb2
import face_recognition_pb2_grpc 
import sys
import os

project_root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))  # C:\dev\smart-surveillance
sys.path.insert(0, project_root)

from proto.db import database_service_pb2
from proto.db import database_service_pb2_grpc

# Настройка логирования
logging.basicConfig(level=logging.INFO, format='%(asctime)s - %(levelname)s - %(message)s')

# Определение класса gRPC-сервиса
class FaceRecognitionService(face_recognition_pb2_grpc.FaceRecognitionServicer):  

    def __init__(self):
        # Храним эмбеддинги и имена известных лиц
        self.known_encodings = []  
        self.known_names = []
        # Загружаем известные лица из базы при запуске
        self.refresh_known_faces()

    def refresh_known_faces(self):
        """
        Загружает известные лица из базы данных через gRPC.
        """
        # Подключаемся к Go-серверу базы данных
        with grpc.insecure_channel('localhost:50053') as channel:  
            stub = database_service_pb2_grpc.DatabaseServiceStub(channel)
            try:
                # Вызываем метод GetKnownEncodings
                response = stub.GetKnownEncodings(database_service_pb2.GetKnownEncodingsRequest())

                # Очищаем старые данные
                self.known_encodings = []
                self.known_names = []

                # Проходим по каждому лицу из базы
                for enc_data in response.encodings:
                    
                    encoding_bytes = enc_data.encoding
                    # Преобразуем байты обратно в массив NumPy (dtype должен совпадать с тем, что в базе)
                    encoding_np = np.frombuffer(encoding_bytes, dtype=np.float64)  # <-- dtype зависит от сохранения
                    self.known_encodings.append(encoding_np)
                    self.known_names.append(enc_data.name)

                logging.info(f"Loaded {len(self.known_names)} known faces from DB.")

            except grpc.RpcError as e:
                logging.error(f"gRPC error loading encodings: {e}")

    def RecognizeFace(self, request, context):
        """
        Метод распознавания лица, вызывается через gRPC.
        request - объект, содержащий изображение лица (bytes)
        context - контекст вызова
        """
        # Получаем байты изображения лица из запроса
        face_image_data = request.face_image  

        # Преобразуем байты в массив NumPy
        nparr = np.frombuffer(face_image_data, np.uint8) 

        # Декодируем байты в изображение OpenCV
        face_image = cv2.imdecode(nparr, cv2.IMREAD_COLOR)

        # face_recognition требует RGB, а OpenCV по умолчанию BGR
        rgb_face_image = cv2.cvtColor(face_image, cv2.COLOR_BGR2RGB)  

        # Извлекаем эмбеддинги лиц из изображения (обычно одно лицо на кадр)
        face_encodings = face_recognition.face_encodings(rgb_face_image)

        # Проверяем, были ли найдены лица
        if face_encodings:
            # Берем эмбеддинг первого (или единственного) лица
            face_encoding = face_encodings[0]

            # Сравниваем с известными лицами
            matches = face_recognition.compare_faces(self.known_encodings, face_encoding, tolerance=0.6)
            face_distances = face_recognition.face_distance(self.known_encodings, face_encoding)

            # Проверяем, есть ли совпадения
            if True in matches:
                # Находим индекс самого близкого совпадения
                best_match_idx = np.argmin(face_distances)
                name = self.known_names[best_match_idx]
                # Вычисляем уверенность как 1 - расстояние
                confidence = float(1 - face_distances[best_match_idx])
                # Возвращаем результат (узнанное имя и уверенность)
                return face_recognition_pb2.RecognitionResponse(person_name=name, confidence=confidence)

        # Если лицо не найдено в базе, возвращаем "Unknown"
        return face_recognition_pb2.RecognitionResponse(person_name="Unknown", confidence=0.0)

# Запуск gRPC-сервера
if __name__ == "__main__":
    # Создаем сервер с пулом потоков
    server = grpc.server(futures.ThreadPoolExecutor(max_workers=10))  

    # Регистрируем наш сервис в сервере
    face_recognition_pb2_grpc.add_FaceRecognitionServicer_to_server(FaceRecognitionService(), server)  

    # Назначаем порт для прослушивания
    server.add_insecure_port("[::]:50052")

    # Запускаем сервер
    server.start()
    logging.info("Face Recognition Service listening on port 50052")
    # Ждем завершения 
    server.wait_for_termination()