FROM python:3.12-slim
ARG APP_VERSION
LABEL org.opencontainers.image.version=${APP_VERSION}
WORKDIR /service
COPY embedding-service/requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY embedding-service/server.py .
ENV EMBEDDING_HOST=0.0.0.0 HF_HOME=/models
VOLUME /models
EXPOSE 8090
HEALTHCHECK --interval=30s --start-period=180s CMD python -c "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8090/health',timeout=3)"
CMD ["python", "server.py"]
