import unittest
from unittest.mock import patch

from PIL import Image
import paddle


class DocumentTest(unittest.TestCase):
    def setUp(self):
        from unittest.mock import Mock
        self.ask = Mock(return_value="")
        self.enterContext(patch.object(paddle, "ask", side_effect=lambda kind, **facts:
            "" if kind == "output" else self.ask(kind, **facts)))

    def test_mixed_page(self):
        stream = paddle.io.BytesIO()
        Image.new("RGB", (40,40), "black").save(stream,"PDF")
        converter = unittest.mock.Mock()
        converter.convert_stream.return_value.text_content = "1"
        self.ask.return_value = "ocr"
        with paddle.pdf.PdfDocument(stream.getvalue()) as doc:
            _, image = paddle.page_text(doc,0,converter)
        self.ask.assert_called_once_with("page", chars=1, raster=True, white=False)
        self.assertEqual(image.info["native"],"1")

    def test_merge(self):
        image = Image.new("L", (100,100))
        image.info["native"] = "회사 자료\n1"
        sent = []
        with patch.object(paddle,"infer",return_value=iter([(None,"회사자료\n본문\n1")])):
            paddle.pdf_batch([(1,"OCR",image)],sent.append)
        self.assertEqual(sent[0]["page"],"## 1쪽 (MarkItDown + OCR)\n\n회사 자료\n1\n본문\n\n")

    def test_rows(self):
        words = [(0, 40, 6), (1, 50, 6), (2, 30, 5), (12, 30, 5)]
        self.assertEqual(paddle.document_layout(words, 10000)[0], 2)
        self.assertEqual(paddle.document_layout(words + [(24, 30, 5)], 10000)[0], 3)
        self.assertLess(paddle.document_layout(words + [(24, 30, 5)], 500000)[1], 100)

    def test_photo_skips_recognition(self):
        self.ask.side_effect=["detect",""]
        image = Image.new("RGB", (100, 100), "white")
        image.putpixel((1, 1), (0, 0, 0))
        with patch("PIL.Image.open", return_value=image), patch.object(
            paddle, "is_document", return_value=dict(rows=0,area=0,bright=0)
        ) as check:
            self.assertEqual(list(paddle.pages(paddle.Path("photo.jpg")))[0][1], "")
            check.assert_called_once()

    @patch.object(paddle, "MIN_LINES", 4)
    def test_four_lines(self):
        rows = [(n * 10, 40, 6) for n in range(4)]
        self.assertEqual(paddle.document_layout(rows[:3], 10000)[0], 3)
        self.assertEqual(paddle.document_layout(rows, 10000)[0], 4)

    @patch.object(paddle, "MIN_LINES", 0)
    def test_no_detector(self):
        self.ask.return_value="ocr"
        image = Image.new("RGB", (100, 100), "white")
        image.putpixel((1, 1), (0, 0, 0))
        with patch("PIL.Image.open", return_value=image), patch.object(
            paddle, "is_document"
        ) as check:
            self.assertIsInstance(list(paddle.pages(paddle.Path("photo.jpg")))[0][1], Image.Image)
            check.assert_not_called()

    def test_serial_and_parallel_frames(self):
        for size, expected in ((1, [1, 1, 1]), (2, [2, 1]), (4, [3])):
            events = [("f1", 1), ("f2", 2), (None, None), ("f3", 3), (None, None)]
            with patch.object(paddle, "BATCH_SIZE", size), patch.object(
                paddle, "events", return_value=iter(events)
            ), patch.object(paddle, "infer", side_effect=lambda group: iter(
                (None, str(i)) for i in group
            )) as run:
                paddle.process([], lambda _: None)
                self.assertEqual([len(call.args[0]) for call in run.call_args_list], expected)

    def test_explicit_parallel_oom(self):
        self.ask.return_value="stop"
        import torch
        with patch.object(paddle, "recognize", side_effect=torch.cuda.OutOfMemoryError()) as run:
            with self.assertRaises(torch.cuda.OutOfMemoryError):
                list(paddle.infer([1, 2]))
            run.assert_called_once()

    def test_mixed_files(self):
        events = [("p1", 1), ("p2", "plain"), (None, None),
                  ("p3", 2), (None, None), ("p4", 3), (None, None),
                  ("p5", 4), (None, None)]
        sent = []
        with patch.object(paddle, "events", return_value=iter(events)), patch.object(
            paddle, "infer", side_effect=lambda group: iter(
                ("failed", None) if i == 2 else (None, str(i)) for i in group
            )
        ):
            paddle.process([], sent.append)
        self.assertEqual(sent, [
            {"page": "p1\n\n1\n\n"}, {"page": "p2\n\nplain\n\n"}, {"done": True},
            {"page": ""}, {"error": "failed"}, {"page": "p4\n\n3\n\n"},
            {"done": True}, {"page": "p5\n\n4\n\n"}, {"done": True},
        ])

    def test_split_and_retry(self):
        self.ask.return_value="batch"
        import torch

        def recognize(group, limit):
            if len(group) > 2:
                raise torch.cuda.OutOfMemoryError()
            return [str(item) for item in group]

        with patch.object(paddle, "recognize", side_effect=recognize):
            results = list(paddle.infer([1, 2, 3, 4]))
        self.assertEqual(results, [(None, str(i)) for i in range(1, 5)])

    def test_repeat_index(self):
        import torch
        from transformers import NoRepeatNGramLogitsProcessor

        fast, original = paddle.NoRepeat(), NoRepeatNGramLogitsProcessor(24)
        tokens = torch.tensor([list(range(25)) * 3, [0, 1, 2] * 25])
        for end in range(28, 76):
            ids = tokens[:, :end]
            scores = torch.zeros((2, 32))
            self.assertTrue(torch.equal(fast(ids, scores.clone()), original(ids, scores.clone())))

    def test_truncation_recovery(self):
        page = Image.new("RGB", (100, 200), "white")
        for x in range(100):
            page.putpixel((x, 100), (0, 0, 0))
        top, bottom = paddle.split_page(page)
        self.assertNotEqual(top.height, 100)
        self.assertEqual(top.height + bottom.height, page.height)
        for parts, expected in [
            (["top", "bottom"], (None, "top\nbottom")),
            (["", "bottom"], ("TruncatedOutput", None)),
        ]:
            self.ask.side_effect=["single","split"]
            replies = [[None, "other"], [None], [parts[0]], [parts[1]]]
            with patch.object(paddle, "recognize", side_effect=replies) as run:
                out = list(paddle.infer([page, page]))
                self.assertEqual(out, [expected, (None, "other")])
                self.assertEqual(run.call_count, 4 if parts[0] else 3)

    def test_isolate_before_lowering_resolution(self):
        page = Image.new("L", (1600, 2000))
        self.ask.side_effect=["single","resolution"]
        replies = [["first", None], [None], ["last"]]
        with patch.object(paddle, "recognize", side_effect=replies) as run:
            result = list(paddle.infer([page, page]))
        self.assertEqual(result, [(None, "first"), (None, "last")])
        calls = [c.args for c in run.call_args_list]
        self.assertEqual([len(c[0]) for c in calls], [2, 1, 1])
        self.assertEqual(calls[0][1], calls[1][1])
        self.assertEqual(calls[2], ([page], 1_003_520))

    def test_loop_guard_is_per_row(self):
        import torch
        guard = paddle.NoRepeat(99)
        for i in range(513):
            scores = guard(torch.tensor([[i % 3], [i % 61], [99 if i == 1 else 0]]), torch.zeros(3, 100))
        self.assertEqual(guard.aborted, {0})
        self.assertEqual(scores[0].argmax().item(), 99)
        self.assertFalse(paddle.repetitive(([1, 2, 3, 4, 5] * 52)[:256] + list(range(256))))

    def test_only_truncated_half_is_split_again(self):
        page = Image.new("RGB", (300, 500), "white")
        for last, expected in [
            (["a", "b"], (None, "first\na\nb")),
            (["a", None], ("TruncatedOutput", None)),
        ]:
            self.ask.side_effect=["split","split",""]
            with patch.object(paddle, "recognize", side_effect=[[None], ["first"], [None], [last[0]], [last[1]]]) as run:
                self.assertEqual(list(paddle.infer([page])), [expected])
                self.assertEqual(run.call_count, 5)
                self.assertEqual(sum(c.args[0][0].height for c in run.call_args_list[-2:]), 250)

    def test_pdf_completed_and_failed_pages(self):
        mock_converter = patch.object(paddle, "MarkItDown")
        mock_converter.start()
        self.addCleanup(mock_converter.stop)
        import tempfile
        import hashlib
        with tempfile.TemporaryDirectory() as tmp:
            path = paddle.Path(tmp) / "local.pdf"
            with paddle.pdf.PdfDocument.new() as doc:
                for _ in range(4):
                    doc.new_page(100, 100).close()
                doc.save(path)
            request = dict(path=str(path), digest=hashlib.sha256(path.read_bytes()).hexdigest(),
                           batch=4, skip=[2])
            for size in (1, 2, 4):
                with patch.object(paddle, "page_text", return_value=("OCR", object())), patch.object(
                    paddle, "infer", side_effect=lambda group: iter((None, "test") for _ in group)
                ) as run:
                    paddle.pdf_request(dict(request, batch=size), lambda _: None)
                    self.assertEqual([len(call.args[0]) for call in run.call_args_list],
                                     {1: [1, 1, 1], 2: [2, 1], 4: [3]}[size])
            sent = []
            with patch.object(paddle, "page_text", side_effect=[
                ("MarkItDown", "one"), ("OCR", object()), ("", "")
            ]) as render, patch.object(paddle, "infer", return_value=iter([("TruncatedOutput", None)])):
                paddle.pdf_request(request, sent.append)
            self.assertEqual([call.args[1] for call in render.call_args_list], [0, 2, 3])
            self.assertEqual(sent, [{"count": 4}, {"number": 1, "page": "## 1쪽 (MarkItDown)\n\none\n\n"},
                                    {"number": 3, "failed": "TruncatedOutput"},
                                    {"number": 4, "page": ""}, {"done": True}])
