"""Runs inside the hub: signs in, adds the server the hub itself lives on and puts a VPN there. It talks to the hub like
the panel does. Every line it prints is a step: name, state and, after a failure, the words of the hub.

For a hub on the computer of its owner it runs there: the app has signed in already and tells where the hub is."""

import http.client
import json
import os
import sys
import time

plan, _, key = sys.stdin.read().partition("\n")
plan = json.loads(plan)
hub, cookie = os.environ.get("HUB", "127.0.0.1:8000"), os.environ.get("HUB_COOKIE", "")


def step(*words):
    print(*[" ".join(str(word).split()) for word in words], flush=True)


def call(method, path, body=None):
    global cookie
    line = http.client.HTTPConnection(hub, timeout=300)
    headers = {
        "Content-Type": "application/json",
        "X-Requested-With": "vpnhub-setup",
        "Accept-Language": plan["lang"],
        "Cookie": cookie,
    }
    line.request(method, "/api/v1" + path, None if body is None else json.dumps(body), headers)
    answer = line.getresponse()
    said = answer.read()
    if answer.status >= 400:
        try:
            said = json.loads(said)["message"]
        except (ValueError, KeyError, TypeError):
            said = f"HTTP {answer.status}"
        raise RuntimeError(said)
    if fresh := answer.getheader("Set-Cookie"):
        cookie = fresh.split(";")[0]
    return json.loads(said)


def main():
    if not cookie:
        step("enter", "run")
        try:
            call("POST", "/auth/login", {"phone": plan["phone"], "password": plan["password"]})
        except RuntimeError as e:
            step("enter", "fail", e)
            return 1
        step("enter", "ok")

    step("vpn", "run")
    server = next((one for one in call("GET", "/servers") if one["ip"] == plan["ip"]), None)
    if server is None:
        server = call(
            "POST",
            "/servers",
            {
                "name": plan["name"],
                "location": plan["location"],
                "provider": plan.get("provider"),
                "ip": plan["ip"],
                "sshPort": str(plan["port"]),
                "sshUser": os.environ["SSH_USER"],
                "auth": "key",
                "secret": key,
            },
        )
    here = f"/servers/{server['id']}"
    if server["status"] != "online":
        call("POST", here + "/check")
        server = call("GET", here)
    if server["status"] != "online":
        step("vpn", "fail")
        return 1
    step("vpn", "ok")

    def now():
        return {one["proto"]: one for one in call("GET", here)["protocols"]}

    protocols = now()
    missing = [one for one in plan["protos"] if not protocols.get(one, {}).get("installed")]
    for one in plan["protos"]:
        step(one, "run" if one in missing else "ok")
    if missing:
        call("POST", here + "/vpns/amnezia/install", {"protos": missing})
    fixed = False
    until = time.monotonic() + 1200
    while missing and time.monotonic() < until:
        time.sleep(3)
        protocols = now()
        for one in [one for one in missing if protocols[one]["state"] != "installing"]:
            if protocols[one]["installed"]:
                step(one, "ok")
                missing.remove(one)
        failed = [one for one in missing if protocols[one]["state"] == "error"]
        if failed and not any(protocols[one]["state"] == "installing" for one in missing):
            if not fixed and any((protocols[one]["remediation"] or {}).get("kind") == "auto" for one in failed):
                fixed = True
                call("POST", here + "/vpns/amnezia/fix")
                continue
            break
    for one in missing:
        step(one, "fail", protocols[one]["error"] or "")

    if len(missing) == len(plan["protos"]):
        return 1
    # the owner is a member of a group like everybody else, otherwise their devices get no servers
    groups = call("GET", "/groups")
    group = groups[0] if groups else call("POST", "/groups", {"name": plan["group"]})
    if server["id"] not in json.dumps(group):
        call("PUT", f"/groups/{group['id']}/access/servers/{server['id']}")
    return 0


try:
    sys.exit(main())
except Exception as e:  # noqa: BLE001 — whatever it is, the person has to see it and not a silent stop
    step("vpn", "fail", e)
    sys.exit(1)
