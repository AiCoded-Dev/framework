module signup

go 1.26.0

require (
	aicoded.dev/framework v0.0.0-00010101000000-000000000000
	example.com/plain v0.1.0
)

require (
	connectrpc.com/connect v1.21.0 // indirect
	filippo.io/edwards25519 v1.2.0 // indirect
	github.com/coder/websocket v1.8.15 // indirect
	github.com/go-sql-driver/mysql v1.10.1 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)

replace (
	aicoded.dev/framework => ../../..
	example.com/plain => ./third/plain
)
