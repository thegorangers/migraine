#!/usr/bin/env python3
"""Send a PR notification from a trusted workflow_run without leaking secrets."""

from __future__ import annotations

import html
import json
import os
from pathlib import Path
import sys
import urllib.error
import urllib.request


def build_message(pr: dict) -> str:
    number = pr.get("number")
    title = html.escape(str(pr.get("title", "")))
    url = html.escape(str(pr.get("html_url", "")), quote=True)
    user = pr.get("user") or {}
    login = html.escape(str(user.get("login", "unknown")))
    author_url = html.escape(str(user.get("html_url", "")), quote=True)
    return (
        f"Action: workflow completed successfully<br>"
        f"Author: <a href=\"{author_url}\">{login}</a><br>"
        f"PR: <a href=\"{url}\">{title}</a> ({number})"
    )


def send_message(token: str, chat_id: str, text: str, opener=urllib.request.urlopen) -> None:
    if not token or not chat_id:
        raise ValueError("Telegram credentials are not configured")
    # Do not include the token in an exception or log URL.
    payload = json.dumps({
        "chat_id": chat_id,
        "text": text,
        "parse_mode": "HTML",
        "disable_web_page_preview": True,
    }).encode("utf-8")
    request = urllib.request.Request(
        f"https://api.telegram.org/bot{token}/sendMessage",
        data=payload,
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    try:
        with opener(request, timeout=15) as response:
            status = getattr(response, "status", 200)
            if status < 200 or status >= 300:
                raise RuntimeError(f"Telegram API returned HTTP {status}")
    except urllib.error.HTTPError as exc:
        raise RuntimeError(f"Telegram API returned HTTP {exc.code}") from None
    except (urllib.error.URLError, TimeoutError, OSError) as exc:
        raise RuntimeError(f"Telegram API transport error: {type(exc).__name__}") from None


def main() -> int:
    event_path = os.environ.get("GITHUB_EVENT_PATH", "")
    if not event_path:
        print("GITHUB_EVENT_PATH is not set", file=sys.stderr)
        return 1
    event = json.loads(Path(event_path).read_text(encoding="utf-8"))
    run = event.get("workflow_run") or {}
    token = os.environ.get("TELEGRAM_TOKEN", "")
    chat_id = os.environ.get("TELEGRAM_TO", "")
    sent = 0
    for pr in run.get("pull_requests") or []:
        send_message(token, chat_id, build_message(pr))
        sent += 1
    print(f"Sent Telegram notifications for {sent} pull request(s)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
