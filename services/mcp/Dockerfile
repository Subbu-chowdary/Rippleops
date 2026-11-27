FROM python:3.12-slim
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY rippleops_mcp ./rippleops_mcp
ENV PYTHONUNBUFFERED=1 MCP_MODE=sse MCP_HTTP_HOST=0.0.0.0 MCP_HTTP_PORT=8086
EXPOSE 8086
CMD ["python", "-m", "rippleops_mcp"]
