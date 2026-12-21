"""Embedded local OCR converter. One JSON response per page and one final status per file."""
import gc
import hashlib
import io
import json
import os
import sys
from collections import Counter, deque
from functools import cache
from pathlib import Path

import pypdfium2 as pdf
from markitdown import MarkItDown


MIN_LINES = 3
BATCH_SIZE = 4
STRICT_BATCH = False


@cache
def load_model():
    from transformers import AutoProcessor, AutoModelForImageTextToText
    import torch

    folder = Path(os.environ["KOMDIT_PADDLE_MODEL"]).resolve(strict=True)
    processor = AutoProcessor.from_pretrained(folder, local_files_only=True)
    total = torch.cuda.get_device_properties(0).total_memory
    torch.cuda.set_per_process_memory_fraction(min(0.72, 12 * 2**30 / total))
    model = AutoModelForImageTextToText.from_pretrained(
        folder, dtype=torch.bfloat16, local_files_only=True, use_safetensors=True
    ).to("cuda").eval()
    processor.tokenizer.padding_side = "left"
    return processor, model


class NoRepeat:
    """Index each 24-token sequence once during greedy decoding."""
    def __init__(self, eos=None):
        self.index = []
        self.previous = []
        self.eos = eos
        self.windows = []
        self.aborted = set()
        self.finished = set()
        self.steps = 0

    def __call__(self, input_ids, scores):
        first = not self.index
        self.steps += 1
        tokens = (input_ids if first else input_ids[:, -1:]).tolist()
        for i, row in enumerate(tokens):
            if first:
                self.index.append({})
                self.previous.append(())
                self.windows.append(deque(maxlen=512))
            elif self.eos is not None:
                if row[0] == self.eos:
                    self.finished.add(i)
                if i in self.finished:
                    continue
                window = self.windows[i]
                window.append(row[0])
                if len(window) == 512 and self.steps % 128 == 1:
                    if repetitive(list(window)):
                        # End only this row. recognize() rejects the synthetic end.
                        self.aborted.add(i)
                        scores[i].fill_(-float("inf"))
                        scores[i, self.eos] = 0
                        continue
            prefix = self.previous[i]
            for token in row:
                if len(prefix) == 23:
                    self.index[i].setdefault(prefix, set()).add(token)
                prefix = (*prefix[-22:], token)
            self.previous[i] = prefix
            banned = self.index[i].get(prefix)
            if banned:
                scores[i, list(banned)] = -float("inf")
        return scores


def repetitive(tokens):
    # Require both halves to collapse, not just one repeated table heading.
    for part in (tokens[:256], tokens[256:]):
        if len(set(part)) > 24:
            return False
        grams = Counter(zip(part, part[1:], part[2:], part[3:], part[4:]))
        if max(grams.values(), default=0) < 24:
            return False
    return True


def recognize(images, limit):
    import torch

    processor, model = load_model()
    processor.image_processor.size["longest_edge"] = limit
    chats = [[{"role": "user", "content": [
        {"type": "image", "image": image},
        {"type": "text", "text": "OCR:"},
    ]}] for image in images]
    x = processor.apply_chat_template(
        chats, tokenize=True, add_generation_prompt=True,
        return_dict=True, return_tensors="pt", processor_kwargs={"padding": True}
    ).to("cuda")
    x.pop("token_type_ids", None)
    x["pixel_values"] = x["pixel_values"].to(torch.bfloat16)
    eos = model.generation_config.eos_token_id
    guard = NoRepeat(eos)
    with torch.inference_mode():
        y = model.generate(**x, do_sample=False, use_cache=True, max_time=105,
                           max_new_tokens=4100, logits_processor=[guard])
    outputs = []
    for ids in y[:, x["input_ids"].shape[1]:].tolist():
        if len(outputs) in guard.aborted or eos not in ids:
            outputs.append(None)
        else:
            outputs.append(processor.decode(ids[:ids.index(eos)], skip_special_tokens=True).strip())
    return outputs


