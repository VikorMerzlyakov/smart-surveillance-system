import grpc
import cv2
import numpy as np
import face_recognition
import time
import logging

# --- Добавь PIL для кириллического текста ---
from PIL import Image, ImageDraw, ImageFont
import os

import face_recognition_pb2
import face_recognition_pb2_grpc
import sys

project_root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))  # C:\dev\smart-surveillance
sys.path.insert(0, project_root)

from proto.db import database_service_pb2
from proto.db import database_service_pb2_grpc

logging.basicConfig(level=logging.INFO, format='%(asctime)s - %(levelname)s - %(message)s')

def draw_text_on_cv2_image(cv2_img, text, position, font_size=20, color=(0, 255, 0)):
    """
    Рисует кириллический текст на изображении OpenCV.
    cv2_img: изображение OpenCV (numpy array)
    text: строка текста
    position: (x, y) координаты
    font_size: размер шрифта
    color: цвет в формате BGR
    """
    # Преобразуем цвет из BGR в RGB
    color_rgb = tuple(reversed(color))

    # Конвертируем изображение OpenCV в PIL
    pil_img = Image.fromarray(cv2.cvtColor(cv2_img, cv2.COLOR_BGR2RGB))

    # Создаём объект рисования
    draw = ImageDraw.Draw(pil_img)

    
    # Если не указать, использует системный шрифт по умолчанию
    try:
        font = ImageFont.truetype("arial.ttf", font_size)  # Windows
    except OSError:
        try:
            font = ImageFont.truetype("DejaVuSans.ttf", font_size)  # Linux
        except OSError:
            font = ImageFont.load_default()  # Запасной вариант

    # Рисуем текст
    draw.text(position, text, fill=color_rgb, font=font)

    # Конвертируем обратно в OpenCV
    cv2_img[:] = cv2.cvtColor(np.array(pil_img), cv2.COLOR_RGB2BGR)

def run():
    logging.info("1. Запуск захвата кадра...")
    try:
        recognition_channel = grpc.insecure_channel("localhost:50052")
        logging.info("2. Создан канал gRPC для распознавания.")
        recognition_stub = face_recognition_pb2_grpc.FaceRecognitionStub(recognition_channel)
        logging.info("3. Создан stub для распознавания.")
    except Exception as e:
        logging.error(f"Ошибка при создании gRPC-канала для распознавания: {e}")
        return

    try:
        db_channel = grpc.insecure_channel("localhost:50053")
        logging.info("4. Создан канал gRPC для базы данных.")
        db_stub = database_service_pb2_grpc.DatabaseServiceStub(db_channel)
        logging.info("5. Создан stub для базы данных.")
    except Exception as e:
        logging.error(f"Ошибка при создании gRPC-канала для базы данных: {e}")
        return

    # захват кадра
    cap = cv2.VideoCapture(0)
    ret, frame = cap.read()
    cap.release()

    if not ret:
        print("Failed to capture frame")
        logging.error("6. Не удалось захватить кадр.")
        return

    logging.info("7. Кадр захвачен, детекция лиц...")

    # Детекция лиц
    rgb_frame = cv2.cvtColor(frame, cv2.COLOR_BGR2RGB)
    face_locations = face_recognition.face_locations(rgb_frame)

    logging.info(f"8. Найдено {len(face_locations)} лиц")

    # проход по каждому обнаруженному лицу
    for i, (top, right, bottom, left) in enumerate(face_locations):
        logging.info(f"9.{i+1} Обработка лица {i+1}...")
        # выбираем область лица
        face_image = frame[top:bottom, left:right]

        # Encode face image для отправки в grpc
        _, buffer = cv2.imencode('.jpg', face_image)
        face_image_bytes = buffer.tobytes()

        # вызов сервиса распознования
        try:
            logging.info(f"10.{i+1} Отправка лица {i+1} в face_recognition_service...")
            response = recognition_stub.RecognizeFace(face_recognition_pb2.FaceImage(face_image=face_image_bytes))
            recognized_name = response.person_name
            confidence = response.confidence

            print(f"Recognized: {recognized_name}, Confidence: {confidence:.2f}")
            logging.info(f"11.{i+1} Получен ответ: {recognized_name}, Confidence: {confidence:.2f}")

            # Рисуем рамку
            color = (0, 255, 0) if recognized_name != "Unknown" else (0, 0, 255)  # Green if known, Red if unknown
            cv2.rectangle(frame, (left, top), (right, bottom), color, 2)

            # Рисуем имя с помощью PIL
            label = f"{recognized_name} ({confidence:.2f})" if recognized_name != "Unknown" else "Unknown"
            # Позиция: над рамкой
            text_position = (left, top - 25)
            draw_text_on_cv2_image(frame, label, text_position, font_size=20, color=color)

            # если лицо распознано, то сохраняем событие
            if recognized_name != "Unknown":
                try:
                    save_response = db_stub.SaveEvent(database_service_pb2.SaveEventRequest(
                        person_name=recognized_name,
                        image_path=f"recording/frame_{int(time.time())}.jpg"
                    ))
                    if save_response.success:
                        print(f"Event saved for: {recognized_name}")
                        logging.info(f"12.{i+1} Событие для {recognized_name} сохранено в БД.")
                except grpc.RpcError as e:
                    print(f"gRPC error saving event: {e}")
                    logging.error(f"12.{i+1} gRPC error saving event: {e}")
        except grpc.RpcError as e:
            print(f"gRPC error recognizing face: {e}")
            logging.error(f"10.{i+1} gRPC error recognizing face: {e}")
        except Exception as e:
            print(f"Unexpected error recognizing face: {e}")
            logging.error(f"10.{i+1} Unexpected error recognizing face: {e}")

    # project_root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))  # C:\dev\smart-surveillance
    output_path = os.path.join(project_root, "recording", "latest.jpg")
    os.makedirs(os.path.dirname(output_path), exist_ok=True)
    success = cv2.imwrite(output_path, frame)
    if success:
        print("OK: capture and recognition completed.")
        logging.info("13. Файл latest.jpg успешно сохранён.")
    else:
        print("Error: could not write image to recording/latest.jpg")
        logging.error("13. Ошибка записи файла latest.jpg.")

if __name__ == "__main__":
    run()