"""Embedded local OCR converter. One JSON response per page and one final status per file."""
import gc
import hashlib
import io
import json
import os
import sys
from functools import cache
from pathlib import Path

import pypdfium2 as pdf
from markitdown import MarkItDown


MIN_LINES = 3


@cache
def load_model():
    from transformers import AutoProcessor, AutoModelForImageTextToText
    import torch

    folder = Path(os.environ["KOMDIT_PADDLE_MODEL"]).resolve(strict=True)
    processor = AutoProcessor.from_pretrained(folder, local_files_only=True)
    total = torch.cuda.get_device_properties(0).total_memory
    torch.cuda.set_per_process_memory_fraction(min(0.72, 5 * 2**30 / total))
    model = AutoModelForImageTextToText.from_pretrained(
        folder, dtype=torch.bfloat16, local_files_only=True, use_safetensors=True
    ).to("cuda").eval()
    return processor, model


def read_image(image):
    import torch

    # Avoid the quadratic fallback for large GQA inputs on Windows.
    limits = (2_100_000, 1_003_520) if sys.platform == "win32" else (4_200_000, 2_100_000, 1_003_520)
    for limit in limits:
        try:
            return recognize(image, limit)
        except torch.cuda.OutOfMemoryError:
            if limit == 1_003_520:
                raise
        gc.collect()
        torch.cuda.empty_cache()
        print('{"retry":true}', file=sys.__stdout__, flush=True)


def recognize(image, limit):
    import torch

    processor, model = load_model()
    processor.image_processor.size["longest_edge"] = limit
    chat = [{"role": "user", "content": [
        {"type": "image", "image": image},
        {"type": "text", "text": "OCR:"},
    ]}]
    x = processor.apply_chat_template(
        chat, tokenize=True, add_generation_prompt=True,
        return_dict=True, return_tensors="pt"
    ).to("cuda")
    x.pop("token_type_ids", None)
    x["pixel_values"] = x["pixel_values"].to(torch.bfloat16)
    with torch.inference_mode():
        y = model.generate(**x, do_sample=False, use_cache=True, max_time=105,
                           max_new_tokens=4100, no_repeat_ngram_size=24)
    ids = y[0, x["input_ids"].shape[1]:]
    if len(ids) >= 4100 or ids[-1].item() != model.generation_config.eos_token_id:
        raise ValueError("OCR output truncated")
    return processor.decode(ids, skip_special_tokens=True).strip()


def page_text(doc, index, converter):
    stream = io.BytesIO()
    with pdf.PdfDocument.new() as single:
        single.import_pages(doc, [index])
        single.save(stream)
    stream.seek(0)
    text = converter.convert_stream(stream, file_extension=".pdf").text_content.strip()
    if text:
        return "MarkItDown", text
    page = doc[index]
    try:
        scale = min(200 / 72, 3200 / max(page.get_size()))
        image = page.render(scale=scale).to_pil().convert("RGB")
    finally:
        page.close()
    if image.convert("L").getextrema() == (255, 255):
        return "", ""
    return "PaddleOCR-VL-1.5", read_image(image)


@cache
def detector():
    import cv2
    import onnxruntime as ort

    path = Path(os.environ["KOMDIT_PADDLE_MODEL"]) / "PP-OCRv5_mobile_det.onnx"
    expected = "a431985659dc921974177a95adcfbb90fd9e51989a5e04d70d0b75f597b6e61d"
    data = path.read_bytes()
    if hashlib.sha256(data).hexdigest() != expected:
        raise ValueError("unexpected detector weights")
    opts = ort.SessionOptions()
    opts.intra_op_num_threads = 2
    return ort.InferenceSession(data, sess_options=opts, providers=["CPUExecutionProvider"])


def document_layout(boxes, pixels):
    # Separate words on the same baseline count as one row.
    if sum(w * h for y, w, h in boxes) < pixels * 0.01:
        return False
    rows = 0
    bottom = -1
    for y, w, h in sorted(boxes, key=lambda box: box[0] + box[2]):
        if y >= bottom:
            rows += 1
            bottom = y + h
    return rows >= MIN_LINES


def is_document(image):
    import cv2
    import numpy as np

    width, height = [32 * max(1, round(d * 20 / max(image.size))) for d in image.size]
    bgr = cv2.resize(np.asarray(image)[:, :, ::-1], (width, height))
    if np.mean((bgr.min(2) > 160) & (np.ptp(bgr, axis=2) < 45)) <= 0.4:
        return False
    x = bgr.astype(np.float32) / 255
    x -= [.485, .456, .406]
    x /= [.229, .224, .225]
    model = detector()
    prob = model.run(None, {model.get_inputs()[0].name: x.transpose(2, 0, 1)[None]})[0][0, 0]
    contours, _ = cv2.findContours((prob > .3).astype(np.uint8), cv2.RETR_LIST, cv2.CHAIN_APPROX_SIMPLE)
    boxes = []
    for contour in contours[:1000]:
        x0, y, w, h = cv2.boundingRect(contour)
        if h < 3 or w < 2 * h:
            continue
        mask = np.zeros((h, w), np.uint8)
        cv2.fillPoly(mask, [contour], 1, offset=(-x0, -y))
        if cv2.mean(prob[y:y+h, x0:x0+w], mask)[0] >= .6:
            boxes.append((y, w, h))
    return document_layout(boxes, prob.size)


def pages(path):
    from PIL import Image, ImageOps, ImageSequence

    if path.suffix.lower() == ".pdf":
        converter = MarkItDown(enable_plugins=False)
        with pdf.PdfDocument(path) as doc:
            for index in range(len(doc)):
                source, text = page_text(doc, index, converter)
                yield f"## {index + 1}쪽 ({source})", text
        return
    with Image.open(path) as src:
        for number, frame in enumerate(ImageSequence.Iterator(src), 1):
            image = ImageOps.exif_transpose(frame).convert("RGBA")
            image.thumbnail((3200, 3200))
            bg = Image.new("RGB", image.size, "white")
            bg.paste(image, mask=image.getchannel("A"))
            blank = all(a == b for a, b in bg.getextrema())
            yield f"## {number} (PaddleOCR-VL-1.5)", read_image(bg) if not blank and (MIN_LINES == 0 or is_document(bg)) else ""


def serve():
    output = sys.stdout
    sys.stdout = sys.stderr
    for line in sys.stdin:
        try:
            for title, text in pages(Path(json.loads(line))):
                page = f"{title}\n\n{text}\n\n" if text else ""
                print(json.dumps({"page": page}), file=output, flush=True)
            print('{"done":true}', file=output, flush=True)
        except Exception as exc:
            # Do not copy document contents or stack traces into logs.
            print(json.dumps({"error": type(exc).__name__}), file=output, flush=True)
            return


if __name__ == "__main__":
    if sys.argv[1:] == ["detector"]:
        detector()
    else:
        MIN_LINES = int(sys.argv[1])
        serve()
