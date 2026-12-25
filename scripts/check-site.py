"""Check the metadata a crawler sees without running JavaScript."""

import json
import struct
import unittest
import xml.etree.ElementTree as ET
from html.parser import HTMLParser
from pathlib import Path

SITE = Path(__file__).resolve().parents[1] / "site"
BASE = "https://vahe-evoyan.github.io/mlxpress/"


class Head(HTMLParser):
    def __init__(self):
        super().__init__()
        self.meta = {}
        self.links = {}
        self.schema = []
        self.in_schema = False
        html = (SITE / "index.html").read_text(encoding="utf-8")
        self.feed(html.partition("</head>")[0])
        self.close()

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if tag == "meta":
            self.meta[attrs.get("property") or attrs.get("name")] = attrs.get("content")
        elif tag == "link":
            self.links[attrs["rel"]] = attrs["href"]
        elif tag == "script":
            self.in_schema = attrs.get("type") == "application/ld+json"

    def handle_data(self, data):
        if self.in_schema:
            self.schema.append(json.loads(data))

    def handle_endtag(self, tag):
        if tag == "script":
            self.in_schema = False


class SiteTests(unittest.TestCase):
    def test_preview(self):
        meta = Head().meta
        image = meta["og:image"]
        self.assertTrue(image.startswith(BASE), f"Expected absolute preview URL, got {image}")
        for prefix in ("og", "twitter"):
            for field in ("title", "description", "image:alt"):
                self.assertTrue(meta[f"{prefix}:{field}"].strip())
        self.assertEqual(meta["twitter:image"], image)
        self.assertEqual(meta["twitter:card"], "summary_large_image")
        self.assertEqual(meta["og:image:type"], "image/png")
        png = (SITE / image[len(BASE) :]).read_bytes()
        self.assertEqual(png[:8], b"\x89PNG\r\n\x1a\n")
        size = struct.unpack(">II", png[16:24])
        self.assertEqual(size, (int(meta["og:image:width"]), int(meta["og:image:height"])))
        self.assertGreaterEqual(size[0], 1200)

    def test_discovery(self):
        head = Head()
        self.assertEqual(head.links["canonical"], BASE)
        self.assertEqual(head.meta["og:url"], BASE)
        app = next(item for item in head.schema if item["@type"] == "SoftwareApplication")
        self.assertEqual(app["url"], BASE)
        self.assertEqual(app["name"], "MLXpress")
        self.assertEqual(app["image"], head.meta["og:image"])
        self.assertEqual(head.links["sitemap"], BASE + "sitemap.xml")
        sitemap = ET.parse(SITE / "sitemap.xml")
        self.assertIn(BASE, [node.text for node in sitemap.findall(".//{*}loc")])
        self.assertEqual(head.links["alternate"], BASE + "llms.txt")
        self.assertIn(BASE, (SITE / "llms.txt").read_text(encoding="utf-8"))


if __name__ == "__main__":
    unittest.main()
