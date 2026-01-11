from ultralytics import YOLO
import cv2
import sys
import os
import logging

# Настройка логирования
logging.basicConfig(level=logging.INFO, format='%(asctime)s - %(levelname)s - %(message)s')

def safe_capture_and_detect():
    """
    Безопасно захватывает кадр с камеры и запускает детекцию.
    Возвращает True, если успешно, False в случае ошибки.
    """
    model_path = "yolov5s.pt"  
    output_path = sys.argv[1] if len(sys.argv) > 1 else "recording/latest.jpg"

    # Захват кадра с камеры (с повторными попытками)
    cap = cv2.VideoCapture(0)
    if not cap.isOpened():
        print("Ошибка: не удалось открыть веб-камеру", file=sys.stderr)
        return False

    # Попробуем 3 раза получить кадр
    frame = None
    for attempt in range(3):
        ret, frame = cap.read()
        if ret:
            logging.info(f"Кадр получен с попытки {attempt + 1}")
            break
        else:
            logging.warning(f"Попытка {attempt + 1}: не удалось получить кадр")
    else:
        print("Ошибка: не удалось получить кадр с камеры", file=sys.stderr)
        cap.release()
        return False

    cap.release()

    # Загрузка модели (с кэшированием)
    try:
        model = YOLO(model_path)
    except Exception as e:
        print(f"Ошибка загрузки модели: {e}", file=sys.stderr)
        return False

    # Детекция
    try:
        results = model(frame)
    except Exception as e:
        print(f"Ошибка во время детекции: {e}", file=sys.stderr)
        return False

    # Обработка результатов
    person_count = 0
    for r in results:
        for box in r.boxes:
            # class_id 0 = человек
            if int(box.cls[0]) == 0 and box.conf[0] > 0.5:
                x1, y1, x2, y2 = map(int, box.xyxy[0])
                confidence = box.conf[0]

                # Рисуем рамку
                cv2.rectangle(frame, (x1, y1), (x2, y2), (0, 255, 0), 2)
                cv2.putText(frame, f"Person {confidence:.2f}", (x1, y1 - 10), cv2.FONT_HERSHEY_SIMPLEX, 0.6, (0, 255, 0), 2)

                person_count += 1
                print(f"Обнаружен человек с уверенностью: {confidence:.2f}", file=sys.stderr)

    # Создаём папку, если её нет
    os.makedirs(os.path.dirname(output_path), exist_ok=True)

    # Сохраняем изображение
    try:
        cv2.imwrite(output_path, frame)
    except Exception as e:
        print(f"Ошибка сохранения изображения: {e}", file=sys.stderr)
        return False

    print(f"OK: обнаружено {person_count} человек(а)", file=sys.stderr)
    return True

if __name__ == "__main__":
    # Обернём вызов в try-except на случай фатальных ошибок импорта или выполнения
    try:
        success = safe_capture_and_detect()
        if not success:
            # Важно: если скрипт не смог выполнить задачу, он всё равно завершается с кодом 0
            # Это позволяет Go-серверу не считать это фатальной ошибкой
            # Go-сервер сам проверит, был ли файл создан/обновлён
            pass # sys.exit(1) - не делаем, чтобы не падал сервер
    except KeyboardInterrupt:
        print("\nСкрипт прерван пользователем.", file=sys.stderr)
        sys.exit(0)
    except Exception as e:
        print(f"Неожиданная ошибка в скрипте: {e}", file=sys.stderr)
