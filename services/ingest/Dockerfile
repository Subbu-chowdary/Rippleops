FROM python:3.12-slim
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY rippleops_ingest ./rippleops_ingest
ENV PYTHONUNBUFFERED=1 RIPPLEOPS_LOG_FORMAT=json INGEST_MODE=serve
EXPOSE 8084
CMD ["python", "-m", "rippleops_ingest.app"]
