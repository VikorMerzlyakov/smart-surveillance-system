import face_recognition
import grpc
import sys
import os

project_root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))  # C:\dev\smart-surveillance
sys.path.insert(0, project_root)

from proto.db import database_service_pb2
from proto.db import database_service_pb2_grpc

def addKnownFace(imagePath, name):
    image = face_recognition.load_image_file(imagePath)
    face_encodings = face_recognition.face_encodings(image)

    if len(face_encodings) == 0:
        print("не кдалось найти лицо")
        return
    elif len(face_encodings) > 1:
        print("Найдено несколько лиц. Используем первое.")
    
    encoding = face_encodings[0]

    with grpc.insecure_channel('localhost:50053') as channel:
        stub = database_service_pb2_grpc.DatabaseServiceStub(channel)

        encoding_bytes = encoding.tobytes()

        response = stub.AddKnownFace(database_service_pb2.AddKnownFaceRequest(
            name=name,
            encoding=encoding_bytes
        ))

        if response.success:
            print(f"Лицо '{name}' успешно добавлено в базу.")
        else:
            print(f"Ошибка при добавлении лица: {response.message}")

if __name__ == "__main__":
    addKnownFace("new_people/new_face.jpg", "Пестова Дарья")