def split_page(image):
    # Choose a light row near the middle to avoid cutting through a line.
    import numpy as np

    width, height = image.size
    if height < 64:
        return []
    top, bottom = height * 2 // 5, height * 3 // 5
    band = np.asarray(image.crop((0, top, width, bottom)).convert("L"))
    ink = (band < 175).mean(axis=1)
    cut = min(range(top, bottom), key=lambda y: (ink[y-top], abs(y-height//2)))
    return [image.crop((0, 0, width, cut)), image.crop((0, cut, width, height))]


def recover_page(image, notify, remaining):
    parts = split_page(image)
    if not parts:
        return "TruncatedOutput", None
    lines = []
    for part in parts:
        notify()
        error, text = next(infer([part], notify, remaining=remaining))
        if error or not text:
            return error or "TruncatedOutput", None
        lines.append(text)
    return None, "\n".join(lines)


def infer(images, notify, remaining=2, limits=None):
    import torch

    if limits is None:
        limits = [2_100_000, 1_003_520]
        if sys.platform != "win32":
            limits.insert(0, 4_200_000)
    for pos, limit in enumerate(limits):
        try:
            results = recognize(images, limit)
        except torch.cuda.OutOfMemoryError:
            if STRICT_BATCH:
                raise
            results = None
        except Exception as exc:
            if len(images) == 1:
                yield type(exc).__name__, None
                return
            results = None
        if results is not None:
            for image, text in zip(images, results, strict=True):
                if text is not None:
                    yield None, text
                elif len(images) > 1:
                    notify()
                    yield from infer([image], notify, remaining, limits[pos:])
                elif pos + 1 < len(limits) and image.width * image.height > 500_000:
                    notify()
                    smaller = min(limits[-1], image.width * image.height * 2 // 3)
                    yield from infer([image], notify, remaining, [smaller])
                elif remaining > 0:
                    yield recover_page(image, notify, remaining - 1)
                else:
                    yield "TruncatedOutput", None
            return
        gc.collect()
        torch.cuda.empty_cache()
        if len(images) > 1:
            mid = len(images) // 2
            for part in (images[:mid], images[mid:]):
                notify()
                yield from infer(part, notify, remaining)
            return
        if limit != limits[-1]:
            notify()
    yield "OutOfMemoryError", None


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
    return "PaddleOCR-VL-1.5", image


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
            yield f"## {number} (PaddleOCR-VL-1.5)", bg if not blank and (MIN_LINES == 0 or is_document(bg)) else ""


def events(paths):
    for path in paths:
        try:
            yield from pages(Path(path))
        except Exception as exc:
            yield None, type(exc).__name__
        else:
            yield None, None


def process(paths, send):
    from itertools import islice

    stream = events(paths)
    error = None
    while True:
        group = []
        images = []
        for title, value in islice(stream, BATCH_SIZE * 2):
            group.append((title, value))
            if title and not isinstance(value, str):
                images.append(value)
                if len(images) == BATCH_SIZE:
                    break
        if not group:
            break
        replies = infer(images, lambda: send({"retry": True})) if images else None
        for title, value in group:
            if title is None:
                send({"error": error or value} if error or value else {"done": True})
                error = None
                continue
            if not isinstance(value, str):
                failure, value = next(replies)
                error = error or failure
            send({"page": f"{title}\n\n{value}\n\n" if value else ""})


def pdf_batch(batch, send):
    images = [value for _, _, value in batch if not isinstance(value, str)]
    replies = infer(images, lambda: send({"retry": True})) if images else None
    for number, source, value in batch:
        if not isinstance(value, str):
            failure, value = next(replies)
            if failure:
                send({"number": number, "failed": failure})
                continue
        text = f"## {number}쪽 ({source})\n\n{value}\n\n" if value else ""
        send({"number": number, "page": text})


def pdf_request(request, send):
    try:
        skip = set(request["skip"])
        converter = MarkItDown(enable_plugins=False)
        with open(request["path"], "rb") as stream:
            if hashlib.file_digest(stream, "sha256").hexdigest() != request["digest"]:
                send({"error": "PDF changed before OCR"})
                return
            stream.seek(0)
            with pdf.PdfDocument(stream) as doc:
                send({"count": len(doc)})
                batch = []
                for index in range(len(doc)):
                    number = index + 1
                    if number in skip:
                        continue
                    if request["batch"] == 1:
                        send({"number": number, "started": True})
                    try:
                        source, value = page_text(doc, index, converter)
                    except Exception as exc:
                        send({"number": number, "failed": type(exc).__name__})
                        continue
                    batch.append((number, source, value))
                    if len(batch) == request["batch"]:
                        pdf_batch(batch, send)
                        batch.clear()
                if batch:
                    pdf_batch(batch, send)
        send({"done": True})
    except Exception as exc:
        send({"error": type(exc).__name__})


def serve():
    output = sys.stdout
    sys.stdout = sys.stderr
    for line in sys.stdin:
        request = json.loads(line)
        handler = pdf_request if isinstance(request, dict) else process
        try:
            handler(request, lambda msg: print(json.dumps(msg), file=output, flush=True))
        except Exception as exc:
            print(json.dumps({"error": type(exc).__name__}), file=output, flush=True)
            return


if __name__ == "__main__":
    if sys.argv[1:] == ["detector"]:
        detector()
    else:
        MIN_LINES = int(sys.argv[1])
        if len(sys.argv) >= 4:
            BATCH_SIZE = int(sys.argv[2])
            STRICT_BATCH = sys.argv[3] == "true"
        serve()
