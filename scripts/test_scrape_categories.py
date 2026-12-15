import contextlib
import copy
import io
import os
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from unittest import mock

from scripts import scrape_categories
from scripts.scrape_categories import (
    LocationSlugMissing,
    category_path,
    get,
    load_config,
    main,
    report_location_id_mismatch,
    resolve,
)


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

    def test_category_path_uses_resolver_slug_without_appending_id(self):
        self.assertEqual(
            category_path("/canada/ontario/toronto/"),
            "canada:ontario:toronto",
        )

    def test_category_path_preserves_id_already_in_slug(self):
        self.assertEqual(
            category_path("south-africa/northern-cape/kimberley/1819"),
            "south-africa:northern-cape:kimberley:1819",
        )

    def test_resolve_accepts_top_level_slug(self):
        response = {"Slug": "canada/ontario/toronto", "GeoInfo": {"LocationID": "178314"}}
        with mock.patch("scripts.scrape_categories.get", return_value=response):
            self.assertEqual(resolve("Toronto", False), ("canada:ontario:toronto", "178314"))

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

    def test_skip_existing_uses_valid_payload_without_request(self):
        with tempfile.TemporaryDirectory() as out_dir:
            locations = os.path.join(out_dir, "locations.txt")
            with open(locations, "w", encoding="utf-8") as location_file:
                location_file.write("a:b:777\n")
            with open(os.path.join(out_dir, "777.json"), "w", encoding="utf-8") as payload:
                payload.write('{"GeoInfo":{"LocationID":"777"},"Result":{"Count":12,"Items":[{}]}}')
            output = io.StringIO()
            with mock.patch(
                "sys.argv",
                ["scrape_categories.py", locations, "--out", out_dir,
                 "--conf", "conf/app.conf", "--delay", "0", "--skip-existing"],
            ), contextlib.redirect_stdout(output), mock.patch("scripts.scrape_categories.get") as get_mock:
                with self.assertRaises(SystemExit) as result:
                    main()
            self.assertEqual(result.exception.code, 0)
            self.assertIn("a:b:777 | skipped | 777 | 777 | 1 | 12 |", output.getvalue())
            get_mock.assert_not_called()

    def test_resolver_id_without_slug_is_reported_as_skipped(self):
        with tempfile.TemporaryDirectory() as out_dir:
            locations = os.path.join(out_dir, "locations.txt")
            with open(locations, "w", encoding="utf-8") as location_file:
                location_file.write("location with no slug\n")
            output = io.StringIO()
            with mock.patch(
                "sys.argv",
                ["scrape_categories.py", locations, "--out", out_dir,
                 "--conf", "conf/app.conf", "--delay", "0"],
            ), contextlib.redirect_stdout(output), mock.patch(
                "scripts.scrape_categories.resolve",
                side_effect=LocationSlugMissing("123"),
            ), mock.patch("scripts.scrape_categories.get") as get_mock:
                with self.assertRaises(SystemExit) as result:
                    main()
            self.assertEqual(result.exception.code, 0)
            self.assertIn("location with no slug | skipped | 123", output.getvalue())
            get_mock.assert_not_called()


if __name__ == "__main__":
    unittest.main()
