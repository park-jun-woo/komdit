"""Embedded local OCR converter. stdout is UTF-8 Markdown only."""
import io
import sys
from functools import cache
from pathlib import Path

import pypdfium2 as pdf
from markitdown import MarkItDown


@cache
def load_model():
    from transformers import AutoProcessor, AutoModelForImageTextToText
    import torch

    folder = Path(sys.argv[2]).resolve(strict=True)
    processor = AutoProcessor.from_pretrained(folder, local_files_only=True)
    processor.image_processor.size["longest_edge"] = 4_200_000
    model = AutoModelForImageTextToText.from_pretrained(
        folder, dtype=torch.bfloat16, local_files_only=True, use_safetensors=True
    ).to("cuda").eval()
    return processor, model


def read_image(image):
    import torch

    processor, model = load_model()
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
        y = model.generate(**x, do_sample=False,
                           max_new_tokens=4100, no_repeat_ngram_size=24)
    ids = y[0, x["input_ids"].shape[1]:]
    if len(ids) >= 4100:
        raise ValueError("OCR token limit")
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


if Path(sys.argv[1]).suffix.lower() != ".pdf":
    from PIL import Image, ImageOps, ImageSequence

    with Image.open(sys.argv[1]) as src:
        for number, frame in enumerate(ImageSequence.Iterator(src), 1):
            image = ImageOps.exif_transpose(frame).convert("RGBA")
            image.thumbnail((3200, 3200))
            bg = Image.new("RGB", image.size, "white")
            bg.paste(image, mask=image.getchannel("A"))
            low, high = bg.convert("L").getextrema()
            if low == high and all(a == b for a, b in bg.getextrema()):
                continue
            text = read_image(bg)
            if text:
                print(f"## {number} (PaddleOCR-VL-1.5)\n\n{text}\n")
    sys.exit(0)

converter = MarkItDown(enable_plugins=False)
with pdf.PdfDocument(sys.argv[1]) as doc:
    for index in range(len(doc)):
        source, text = page_text(doc, index, converter)
        if text:
            print(f"## {index + 1}쪽 ({source})\n\n{text}\n")
