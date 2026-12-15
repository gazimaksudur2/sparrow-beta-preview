import contextlib
import copy
import io
import os
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from scripts import scrape_categories
from scripts.scrape_categories import category_path, get, load_config, report_location_id_mismatch


class ScrapeCategoriesTest(unittest.TestCase):
    def test_load_config_supports_plain_and_export_lines(self):
        with tempfile.NamedTemporaryFile("w", delete=False) as config:
            config.write("travelapiurl = https://example.invalid/v1\n")
            config.write("travelapiorigin = example-origin\n")
            config.write("export X_API_KEY='test-secret'\n")
            path = config.name
        try:
            values = load_config(path)
            self.assertEqual(values["travelapiurl"], "https://example.invalid/v1")
            self.assertEqual(values["travelapiorigin"], "example-origin")
            self.assertEqual(values["X_API_KEY"], "test-secret")
        finally:
            os.unlink(path)
    def test_category_path_appends_missing_location_id(self):
        self.assertEqual(
            category_path("/south-africa/northern-cape/kimberley/", "1819"),
            "south-africa:northern-cape:kimberley:1819",
        )

    def test_category_path_does_not_duplicate_location_id(self):
        self.assertEqual(
            category_path("south-africa:northern-cape:kimberley:1819", "1819"),
            "south-africa:northern-cape:kimberley:1819",
        )

    def test_mismatch_is_reported_without_mutating_payload(self):
        payload = {"GeoInfo": {"LocationID": "973", "City": "Dhaka"}}
        original = copy.deepcopy(payload)
        output = io.StringIO()
        with contextlib.redirect_stderr(output):
            report_location_id_mismatch(payload, "1819", "resolver", "Kimberley")

        self.assertIn("resolver LocationID 1819 differs from payload GeoInfo.LocationID 973", output.getvalue())
        self.assertEqual(payload, original)

    def test_fake_server_retries_http_5xx(self):
        requests = {"count": 0}

        class Handler(BaseHTTPRequestHandler):
            def do_GET(self):
                requests["count"] += 1
                if requests["count"] <= 2:
                    self.send_response(500)
                    self.end_headers()
                    self.wfile.write(b'{"error":"retry"}')
                else:
                    body = b'{"Result":{"Items":[]}}'
                    self.send_response(200)
                    self.send_header("Content-Type", "application/json")
                    self.send_header("Content-Length", str(len(body)))
                    self.end_headers()
                    self.wfile.write(body)

            def log_message(self, format, *args):
                return

        server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            data = get(
                f"http://127.0.0.1:{server.server_port}/category",
                timeout=1,
                connect_timeout=1,
                retries=2,
            )
            self.assertEqual(data["Result"]["Items"], [])
            self.assertEqual(requests["count"], 3)
        finally:
            server.shutdown()
            server.server_close()


if __name__ == "__main__":
    unittest.main()
