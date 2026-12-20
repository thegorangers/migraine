#!/usr/bin/env python3
"""Unit and local-mock integration tests for scripts/automated_review.py.

Uses only the Python standard library and the system openssl CLI. Every HTTP
call is served by an in-process loopback mock server; no real GitHub writes
are performed.
"""

from __future__ import annotations

import base64
import copy
import io
import json
import subprocess
import tempfile
import threading
import unittest
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from unittest import mock

from automated_review import (
    DEFAULT_API_URL,
    REQUIRED_CHECKS,
    REVIEW_MARKER,
    GitHubClient,
    ReviewBotError,
    ReviewBotRefusal,
    build_app_jwt,
    evaluate_and_review,
    is_sensitive_path,
    main,
    validate_api_base_url,
)

REPO = "thegorangers/migraine"
APP_ID = "123456"
INSTALLATION_ID = 777
APP_SLUG = "migraine-review-bot"
BOT_LOGIN = f"{APP_SLUG}[bot]"
FAKE_TOKEN = "ghs_TEST_INSTALLATION_TOKEN_0123456789abcdef"
HEAD_SHA = "a" * 40
OLD_SHA = "b" * 40
NOW = 1_700_000_000


def generate_ephemeral_key() -> tuple[str, str]:
    """Return (private_pem, public_pem) from a fresh 2048-bit RSA key."""
    with tempfile.TemporaryDirectory() as tmp_dir:
        priv_path = Path(tmp_dir) / "priv.pem"
        pub_path = Path(tmp_dir) / "pub.pem"
        subprocess.run(
            [
                "openssl", "genpkey", "-algorithm", "RSA",
                "-pkeyopt", "rsa_keygen_bits:2048",
                "-out", str(priv_path),
            ],
            check=True,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        subprocess.run(
            ["openssl", "pkey", "-in", str(priv_path), "-pubout", "-out", str(pub_path)],
            check=True,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        return priv_path.read_text(encoding="utf-8"), pub_path.read_text(encoding="utf-8")


def make_event(**run_overrides: object) -> dict:
    run = {
        "conclusion": "success",
        "event": "pull_request",
        "head_sha": HEAD_SHA,
        "head_branch": "feature/rollback",
        "repository": {"full_name": REPO},
        "head_repository": {"full_name": REPO},
        "pull_requests": [
            {
                "number": 42,
                "base": {"repo": {"name": "migraine"}},
            }
        ],
    }
    run.update(run_overrides)
    return {"repository": {"full_name": REPO}, "workflow_run": run}


def make_pr(**overrides: object) -> dict:
    pr = {
        "number": 42,
        "state": "open",
        "draft": False,
        "body": "Adds a rollback flag.",
        "head": {"sha": HEAD_SHA, "repo": {"full_name": REPO}},
        "base": {"repo": {"full_name": REPO}},
    }
    pr.update(overrides)
    return pr


def make_check_runs() -> list[dict]:
    return [
        {
            "id": idx + 1,
            "name": name,
            "head_sha": HEAD_SHA,
            "status": "completed",
            "conclusion": "success",
            "started_at": f"2026-01-01T00:00:{idx:02d}Z",
        }
        for idx, name in enumerate(REQUIRED_CHECKS)
    ]


class MockGitHubHandler(BaseHTTPRequestHandler):
    def log_message(self, *args: object) -> None:  # keep test output quiet
        pass

    def _handle(self) -> None:
        parsed = urllib.parse.urlsplit(self.path)
        path = parsed.path
        length = int(self.headers.get("Content-Length") or 0)
        raw_body = self.rfile.read(length) if length else b""
        body = json.loads(raw_body.decode("utf-8")) if raw_body else None
        record = {
            "method": self.command,
            "path": path,
            "query": urllib.parse.parse_qs(parsed.query),
            "headers": dict(self.headers),
            "body": body,
        }
        self.server.requests.append(record)  # type: ignore[attr-defined]

        route = (self.command, path)
        if route == ("GET", f"/repos/{REPO}/installation"):
            auth = self.headers.get("Authorization", "")
            if auth != f"Bearer {self.server.jwt}" and not auth.startswith("Bearer ey"):
                self._send(401, {"message": "Bad credentials"})
                return
            self._send(200, {"id": INSTALLATION_ID})
        elif route == ("POST", f"/app/installations/{INSTALLATION_ID}/access_tokens"):
            self._send(201, {"token": FAKE_TOKEN, "expires_at": "2026-01-01T01:00:00Z"})
        elif route == ("GET", "/app"):
            self._send(200, {"slug": APP_SLUG})
        elif route == ("GET", f"/repos/{REPO}/pulls/42"):
            self._send(200, copy.deepcopy(self.server.pr))  # type: ignore[attr-defined]
        elif route == ("GET", f"/repos/{REPO}/commits/{HEAD_SHA}/check-runs"):
            self._send(200, {"total_count": len(self.server.check_runs), "check_runs": copy.deepcopy(self.server.check_runs)})  # type: ignore[attr-defined]
        elif route == ("GET", f"/repos/{REPO}/pulls/42/files"):
            self._send(200, copy.deepcopy(self.server.files))  # type: ignore[attr-defined]
        elif route == ("GET", f"/repos/{REPO}/pulls/42/reviews"):
            self._send(200, copy.deepcopy(self.server.reviews))  # type: ignore[attr-defined]
        elif route == ("POST", f"/repos/{REPO}/pulls/42/reviews"):
            self.server.posted_reviews.append(body)  # type: ignore[attr-defined]
            self.server.reviews.append({  # type: ignore[attr-defined]
                "id": 9000 + len(self.server.posted_reviews),  # type: ignore[attr-defined]
                "state": "APPROVED",
                "commit_id": body.get("commit_id"),
                "body": body.get("body"),
                "user": {"login": BOT_LOGIN},
            })
            self._send(201, {"id": 9999, "state": "APPROVED"})
        else:
            self._send(404, {"message": f"Unexpected route {route}"})

    def _send(self, status: int, payload: object) -> None:
        data = json.dumps(payload).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    do_GET = _handle
    do_POST = _handle


class AutomatedReviewTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.private_pem, cls.public_pem = generate_ephemeral_key()

    def setUp(self) -> None:
        self.server = ThreadingHTTPServer(("127.0.0.1", 0), MockGitHubHandler)
        self.server.requests = []  # type: ignore[attr-defined]
        self.server.jwt = None  # type: ignore[attr-defined]
        self.server.pr = make_pr()  # type: ignore[attr-defined]
        self.server.check_runs = make_check_runs()  # type: ignore[attr-defined]
        self.server.files = [{"filename": "cmd/root.go", "status": "modified"}]  # type: ignore[attr-defined]
        self.server.reviews = []  # type: ignore[attr-defined]
        self.server.posted_reviews = []  # type: ignore[attr-defined]
        self.thread = threading.Thread(
            target=self.server.serve_forever, kwargs={"poll_interval": 0.05}, daemon=True
        )
        self.thread.start()
        self.api_url = f"http://127.0.0.1:{self.server.server_port}"

    def tearDown(self) -> None:
        self.server.shutdown()
        self.server.server_close()
        self.thread.join(timeout=2)

    def run_review(self, event: dict | None = None, out: io.StringIO | None = None) -> bool:
        return evaluate_and_review(
            event or make_event(),
            app_id=APP_ID,
            private_key_pem=self.private_pem,
            api_base_url=self.api_url,
            now=NOW,
            out=out or io.StringIO(),
        )

    def posted_reviews(self) -> list[dict]:
        return [
            r for r in self.server.requests  # type: ignore[attr-defined]
            if r["method"] == "POST" and r["path"] == f"/repos/{REPO}/pulls/42/reviews"
        ]

    def test_jwt_format_claims_and_rs256_signature(self) -> None:
        jwt = build_app_jwt(APP_ID, self.private_pem, now=NOW)
        parts = jwt.split(".")
        self.assertEqual(len(parts), 3)

        def decode(segment: str) -> dict:
            padded = segment + "=" * (-len(segment) % 4)
            return json.loads(base64.urlsafe_b64decode(padded))

        self.assertEqual(decode(parts[0]), {"alg": "RS256", "typ": "JWT"})
        payload = decode(parts[1])
        self.assertEqual(payload, {"iat": NOW - 60, "exp": NOW + 600, "iss": APP_ID})

        with tempfile.TemporaryDirectory() as tmp_dir:
            data_path = Path(tmp_dir) / "signing-input.txt"
            sig_path = Path(tmp_dir) / "sig.bin"
            pub_path = Path(tmp_dir) / "pub.pem"
            data_path.write_bytes(f"{parts[0]}.{parts[1]}".encode("ascii"))
            sig_path.write_bytes(base64.urlsafe_b64decode(parts[2] + "=" * (-len(parts[2]) % 4)))
            pub_path.write_text(self.public_pem, encoding="utf-8")
            proc = subprocess.run(
                ["openssl", "dgst", "-sha256", "-verify", str(pub_path), "-signature", str(sig_path), str(data_path)],
                capture_output=True,
                text=True,
                check=False,
            )
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertIn("Verified OK", proc.stdout)

    def test_token_api_flow_and_valid_approval_exactly_once(self) -> None:
        out = io.StringIO()
        self.assertTrue(self.run_review(out=out))
        self.assertFalse(self.run_review(out=out))

        posts = self.posted_reviews()
        self.assertEqual(len(posts), 1)
        payload = posts[0]["body"]
        self.assertEqual(payload["event"], "APPROVE")
        self.assertEqual(payload["commit_id"], HEAD_SHA)
        self.assertIn(HEAD_SHA, payload["body"])
        for check in REQUIRED_CHECKS:
            self.assertIn(check, payload["body"])
        self.assertIn("already approved", out.getvalue())

        # Token exchange went through installation lookup -> access token.
        paths = [(r["method"], r["path"]) for r in self.server.requests]  # type: ignore[attr-defined]
        self.assertIn(("GET", f"/repos/{REPO}/installation"), paths)
        self.assertIn(("POST", f"/app/installations/{INSTALLATION_ID}/access_tokens"), paths)
        # Never merges and never touches non-loopback GitHub endpoints.
        self.assertFalse(any("merge" in r["path"] for r in self.server.requests))  # type: ignore[attr-defined]

    def test_fork_workflow_run_refused_before_token_exchange(self) -> None:
        event = make_event(head_repository={"full_name": "attacker/migraine"})
        with self.assertRaises(ReviewBotRefusal):
            self.run_review(event)
        self.assertEqual(self.server.requests, [])  # type: ignore[attr-defined]
        self.assertEqual(self.posted_reviews(), [])

    def test_fork_pr_head_repo_refused(self) -> None:
        self.server.pr = make_pr(head={"sha": HEAD_SHA, "repo": {"full_name": "attacker/migraine"}})  # type: ignore[attr-defined]
        with self.assertRaisesRegex(ReviewBotRefusal, "fork refused"):
            self.run_review()
        self.assertEqual(self.posted_reviews(), [])

    def test_draft_pr_refused(self) -> None:
        self.server.pr = make_pr(draft=True)  # type: ignore[attr-defined]
        with self.assertRaisesRegex(ReviewBotRefusal, "draft"):
            self.run_review()
        self.assertEqual(self.posted_reviews(), [])

    def test_stale_head_sha_refused(self) -> None:
        self.server.pr = make_pr(head={"sha": OLD_SHA, "repo": {"full_name": REPO}})  # type: ignore[attr-defined]
        with self.assertRaisesRegex(ReviewBotRefusal, "stale"):
            self.run_review()
        self.assertEqual(self.posted_reviews(), [])

    def test_failed_check_and_newer_rerun_failure_refused(self) -> None:
        runs = make_check_runs()
        runs[0] = {**runs[0], "conclusion": "failure"}
        self.server.check_runs = runs  # type: ignore[attr-defined]
        with self.assertRaisesRegex(ReviewBotRefusal, "test"):
            self.run_review()
        self.assertEqual(self.posted_reviews(), [])

        # An older green run must not mask a newer failed re-run of the same name.
        self.server.check_runs = make_check_runs() + [{  # type: ignore[attr-defined]
            "id": 99,
            "name": "test",
            "head_sha": HEAD_SHA,
            "status": "completed",
            "conclusion": "failure",
            "started_at": "2026-01-01T01:00:00Z",
        }]  # type: ignore[attr-defined]
        with self.assertRaisesRegex(ReviewBotRefusal, "test"):
            self.run_review()
        self.assertEqual(self.posted_reviews(), [])

    def test_missing_and_incomplete_checks_refused(self) -> None:
        self.server.check_runs = [r for r in make_check_runs() if r["name"] != "gitleaks"]  # type: ignore[attr-defined]
        with self.assertRaisesRegex(ReviewBotRefusal, "Missing required check: gitleaks"):
            self.run_review()
        self.assertEqual(self.posted_reviews(), [])

        runs = make_check_runs()
        runs[3] = {**runs[3], "status": "in_progress", "conclusion": None}
        self.server.check_runs = runs  # type: ignore[attr-defined]
        with self.assertRaisesRegex(ReviewBotRefusal, "lint"):
            self.run_review()
        self.assertEqual(self.posted_reviews(), [])

    def test_sensitive_diff_without_marker_refused_and_with_marker_approved(self) -> None:
        self.server.files = [{"filename": ".github/workflows/release.yml", "status": "modified"}]  # type: ignore[attr-defined]
        with self.assertRaisesRegex(ReviewBotRefusal, REVIEW_MARKER):
            self.run_review()
        self.assertEqual(self.posted_reviews(), [])

        # Marker matching is case-sensitive and exact.
        self.server.pr = make_pr(body="independent review: passed")  # type: ignore[attr-defined]
        with self.assertRaises(ReviewBotRefusal):
            self.run_review()
        self.assertEqual(self.posted_reviews(), [])

        self.server.pr = make_pr(body=f"Reviewed by a second maintainer.\n{REVIEW_MARKER}\n")  # type: ignore[attr-defined]
        self.assertTrue(self.run_review())
        self.assertEqual(len(self.posted_reviews()), 1)
        self.assertEqual(self.server.pr["body"].count(REVIEW_MARKER), 1)  # type: ignore[attr-defined]

    def test_non_success_and_push_workflow_runs_refused(self) -> None:
        with self.assertRaises(ReviewBotRefusal):
            self.run_review(make_event(conclusion="failure"))
        with self.assertRaises(ReviewBotRefusal):
            self.run_review(make_event(event="push"))
        self.assertEqual(self.server.requests, [])  # type: ignore[attr-defined]

    def test_sensitive_path_matching(self) -> None:
        self.assertTrue(is_sensitive_path(".github/workflows/secret-scan.yml"))
        self.assertTrue(is_sensitive_path("scripts/scan-secrets.sh"))
        self.assertFalse(is_sensitive_path("docs/review-bot.md"))
        self.assertFalse(is_sensitive_path("cmd/root.go"))

    def test_api_url_validation(self) -> None:
        self.assertEqual(validate_api_base_url(DEFAULT_API_URL), DEFAULT_API_URL)
        with self.assertRaises(ReviewBotError):
            validate_api_base_url("http://api.github.com")
        with self.assertRaises(ReviewBotError):
            validate_api_base_url("https://api.github.com?x=1")

    def test_main_fails_closed_on_api_error_and_logs_no_secrets(self) -> None:
        # Build a JWT via evaluate_and_review first so we know its exact value.
        jwt = build_app_jwt(APP_ID, self.private_pem, now=NOW)
        self.server.jwt = jwt  # type: ignore[attr-defined]
        # Force an API failure on the check-runs endpoint by pointing at a
        # server whose commit SHA route is not registered.
        bad_event = make_event(head_sha=OLD_SHA)
        self.server.pr = make_pr(head={"sha": OLD_SHA, "repo": {"full_name": REPO}})  # type: ignore[attr-defined]
        with tempfile.NamedTemporaryFile("w", suffix=".json", delete=False) as handle:
            json.dump(bad_event, handle)
            event_file = handle.name
        out_buf, err_buf = io.StringIO(), io.StringIO()
        env = {
            "REVIEW_APP_ID": APP_ID,
            "REVIEW_APP_PRIVATE_KEY": self.private_pem,
            "GITHUB_API_URL": self.api_url,
            "GITHUB_EVENT_PATH": event_file,
        }
        try:
            with mock.patch("sys.stdout", out_buf), mock.patch("sys.stderr", err_buf):
                rc = main(env=env)
        finally:
            Path(event_file).unlink(missing_ok=True)
        self.assertEqual(rc, 1)
        combined = out_buf.getvalue() + err_buf.getvalue()
        self.assertIn("Automated review failed closed", combined)
        self.assertNotIn(self.private_pem.strip(), combined)
        self.assertNotIn(self.private_pem.splitlines()[1], combined)
        self.assertNotIn(jwt, combined)
        self.assertNotIn(FAKE_TOKEN, combined)

        # Success path logs also stay free of secrets.
        ok_event_file = tempfile.NamedTemporaryFile("w", suffix=".json", delete=False)
        try:
            json.dump(make_event(), ok_event_file)
            ok_event_file.close()
            out_buf, err_buf = io.StringIO(), io.StringIO()
            env["GITHUB_EVENT_PATH"] = ok_event_file.name
            with mock.patch("sys.stdout", out_buf), mock.patch("sys.stderr", err_buf):
                rc = main(env=env)
        finally:
            Path(ok_event_file.name).unlink(missing_ok=True)
        self.assertEqual(rc, 0, err_buf.getvalue())
        combined = out_buf.getvalue() + err_buf.getvalue()
        self.assertNotIn(self.private_pem.splitlines()[1], combined)
        self.assertNotIn(FAKE_TOKEN, combined)
        for part in jwt.split("."):
            self.assertNotIn(part, combined)

    def test_github_client_rejects_invalid_json_and_http_errors(self) -> None:
        client = GitHubClient(self.api_url)
        with self.assertRaises(ReviewBotError):
            client.get_json("/nonexistent", token=FAKE_TOKEN)


if __name__ == "__main__":
    unittest.main()
