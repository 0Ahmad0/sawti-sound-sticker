FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -o /bot .

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ffmpeg ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=build /bot /bot
# mount a volume at /data so a redeploy does not log the bot out (Railway rejects the VOLUME keyword)
ENV DB=/data/bot.db
CMD ["/bot"]
