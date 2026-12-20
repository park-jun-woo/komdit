"""Embedded local OCR converter. One JSON response per page and one final status per file."""
import gc
import io
import json
import os
import sys
from functools import cache
from pathlib import Path

import pypdfium2 as pdf
from markitdown import MarkItDown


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
            yield f"## {number} (PaddleOCR-VL-1.5)", "" if blank else read_image(bg)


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
    serve()
