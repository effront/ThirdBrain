FROM python:3.12-slim

WORKDIR /app

RUN pip install --no-cache-dir \
    flask==3.1.* \
    sentence-transformers==3.3.* \
    gunicorn==23.*

COPY server.py .

RUN useradd -r -s /usr/sbin/nologin appuser
USER appuser

EXPOSE 8090

CMD ["gunicorn", "--bind", "0.0.0.0:8090", "--workers", "1", "--timeout", "120", "server:app"]
