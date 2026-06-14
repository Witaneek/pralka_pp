# syntax=docker/dockerfile:1

# ---------------------------------------------------------------------------
# Etap 1: kompilacja (build)
# Statyczne binaria (CGO_ENABLED=0) — dzięki temu obraz wynikowy może być mały.
# Pliki interfejsu graficznego są wkompilowane w binarkę (go:embed), więc obraz
# nie potrzebuje żadnych dodatkowych zasobów.
# ---------------------------------------------------------------------------
FROM golang:1.25-alpine AS build

WORKDIR /src

# Najpierw zależności (lepsze wykorzystanie cache warstw Dockera).
COPY go.mod go.sum ./
RUN go mod download

# Reszta źródeł.
COPY . .

# Kompilacja serwera i klienta.
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/client ./cmd/client

# ---------------------------------------------------------------------------
# Etap 2: obraz wynikowy (runtime)
# Lekki Alpine z bazą stref czasowych (poprawne godziny rezerwacji) oraz
# użytkownikiem bez uprawnień roota.
# ---------------------------------------------------------------------------
FROM alpine:3.20

RUN apk add --no-cache tzdata && \
    addgroup -S app && adduser -S app -G app && \
    mkdir -p /data && chown app:app /data

ENV TZ=Europe/Warsaw

# Oba programy trafiają do PATH — domyślnie uruchamiany jest serwer, ale ten
# sam obraz pozwala uruchomić też klienta: `docker run <obraz> client ...`.
COPY --from=build /out/server /usr/local/bin/server
COPY --from=build /out/client /usr/local/bin/client

WORKDIR /data
VOLUME ["/data"]
USER app

# 8080 — Web GUI (HTTP), 9000 — protokół TCP.
EXPOSE 8080 9000

# Stan zapisywany jest do /data/pralka_state.json (domyślna ścieżka względna w
# katalogu roboczym /data, podłączonym jako wolumen).
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -q -O - http://localhost:8080/ >/dev/null 2>&1 || exit 1

CMD ["server"]
