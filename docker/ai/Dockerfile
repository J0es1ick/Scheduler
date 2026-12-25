FROM python:3.12-slim
WORKDIR /app
COPY ai/requirements.txt ./ai/
RUN pip install --no-cache-dir -r ai/requirements.txt && mkdir -p /run/scheduler-ai && chown 65532:65532 /run/scheduler-ai
COPY ai/__init__.py ai/server.py ai/schema.py ai/runtime.py ./ai/
COPY ai/model ./ai/model
COPY ai/dialogue ./ai/dialogue
USER 65532:65532
ENV PYTHONDONTWRITEBYTECODE=1 OPENBLAS_NUM_THREADS=1 OMP_NUM_THREADS=1
ENTRYPOINT ["python", "-m", "ai.server"]
