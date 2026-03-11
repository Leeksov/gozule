#!/bin/bash
set -e

# Check if Go is installed
if ! command -v go &> /dev/null; then
    echo "[!] Go is not installed!"
    echo "[*] To install Go, run: ./install-go.sh"
    echo "[*] Or install manually from: https://go.dev/dl/"
    exit 1
fi

echo "[*] Using Go: $(go version)"
echo "[*] Updating dependencies..."
go mod tidy

# Create bin directory if it doesn't exist
mkdir -p bin

# Clean up bin directory - remove old cyan directory if it exists
if [ -d bin/cyan ]; then
    echo "[*] Removing old bin/cyan directory..."
    rm -rf bin/cyan
fi

# Move old executables from root to bin/ if they exist (only if they are files, not directories)
if [ -f cyan ] && [ ! -d cyan ]; then
    echo "[*] Moving old cyan executable to bin/"
    mv cyan bin/ 2>/dev/null || true
fi
if [ -f cgen ] && [ ! -d cgen ]; then
    echo "[*] Moving old cgen executable to bin/"
    mv cgen bin/ 2>/dev/null || true
fi

echo "[*] Building cyan..."
go build -o bin/cyan ./cmd/cyan

echo "[*] Building cgen..."
go build -o bin/cgen ./cmd/cgen

echo "[*] Build complete!"
ls -lh bin/cyan bin/cgen 2>/dev/null || echo "Executables created in bin/: cyan, cgen"
