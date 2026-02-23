import io
import json

import fitz
import pytesseract
from flask import Flask, jsonify, request, send_from_directory
from PIL import Image

app = Flask(__name__, static_folder="static")


@app.route("/")
def index():
    return send_from_directory("static", "index.html")


@app.route("/ocr", methods=["POST"])
def ocr():
    file = request.files.get("file")
    if not file:
        return jsonify({"results": [], "error": "No file provided"}), 400

    regions_json = request.form.get("regions", "[]")
    page_num = int(request.form.get("page", "0"))

    try:
        regions = json.loads(regions_json)
    except json.JSONDecodeError:
        return jsonify({"results": [], "error": "Invalid regions JSON"}), 400

    try:
        img = _load_image(file, page_num, dpi=300)
    except Exception as e:
        return jsonify({"results": [], "error": str(e)}), 400

    if not regions:
        regions = [{"x": 0, "y": 0, "w": img.width, "h": img.height}]

    try:
        results = []
        for region in regions:
            x, y, w, h = int(region["x"]), int(region["y"]), int(region["w"]), int(region["h"])
            cropped = img.crop((x, y, x + w, y + h))
            cropped = _pad_for_ocr(cropped)
            text = pytesseract.image_to_string(
                cropped, lang="eng", config="--psm 7"
            ).strip()
            results.append({"region": region, "text": text})
    except Exception as e:
        return jsonify({"results": [], "error": str(e)}), 500

    return jsonify({"results": results, "error": None})


@app.route("/preview", methods=["POST"])
def preview():
    file = request.files.get("file")
    if not file:
        return "No file provided", 400

    page_num = int(request.form.get("page", "0"))

    try:
        img = _load_image(file, page_num, dpi=150)
    except Exception as e:
        return str(e), 400

    buf = io.BytesIO()
    img.save(buf, format="JPEG", quality=85)
    buf.seek(0)
    return buf.getvalue(), 200, {"Content-Type": "image/jpeg"}


@app.route("/pdf-info", methods=["POST"])
def pdf_info():
    file = request.files.get("file")
    if not file:
        return jsonify({"error": "No file provided"}), 400

    try:
        data = file.read()
        doc = fitz.open(stream=data, filetype="pdf")
        pages = len(doc)
        doc.close()
        return jsonify({"pages": pages})
    except Exception as e:
        return jsonify({"error": str(e)}), 400


def _pad_for_ocr(img, pad=40, bg=255):
    """Add white padding around a cropped region so tesseract can detect text."""
    padded = Image.new("RGB", (img.width + pad * 2, img.height + pad * 2), (bg, bg, bg))
    padded.paste(img, (pad, pad))
    return padded


def _load_image(file, page_num=0, dpi=300):
    data = file.read()
    filename = file.filename or ""

    if filename.lower().endswith(".pdf"):
        doc = fitz.open(stream=data, filetype="pdf")
        if page_num >= len(doc):
            doc.close()
            raise ValueError(f"Page {page_num} out of range (total: {len(doc)})")
        page = doc[page_num]
        scale = dpi / 72
        pix = page.get_pixmap(matrix=fitz.Matrix(scale, scale))
        img = Image.frombytes("RGB", (pix.width, pix.height), pix.samples)
        doc.close()
        return img

    return Image.open(io.BytesIO(data)).convert("RGB")


if __name__ == "__main__":
    app.run(host="127.0.0.1", port=5000, debug=True)
