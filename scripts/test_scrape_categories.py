import contextlib
import copy
import io
import unittest

from scripts.scrape_categories import category_path, report_location_id_mismatch


class ScrapeCategoriesTest(unittest.TestCase):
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


if __name__ == "__main__":
    unittest.main()
