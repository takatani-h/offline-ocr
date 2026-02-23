#!/bin/bash
set -e
mkdir -p build
GOOS=windows GOARCH=amd64 go build -o build/offline-ocr.exe .
echo "Built build/offline-ocr.exe"
