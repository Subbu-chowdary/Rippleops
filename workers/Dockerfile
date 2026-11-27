FROM python:3.12-slim
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY . .
ENV PYTHONUNBUFFERED=1 RIPPLEOPS_LOG_FORMAT=json
CMD ["python", "-m", "rippleops_workers.ingest.pipeline"]
