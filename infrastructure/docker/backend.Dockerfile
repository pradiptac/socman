# One image holds api, worker and migrate. Choose with the command.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# The release that the software says it is. `migrate manifest` and the platform screens show it.
ARG RELEASE=development
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X github.com/pradiptac/socman/backend/internal/installation.Release=$RELEASE" -o /out/ ./cmd/...

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /usr/local/bin/
EXPOSE 8080 9090
CMD ["api"]
