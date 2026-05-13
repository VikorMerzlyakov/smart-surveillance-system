FROM python:3.9-slim

WORKDIR /app

# Устанавливаем системные зависимости для OpenCV, face_recognition и компиляции
# libgl1 заменяет libgl1-mesa-glx
# libglib2.0-0 нужен для некоторых библиотек
RUN apt-get update && apt-get install -y \
    cmake \
    build-essential \
    libsm6 \
    libxext6 \
    libxrender-dev \
    libgl1 \
    libglib2.0-0 \
    && rm -rf /var/lib/apt/lists/*

# Копируем требования и устанавливаем их
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

# Устанавливаем grpcio-tools отдельно, если его нет в requirements, 
# или добавь его в requirements.txt
RUN pip install grpcio-tools protobuf

# Копируем весь код сервиса
COPY . .

# Копируем proto файлы из корня проекта (предполагаем, что docker-compose запускается из корня)
# Важно: контекст сборки в docker-compose должен быть настроен правильно, 
# либо мы копируем proto вручную. 
# Для простоты, давай скопируем папку proto из корня в контейнер
COPY ../proto ./proto_base

# Генерируем Python-код из proto файлов внутри контейнера
RUN mkdir -p /app/proto
RUN python -m grpc_tools.protoc -I./proto_base --python_out=/app/proto --grpc_python_out=/app/proto ./proto_base/db.proto
RUN touch /app/proto/__init__.py

# Открываем порт для Flask админки (если нужно)
EXPOSE 5000

# Запуск основного скрипта
CMD ["python", "main.py"]