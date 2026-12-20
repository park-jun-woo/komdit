import unittest
from unittest.mock import patch

from PIL import Image
import paddle


class DocumentTest(unittest.TestCase):
    def test_rows(self):
        words = [(0, 40, 6), (1, 50, 6), (2, 30, 5), (12, 30, 5)]
        self.assertFalse(paddle.document_layout(words, 10000))
        self.assertTrue(paddle.document_layout(words + [(24, 30, 5)], 10000))
        self.assertFalse(paddle.document_layout(words + [(24, 30, 5)], 500000))

    def test_photo_skips_recognition(self):
        image = Image.new("RGB", (100, 100), "white")
        image.putpixel((1, 1), (0, 0, 0))
        with patch("PIL.Image.open", return_value=image), patch.object(
            paddle, "is_document", return_value=False
        ), patch.object(paddle, "read_image") as read:
            self.assertEqual(list(paddle.pages(paddle.Path("photo.jpg")))[0][1], "")
            read.assert_not_called()

    @patch.object(paddle, "MIN_LINES", 4)
    def test_four_lines(self):
        rows = [(n * 10, 40, 6) for n in range(4)]
        self.assertFalse(paddle.document_layout(rows[:3], 10000))
        self.assertTrue(paddle.document_layout(rows, 10000))

    @patch.object(paddle, "MIN_LINES", 0)
    def test_no_detector(self):
        image = Image.new("RGB", (100, 100), "white")
        image.putpixel((1, 1), (0, 0, 0))
        with patch("PIL.Image.open", return_value=image), patch.object(
            paddle, "is_document"
        ) as check, patch.object(paddle, "read_image", return_value="ok"):
            self.assertEqual(list(paddle.pages(paddle.Path("photo.jpg")))[0][1], "ok")
            check.assert_not_called()
