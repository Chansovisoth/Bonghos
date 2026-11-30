module github.com/Chansovisoth/Bonghos

go 1.27.4

replace golang.org/x/crypto => ./third_party/crypto

replace golang.org/x/sys => ./third_party/sys

replace golang.org/x/term => ./third_party/term

replace rsc.io/qr => ./third_party/qr

require (
	github.com/creack/pty v1.1.24
	github.com/gorilla/websocket v1.5.1
	github.com/klauspost/compress v1.20.2
	github.com/mattn/go-sqlite3 v1.14.22
	golang.org/x/crypto v0.35.0
	golang.org/x/image v0.48.0
	golang.org/x/sys v0.50.0
	golang.org/x/term v0.29.0
	rsc.io/qr v0.0.0-00010101000000-000000000000
)

require golang.org/x/net v0.36.0 // indirect
