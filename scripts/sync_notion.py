#!/usr/bin/env python3
"""Sync a GitHub PR lifecycle event to a Notion ticket's Status (found via its TASK-### Unique ID) (one-way, stdlib only)."""
import json
import os
import re
import sys
import time
import urllib.error
import urllib.request

NOTION_VERSION = "2022-06-28"
STATUS_PROPERTY = "Status"

# statuses that the action shouldn't touch since it can only be deliberatly be set by devs
PROTECTED_STATUSES = {"Blocked", "To do", "Done"}

# unique ID property for each ticket
UNIQUE_ID_PROPERTY = "ID"
TICKET_PREFIX = "TASK"
# ticket 'Done' on if the merged toarget is main.
DONE_BRANCH = "main"

# only tickets whose Department property has this value are ever updated.
DEPARTMENT_PROPERTY = "Department"
DEPARTMENT_VALUE = "Software Development"

TICKET_RE = re.compile(rf"\b{TICKET_PREFIX}-(\d+)\b", re.IGNORECASE)


def log(msg):
    print(msg, flush=True)


def find_ticket_number(pr):
    """Look for TASK-123 in the PR description, then the title, then the branch name."""
    sources = [
        pr.get("body") or "",
        pr.get("title") or "",
        (pr.get("head") or {}).get("ref") or "",
    ]
    for text in sources:
        m = TICKET_RE.search(text)
        if m:
            return int(m.group(1))
    return None


def find_page(db_id, number, token):
    """Query the database for the ticket with this Unique ID number."""
    result = notion_request(
        "POST",
        f"/databases/{db_id}/query",
        token,
        {"filter": {"property": UNIQUE_ID_PROPERTY, "unique_id": {"equals": number}}},
    )
    for page in result.get("results", []):
        uid = (page.get("properties", {}).get(UNIQUE_ID_PROPERTY) or {}).get("unique_id") or {}
        if uid.get("number") == number and (uid.get("prefix") or "").upper() == TICKET_PREFIX:
            return page
    return None


def page_title(page):
    """Return the title text of a Notion page."""
    for prop in (page.get("properties") or {}).values():
        if prop.get("type") == "title":
            return "".join(t.get("plain_text") or "" for t in prop.get("title") or [])
    return ""


def page_departments(page, token):
    """Return the names of the department pages the ticket's Department relation links to."""
    prop = (page.get("properties") or {}).get(DEPARTMENT_PROPERTY) or {}
    if prop.get("type") != "relation":
        return None
    names = []
    for linked in prop.get("relation") or []:
        names.append(page_title(notion_request("GET", f"/pages/{linked['id']}", token)))
    return names


def compute_status(action, pr):
    """Return (status, is_merge). status is None when the event should be ignored."""
    if action == "opened":
        return ("In progress" if pr.get("draft") else "In review"), False
    if action == "ready_for_review":
        return "In review", False
    if action == "converted_to_draft":
        return "In progress", False
    if action == "closed" and pr.get("merged"):
        if (pr.get("base") or {}).get("ref") != DONE_BRANCH:
            return None, False
        return "Done", True
    return None, False


def notion_request(method, path, token, body=None, retries=5):
    url = f"https://api.notion.com/v1{path}"
    data = json.dumps(body).encode() if body is not None else None
    headers = {
        "Authorization": f"Bearer {token}",
        "Notion-Version": NOTION_VERSION,
        "Content-Type": "application/json",
    }
    for attempt in range(retries):
        req = urllib.request.Request(url, data=data, headers=headers, method=method)
        try:
            with urllib.request.urlopen(req, timeout=30) as resp:
                return json.load(resp)
        except urllib.error.HTTPError as e:
            if e.code == 429 or e.code >= 500:
                wait = float(e.headers.get("Retry-After") or 2 ** attempt)
                log(f"Notion returned {e.code}; retrying in {wait:.0f}s")
                time.sleep(wait)
                continue
            detail = e.read().decode(errors="replace")
            raise RuntimeError(f"Notion API error {e.code}: {detail}") from e
        except urllib.error.URLError as e:
            log(f"Network error: {e}; retrying")
            time.sleep(2 ** attempt)
    raise RuntimeError("Notion API: retries exhausted")


def main():
    token = os.environ.get("NOTION_API_KEY")
    db_id = os.environ.get("NOTION_DATABASE_ID")
    if not token or not db_id:
        log("ERROR: NOTION_API_KEY and NOTION_DATABASE_ID must be set.")
        return 1

    with open(os.environ["GITHUB_EVENT_PATH"]) as f:
        event = json.load(f)
    action = event.get("action")
    pr = event.get("pull_request") or {}

    target, is_merge = compute_status(action, pr)
    if target is None:
        log(f"Event '{action}' (base: {(pr.get('base') or {}).get('ref')}) does not map to a status. Nothing to do.")
        return 0

    number = find_ticket_number(pr)
    if number is None:
        log(f"No {TICKET_PREFIX}-### ticket ID found in PR description, title, or branch name. Skipping.")
        return 0

    page = find_page(db_id, number, token)
    if page is None:
        log(f"No ticket {TICKET_PREFIX}-{number} found in the database. Skipping.")
        return 0
    page_id = page["id"]

    if page.get("archived") or page.get("in_trash"):
        log(f"{TICKET_PREFIX}-{number} is archived/trashed. Skipping.")
        return 0

    departments = page_departments(page, token)
    if departments is None:
        log(f"Property '{DEPARTMENT_PROPERTY}' is missing or not a relation. Skipping.")
        return 0
    if DEPARTMENT_VALUE.lower() not in [d.strip().lower() for d in departments]:
        log(f"{TICKET_PREFIX}-{number} is not a '{DEPARTMENT_VALUE}' ticket (Department: {departments or 'empty'}). Skipping.")
        return 0

    prop = (page.get("properties") or {}).get(STATUS_PROPERTY)
    if not prop or prop.get("type") != "status":
        log(f"Property '{STATUS_PROPERTY}' is missing or not a Status type. Skipping.")
        return 0

    current = ((prop.get("status") or {}).get("name"))
    if current == target:
        log(f"Already '{target}'. No update needed.")
        return 0
    if not is_merge and current in PROTECTED_STATUSES:
        log(f"Current status '{current}' is protected; not changing to '{target}'.")
        return 0

    notion_request(
        "PATCH",
        f"/pages/{page_id}",
        token,
        {"properties": {STATUS_PROPERTY: {"status": {"name": target}}}},
    )
    log(f"Updated {TICKET_PREFIX}-{number}: '{current}' -> '{target}' (event: {action}).")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except Exception as exc:  # log surface failures in the Actions log
        log(f"ERROR: {exc}")
        sys.exit(1)