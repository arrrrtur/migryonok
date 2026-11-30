# Образ backend: API + бот + планировщик в одном статическом бинарнике.
# Сборка из корня репозитория: docker build -f backend/Dockerfile backend
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migryonok ./cmd/migryonok

# distroless/static: без shell и пакетов, только сертификаты и tzdata — для time.LoadLocation.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/migryonok /migryonok
ENV TZ=UTC HTTP_ADDR=:8080
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/migryonok"]
