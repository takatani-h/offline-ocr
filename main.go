package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed static/index.html
var staticFS embed.FS

var tesseractPath string

func main() {
	tesseractPath = findTesseract()
	if tesseractPath == "" {
		log.Println("WARNING: tesseract not found. OCR will not work.")
		log.Println("Install Tesseract OCR: https://github.com/tesseract-ocr/tesseract")
	} else {
		log.Printf("Using tesseract: %s", tesseractPath)
	}

	http.HandleFunc("/", handleIndex)
	http.HandleFunc("/ocr", handleOCR)

	addr := "127.0.0.1:5000"
	log.Printf("Starting server at http://%s", addr)

	// Auto-open browser
	go openBrowser("http://" + addr)

	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatal(err)
	}
}

func findTesseract() string {
	// Try PATH first
	p, err := exec.LookPath("tesseract")
	if err == nil {
		return p
	}

	// Windows known paths
	if runtime.GOOS == "windows" {
		candidates := []string{
			filepath.Join(os.Getenv("ProgramFiles"), "Tesseract-OCR", "tesseract.exe"),
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "Tesseract-OCR", "tesseract.exe"),
			`C:\Program Files\Tesseract-OCR\tesseract.exe`,
			`C:\Program Files (x86)\Tesseract-OCR\tesseract.exe`,
		}
		for _, c := range candidates {
			if _, err := os.Stat(c); err == nil {
				return c
			}
		}
	}

	return ""
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func handleIndex(w http.ResponseWriter, r *http.Request) {
	data, err := staticFS.ReadFile("static/index.html")
	if err != nil {
		http.Error(w, "internal error", 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(data)
}

type Region struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

type OCRResult struct {
	Region Region `json:"region"`
	Text   string `json:"text"`
}

type OCRResponse struct {
	Results []OCRResult `json:"results"`
	Error   *string     `json:"error"`
}

func jsonError(w http.ResponseWriter, msg string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	errMsg := msg
	resp := OCRResponse{Results: []OCRResult{}, Error: &errMsg}
	json.NewEncoder(w).Encode(resp)
}

func handleOCR(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, "Method not allowed", 405)
		return
	}

	if tesseractPath == "" {
		jsonError(w, "Tesseract not found. Please install Tesseract OCR.", 500)
		return
	}

	// Parse multipart form (max 32MB)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		jsonError(w, "Failed to parse form: "+err.Error(), 400)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		jsonError(w, "No file provided", 400)
		return
	}
	defer file.Close()

	regionsJSON := r.FormValue("regions")
	if regionsJSON == "" {
		regionsJSON = "[]"
	}

	var regions []Region
	if err := json.Unmarshal([]byte(regionsJSON), &regions); err != nil {
		jsonError(w, "Invalid regions JSON", 400)
		return
	}

	// Decode image
	img, err := decodeImage(file, header.Filename)
	if err != nil {
		jsonError(w, "Failed to decode image: "+err.Error(), 400)
		return
	}

	bounds := img.Bounds()
	if len(regions) == 0 {
		regions = []Region{{X: 0, Y: 0, W: bounds.Dx(), H: bounds.Dy()}}
	}

	results := make([]OCRResult, 0, len(regions))
	for _, reg := range regions {
		cropped := cropImage(img, reg)
		padded := padForOCR(cropped, 40)

		text, err := runTesseract(padded)
		if err != nil {
			jsonError(w, "Tesseract error: "+err.Error(), 500)
			return
		}

		results = append(results, OCRResult{Region: reg, Text: text})
	}

	w.Header().Set("Content-Type", "application/json")
	resp := OCRResponse{Results: results, Error: nil}
	json.NewEncoder(w).Encode(resp)
}

func decodeImage(r io.Reader, filename string) (image.Image, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".jpg", ".jpeg":
		return jpeg.Decode(r)
	case ".png":
		return png.Decode(r)
	default:
		// Try generic decode
		img, _, err := image.Decode(r)
		return img, err
	}
}

func cropImage(img image.Image, reg Region) image.Image {
	rect := image.Rect(reg.X, reg.Y, reg.X+reg.W, reg.Y+reg.H)
	// Intersect with image bounds
	rect = rect.Intersect(img.Bounds())

	cropped := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	draw.Draw(cropped, cropped.Bounds(), img, rect.Min, draw.Src)
	return cropped
}

func padForOCR(img image.Image, pad int) image.Image {
	bounds := img.Bounds()
	w := bounds.Dx() + pad*2
	h := bounds.Dy() + pad*2

	padded := image.NewRGBA(image.Rect(0, 0, w, h))
	// Fill with white
	draw.Draw(padded, padded.Bounds(), &image.Uniform{color.White}, image.Point{}, draw.Src)
	// Paste original
	draw.Draw(padded, image.Rect(pad, pad, pad+bounds.Dx(), pad+bounds.Dy()), img, bounds.Min, draw.Src)
	return padded
}

func runTesseract(img image.Image) (string, error) {
	// Write image to temp file
	tmpFile, err := os.CreateTemp("", "ocr-*.png")
	if err != nil {
		return "", fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if err := png.Encode(tmpFile, img); err != nil {
		tmpFile.Close()
		return "", fmt.Errorf("failed to encode image: %w", err)
	}
	tmpFile.Close()

	cmd := exec.Command(tesseractPath, tmpPath, "stdout", "--psm", "7")
	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("tesseract failed: %s", string(exitErr.Stderr))
		}
		return "", fmt.Errorf("tesseract failed: %w", err)
	}

	return strings.TrimSpace(string(out)), nil
}
