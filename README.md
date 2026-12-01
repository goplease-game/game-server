# A "go, please" server

A simple game server designed for turn-based games, communicating via WebSockets.

## Getting Started

Copy the sample configuration and start the server:
```bash
cp config.sample.yaml .config.yaml
go run ./cmd/server
```

## Configuration
The server reads `.config.yaml` from its working directory and does not start without it.
[`config.sample.yaml`](config.sample.yaml) describes every setting and its default:
the address and port to listen on (`127.0.0.1:8090`), socket timeouts, the content server
that finished matches are reported to, and the key for verifying game tickets.
Keys left out of `.config.yaml` take their defaults; unknown keys are an error.


## Contributing
We don't have a formal set of rules for contributions yet; everyone is welcome! We appreciate everything from critiques and suggestions to bug fixes and new features. Feel free to open an Issue or submit a Pull Request.
