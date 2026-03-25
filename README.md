# 🦅 waka

**Local AI-Powered CLI Agent**

Waka is a privacy-first, offline-capable CLI agent powered by local AI models. Built with Go and powered by llama.cpp via kronk.

## Features

- 🦅 **Local-First AI** - Runs entirely offline using local LLM models
- 🔒 **Privacy-Preserving** - Your data never leaves your machine
- 💰 **Cost-Free** - No API costs or usage limits
- ⚡ **Fast & Efficient** - Native Go binary with minimal overhead
- 🛠️ **Tool Execution** - Can execute shell commands, read/write files, and more
- 👁️ **Multimodal** - Vision and audio support (with appropriate models)
- 🧠 **Reasoning Display** - Shows model's thinking process in real-time (red text)

## Installation

### Prerequisites

- Go 1.21 or higher
- 8GB+ RAM (for 7B models)
- Optional: NVIDIA GPU with CUDA for acceleration

### Build from Source

```bash
# Clone the repository
git clone https://github.com/yourorg/waka.git
cd waka

# Build
make build

# Run
./bin/waka
```

## Quick Start

```bash
# Run waka
make run

# Or directly
./bin/waka

# Run with debug logging
./bin/waka --debug
# or
./bin/waka -d
```

### Debug Logging

When running with `--debug` flag, waka creates a `waka.log` file in the current directory with detailed logs:

```bash
# Enable debug logging
./bin/waka --debug

# View logs in real-time (in another terminal)
tail -f waka.log
```

**Log levels:**
- `DEBUG` - Detailed operation information
- `INFO` - Important events (model load, etc.)
- `ERROR` - Error conditions
- `STREAM` - Streaming token data

## Usage

_Waka is currently in development. More features coming soon!_

### Planned Features

- Interactive chat mode
- Tool execution (file operations, shell commands)
- RAG (Retrieval-Augmented Generation) for codebase awareness
- Vision and audio understanding
- Grammar-constrained output (JSON mode)

## Configuration

_Waka will support configuration via:_

- Environment variables
- JSON/TOML config files
- Command-line flags

## Development

### Project Structure

```
waka/
├── cmd/waka/          # CLI entry point
├── pkg/
│   ├── cli/          # Terminal UI
│   ├── localai/      # Local AI (kronk)
│   └── core/         # Core logic
├── internal/         # Internal packages
├── Makefile
└── README.md
```

### Build Commands

```bash
make build     # Build the binary
make run       # Run the application
make test      # Run tests
make clean     # Clean build artifacts
```

## Roadmap

### Phase 1: Foundation ✅
- [x] Project structure
- [x] Basic CLI
- [x] Build system

### Phase 2: Core CLI ✅
- [x] Cobra CLI framework
- [x] Interactive mode
- [x] Basic commands

### Phase 3: Terminal UI ✅
- [x] Bubble Tea integration
- [x] Streaming responses
- [x] Rich TUI components

### Phase 4: Local AI ✅
- [x] Kronk integration
- [x] Model management
- [x] Chat with local models
- [x] Tool execution system

### Phase 5: Advanced Features (Next)
- [ ] RAG pipeline
- [ ] Vision support
- [ ] Audio support
- [ ] Grammar constraints
- [ ] Model switching

## Technology Stack

- **Language:** Go 1.21+
- **Local AI:** kronk + llama.cpp
- **Terminal UI:** Bubble Tea (planned)
- **CLI Framework:** Cobra (planned)

## License

Apache 2.0 - See [LICENSE](LICENSE) for details.

## Contributing

Contributions are welcome! Please feel free to submit a Pull Request.

## Acknowledgments

- [kronk](https://github.com/ardanlabs/kronk) by Ardan Labs
- [llama.cpp](https://github.com/ggerganov/llama.cpp) by Georgi Gerganov
- [Bubble Tea](https://github.com/charmbracelet/bubbletea) by Charmbracelet

---

**Built with ❤️ using Go and local AI**
