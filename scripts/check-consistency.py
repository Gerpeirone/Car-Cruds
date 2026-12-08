"""HTTP + read-only PostgreSQL proofs. Only isolated cc-startup-audit-* projects."""
import argparse
from collections import Counter
import concurrent.futures
import datetime as dt
import hashlib
import http.client
import http.server
import json
import secrets
import socket
import subprocess
import threading
import time
import urllib.error
import urllib.request
from pathlib import Path


def docker(*args):
    return subprocess.check_output(["docker", *args], text=True, encoding="utf-8", stderr=subprocess.PIPE).strip()


def literal(value):
    return "'" + str(value).replace("'", "''") + "'"


class Audit:
    def __init__(self, args):
        import re
        if not re.fullmatch(r"cc-startup-audit-[a-z0-9-]+", args.project):
            raise ValueError("Solo se admite un proyecto aislado cc-startup-audit-*")
        if not 2 <= args.requests <= 24 or not 1 <= args.rounds <= 10:
            raise ValueError("Solicitudes: 2..24; rondas: 1..10")
        self.args, self.run = args, secrets.token_hex(6)
        self.prefix = "proof-" + self.run + "-"
        self.vehicles, self.users, self.results = [], [], []
        self.sql_evidence = []
        containers = {}
        for name in ["gateway", "rentals", "postgres"]:
            value = json.loads(docker("inspect", args.project + "-" + name + "-1"))[0]
            assert value["Config"]["Labels"]["com.docker.compose.project"] == args.project
            assert value["State"]["Running"], name + " no está funcionando"
            containers[name] = value
        ports = containers["gateway"]["NetworkSettings"]["Ports"]["8080/tcp"]
        assert len(ports) == 1 and ports[0]["HostIp"] in ("127.0.0.1", "::1")
        self.base = "http://127.0.0.1:" + ports[0]["HostPort"]
        env = dict(v.split("=", 1) for v in containers["gateway"]["Config"]["Env"])
        self.admin = {"id": "operador", "authorization": "Bearer " + env["AUTH_ADMIN_TOKEN"]}
        self.pg = args.project + "-postgres-1"
        # Uses a fixed offset only to choose future test dates; business validation
        # and the tested range boundaries remain in the real backend.
        self.today = dt.datetime.now(dt.timezone(dt.timedelta(hours=-3))).date()

    def sql(self, query):
        statement = "BEGIN READ ONLY; " + query + "; COMMIT;"
        raw = docker("exec", self.pg, "psql", "-X", "-qAt", "-v", "ON_ERROR_STOP=1", "-U", "postgres", "-d", "rentals", "-c", statement)
        value = json.loads(raw)
        self.sql_evidence.append({"sql": query, "rows": value})
        return value

    def request(self, path, body=None, user=None, key=None, method=None, raw=None, base=None, timeout=10):
        method = method or ("POST" if body is not None or raw is not None else "GET")
        headers = {"Content-Type": "application/json", "X-Request-ID": self.prefix + secrets.token_hex(8)}
        if user:
            if "cookie" in user:
                headers["Cookie"] = user["cookie"]
            else:
                headers["Authorization"] = user["authorization"]
        if key:
            headers["Idempotency-Key"] = key
        data = raw if raw is not None else (json.dumps(body).encode() if body is not None else None)
        request = urllib.request.Request((base or self.base) + path, data=data, headers=headers, method=method)
        started = time.perf_counter()
        try:
            response = urllib.request.urlopen(request, timeout=timeout)
        except urllib.error.HTTPError as error:
            response = error
        payload = json.loads(response.read())
        assert response.headers.get("X-Request-ID") == headers["X-Request-ID"]
        return {"method": method, "path": path, "key": key, "status": response.status,
                "body": payload, "requestID": headers["X-Request-ID"],
                "elapsedMs": round((time.perf_counter() - started) * 1000, 2)}

    def register(self):
        # Registration responses contain session cookies; those are never stored
        # in the evidence or printed. These are real distinct CUSTOMER accounts.
        suffix = secrets.token_hex(6)
        data = {"firstName": "Prueba", "lastName": "Concurrencia", "email": suffix + "@example.test",
                "dni": str(secrets.randbelow(70000000) + 10000000), "phone": "3515550123",
                "password": "Prueba #9 " + secrets.token_urlsafe(20)}
        data["passwordConfirmation"] = data["password"]
        req = urllib.request.Request(self.base + "/v1/auth/register", data=json.dumps(data).encode(),
                                     headers={"Content-Type": "application/json"})
        with urllib.request.urlopen(req, timeout=10) as response:
            account = json.loads(response.read())
            cookie = "; ".join(v.split(";", 1)[0] for v in response.headers.get_all("Set-Cookie"))
        assert account["role"] == "client"
        user = {"id": account["id"], "cookie": cookie}
        assert self.request("/v1/auth/me", user=user)["body"]["id"] == account["id"]
        self.users.append(user)
        return user

    def vehicle(self):
        name = self.prefix + "v" + str(len(self.vehicles))
        letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
        plate = "Q" + secrets.choice(letters) + str(secrets.randbelow(1000)).zfill(3) + "".join(secrets.choice(letters) for _ in range(2))
        body = {"vehicleId": name, "plate": plate, "year": 2024, "brand": "Prueba", "model": self.run,
                "category": "sedan", "transmission": "manual", "seats": 5, "dailyRateMinor": 1000000, "currency": "ARS"}
        result = self.request("/v1/vehicles", body, self.admin)
        assert result["status"] == 201, result
        self.vehicles.append(body)
        return name

    def booking(self, vehicle, start=10, days=2):
        return {"vehicleId": vehicle, "startsOn": str(self.today + dt.timedelta(days=start)),
                "endsOn": str(self.today + dt.timedelta(days=start + days)), "expectedTotalMinor": days * 1000000}

    def intent(self, body, user=0, key=None):
        return {"path": "/v1/me/reservations", "body": body, "user": self.users[user], "key": key or self.prefix + secrets.token_hex(8)}

    def parallel(self, intents):
        barrier = threading.Barrier(len(intents))
        def send(intent):
            barrier.wait(timeout=15)
            return self.request(**intent)
        with concurrent.futures.ThreadPoolExecutor(max_workers=len(intents)) as pool:
            return list(pool.map(send, intents))

    def snapshot(self, vehicles, keys):
        vs = ",".join(map(literal, vehicles))
        ks = ",".join(map(literal, keys)) or "NULL"
        return self.sql("SELECT json_build_object(" +
            "'reservations',(SELECT coalesce(json_agg(t),'[]'::json) FROM (SELECT * FROM rental_reservations WHERE vehicle_id IN (" + vs + ") ORDER BY id)t)," +
            "'agenda',(SELECT coalesce(json_agg(t),'[]'::json) FROM (SELECT id,reservation_id,vehicle_id,starts_on,ends_on,occupied,kind,period::text FROM rental_agenda WHERE vehicle_id IN (" + vs + ") ORDER BY id)t)," +
            "'idempotency',(SELECT coalesce(json_agg(t),'[]'::json) FROM (SELECT app,operation,key,fingerprint,response_status,response_json FROM rental_idempotency WHERE key IN (" + ks + ") ORDER BY app,key)t)," +
            "'outbox',(SELECT count(*) FROM rental_outbox WHERE payload->>'vehicleId' IN (" + vs + ")))")

    def check(self, name, fn):
        try:
            detail = fn()
            self.results.append({"name": name, "status": "PASS", **detail})
            replies = detail.get("http", [])
            if "upstream" in detail:
                replies = [detail["upstream"], detail["replay"]]
            counts = Counter(r["status"] for r in replies)
            summary = " HTTP=" + ",".join(str(k) + "x" + str(v) for k, v in sorted(counts.items())) if counts else ""
            if detail.get("retryHttp"):
                settled = Counter(r["status"] for r in detail["finalHttp"])
                summary += " retries=" + str(len(detail["retryHttp"])) + " final=" + str(dict(settled))
            database = detail.get("database", {})
            if "reservations" in database:
                summary += " SQL reservations/agenda/keys=" + "/".join(str(len(database[k])) for k in ["reservations", "agenda", "idempotency"])
            print("PASS " + name + summary, flush=True)
        except Exception as error:
            self.results.append({"name": name, "status": "FAIL", "error": str(error).splitlines()[0]})
            print("FAIL " + name + ": " + str(error).splitlines()[0], flush=True)

    def race(self, kind):
        vehicle = self.vehicle()
        vehicles = [vehicle]
        if kind == "different-vehicles":
            vehicles += [self.vehicle() for _ in range(3)]
        intents = [self.intent(self.booking(vehicle), i % 2) for i in range(2)]
        wins = 1
        if kind == "many":
            intents = [self.intent(self.booking(vehicle), i % 2) for i in range(self.args.requests)]
        elif kind == "maintenance":
            payload = self.booking(vehicle)
            intents[1] = {"path": "/v1/maintenance", "user": self.admin, "key": self.prefix + secrets.token_hex(8),
                          "body": {k: v for k, v in payload.items() if k != "expectedTotalMinor"}}
        elif kind == "different-vehicles":
            intents = [self.intent(self.booking(v), i % 2) for i, v in enumerate(vehicles)]
            wins = len(vehicles)
        elif kind == "adjacent-periods":
            intents = [self.intent(self.booking(vehicle, 10 + i * 2), i % 2) for i in range(3)]
            wins = 3
        replies = self.parallel(intents)
        before_retry = self.snapshot(vehicles, [x["key"] for x in intents])
        initial, retries = list(replies), []
        # A 503 is uncertain/transient, not proof of a business conflict. Keep
        # the original response and resolve it with the identical intent/key.
        # PostgreSQL can abort an exclusion-constraint race with 40P01.
        for index, reply in enumerate(replies):
            for attempt in range(3):
                if reply["status"] != 503:
                    break
                time.sleep(.1 * (attempt + 1))
                reply = self.request(**intents[index])
                retries.append(reply)
            replies[index] = reply
        snapshot = self.snapshot(vehicles, [x["key"] for x in intents])
        detail = {"http": initial, "retryHttp": retries, "finalHttp": replies,
                  "databaseBeforeRetries": before_retry, "database": snapshot}
        for intent, reply in zip(intents, replies):
            if reply["status"] == 201 and intent["path"] == "/v1/me/reservations":
                assert reply["body"]["customerId"] == intent["user"]["id"], detail
        # Keep the observations even when the expected count fails.
        assert sum(r["status"] == 201 for r in replies) == wins, detail
        assert all(r["status"] == 201 or (r["status"] == 409 and r["body"]["code"] == "VEHICLE_UNAVAILABLE") for r in replies), detail
        assert len(snapshot["agenda"]) == wins and snapshot["outbox"] == 0, detail
        reservations = sum(r["path"] != "/v1/maintenance" and r["status"] == 201 for r in replies)
        assert len(snapshot["reservations"]) == reservations, detail
        return detail

    def idempotency(self, kind):
        vehicle, key = self.vehicle(), self.prefix + secrets.token_hex(8)
        body = self.booking(vehicle)
        request = self.intent(body, key=key)
        first = self.request(**request)
        assert first["status"] == 201, first
        if kind == "different-body":
            changed = dict(body, expectedTotalMinor=body["expectedTotalMinor"] + 1)
            replies = [first, self.request(**dict(request, body=changed))]
            assert replies[-1]["status"] == 409 and replies[-1]["body"]["code"] == "IDEMPOTENCY_KEY_REUSED", replies
        elif kind == "restart":
            cancelled = self.request("/v1/reservations/" + first["body"]["id"], user=self.admin, method="DELETE")
            assert cancelled["status"] == 200
            docker("restart", self.args.project + "-rentals-1")
            self.wait_ready()
            replies = [first, self.request(**request)]
        else:
            raw = json.dumps(dict(reversed(list(body.items()))), indent=2).encode()
            replies = [first, self.request(**dict(request, body=None, raw=raw))]
        if kind != "different-body":
            assert replies[1]["status"] == 201 and replies[1]["body"] == first["body"], replies
        snapshot = self.snapshot([vehicle], [key])
        assert len(snapshot["reservations"]) == len(snapshot["agenda"]) == len(snapshot["idempotency"]) == 1
        if kind == "restart":
            assert snapshot["reservations"][0]["status"] == "CANCELLED"
            assert snapshot["idempotency"][0]["response_json"]["status"] == "RESERVED"
        return {"http": replies, "database": snapshot}

    def concurrent_key(self, changed=False, scoped=False):
        vehicles = [self.vehicle()]
        if scoped:
            vehicles.append(self.vehicle())
        key = self.prefix + secrets.token_hex(8)
        intents = [self.intent(self.booking(vehicles[0]), key=key) for _ in range(self.args.requests)]
        if changed:
            intents = [intents[0], self.intent(self.booking(vehicles[0], start=20), key=key)]
        if scoped:
            intents = [intents[0], self.intent(self.booking(vehicles[1]), user=1, key=key)]
        replies = self.parallel(intents)
        snapshot = self.snapshot(vehicles, [key])
        expected = 2 if scoped else 1
        assert len(snapshot["reservations"]) == len(snapshot["agenda"]) == len(snapshot["idempotency"]) == expected
        if changed:
            assert sorted(r["status"] for r in replies) == [201, 409]
            assert next(r for r in replies if r["status"] == 409)["body"]["code"] == "IDEMPOTENCY_KEY_REUSED"
        else:
            assert all(r["status"] == 201 for r in replies)
            assert len({r["body"]["id"] for r in replies}) == expected
            if not scoped:
                assert len({json.dumps(r["body"], sort_keys=True) for r in replies}) == 1
        return {"http": replies, "database": snapshot}

    def wait_ready(self):
        deadline = time.monotonic() + 45
        while time.monotonic() < deadline:
            try:
                if self.request("/v1/me/reservations", user=self.users[0])["status"] == 200:
                    return
            except Exception:
                pass
            time.sleep(.3)
        raise RuntimeError("El backend aislado no recuperó disponibilidad")

    def lost_response(self, timeout=False):
        vehicle, key = self.vehicle(), self.prefix + secrets.token_hex(8)
        body, audit = self.booking(vehicle), self
        class Proxy(http.server.BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass
            def do_POST(self):
                self.rfile.read(int(self.headers.get("Content-Length", 0)))
                try:
                    self.server.committed = audit.request(**audit.intent(body, key=key))
                    self.server.committed_at = time.perf_counter()
                finally:
                    self.server.done.set()
                if timeout:
                    time.sleep(1)
                self.connection.shutdown(socket.SHUT_RDWR)
                self.connection.close()
        with http.server.ThreadingHTTPServer(("127.0.0.1", 0), Proxy) as server:
            server.daemon_threads = True
            server.done = threading.Event()
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()
            failure = None
            try:
                self.request("/v1/me/reservations", body, self.users[0], key,
                             base="http://127.0.0.1:" + str(server.server_port), timeout=.25 if timeout else 5)
            except (urllib.error.URLError, TimeoutError, ConnectionError, http.client.HTTPException) as error:
                failure = type(error).__name__
                failed_at = time.perf_counter()
            assert server.done.wait(15) and failure
            assert server.committed_at <= failed_at, "El fallo no ocurrió después del commit"
            server.shutdown()
            committed = server.committed
        assert committed["status"] == 201
        before_retry = self.snapshot([vehicle], [key])
        replay = self.request(**self.intent(body, key=key))
        assert replay["status"] == 201 and replay["body"] == committed["body"]
        after_retry = self.snapshot([vehicle], [key])
        assert before_retry == after_retry and len(after_retry["reservations"]) == 1
        return {"clientFailure": failure, "failureObservedAfterCommit": True, "upstream": committed, "replay": replay, "beforeRetry": before_retry, "database": after_retry}

    def rejected(self, malformed=False):
        vehicle, key = self.vehicle(), self.prefix + secrets.token_hex(8)
        body = self.booking(vehicle)
        if malformed:
            body.pop("vehicleId")
        else:
            body["expectedTotalMinor"] += 1
        reply = self.request(**self.intent(body, key=key))
        snapshot = self.snapshot([vehicle], [key])
        assert reply["status"] == (400 if malformed else 409), reply
        assert not snapshot["reservations"] and not snapshot["agenda"] and snapshot["outbox"] == 0
        assert len(snapshot["idempotency"]) == (0 if malformed else 1)
        return {"http": [reply], "database": snapshot}

    def storage_outage(self):
        vehicle, key = self.vehicle(), self.prefix + secrets.token_hex(8)
        request = self.intent(self.booking(vehicle), key=key)
        docker("stop", self.pg)
        try:
            failed = self.request(**request)
            assert failed["status"] == 503, failed
        finally:
            docker("start", self.pg)
            self.wait_ready()
        before = self.snapshot([vehicle], [key])
        assert not before["reservations"] and not before["agenda"] and not before["idempotency"]
        replay = self.request(**request)
        assert replay["status"] == 201, replay
        after = self.snapshot([vehicle], [key])
        assert len(after["reservations"]) == len(after["agenda"]) == len(after["idempotency"]) == 1
        return {"http": [failed, replay], "beforeRetry": before, "database": after}

    def invariants(self):
        result = self.sql("SELECT json_build_object(" +
            "'overlaps',(SELECT count(*) FROM rental_agenda a JOIN rental_agenda b ON a.id<b.id AND a.vehicle_id=b.vehicle_id AND a.period && b.period WHERE a.occupied AND b.occupied)," +
            "'missingAgenda',(SELECT count(*) FROM rental_reservations r LEFT JOIN rental_agenda a ON a.reservation_id=r.id WHERE a.id IS NULL)," +
            "'orphanAgenda',(SELECT count(*) FROM rental_agenda a LEFT JOIN rental_reservations r ON r.id=a.reservation_id WHERE a.kind='RESERVATION' AND r.id IS NULL)," +
            "'kindMismatch',(SELECT count(*) FROM rental_agenda WHERE (kind='MAINTENANCE')<>(reservation_id IS NULL))," +
            "'inconsistentState',(SELECT count(*) FROM rental_reservations r JOIN rental_agenda a ON a.reservation_id=r.id WHERE a.vehicle_id<>r.vehicle_id OR a.starts_on<>r.starts_on OR a.ends_on<>r.ends_on OR a.occupied<>(r.status IN ('RESERVED','ACTIVE')))," +
            "'overlappingReservations',(SELECT count(*) FROM rental_reservations a JOIN rental_reservations b ON a.id<b.id AND a.vehicle_id=b.vehicle_id AND daterange(a.starts_on,a.ends_on,'[)') && daterange(b.starts_on,b.ends_on,'[)') WHERE a.status IN ('RESERVED','ACTIVE') AND b.status IN ('RESERVED','ACTIVE'))," +
            "'duplicateIdempotencyKeys',(SELECT count(*) FROM (SELECT app,operation,key FROM rental_idempotency GROUP BY app,operation,key HAVING count(*)>1)t)," +
            "'multipleActive',(SELECT count(*) FROM (SELECT vehicle_id FROM rental_reservations WHERE status='ACTIVE' GROUP BY vehicle_id HAVING count(*)>1)t))")
        assert all(v == 0 for v in result.values()), result
        return {"database": result}

    def cleanup(self):
        ids = ",".join(literal(v["vehicleId"]) for v in self.vehicles)
        if not ids:
            return
        rows = self.sql("SELECT coalesce(json_agg(t),'[]'::json) FROM (SELECT id,status FROM rental_reservations WHERE vehicle_id IN (" + ids + "))t")
        for row in rows:
            if row["status"] == "RESERVED":
                assert self.request("/v1/reservations/" + row["id"], user=self.admin, method="DELETE")["status"] == 200
        for body in self.vehicles:
            current = self.request("/v1/vehicles/" + body["vehicleId"], user=self.admin)["body"]
            assert self.request("/v1/vehicles/" + body["vehicleId"], dict(body, active=False, version=current["version"]), self.admin, method="PUT")["status"] == 200


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--project", required=True)
    parser.add_argument("--requests", type=int, default=16)
    parser.add_argument("--rounds", type=int, default=3)
    parser.add_argument("--skip-db-outage", action="store_true")
    parser.add_argument("--pause-before-cleanup", action="store_true",
                        help="pausar para consultar los registros desde otra terminal durante el examen")
    parser.add_argument("--output", default="output/consistency-latest.json")
    args = parser.parse_args()
    audit = Audit(args)
    print("RUN project=" + args.project + " prefix=" + audit.prefix, flush=True)
    try:
        audit.register()
        audit.register()
        metadata = audit.sql("SELECT json_build_object('version',version(),'isolation',current_setting('transaction_isolation'),'constraints',(SELECT json_agg(t) FROM (SELECT conname,pg_get_constraintdef(oid) AS definition FROM pg_constraint WHERE conrelid IN ('rental_agenda'::regclass,'rental_idempotency'::regclass,'rental_reservations'::regclass))t),'indexes',(SELECT json_agg(t) FROM (SELECT indexname,indexdef FROM pg_indexes WHERE tablename IN ('rental_reservations','rental_idempotency'))t))")
        for iteration in range(args.rounds):
            for case in ["two-users", "many", "maintenance", "different-vehicles", "adjacent-periods"]:
                audit.check(case + " round=" + str(iteration + 1), lambda case=case: audit.race(case))
        for case in ["same-request", "different-body", "restart"]:
            audit.check("idempotency " + case, lambda case=case: audit.idempotency(case))
        audit.check("concurrent same key", audit.concurrent_key)
        audit.check("concurrent changed payload", lambda: audit.concurrent_key(changed=True))
        audit.check("same key scoped to two users", lambda: audit.concurrent_key(scoped=True))
        audit.check("lost response after commit", audit.lost_response)
        audit.check("client timeout after commit", lambda: audit.lost_response(timeout=True))
        audit.check("rejected price, no partial business writes", audit.rejected)
        audit.check("malformed request, no ledger write", lambda: audit.rejected(malformed=True))
        if not args.skip_db_outage:
            audit.check("PostgreSQL outage and same-key recovery", audit.storage_outage)
        audit.check("database invariants before cleanup", audit.invariants)
        if args.pause_before_cleanup:
            input("Registros disponibles en PostgreSQL. Enter para cancelar solo estas reservas y desactivar sus vehículos: ")
    finally:
        audit.check("cleanup own fixtures", lambda: (audit.cleanup() or {}))
        audit.check("database invariants after cleanup", audit.invariants)
        report = {"run": audit.run, "project": args.project, "gateway": audit.base,
                  "users": [{"id": u["id"], "role": "client"} for u in audit.users],
                  "requestsPerRace": args.requests, "rounds": args.rounds,
                  "metadata": locals().get("metadata"), "results": audit.results, "sqlEvidence": audit.sql_evidence}
        path = Path(args.output)
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    return 0 if all(r["status"] == "PASS" for r in audit.results) else 1


if __name__ == "__main__":
    raise SystemExit(main())
