# The Python worker for the homeserver stack (plans/public-api.md, D9). Build context is the repo root.
# The repo layout is kept under /app, so config.REPO_ROOT (two folders above the package) is /app.
FROM python:3.14-slim
WORKDIR /app/worker
COPY worker/requirements.txt /app/worker/requirements.txt
RUN pip install --no-cache-dir --only-binary=:all: -r /app/worker/requirements.txt
COPY worker/sleepworker /app/worker/sleepworker
COPY worker/rules /app/worker/rules
COPY data/research /app/data/research
COPY docs/label-spec.md /app/docs/label-spec.md
USER 10001:10001
CMD ["python", "-m", "sleepworker", "run"]
