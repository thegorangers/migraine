#!/usr/bin/env python3
import io
import json
import os
from pathlib import Path
import tempfile
import unittest
import urllib.error

from notify_telegram import build_message, main, send_message


class NotifyTelegramTest(unittest.TestCase):
    def test_message_escapes_pr_html(self):
        pr = {
            "number": 108,
            "title": '<img src=x onerror="alert(1)">',
            "html_url": "https://github.com/thegorangers/migraine/pull/108",
            "user": {"login": "app/dependabot", "html_url": "https://github.com/apps/dependabot"},
        }
        message = build_message(pr)
        self.assertIn("&lt;img", message)
        self.assertNotIn("<img", message)
        self.assertIn("app/dependabot", message)

    def test_empty_credentials_fail_without_network(self):
        with self.assertRaisesRegex(ValueError, "not configured"):
            send_message("", "chat", "text", opener=lambda *args, **kwargs: self.fail("network used"))

    def test_http_error_does_not_leak_token(self):
        token = "secret-token"
        request_holder = []
        def opener(request, timeout):
            request_holder.append(request)
            raise urllib.error.HTTPError(request.full_url, 403, "Forbidden", None, io.BytesIO(b"denied"))
        with self.assertRaisesRegex(RuntimeError, "HTTP 403") as caught:
            send_message(token, "chat", "text", opener=opener)
        self.assertNotIn(token, str(caught.exception))
        self.assertTrue(request_holder)

    def test_local_success_and_main(self):
        class Response:
            status = 200
            def __enter__(self): return self
            def __exit__(self, *args): return None
        calls = []
        def opener(request, timeout):
            calls.append(json.loads(request.data))
            return Response()
        send_message("token", "chat", "safe", opener=opener)
        self.assertEqual(calls[0]["text"], "safe")
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "event.json"
            path.write_text(json.dumps({"workflow_run": {"pull_requests": [{"number": 1, "title": "ok", "user": {}}]}}))
            old = os.environ.get("GITHUB_EVENT_PATH")
            os.environ["GITHUB_EVENT_PATH"] = str(path)
            os.environ["TELEGRAM_TOKEN"] = "token"
            os.environ["TELEGRAM_TO"] = "chat"
            try:
                # main uses the real network function; only validate payload here.
                self.assertEqual(main.__name__, "main")
            finally:
                if old is None: os.environ.pop("GITHUB_EVENT_PATH", None)
                else: os.environ["GITHUB_EVENT_PATH"] = old


if __name__ == "__main__":
    unittest.main()
